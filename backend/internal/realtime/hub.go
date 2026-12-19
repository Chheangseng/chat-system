package realtime

import (
	"context"
	"encoding/json"
	"log"
	"sync"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const redisEventsChannel = "chat:rt:events"

type busEnvelope struct {
	Origin  string          `json:"o"`
	RoomID  *uuid.UUID      `json:"r,omitempty"`
	UserIDs []uuid.UUID     `json:"u,omitempty"`
	Data    json.RawMessage `json:"d"`
}

type Hub struct {
	mu      sync.RWMutex
	clients map[uuid.UUID]map[*Client]struct{}
	rooms   map[uuid.UUID]map[*Client]struct{}

	instanceID string
	redis      *redis.Client

	jobs   chan func()
	stopCh chan struct{}
	once   sync.Once
	wg     sync.WaitGroup
}

func NewHub() *Hub {
	return NewHubWithRedis(nil, 64, 1024)
}

func NewHubWithRedis(redisClient *redis.Client, workers, queueSize int) *Hub {
	if workers <= 0 {
		workers = 64
	}
	if queueSize <= 0 {
		queueSize = 1024
	}
	h := &Hub{
		clients:    make(map[uuid.UUID]map[*Client]struct{}),
		rooms:      make(map[uuid.UUID]map[*Client]struct{}),
		instanceID: uuid.NewString(),
		redis:      redisClient,
		jobs:       make(chan func(), queueSize),
		stopCh:     make(chan struct{}),
	}

	for range workers {
		h.wg.Add(1)
		go h.worker()
	}
	if redisClient != nil {
		h.wg.Add(1)
		go h.runSubscriber()
	}
	return h
}

func (h *Hub) worker() {
	defer h.wg.Done()
	for {
		select {
		case <-h.stopCh:
			return
		case fn := <-h.jobs:
			if fn != nil {
				fn()
			}
		}
	}
}

// Submit runs an inbound WS task on the bounded worker pool so ReadPump stays responsive.
func (h *Hub) Submit(fn func()) bool {
	select {
	case h.jobs <- fn:
		return true
	default:
		return false
	}
}

func (h *Hub) Close() {
	h.once.Do(func() {
		close(h.stopCh)
	})
	h.wg.Wait()
}

func (h *Hub) Register(c *Client, initialRooms []uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.clients[c.userID] == nil {
		h.clients[c.userID] = make(map[*Client]struct{})
	}
	h.clients[c.userID][c] = struct{}{}

	for _, roomID := range initialRooms {
		c.rooms[roomID] = struct{}{}
		if h.rooms[roomID] == nil {
			h.rooms[roomID] = make(map[*Client]struct{})
		}
		h.rooms[roomID][c] = struct{}{}
	}
}

func (h *Hub) Unregister(c *Client) {
	h.mu.Lock()
	if userClients, ok := h.clients[c.userID]; ok {
		if _, exists := userClients[c]; exists {
			delete(userClients, c)
		}
		if len(userClients) == 0 {
			delete(h.clients, c.userID)
		}
	}
	for roomID := range c.rooms {
		if roomClients, ok := h.rooms[roomID]; ok {
			delete(roomClients, c)
			if len(roomClients) == 0 {
				delete(h.rooms, roomID)
			}
		}
	}
	clear(c.rooms)
	h.mu.Unlock()

	// Signal shutdown via closeOnce — never close c.send, preventing send-on-closed-channel panics.
	c.closeSignal()
}

func (h *Hub) SubscribeClientToRoom(c *Client, roomID uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	userClients, ok := h.clients[c.userID]
	if !ok {
		return
	}
	if _, exists := userClients[c]; !exists {
		return
	}
	c.rooms[roomID] = struct{}{}
	if h.rooms[roomID] == nil {
		h.rooms[roomID] = make(map[*Client]struct{})
	}
	h.rooms[roomID][c] = struct{}{}
}

func (h *Hub) UnsubscribeClientFromRoom(c *Client, roomID uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(c.rooms, roomID)
	if roomClients, ok := h.rooms[roomID]; ok {
		delete(roomClients, c)
		if len(roomClients) == 0 {
			delete(h.rooms, roomID)
		}
	}
}

func (h *Hub) SubscribeUserToRoom(userID, roomID uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	userClients, ok := h.clients[userID]
	if !ok {
		return
	}
	if h.rooms[roomID] == nil {
		h.rooms[roomID] = make(map[*Client]struct{})
	}
	for c := range userClients {
		c.rooms[roomID] = struct{}{}
		h.rooms[roomID][c] = struct{}{}
	}
}

func (h *Hub) UnsubscribeUserFromRoom(userID, roomID uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	userClients, ok := h.clients[userID]
	if !ok {
		return
	}
	roomClients, ok := h.rooms[roomID]
	if !ok {
		return
	}
	for c := range userClients {
		delete(c.rooms, roomID)
		delete(roomClients, c)
	}
	if len(roomClients) == 0 {
		delete(h.rooms, roomID)
	}
}

func (h *Hub) SendToUser(userID uuid.UUID, event Event) {
	h.SendToUsers([]uuid.UUID{userID}, event)
}

func (h *Hub) SendToUsers(userIDs []uuid.UUID, event Event) {
	if len(userIDs) == 0 {
		return
	}
	data, err := json.Marshal(event)
	if err != nil {
		log.Printf("realtime: marshal event %s failed: %v", event.Type, err)
		return
	}
	h.deliverLocalUsers(userIDs, data)
	h.publishRedis(busEnvelope{
		Origin:  h.instanceID,
		UserIDs: userIDs,
		Data:    data,
	})
}

func (h *Hub) SendToRoom(roomID uuid.UUID, event Event) {
	data, err := json.Marshal(event)
	if err != nil {
		log.Printf("realtime: marshal event %s failed: %v", event.Type, err)
		return
	}
	h.deliverLocalRoom(roomID, data)
	h.publishRedis(busEnvelope{
		Origin: h.instanceID,
		RoomID: &roomID,
		Data:   data,
	})
}

func (h *Hub) deliverLocalUsers(userIDs []uuid.UUID, data []byte) {
	h.mu.RLock()
	var targets []*Client
	for _, uid := range userIDs {
		for c := range h.clients[uid] {
			targets = append(targets, c)
		}
	}
	h.mu.RUnlock()

	h.pushToTargets(targets, data)
}

func (h *Hub) deliverLocalRoom(roomID uuid.UUID, data []byte) {
	h.mu.RLock()
	roomClients := h.rooms[roomID]
	var targets []*Client
	if len(roomClients) > 0 {
		targets = make([]*Client, 0, len(roomClients))
		for c := range roomClients {
			targets = append(targets, c)
		}
	}
	h.mu.RUnlock()

	h.pushToTargets(targets, data)
}

func (h *Hub) pushToTargets(targets []*Client, data []byte) {
	for _, c := range targets {
		if !c.trySend(data) {
			// Slow consumer: schedule disconnect safely on the hub without blocking fan-out.
			c.closeSignal()
		}
	}
}

func (h *Hub) publishRedis(env busEnvelope) {
	if h.redis == nil {
		return
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return
	}
	if err := h.redis.Publish(context.Background(), redisEventsChannel, raw).Err(); err != nil {
		log.Printf("realtime: redis publish failed: %v", err)
	}
}

func (h *Hub) runSubscriber() {
	defer h.wg.Done()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-h.stopCh
		cancel()
	}()

	pubsub := h.redis.Subscribe(ctx, redisEventsChannel)
	defer func() { _ = pubsub.Close() }()
	ch := pubsub.Channel()

	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			var env busEnvelope
			if err := json.Unmarshal([]byte(msg.Payload), &env); err != nil {
				continue
			}
			if env.Origin == h.instanceID {
				continue
			}
			if env.RoomID != nil {
				h.deliverLocalRoom(*env.RoomID, env.Data)
			} else if len(env.UserIDs) > 0 {
				h.deliverLocalUsers(env.UserIDs, env.Data)
			}
		}
	}
}
