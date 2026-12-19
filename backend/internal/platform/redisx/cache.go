package redisx

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

type localEntry struct {
	data      []byte
	expiresAt time.Time
}

// Cache provides a two-tier (bounded in-process L1 + Redis L2) cache with
// singleflight stampede protection and explicit key invalidation.
type Cache struct {
	redis   *redis.Client
	sf      singleflight.Group
	mu      sync.RWMutex
	l1      map[string]localEntry
	l1TTL   time.Duration
	maxSize int
}

func NewCache(redisClient *redis.Client, l1TTL time.Duration) *Cache {
	if l1TTL <= 0 {
		l1TTL = 5 * time.Second
	}
	return &Cache{
		redis:   redisClient,
		l1:      make(map[string]localEntry, 1024),
		l1TTL:   l1TTL,
		maxSize: 16384,
	}
}

func (c *Cache) GetOrLoad(ctx context.Context, key string, redisTTL time.Duration, dest any, loader func(context.Context) (any, error)) error {
	if raw, ok := c.getL1(key); ok {
		return json.Unmarshal(raw, dest)
	}

	res, err, _ := c.sf.Do(key, func() (any, error) {
		if raw, ok := c.getL1(key); ok {
			return raw, nil
		}

		if c.redis != nil {
			raw, err := c.redis.Get(ctx, key).Bytes()
			if err == nil {
				c.setL1(key, raw)
				return raw, nil
			}
			if !errors.Is(err, redis.Nil) {
				// Fall through to DB loader on transient Redis error.
			}
		}

		val, err := loader(ctx)
		if err != nil {
			return nil, err
		}
		raw, err := json.Marshal(val)
		if err != nil {
			return nil, err
		}

		c.setL1(key, raw)
		if c.redis != nil && redisTTL > 0 {
			_ = c.redis.Set(ctx, key, raw, redisTTL).Err()
		}
		return raw, nil
	})
	if err != nil {
		return err
	}
	return json.Unmarshal(res.([]byte), dest)
}

func (c *Cache) Delete(ctx context.Context, keys ...string) {
	if len(keys) == 0 {
		return
	}
	c.mu.Lock()
	for _, k := range keys {
		delete(c.l1, k)
	}
	c.mu.Unlock()

	if c.redis != nil {
		_ = c.redis.Del(ctx, keys...).Err()
	}
}

func (c *Cache) getL1(key string) ([]byte, bool) {
	now := time.Now().UnixNano()
	c.mu.RLock()
	entry, ok := c.l1[key]
	c.mu.RUnlock()
	if !ok || entry.expiresAt.UnixNano() <= now {
		if ok {
			c.mu.Lock()
			delete(c.l1, key)
			c.mu.Unlock()
		}
		return nil, false
	}
	return entry.data, true
}

func (c *Cache) setL1(key string, data []byte) {
	c.mu.Lock()
	if len(c.l1) >= c.maxSize {
		now := time.Now()
		for k, v := range c.l1 {
			if !v.expiresAt.After(now) {
				delete(c.l1, k)
			}
		}
		if len(c.l1) >= c.maxSize {
			clear(c.l1)
		}
	}
	c.l1[key] = localEntry{
		data:      data,
		expiresAt: time.Now().Add(c.l1TTL),
	}
	c.mu.Unlock()
}
