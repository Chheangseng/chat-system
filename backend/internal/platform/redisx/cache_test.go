package redisx

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCacheSingleflightCoalescesStampede(t *testing.T) {
	cache := NewCache(nil, 5*time.Second)

	var loads atomic.Int32
	var wg sync.WaitGroup
	const callers = 50

	for range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var got string
			err := cache.GetOrLoad(context.Background(), "hot-key", time.Minute, &got, func(_ context.Context) (any, error) {
				loads.Add(1)
				time.Sleep(25 * time.Millisecond)
				return "Alice", nil
			})
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			if got != "Alice" {
				t.Errorf("expected Alice, got %q", got)
			}
		}()
	}
	wg.Wait()

	if n := loads.Load(); n != 1 {
		t.Fatalf("expected singleflight to coalesce %d callers into 1 load, got %d", callers, n)
	}

	// Explicit invalidation forces reload.
	cache.Delete(context.Background(), "hot-key")
	var got string
	err := cache.GetOrLoad(context.Background(), "hot-key", time.Minute, &got, func(_ context.Context) (any, error) {
		loads.Add(1)
		return "Alice Updated", nil
	})
	if err != nil || got != "Alice Updated" || loads.Load() != 2 {
		t.Fatalf("expected reload after Delete, got val=%q err=%v loads=%d", got, err, loads.Load())
	}
}
