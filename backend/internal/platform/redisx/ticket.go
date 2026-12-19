package redisx

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

var ErrInvalidTicket = errors.New("invalid or expired websocket ticket")

type TicketClaims struct {
	UserID   uuid.UUID `json:"uid"`
	Username string    `json:"username"`
}

// TicketStore issues short-lived, single-use WebSocket handshake tickets stored in Redis.
// Tickets are consumed atomically via GETDEL so JWTs never appear in query strings or proxy logs.
type TicketStore struct {
	client *redis.Client
	ttl    time.Duration
}

func NewTicketStore(client *redis.Client, ttl time.Duration) *TicketStore {
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	return &TicketStore{client: client, ttl: ttl}
}

func (s *TicketStore) TTL() time.Duration {
	return s.ttl
}

func (s *TicketStore) Issue(ctx context.Context, userID uuid.UUID, username string) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate ws ticket: %w", err)
	}
	ticket := base64.RawURLEncoding.EncodeToString(raw)

	data, err := json.Marshal(TicketClaims{UserID: userID, Username: username})
	if err != nil {
		return "", fmt.Errorf("marshal ws ticket: %w", err)
	}

	if err := s.client.Set(ctx, ticketKey(ticket), data, s.ttl).Err(); err != nil {
		return "", fmt.Errorf("store ws ticket: %w", err)
	}
	return ticket, nil
}

func (s *TicketStore) Consume(ctx context.Context, ticket string) (*TicketClaims, error) {
	if ticket == "" || len(ticket) > 128 {
		return nil, ErrInvalidTicket
	}
	data, err := s.client.GetDel(ctx, ticketKey(ticket)).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, ErrInvalidTicket
		}
		return nil, fmt.Errorf("consume ws ticket: %w", err)
	}

	var claims TicketClaims
	if err := json.Unmarshal(data, &claims); err != nil || claims.UserID == uuid.Nil {
		return nil, ErrInvalidTicket
	}
	return &claims, nil
}

func ticketKey(ticket string) string {
	return "ws:ticket:" + ticket
}
