package outbox

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

// PushSink delivers offline/mobile push notifications for outbox events.
type PushSink interface {
	Notify(ctx context.Context, evt Event) error
}

// LogPushSink is the default MVP push sink that logs deliveries without blocking external services.
type LogPushSink struct{}

func (LogPushSink) Notify(_ context.Context, _ Event) error {
	return nil
}

type DispatcherOptions struct {
	PollInterval time.Duration
	BatchSize    int
	MaxAttempts  int
	Workers      int
}

type Dispatcher struct {
	repo       *Repository
	pushSink   PushSink
	httpClient *http.Client
	opts       DispatcherOptions
}

func NewDispatcher(repo *Repository, pushSink PushSink, opts DispatcherOptions) *Dispatcher {
	if opts.PollInterval <= 0 {
		opts.PollInterval = 250 * time.Millisecond
	}
	if opts.BatchSize <= 0 {
		opts.BatchSize = 50
	}
	if opts.MaxAttempts <= 0 {
		opts.MaxAttempts = 5
	}
	if opts.Workers <= 0 {
		opts.Workers = 4
	}
	if pushSink == nil {
		pushSink = LogPushSink{}
	}

	transport := &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     90 * time.Second,
	}
	return &Dispatcher{
		repo:     repo,
		pushSink: pushSink,
		httpClient: &http.Client{
			Timeout:   5 * time.Second,
			Transport: transport,
		},
		opts: opts,
	}
}

func (d *Dispatcher) Run(ctx context.Context) {
	ticker := time.NewTicker(d.opts.PollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := d.ProcessOnce(ctx); err != nil && ctx.Err() == nil {
				log.Printf("outbox: poll error: %v", err)
			}
		}
	}
}

func (d *Dispatcher) ProcessOnce(ctx context.Context) (int, error) {
	events, err := d.repo.ClaimBatch(ctx, d.opts.BatchSize)
	if err != nil {
		return 0, err
	}
	for _, evt := range events {
		if err := d.handle(ctx, evt); err != nil {
			_ = d.repo.MarkRetryOrFailed(ctx, evt.ID, evt.Attempts, d.opts.MaxAttempts, err.Error())
			continue
		}
		_ = d.repo.MarkSent(ctx, evt.ID)
	}
	return len(events), nil
}

func (d *Dispatcher) handle(ctx context.Context, evt Event) error {
	// 1. Audit log for room/membership/moderation/lifecycle events.
	if shouldAudit(evt.EventType) {
		if err := d.repo.WriteAuditLog(ctx, evt); err != nil {
			return fmt.Errorf("write audit log: %w", err)
		}
	}

	// 2. Push notification sink (stubbed by default).
	if evt.EventType == "message.created" || evt.EventType == "invite.received" {
		if err := d.pushSink.Notify(ctx, evt); err != nil {
			return fmt.Errorf("push notify: %w", err)
		}
	}

	// 3. HMAC-signed room webhooks (keep-alive HTTP client pool).
	if evt.RoomID != nil {
		hooks, err := d.repo.ListActiveWebhooks(ctx, *evt.RoomID)
		if err != nil {
			return fmt.Errorf("list webhooks: %w", err)
		}
		for _, hook := range hooks {
			if err := d.deliverWebhook(ctx, hook, evt); err != nil {
				return fmt.Errorf("deliver webhook %s: %w", hook.ID, err)
			}
		}
	}
	return nil
}

func (d *Dispatcher) deliverWebhook(ctx context.Context, hook RoomWebhook, evt Event) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, hook.URL, bytes.NewReader(evt.Payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Chat-Event", evt.EventType)
	req.Header.Set("X-Chat-Delivery", fmt.Sprintf("%d", evt.ID))
	req.Header.Set("X-Chat-Signature", signHMAC(hook.Secret, evt.Payload))

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned status %d", resp.StatusCode)
	}
	return nil
}

func signHMAC(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func shouldAudit(eventType string) bool {
	return strings.HasPrefix(eventType, "room.") ||
		strings.HasPrefix(eventType, "member.") ||
		strings.HasPrefix(eventType, "invite.") ||
		eventType == "message.deleted"
}
