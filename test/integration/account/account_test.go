//go:build integration

package account_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/internal/account"
	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/internal/config"
	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/token"
	"github.com/retouching/dxd.moe/test/databasetest"
)

// parts replaces the services that accounts use.
type parts struct {
	mode    string
	hashes  int
	failure error
}

func (p *parts) Hash(context.Context, string) (string, error) {
	p.hashes++
	return "hash", nil
}

func (p *parts) Settings(context.Context) (*database.Settings, error) {
	return &database.Settings{RegistrationMode: p.mode}, nil
}

func (*parts) CancelAccount(context.Context, string) error        { return nil }
func (p *parts) DeleteAccountFiles(context.Context, string) error { return p.failure }

func each(t *testing.T, test func(t *testing.T, db *database.DB, p *parts, accounts *account.Service)) {
	t.Helper()
	databasetest.Each(t, func(t *testing.T, db *database.DB) {
		memory, err := cache.Open(t.Context(), "memory://", slog.New(slog.DiscardHandler), time.Now)
		if err != nil {
			t.Fatal(err)
		}
		p := &parts{mode: database.RegistrationOpen}
		test(t, db, p, account.New(account.Options{
			Database: db, Cache: memory, Hasher: p, Settings: p, Uploads: p, Files: p, Site: config.Address{Scheme: "https", Host: "example.com"}, Now: time.Now,
		}))
	})
}

func TestRefusedRegistrationsAreNotHashed(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, db *database.DB, p *parts, accounts *account.Service) {
		register := func(name, invite string, want error, hashes int) {
			t.Helper()
			p.hashes = 0
			if _, err := accounts.Register(t.Context(), "client", name, "a password", invite); !errors.Is(err, want) || p.hashes != hashes {
				t.Errorf("Register(%q, %q) error = %v after %d hashes; want %v after %d", name, invite, err, p.hashes, want, hashes)
			}
		}
		register("alice", "", nil, 1)
		register("ALICE", "", account.ErrUsernameTaken, 0)
		p.mode = database.RegistrationInvite
		now := time.Now().Unix()
		if err := db.CreateInvites(t.Context(), []database.Invite{
			{ID: "1", CodeHash: token.HashCode("valid"), CreatedAt: now, ExpiresAt: now + 60}, {ID: "2", CodeHash: token.HashCode("expired"), CreatedAt: now, ExpiresAt: now - 1},
		}); err != nil {
			t.Fatal(err)
		}
		register("bob", "", account.ErrRegistrationClosed, 0)
		register("bob", "unknown", account.ErrInvalidLink, 0)
		register("bob", "expired", account.ErrInvalidLink, 0)
		register("alice", "valid", account.ErrUsernameTaken, 0)
		register("bob", "valid", nil, 1)
		register("carol", "valid", account.ErrInvalidLink, 0)
	})
}
