// Package cachetest holds the tests shared by both caches, and gives a Redis server that tests can stop and start again.
package cachetest

import (
	"context"
	"crypto/rand"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/internal/cache"
)

// RefusedFor returns how long a limit still refuses, or 0 when the error is not a limit.
func RefusedFor(err error) time.Duration {
	if limited, ok := errors.AsType[*cache.LimitError](err); ok {
		return limited.RetryAfter
	}
	return 0
}

// Behaviors must be the same in memory and in Redis.
func Behaviors() map[string]func(t *testing.T, c *cache.Cache) {
	return map[string]func(t *testing.T, c *cache.Cache){
		"counts up to the limit": func(t *testing.T, c *cache.Cache) {
			t.Helper()
			limit := cache.Limit{Name: rand.Text(), Max: 2, Window: time.Hour}
			for i := range 2 {
				if err := c.Take(t.Context(), limit, "a"); err != nil {
					t.Fatalf("Take() number %d error = %v; want nil", i+1, err)
				}
			}
			for range 2 {
				if left := RefusedFor(c.Take(t.Context(), limit, "a")); left < 59*time.Minute || left > time.Hour {
					t.Errorf("Take() over the limit retry after = %v; want about one hour", left)
				}
			}
			if err := c.Take(t.Context(), limit, "b"); err != nil {
				t.Errorf("Take() of another key error = %v; want nil", err)
			}
		},
		"gives actions back": func(t *testing.T, c *cache.Cache) {
			t.Helper()
			limit := cache.Limit{Name: rand.Text(), Max: 1, Window: time.Hour}
			for range 3 {
				if err := c.Take(t.Context(), limit, "a"); err != nil {
					t.Fatalf("Take() after a refund error = %v; want nil", err)
				}
				c.Refund(t.Context(), limit, "a")
			}
			c.Refund(t.Context(), limit, "a")
			c.Refund(t.Context(), limit, "never used")
			_ = c.Take(t.Context(), limit, "a")
			if err := c.Take(t.Context(), limit, "a"); err == nil {
				t.Error("Take() error = nil; extra refunds must not raise the limit")
			}
		},
		"gives an action back to a person who left": func(t *testing.T, c *cache.Cache) {
			t.Helper()
			limit := cache.Limit{Name: rand.Text(), Max: 1, Window: time.Hour}
			_ = c.Take(t.Context(), limit, "a")
			ctx, leave := context.WithCancel(t.Context())
			leave()
			c.Refund(ctx, limit, "a")
			if err := c.Take(t.Context(), limit, "a"); err != nil {
				t.Errorf("Take() after the refund error = %v; want nil", err)
			}
		},
		"keeps values": func(t *testing.T, c *cache.Cache) {
			t.Helper()
			key := rand.Text()
			if got, found := c.Get(t.Context(), key); found {
				t.Errorf("Get() of an unknown key = %q; want nothing", got)
			}
			c.Set(t.Context(), key, []byte("first\x00"), time.Hour)
			c.Set(t.Context(), key, []byte("second\x00"), time.Hour)
			if got, found := c.Get(t.Context(), key); !found || string(got) != "second\x00" {
				t.Errorf("Get() = %q, %v; want the last value", got, found)
			}
			c.Delete(t.Context(), key)
			if got, found := c.Get(t.Context(), key); found {
				t.Errorf("Get() after Delete() = %q; want nothing", got)
			}
		},
		"adds a key once": func(t *testing.T, c *cache.Cache) {
			t.Helper()
			var added atomic.Int64
			var group sync.WaitGroup
			key := rand.Text()
			for range 50 {
				group.Go(func() {
					if c.Add(t.Context(), key, time.Hour) {
						added.Add(1)
					}
				})
			}
			group.Wait()
			if added.Load() != 1 {
				t.Errorf("Add() returned true %d times; want 1", added.Load())
			}
		},
		"counts every action at the same time": func(t *testing.T, c *cache.Cache) {
			t.Helper()
			limit := cache.Limit{Name: rand.Text(), Max: 20, Window: time.Hour}
			var allowed atomic.Int64
			var group sync.WaitGroup
			for range 50 {
				group.Go(func() {
					if c.Take(t.Context(), limit, "a") == nil {
						allowed.Add(1)
					}
				})
			}
			group.Wait()
			if allowed.Load() != 20 {
				t.Errorf("%d actions allowed; want 20", allowed.Load())
			}
		},
	}
}
