package realtime

import (
	"encoding/json"
	"log"
	"sync"

	"github.com/google/uuid"
)

type Hub struct {
	mu      sync.RWMutex
	clients map[uuid.UUID]map[*Client]struct{}
}

func NewHub() *Hub {
	return &Hub{
		clients: make(map[uuid.UUID]map[*Client]struct{}),
	}
}

func (h *Hub) Register(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.clients[c.userID] == nil {
		h.clients[c.userID] = make(map[*Client]struct{})
	}
	h.clients[c.userID][c] = struct{}{}
}

func (h *Hub) Unregister(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	userClients, ok := h.clients[c.userID]
	if !ok {
		return
	}
	if _, exists := userClients[c]; exists {
		delete(userClients, c)
		close(c.send)
	}
	if len(userClients) == 0 {
		delete(h.clients, c.userID)
	}
}

func (h *Hub) SendToUser(userID uuid.UUID, event Event) {
	h.SendToUsers([]uuid.UUID{userID}, event)
}

func (h *Hub) SendToUsers(userIDs []uuid.UUID, event Event) {
	data, err := json.Marshal(event)
	if err != nil {
		log.Printf("realtime: marshal event %s failed: %v", event.Type, err)
		return
	}

	h.mu.RLock()
	var targets []*Client
	for _, uid := range userIDs {
		for c := range h.clients[uid] {
			targets = append(targets, c)
		}
	}
	h.mu.RUnlock()

	for _, c := range targets {
		select {
		case c.send <- data:
		default:
			// Slow consumer; drop connection to prevent blocking hub fan-out.
			go h.Unregister(c)
		}
	}
}
