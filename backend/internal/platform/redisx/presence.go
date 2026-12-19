package redisx

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const (
	defaultPresenceTTL = 90 * time.Second
	presencePrefix     = "presence:user:"
)

// PresenceStore tracks online users in Redis with per-connection refcounts so
// multi-tab sessions don't flap offline when a single tab closes.
type PresenceStore struct {
	client *redis.Client
	ttl    time.Duration
}

func NewPresenceStore(client *redis.Client, ttl time.Duration) *PresenceStore {
	if ttl <= 0 {
		ttl = defaultPresenceTTL
	}
	return &PresenceStore{client: client, ttl: ttl}
}

func (s *PresenceStore) TTL() time.Duration {
	return s.ttl
}

// Connect increments the active connection count for userID and refreshes the TTL.
// Returns true if the user transitioned from offline -> online.
func (s *PresenceStore) Connect(ctx context.Context, userID uuid.UUID) (bool, error) {
	key := presencePrefix + userID.String()
	pipe := s.client.TxPipeline()
	incr := pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, s.ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return false, fmt.Errorf("presence connect %s: %w", userID, err)
	}
	return incr.Val() == 1, nil
}

// Heartbeat extends the TTL for a live user session.
func (s *PresenceStore) Heartbeat(ctx context.Context, userID uuid.UUID) error {
	key := presencePrefix + userID.String()
	return s.client.Expire(ctx, key, s.ttl).Err()
}

// Disconnect decrements the active connection count for userID.
// Returns true if the user transitioned from online -> offline.
func (s *PresenceStore) Disconnect(ctx context.Context, userID uuid.UUID) (bool, error) {
	key := presencePrefix + userID.String()
	n, err := s.client.Decr(ctx, key).Result()
	if err != nil {
		return false, fmt.Errorf("presence disconnect %s: %w", userID, err)
	}
	if n <= 0 {
		_ = s.client.Del(ctx, key).Err()
		return true, nil
	}
	return false, nil
}

// FilterOnline returns a map of userID -> online status for the requested IDs in a single MGET.
func (s *PresenceStore) FilterOnline(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := make(map[uuid.UUID]bool, len(userIDs))
	if len(userIDs) == 0 {
		return out, nil
	}

	keys := make([]string, len(userIDs))
	for i, id := range userIDs {
		keys[i] = presencePrefix + id.String()
	}

	vals, err := s.client.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, fmt.Errorf("presence mget: %w", err)
	}
	for i, val := range vals {
		if val != nil {
			out[userIDs[i]] = true
		}
	}
	return out, nil
}
