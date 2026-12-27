//go:build integration

package cache_test

import (
	"crypto/rand"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/test/cachetest"
	"github.com/retouching/dxd.moe/test/servicetest"
	"github.com/retouching/dxd.moe/test/waittest"
)

func openRedis(t *testing.T, url string) *cache.Cache {
	t.Helper()
	servicetest.Need(t)
	c, err := cache.Open(t.Context(), url, slog.New(slog.DiscardHandler), time.Now)
	if err != nil {
		t.Fatalf("open redis, is test/compose.yaml running? %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestRedis(t *testing.T) {
	t.Parallel()
	for name, test := range cachetest.Behaviors() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			test(t, openRedis(t, cachetest.RedisURL))
		})
	}
}

func TestRedisExpiry(t *testing.T) {
	t.Parallel()
	c := openRedis(t, cachetest.RedisURL)
	key, limit := rand.Text(), cache.Limit{Name: rand.Text(), Max: 1, Window: 200 * time.Millisecond}
	c.Set(t.Context(), key, []byte("value"), 200*time.Millisecond)
	_ = c.Take(t.Context(), limit, "a")
	if err := c.Take(t.Context(), limit, "a"); err == nil {
		t.Error("Take() over the limit error = nil; want a LimitError")
	}
	waittest.Until(t, "the value expires", func() bool { _, found := c.Get(t.Context(), key); return !found })
	waittest.Until(t, "the limit ends", func() bool { return c.Take(t.Context(), limit, "a") == nil })

	// Redis keeps a key without a lifetime forever.
	for _, lifetime := range []time.Duration{0, -time.Hour, time.Nanosecond} {
		c.Set(t.Context(), key, []byte("value"), lifetime)
		_ = c.Add(t.Context(), key, lifetime)
		waittest.Until(t, "a value without a lifetime ends", func() bool { _, found := c.Get(t.Context(), key); return !found })
		waittest.Until(t, "a key without a lifetime ends", func() bool { return c.Add(t.Context(), key, lifetime) })
	}

	block := cache.Limit{Name: rand.Text(), Max: 2, Window: time.Hour, Block: true}
	for range 2 {
		_ = c.Take(t.Context(), block, "a")
	}
	if left := cachetest.RefusedFor(c.Take(t.Context(), block, "a")); left < 59*time.Minute {
		t.Errorf("Take() while blocked retry after = %v; want about one hour", left)
	}
}

func TestRedisIsShared(t *testing.T) {
	t.Parallel()
	first, second := openRedis(t, cachetest.RedisURL), openRedis(t, cachetest.RedisURL)
	limit := cache.Limit{Name: rand.Text(), Max: 1, Window: time.Hour}
	_ = first.Take(t.Context(), limit, "a")
	if err := second.Take(t.Context(), limit, "a"); err == nil {
		t.Error("Take() error = nil; want the count of the other process")
	}
	memory, err := cache.Open(t.Context(), "memory://", slog.New(slog.DiscardHandler), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if !first.Shared() || memory.Shared() {
		t.Error("Shared() must be true with Redis only")
	}
}

func TestRedisStopsAndComesBack(t *testing.T) {
	t.Parallel()
	proxy := cachetest.NewProxy(t)
	var log lines
	c, err := cache.Open(t.Context(), proxy.URL(1), slog.New(slog.NewTextHandler(&log, nil)), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	limit := cache.Limit{Name: rand.Text(), Max: 1, Window: time.Hour}
	_ = c.Take(t.Context(), limit, "a")

	proxy.Stop()
	if err := c.Take(t.Context(), limit, "a"); err != nil {
		t.Errorf("Take() without Redis error = %v; want a new count in memory", err)
	}
	if err := c.Take(t.Context(), limit, "a"); err == nil {
		t.Error("Take() without Redis error = nil; want the limit to count in memory")
	}
	c.Set(t.Context(), limit.Name, []byte("value"), time.Hour)
	if _, found := c.Get(t.Context(), limit.Name); !found {
		t.Error("Get() without Redis found nothing; want the value in memory")
	}
	if c.Reliable() {
		t.Error("Reliable() = true without Redis; want false")
	}
	if count := log.count("redis does not answer"); count != 1 {
		t.Errorf("the failure was logged %d times; want 1", count)
	}

	proxy.Start(t)
	waittest.Until(t, "redis is used again", func() bool {
		_, found := c.Get(t.Context(), limit.Name)
		return !found && log.count("redis answers again") == 1
	})
	if !c.Reliable() {
		t.Error("Reliable() = false once Redis is back; want true")
	}
}

func TestRedisMustAnswerAtTheStart(t *testing.T) {
	t.Parallel()
	proxy := cachetest.NewProxy(t)
	proxy.Stop()
	if _, err := cache.Open(t.Context(), proxy.URL(1), slog.New(slog.DiscardHandler), time.Now); err == nil {
		t.Error("Open() error = nil; want an error")
	}
	secret := "p4ss%word"
	_, err := cache.Open(t.Context(), "redis://user:"+secret+"@127.0.0.1:1/x", slog.New(slog.DiscardHandler), time.Now)
	if err == nil || strings.Contains(err.Error(), "p4ss") {
		t.Errorf("Open() error = %v; want an error without the password", err)
	}
}

// lines is a log that several goroutines can write.
type lines struct {
	mu   sync.Mutex
	text strings.Builder
}

func (l *lines) Write(data []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(data)
}

func (l *lines) count(message string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Count(l.text.String(), message)
}
