// Package cache keeps counters and short-lived values, in memory or in Redis.
package cache

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"
)

// minLifetime is the shortest time a value is kept. Redis counts in milliseconds, and keeps a key forever without a lifetime.
const minLifetime = time.Millisecond

// retryAfter is the pause between two tries when Redis does not answer.
const retryAfter = time.Second

// Limit is a number of actions allowed in a period.
type Limit struct {
	Name   string
	Max    int64
	Window time.Duration
	// Block starts a new period when the limit is reached.
	Block bool
}

// LimitError is returned when a limit is reached.
type LimitError struct {
	Limit      string
	RetryAfter time.Duration
}

// Error names the limit.
func (e *LimitError) Error() string { return "limit reached: " + e.Limit }

type backend interface {
	take(ctx context.Context, key string, limit Limit) (count int64, left time.Duration, err error)
	refund(ctx context.Context, key string) error
	get(ctx context.Context, key string) (value []byte, found bool, err error)
	set(ctx context.Context, key string, value []byte, lifetime time.Duration) error
	add(ctx context.Context, key string, lifetime time.Duration) (added bool, err error)
	remove(ctx context.Context, key string) error
	close() error
}

// Cache keeps values in memory or in Redis. While Redis does not answer, it uses the memory of the process.
type Cache struct {
	memory  *memory
	redis   backend // nil without Redis
	log     *slog.Logger
	down    atomic.Bool
	retryAt atomic.Int64
}

// Open returns the cache of a memory:// or redis:// URL. It fails if Redis does not answer. Redis uses its own clock.
func Open(ctx context.Context, url string, log *slog.Logger, now func() time.Time) (*Cache, error) {
	cache := &Cache{memory: newMemory(now), log: log}
	if strings.HasPrefix(url, "memory://") {
		return cache, nil
	}
	client, err := openRedis(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("open redis: %w", err)
	}
	cache.redis = client
	return cache, nil
}

// Shared tells whether several processes can share the cache.
func (c *Cache) Shared() bool { return c.redis != nil }

// Close releases the connections.
func (c *Cache) Close() error {
	if c.redis == nil {
		return nil
	}
	return c.redis.close()
}

// use runs an operation on Redis, or in memory when there is no Redis or when it does not answer.
func (c *Cache) use(ctx context.Context, operation func(backend) error) {
	if c.redis != nil && (!c.down.Load() || c.tryAgain()) {
		err := operation(c.redis)
		if err == nil {
			if c.down.CompareAndSwap(true, false) {
				c.log.InfoContext(ctx, "redis answers again")
			}
			return
		}
		if !errors.Is(err, context.Canceled) || ctx.Err() == nil {
			c.retryAt.Store(time.Now().Add(retryAfter).UnixNano())
			if c.down.CompareAndSwap(false, true) {
				c.log.ErrorContext(ctx, "redis does not answer, counting in memory", slog.Any("error", err))
			}
		}
	}
	_ = operation(c.memory) // the memory never returns an error
}

// tryAgain lets one operation per second check whether Redis is back.
func (c *Cache) tryAgain() bool {
	now, next := time.Now().UnixNano(), c.retryAt.Load()
	return now >= next && c.retryAt.CompareAndSwap(next, now+int64(retryAfter))
}

// Take counts one action. It returns a LimitError once the limit is reached.
func (c *Cache) Take(ctx context.Context, limit Limit, key string) error {
	var count int64
	var left time.Duration
	c.use(ctx, func(b backend) (err error) {
		count, left, err = b.take(ctx, limitKey(limit, key), limit)
		return err
	})
	if count > limit.Max {
		return &LimitError{Limit: limit.Name, RetryAfter: left}
	}
	return nil
}

// Refund takes back an action counted by Take, even when the person left in the meantime.
func (c *Cache) Refund(ctx context.Context, limit Limit, key string) {
	ctx = context.WithoutCancel(ctx)
	c.use(ctx, func(b backend) error { return b.refund(ctx, limitKey(limit, key)) })
}

func limitKey(limit Limit, key string) string { return "limit:" + limit.Name + ":" + key }

// Reliable tells whether every process sees the same values. It is false while Redis does not answer.
func (c *Cache) Reliable() bool { return !c.down.Load() }

// Get returns a value, if it is still there.
func (c *Cache) Get(ctx context.Context, key string) (value []byte, found bool) {
	c.use(ctx, func(b backend) (err error) {
		value, found, err = b.get(ctx, "value:"+key)
		return err
	})
	return value, found
}

// Set keeps a value for some time.
func (c *Cache) Set(ctx context.Context, key string, value []byte, lifetime time.Duration) {
	c.use(ctx, func(b backend) error { return b.set(ctx, "value:"+key, value, max(lifetime, minLifetime)) })
}

// Add tells whether a key is new, and keeps it for some time. Two calls never both get true.
func (c *Cache) Add(ctx context.Context, key string, lifetime time.Duration) (added bool) {
	c.use(ctx, func(b backend) (err error) {
		added, err = b.add(ctx, "once:"+key, max(lifetime, minLifetime))
		return err
	})
	return added
}

// Delete removes a value.
func (c *Cache) Delete(ctx context.Context, key string) {
	c.use(ctx, func(b backend) error { return b.remove(ctx, "value:"+key) })
}
