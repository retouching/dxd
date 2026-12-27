package password

import (
	"context"
	"time"

	"github.com/retouching/dxd.moe/internal/cache"
)

// Count counts a password of a file or an album for this client, before the Argon2id call. A right one costs as much as a wrong one,
// and so does a new one.
func Count(ctx context.Context, counters *cache.Cache, client string) error {
	return counters.Take(ctx, cache.Limit{Name: "file-token", Max: 60, Window: time.Minute}, client)
}

// Try runs the check of the password of a file or an album within the limits of this client. A check that returns an error counts as a wrong password.
func Try(ctx context.Context, counters *cache.Cache, client string, check func() error) error {
	if err := Count(ctx, counters, client); err != nil {
		return err
	}
	wrong := cache.Limit{Name: "file-password", Max: 10, Window: 15 * time.Minute, Block: true}
	if err := counters.Take(ctx, wrong, client); err != nil {
		return err
	}
	if err := check(); err != nil {
		return err
	}
	counters.Refund(ctx, wrong, client)
	return nil
}
