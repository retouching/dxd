//go:build integration || e2e

// Package waittest waits for something that another program or goroutine does.
package waittest

import (
	"context"
	"testing"
	"time"
)

const (
	pause   = 10 * time.Millisecond
	longest = 30 * time.Second
)

// Until asks again until the answer is yes. The test fails after 30 seconds.
func Until(t testing.TB, what string, check func() bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), longest)
	defer cancel()
	ticker := time.NewTicker(pause)
	defer ticker.Stop()
	for !check() {
		select {
		case <-ctx.Done():
			t.Fatalf("%s: still waiting after %v", what, longest)
		case <-ticker.C:
		}
	}
}
