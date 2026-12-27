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
func (*parts) ExpireAccountFiles(context.Context, string) error   { return nil }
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

func TestInterruptedDeletion(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, db *database.DB, p *parts, accounts *account.Service) {
		kept, err := accounts.Create(t.Context(), "kept", "a password", database.RoleUser, nil)
		if err != nil {
			t.Fatal(err)
		}
		deleted, err := accounts.Create(t.Context(), "deleted", "a password", database.RoleUser, nil)
		if err != nil {
			t.Fatal(err)
		}
		p.failure = errors.New("the disk does not answer")
		if err := accounts.Delete(t.Context(), deleted.ID); err != nil {
			t.Fatalf("Delete() error = %v; want nil, the files are deleted later", err)
		}
		now := time.Now()
		if got, err := db.Account(t.Context(), deleted.ID); err != nil || !got.Banned(now.Unix()) || !got.Deleting {
			t.Errorf("Account() = %+v, %v after an interrupted deletion; want it banned", got, err)
		}
		if _, err := accounts.Get(t.Context(), deleted.ID); !errors.Is(err, account.ErrNotFound) {
			t.Errorf("Get() error = %v during the deletion; want ErrNotFound", err)
		}
		if list, total, err := accounts.List(t.Context(), database.Page{Number: 1, Size: 10}); err != nil || total != 1 || list[0].ID != kept.ID {
			t.Errorf("List() = %+v, %d, %v during the deletion; want the other account", list, total, err)
		}
		if _, err := accounts.Create(t.Context(), "deleted", "a password", database.RoleUser, nil); err != nil {
			t.Errorf("Create() error = %v; want nil, the username is free again", err)
		}
		// Nobody can bring it back with a part of its files.
		if err := accounts.Unban(t.Context(), deleted.ID); !errors.Is(err, account.ErrNotFound) {
			t.Errorf("Unban() error = %v; want ErrNotFound", err)
		}
		if _, err := accounts.Ban(t.Context(), deleted.ID, now.Add(time.Hour).Unix(), false); !errors.Is(err, account.ErrNotFound) {
			t.Errorf("Ban() error = %v; want ErrNotFound", err)
		}
		if err := accounts.FinishDeletions(t.Context()); !errors.Is(err, p.failure) {
			t.Errorf("FinishDeletions() error = %v; want %v", err, p.failure)
		}
		p.failure = nil
		if err := accounts.FinishDeletions(t.Context()); err != nil {
			t.Errorf("FinishDeletions() error = %v; want nil", err)
		}
		if _, err := db.Account(t.Context(), deleted.ID); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("Account() error = %v after FinishDeletions(); want ErrNotFound", err)
		}
		if _, err := db.Account(t.Context(), kept.ID); err != nil {
			t.Errorf("Account() error = %v for another account; want nil", err)
		}
		if err := accounts.Delete(t.Context(), deleted.ID); !errors.Is(err, account.ErrNotFound) {
			t.Errorf("second Delete() error = %v; want ErrNotFound", err)
		}
	})
}
