package realtime

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestHubConcurrentRegisterUnregisterSendNoPanic(t *testing.T) {
	hub := NewHubWithRedis(nil, 16, 256)
	defer hub.Close()

	roomID := uuid.Must(uuid.NewV7())
	var wg sync.WaitGroup

	// Hammer concurrent Register/Unregister alongside SendToRoom broadcasts.
	// With the old Hub (closing c.send outside lock), this panicked immediately.
	for i := range 20 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			uid := uuid.Must(uuid.NewV7())
			for range 100 {
				c := NewClient(hub, nil, uid, ClientDeps{})
				hub.Register(c, []uuid.UUID{roomID})
				// Drain async in a small slice to simulate real WritePump
				go func(cl *Client) {
					for {
						select {
						case <-cl.done:
							return
						case <-cl.send:
						}
					}
				}(c)
				if idx%3 == 0 {
					time.Sleep(time.Microsecond)
				}
				hub.Unregister(c)
			}
		}(i)
	}

	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 200 {
				hub.SendToRoom(roomID, NewEvent(EventMessageCreated, map[string]any{
					"room_id": roomID,
					"content": "stress test message",
				}))
			}
		}()
	}

	wg.Wait()
}

func TestHubRoomSubscriptionIsolation(t *testing.T) {
	hub := NewHubWithRedis(nil, 4, 64)
	defer hub.Close()

	roomA := uuid.Must(uuid.NewV7())
	roomB := uuid.Must(uuid.NewV7())
	userA := uuid.Must(uuid.NewV7())
	userB := uuid.Must(uuid.NewV7())

	clientA := NewClient(hub, nil, userA, ClientDeps{})
	clientB := NewClient(hub, nil, userB, ClientDeps{})
	hub.Register(clientA, []uuid.UUID{roomA})
	hub.Register(clientB, []uuid.UUID{roomB})
	defer hub.Unregister(clientA)
	defer hub.Unregister(clientB)

	hub.SendToRoom(roomA, NewEvent(EventMessageCreated, map[string]any{"room_id": roomA, "text": "hello A"}))

	select {
	case <-clientA.send:
	case <-time.After(time.Second):
		t.Fatal("expected clientA in roomA to receive event")
	}

	select {
	case msg := <-clientB.send:
		t.Fatalf("expected clientB in roomB NOT to receive roomA event, got %s", string(msg))
	default:
	}
}

func BenchmarkHubSendToRoom100(b *testing.B) {
	hub := NewHubWithRedis(nil, 4, 64)
	defer hub.Close()

	roomID := uuid.Must(uuid.NewV7())
	clients := make([]*Client, 100)
	stop := make(chan struct{})
	for i := range clients {
		c := NewClient(hub, nil, uuid.Must(uuid.NewV7()), ClientDeps{})
		clients[i] = c
		hub.Register(c, []uuid.UUID{roomID})
		go func(cl *Client) {
			for {
				select {
				case <-stop:
					return
				case <-cl.send:
				}
			}
		}(c)
	}
	defer func() {
		close(stop)
		for _, c := range clients {
			hub.Unregister(c)
		}
	}()

	evt := NewEvent(EventMessageCreated, map[string]any{
		"room_id": roomID,
		"content": "benchmark payload for fan-out latency",
		"seq":     42,
	})

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		hub.SendToRoom(roomID, evt)
	}
}
