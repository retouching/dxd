package cache_test

import (
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/test/cachetest"
)

func open(t *testing.T) *cache.Cache {
	t.Helper()
	c, err := cache.Open(t.Context(), "memory://", slog.New(slog.DiscardHandler), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLimitEndsWithItsPeriod(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c, limit := open(t), cache.Limit{Name: "login", Max: 2, Window: time.Minute}
		for i := range 2 {
			if err := c.Take(t.Context(), limit, "a"); err != nil {
				t.Fatalf("Take() number %d error = %v; want nil", i+1, err)
			}
			time.Sleep(10 * time.Second)
		}
		if got := cachetest.RefusedFor(c.Take(t.Context(), limit, "a")); got != 40*time.Second {
			t.Errorf("Take() over the limit retry after = %v; want 40s", got)
		}
		if err := c.Take(t.Context(), limit, "b"); err != nil {
			t.Errorf("Take() of another key error = %v; want nil", err)
		}
		time.Sleep(40*time.Second - time.Nanosecond)
		if err := c.Take(t.Context(), limit, "a"); err == nil {
			t.Error("Take() just before the end error = nil; want a LimitError")
		}
		time.Sleep(time.Nanosecond)
		if err := c.Take(t.Context(), limit, "a"); err != nil {
			t.Errorf("Take() after the period error = %v; want nil", err)
		}
	})
}

func TestBlockStartsWhenTheLimitIsReached(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c, limit := open(t), cache.Limit{Name: "file", Max: 2, Window: time.Minute, Block: true}
		_ = c.Take(t.Context(), limit, "a")
		time.Sleep(50 * time.Second)
		_ = c.Take(t.Context(), limit, "a")
		time.Sleep(50 * time.Second)
		if got := cachetest.RefusedFor(c.Take(t.Context(), limit, "a")); got != 10*time.Second {
			t.Errorf("Take() while blocked retry after = %v; want 10s", got)
		}
	})
}

func TestMemoryFollowsItsClock(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_798_329_600, 0)
	c, err := cache.Open(t.Context(), "memory://", slog.New(slog.DiscardHandler), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	limit := cache.Limit{Name: "test", Max: 1, Window: time.Minute}
	c.Set(t.Context(), "settings", []byte("value"), time.Minute)
	if err := c.Take(t.Context(), limit, "client"); err != nil || !c.Add(t.Context(), "key", time.Minute) {
		t.Fatalf("Take() error = %v; want nil, and true from Add()", err)
	}
	if err := c.Take(t.Context(), limit, "client"); err == nil || c.Add(t.Context(), "key", time.Minute) {
		t.Errorf("Take() error = %v over the limit; want an error, and false from Add()", err)
	}
	now = now.Add(time.Minute)
	if got, found := c.Get(t.Context(), "settings"); found {
		t.Errorf("Get() a minute later on this clock = %q; want nothing", got)
	}
	if err := c.Take(t.Context(), limit, "client"); err != nil || !c.Add(t.Context(), "key", time.Minute) {
		t.Errorf("Take() error = %v a minute later on this clock; want nil, and true from Add()", err)
	}
}

func TestShortestLifetime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := open(t)
		for _, lifetime := range []time.Duration{0, -time.Hour, time.Nanosecond} {
			c.Set(t.Context(), "value", []byte("value"), lifetime)
			if _, found := c.Get(t.Context(), "value"); !found {
				t.Errorf("Get() after Set() for %v found nothing; want the value for a millisecond", lifetime)
			}
			if !c.Add(t.Context(), "key", lifetime) || c.Add(t.Context(), "key", lifetime) {
				t.Errorf("Add() for %v must be true, then false", lifetime)
			}
			time.Sleep(time.Millisecond)
			if _, found := c.Get(t.Context(), "value"); found {
				t.Errorf("Get() a millisecond after Set() for %v found a value; want nothing", lifetime)
			}
			if !c.Add(t.Context(), "key", lifetime) {
				t.Errorf("Add() a millisecond after Add() for %v = false; want true", lifetime)
			}
			time.Sleep(time.Millisecond)
		}
	})
}

func TestMemory(t *testing.T) {
	t.Parallel()
	for name, test := range cachetest.Behaviors() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			test(t, open(t))
		})
	}
}

func TestValuesExpire(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := open(t)
		c.Set(t.Context(), "settings", []byte("value"), time.Minute)
		if got, found := c.Get(t.Context(), "settings"); !found || string(got) != "value" {
			t.Errorf("Get() = %q, %v; want the value", got, found)
		}
		time.Sleep(time.Minute)
		if got, found := c.Get(t.Context(), "settings"); found {
			t.Errorf("Get() after the lifetime = %q; want nothing", got)
		}
		c.Set(t.Context(), "settings", []byte("value"), time.Hour)
		c.Delete(t.Context(), "settings")
		if _, found := c.Get(t.Context(), "settings"); found {
			t.Error("Get() after Delete() found a value")
		}
	})
}
