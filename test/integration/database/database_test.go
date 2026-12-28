//go:build integration

package database_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/pressly/goose/v3"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/test/databasetest"
	"github.com/retouching/dxd.moe/test/waittest"
)

const now = int64(1_798_329_600)

func pointer[T any](value T) *T { return &value }

func mustAccount(t *testing.T, db *database.DB, name, role string) *database.Account {
	t.Helper()
	account := &database.Account{ID: "id-" + name, Username: name, UsernameKey: strings.ToLower(name), Role: role, PasswordHash: "hash", CreatedAt: now}
	if err := db.CreateAccount(t.Context(), account); err != nil {
		t.Fatalf("CreateAccount(%q) error = %v", name, err)
	}
	return account
}

func mustStorage(t *testing.T, db *database.DB, names ...string) {
	t.Helper()
	storages := []database.Storage{}
	for _, name := range names {
		storages = append(storages, database.Storage{Name: name, URLPath: "/" + name, Enabled: true})
	}
	if err := db.SyncStorages(t.Context(), storages); err != nil {
		t.Fatalf("SyncStorages() error = %v", err)
	}
}

func newUpload(id string, accountID *string, size int64) *database.Upload {
	return &database.Upload{ID: id, AccountID: accountID, TokenID: "token", Name: "a.png", Extension: "png", Size: size, PartSize: 8 << 20, FileKey: []byte{1, 2}, CreatedAt: now, ExpiresAt: now + 60}
}

func newFile(upload *database.Upload) *database.File {
	return &database.File{ID: upload.ID, Storage: upload.Storage, AccountID: upload.AccountID, Name: upload.Name, Extension: "png", Type: "image/png", Category: "image", Size: upload.Size, UploadedAt: now}
}

func newPasskey(id, accountID string, credentialID ...byte) *database.Passkey {
	return &database.Passkey{ID: id, AccountID: accountID, CredentialID: credentialID, Credential: []byte("credential"), Name: []byte("name"), CreatedAt: now}
}

func plenty(names ...string) []database.Candidate {
	list := []database.Candidate{}
	for _, name := range names {
		list = append(list, database.Candidate{Name: name, Free: 1 << 40})
	}
	return list
}

// openRaw connects to a database without the package under test.
func openRaw(t *testing.T, url string) (raw *sql.DB, driver string) {
	t.Helper()
	driver, source := "pgx", url
	if path, ok := strings.CutPrefix(url, "sqlite://"); ok {
		driver, source = "sqlite", "file:"+path+"?_pragma=journal_mode(WAL)"
	}
	raw, err := sql.Open(driver, source)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	return raw, driver
}

// migrateTo gives a database as an older version of dxd left it.
func migrateTo(t *testing.T, url string, version int64) *sql.DB {
	t.Helper()
	raw, driver := openRaw(t, url)
	dialect, folder := goose.DialectPostgres, "postgres"
	if driver == "sqlite" {
		dialect, folder = goose.DialectSQLite3, "sqlite"
	}
	provider, err := goose.NewProvider(dialect, raw, os.DirFS("../../../internal/database/migrations/"+folder), goose.WithSlog(slog.New(slog.DiscardHandler)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(t.Context(), version); err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestMigrations(t *testing.T) {
	t.Parallel()
	for _, engine := range databasetest.Engines() {
		t.Run(engine.Name, func(t *testing.T) {
			t.Parallel()
			url := engine.NewURL(t)
			db, err := database.Open(t.Context(), url, slog.New(slog.DiscardHandler))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = db.Close() }()
			if err := db.CheckVersion(t.Context()); !errors.Is(err, database.ErrPending) {
				t.Errorf("CheckVersion() before the migration error = %v; want ErrPending", err)
			}
			if list, err := db.Migrations(t.Context()); err != nil || len(list) < 2 || list[0].Applied || list[1].Applied {
				t.Errorf("Migrations() before the migration = %v, %v; want them pending", list, err)
			}
			raw, driver := openRaw(t, url)
			tables := "SELECT count(*) FROM pg_tables WHERE schemaname = 'public'"
			if driver == "sqlite" {
				tables = "SELECT count(*) FROM sqlite_master"
			}
			var count int
			if err := raw.QueryRowContext(t.Context(), tables).Scan(&count); err != nil || count != 0 {
				t.Errorf("%d tables, error %v before the migration; want 0, a check creates nothing", count, err)
			}
			if names, err := db.Migrate(t.Context()); err != nil || len(names) == 0 {
				t.Fatalf("Migrate() = %v, %v; want the applied migrations", names, err)
			}
			if names, err := db.Migrate(t.Context()); err != nil || len(names) != 0 {
				t.Errorf("second Migrate() = %v, %v; want nothing", names, err)
			}
			if err := db.CheckVersion(t.Context()); err != nil {
				t.Errorf("CheckVersion() error = %v; want nil", err)
			}
			list, err := db.Migrations(t.Context())
			if err != nil || len(list) == 0 || !list[0].Applied {
				t.Errorf("Migrations() = %v, %v; want them applied", list, err)
			}
			applied := "1"
			if driver == "pgx" {
				applied = "TRUE"
			}
			if _, err := raw.ExecContext(t.Context(), "INSERT INTO goose_db_version (version_id, is_applied) VALUES (999, "+applied+")"); err != nil {
				t.Fatal(err)
			}
			if err := db.CheckVersion(t.Context()); !errors.Is(err, database.ErrNewer) {
				t.Errorf("CheckVersion() of a newer database error = %v; want ErrNewer", err)
			}
			if _, err := db.Migrate(t.Context()); !errors.Is(err, database.ErrNewer) {
				t.Errorf("Migrate() of a newer database error = %v; want ErrNewer", err)
			}
		})
	}
}

func TestMigrationOfSecrets(t *testing.T) {
	t.Parallel()
	for _, engine := range databasetest.Engines() {
		t.Run(engine.Name, func(t *testing.T) {
			t.Parallel()
			url := engine.NewURL(t)
			raw := migrateTo(t, url, 4)
			for _, query := range []string{
				`INSERT INTO accounts (id, username, username_key, role, password_hash, totp_secret, totp_pending, totp_last_step, storage_used, created_at)
				VALUES ('a', 'Alice', 'alice', 'user', 'hash', 'active', 'pending', 7, 0, 1)`,
				"INSERT INTO passkeys VALUES ('p', 'a', 'id', '{}', 'Phone', 1, NULL)",
			} {
				if engine.Name == "sqlite" { // STRICT tables refuse a text in a BLOB column
					query = strings.NewReplacer("'active'", "x'01'", "'pending'", "x'02'", "'id', '{}'", "x'03', '{}'").Replace(query)
				}
				if _, err := raw.ExecContext(t.Context(), query); err != nil {
					t.Fatalf("%s: %v", query, err)
				}
			}
			db := databasetest.Open(t, url)
			account, err := db.Account(t.Context(), "a")
			if err != nil || !account.HasTOTP() || account.TOTPLastStep != 7 || account.TOTPPending != nil {
				t.Errorf("Account() = %+v, %v; want its TOTP secret without the pending one", account, err)
			}
			if list, err := db.Passkeys(t.Context(), "a"); err != nil || len(list) != 0 {
				t.Errorf("Passkeys() = %+v, %v; want none", list, err)
			}
		})
	}
}

func TestAccounts(t *testing.T) {
	t.Parallel()
	databasetest.Each(t, func(t *testing.T, db *database.DB) {
		ctx := t.Context()
		alice := mustAccount(t, db, "Alice", database.RoleUser)
		if err := db.CreateAccount(ctx, &database.Account{ID: "x", UsernameKey: "alice", Role: database.RoleUser}); !errors.Is(err, database.ErrDuplicate) {
			t.Errorf("CreateAccount() with a taken name error = %v; want ErrDuplicate", err)
		}
		got, err := db.AccountByUsername(ctx, "alice")
		if err != nil || got.ID != alice.ID || got.Username != "Alice" || got.HasTOTP() || got.StorageLimit != nil {
			t.Errorf("AccountByUsername() = %+v, %v", got, err)
		}
		for _, id := range []string{"missing", alice.ID + "\x00", "\xff"} {
			if _, err := db.Account(ctx, id); !errors.Is(err, database.ErrNotFound) {
				t.Errorf("Account(%q) error = %v; want ErrNotFound", id, err)
			}
		}
		for _, name := range []string{"missing", "alice\x00", "\x00"} {
			if _, err := db.AccountByUsername(ctx, name); !errors.Is(err, database.ErrNotFound) {
				t.Errorf("AccountByUsername(%q) error = %v; want ErrNotFound", name, err)
			}
		}
		bob := mustAccount(t, db, "bob", database.RoleUser)
		bob.Username, bob.UsernameKey = "ALICE", "alice"
		if err := db.UpdateAccount(ctx, bob); !errors.Is(err, database.ErrDuplicate) {
			t.Errorf("UpdateAccount() with a taken name error = %v; want ErrDuplicate", err)
		}
		bob.Username, bob.UsernameKey, bob.Role, bob.StorageLimit = "Bobby", "bobby", database.RoleAdmin, pointer(int64(5))
		if err := db.UpdateAccount(ctx, bob); err != nil {
			t.Errorf("UpdateAccount() error = %v", err)
		}
		list, total, err := db.Accounts(ctx, database.Page{Number: 2, Size: 1})
		if err != nil || total != 2 || len(list) != 1 || list[0].Username != "Bobby" || *list[0].StorageLimit != 5 {
			t.Errorf("Accounts() = %+v, %d, %v; want Bobby on page 2 of 2", list, total, err)
		}
		rivals := make([]*database.Account, 8)
		for i := range rivals {
			rivals[i] = mustAccount(t, db, "rival-"+strconv.Itoa(i), database.RoleUser)
			rivals[i].Username, rivals[i].UsernameKey = "wanted", "wanted"
		}
		var group sync.WaitGroup
		var renamed atomic.Int64
		for _, rival := range rivals {
			group.Go(func() {
				err := db.UpdateAccount(ctx, rival)
				if err == nil {
					renamed.Add(1)
				} else if !errors.Is(err, database.ErrDuplicate) {
					t.Errorf("UpdateAccount() to the name of a parallel request error = %v; want ErrDuplicate", err)
				}
			})
		}
		group.Wait()
		if renamed.Load() != 1 {
			t.Errorf("%d accounts got the same name; want 1", renamed.Load())
		}
		mustAccount(t, db, "root", database.RoleRoot)
		if err := db.CreateAccount(ctx, &database.Account{ID: "r2", Username: "r2", UsernameKey: "r2", Role: database.RoleRoot}); err == nil {
			t.Error("CreateAccount() of a second root error = nil; want an error")
		}
		if root, err := db.RootAccount(ctx); err != nil || root.Username != "root" {
			t.Errorf("RootAccount() = %+v, %v", root, err)
		}
		if err := db.StartDeletion(ctx, bob.ID); err != nil {
			t.Errorf("StartDeletion() error = %v", err)
		}
		if err := db.UpdateAccount(ctx, bob); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("UpdateAccount() during the deletion error = %v; want ErrNotFound", err)
		}
		mustAccount(t, db, "Bobby", database.RoleUser) // the username is free
		if err := db.DeleteAccount(ctx, bob.ID); err != nil {
			t.Errorf("DeleteAccount() error = %v", err)
		}
	})
}

func TestInvitesAndResets(t *testing.T) {
	t.Parallel()
	databasetest.Each(t, func(t *testing.T, db *database.DB) {
		ctx := t.Context()
		err := db.CreateInvites(ctx, []database.Invite{{ID: "a", CodeHash: "ha", CreatedAt: now, ExpiresAt: now + 10}, {ID: "b", CodeHash: "hb", CreatedAt: now, ExpiresAt: now - 1}, {ID: "c", CodeHash: "hc", CreatedAt: now, ExpiresAt: now + 10}})
		if err != nil {
			t.Fatal(err)
		}
		join := func(name, code string) error {
			return db.CreateInvitedAccount(ctx, &database.Account{ID: name, Username: name, UsernameKey: name, Role: database.RoleUser, CreatedAt: now}, code)
		}
		if err := join("one", "hb"); !errors.Is(err, database.ErrInvalidLink) {
			t.Errorf("expired invite error = %v; want ErrInvalidLink", err)
		}
		if err := join("one", "ha"); err != nil {
			t.Errorf("valid invite error = %v; want nil", err)
		}
		if err := join("two", "ha"); !errors.Is(err, database.ErrInvalidLink) {
			t.Errorf("used invite error = %v; want ErrInvalidLink", err)
		}
		if err := join("one", "hc"); !errors.Is(err, database.ErrDuplicate) {
			t.Errorf("invite with a taken name error = %v; want ErrDuplicate", err)
		}
		if invites, total, err := db.Invites(ctx, database.Page{Number: 1, Size: 10}, now); err != nil || total != 1 || invites[0].ID != "c" {
			t.Errorf("Invites() = %v, %d, %v; want the unused invite, kept after a refused registration", invites, total, err)
		}
		if err := errors.Join(db.DeleteInvite(ctx, "c")); err != nil {
			t.Errorf("DeleteInvite() error = %v", err)
		}
		if err := db.DeleteInvite(ctx, "c"); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("second DeleteInvite() error = %v; want ErrNotFound", err)
		}

		if err := db.CreateSession(ctx, &database.Session{ID: "s", AccountID: "one", RefreshID: "r", KeyThumbprint: "k", CreatedAt: now, ExpiresAt: now + 10}); err != nil {
			t.Fatal(err)
		}
		for _, hash := range []string{"old", "new"} {
			if err := db.SavePasswordReset(ctx, &database.PasswordReset{AccountID: "one", CodeHash: hash, CreatedAt: now, ExpiresAt: now + 10}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := db.PasswordResetAccount(ctx, "old", now); !errors.Is(err, database.ErrInvalidLink) {
			t.Errorf("replaced reset link error = %v; want ErrInvalidLink", err)
		}
		if account, err := db.PasswordResetAccount(ctx, "new", now); err != nil || account.ID != "one" {
			t.Errorf("PasswordResetAccount() = %+v, %v", account, err)
		}
		if _, err := db.PasswordResetAccount(ctx, "new", now+10); !errors.Is(err, database.ErrInvalidLink) {
			t.Errorf("expired reset link error = %v; want ErrInvalidLink", err)
		}
		if err := db.ResetPassword(ctx, "one", "new", "hash2", now); err != nil {
			t.Fatalf("ResetPassword() error = %v", err)
		}
		if err := db.ResetPassword(ctx, "one", "new", "hash3", now); !errors.Is(err, database.ErrInvalidLink) {
			t.Errorf("second ResetPassword() error = %v; want ErrInvalidLink", err)
		}
		if _, _, err := db.Session(ctx, "s", now); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("Session() after a reset error = %v; want ErrNotFound", err)
		}
	})
}

func TestSessionsAndCredentials(t *testing.T) {
	t.Parallel()
	databasetest.Each(t, func(t *testing.T, db *database.DB) {
		ctx := t.Context()
		account := mustAccount(t, db, "alice", database.RoleUser)
		for _, id := range []string{"a", "b"} {
			if err := db.CreateSession(ctx, &database.Session{ID: id, AccountID: account.ID, RefreshID: "r1", KeyThumbprint: "k", CreatedAt: now, ExpiresAt: now + 10}); err != nil {
				t.Fatal(err)
			}
		}
		if session, owner, err := db.Session(ctx, "a", now); err != nil || session.RefreshID != "r1" || owner.ID != account.ID {
			t.Errorf("Session() = %+v, %+v, %v", session, owner, err)
		}
		if _, _, err := db.Session(ctx, "a", now+10); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("Session() after its end error = %v; want ErrNotFound", err)
		}
		if err := db.RotateSession(ctx, "a", "r1", "r2"); err != nil {
			t.Errorf("RotateSession() error = %v", err)
		}
		if err := db.RotateSession(ctx, "a", "r1", "r3"); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("RotateSession() with an old token error = %v; want ErrNotFound", err)
		}
		if err := db.SetPassword(ctx, account.ID, "new", "a"); err != nil {
			t.Fatal(err)
		}
		if _, _, err := db.Session(ctx, "b", now); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("other session after a password change error = %v; want ErrNotFound", err)
		}
		if err := db.SetSudo(ctx, "a", now+5); err != nil {
			t.Errorf("SetSudo() error = %v", err)
		}

		if err := db.SetTOTP(ctx, account.ID, []byte("secret"), 10, []string{"c1", "c2"}); err != nil {
			t.Fatal(err)
		}
		for step, want := range map[int64]error{10: database.ErrNotFound, 9: database.ErrNotFound} {
			if err := db.UseTOTPStep(ctx, account.ID, step); !errors.Is(err, want) {
				t.Errorf("UseTOTPStep(%d) error = %v; want %v", step, err, want)
			}
		}
		if err := db.UseTOTPStep(ctx, account.ID, 11); err != nil {
			t.Errorf("UseTOTPStep(11) error = %v; want nil", err)
		}
		if err := db.UseRecoveryCode(ctx, account.ID, "c1"); err != nil {
			t.Errorf("UseRecoveryCode() error = %v", err)
		}
		if err := db.UseRecoveryCode(ctx, account.ID, "c1"); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("second UseRecoveryCode() error = %v; want ErrNotFound", err)
		}
		if err := db.SetTOTP(ctx, account.ID, nil, 0, nil); err != nil {
			t.Fatal(err)
		}
		if got, err := db.Account(ctx, account.ID); err != nil || got.HasTOTP() {
			t.Errorf("Account() after SetTOTP(nil) = %+v, %v; want no TOTP", got, err)
		}

		if err := db.CreatePasskey(ctx, newPasskey("p", account.ID, 1, 2, 3), 2); err != nil {
			t.Fatal(err)
		}
		if err := db.CreatePasskey(ctx, newPasskey("q", account.ID, 1, 2, 3), 2); !errors.Is(err, database.ErrDuplicate) {
			t.Errorf("CreatePasskey() twice error = %v; want ErrDuplicate", err)
		}
		if err := db.CreatePasskey(ctx, newPasskey("q", account.ID, 4), 1); !errors.Is(err, database.ErrTooManyPasskeys) {
			t.Errorf("CreatePasskey() over the limit error = %v; want ErrTooManyPasskeys", err)
		}
		if err := db.CreatePasskey(ctx, newPasskey("q", "unknown", 4), 1); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("CreatePasskey() without an account error = %v; want ErrNotFound", err)
		}
		if err := errors.Join(db.UsePasskey(ctx, "p", []byte{0, 1}, now), db.RenamePasskey(ctx, account.ID, "p", []byte{0, 2})); err != nil {
			t.Error(err)
		}
		if list, err := db.Passkeys(ctx, account.ID); err != nil || len(list) != 1 || !bytes.Equal(list[0].Name, []byte{0, 2}) || !bytes.Equal(list[0].Credential, []byte{0, 1}) || *list[0].LastUsedAt != now {
			t.Errorf("Passkeys() = %+v, %v", list, err)
		}
		if err := db.DeletePasskey(ctx, "other", "p"); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("DeletePasskey() of another account error = %v; want ErrNotFound", err)
		}
		if err := errors.Join(db.DeletePasskey(ctx, account.ID, "p"), db.DeletePasskeys(ctx, account.ID)); err != nil {
			t.Error(err)
		}

		for _, id := range []string{"k1", "k2"} {
			if err := db.SaveAPIKey(ctx, &database.APIKey{AccountID: account.ID, KeyID: id, CreatedAt: now}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := db.APIKeyAccount(ctx, account.ID, "k1"); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("APIKeyAccount() of a replaced key error = %v; want ErrNotFound", err)
		}
		if got, err := db.APIKeyAccount(ctx, account.ID, "k2"); err != nil || got.ID != account.ID {
			t.Errorf("APIKeyAccount() = %+v, %v", got, err)
		}
		if err := db.DeleteAPIKey(ctx, account.ID); err != nil {
			t.Error(err)
		}
		if _, err := db.APIKey(ctx, account.ID); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("APIKey() after its deletion error = %v; want ErrNotFound", err)
		}

		if err := db.SetBan(ctx, account.ID, pointer(now+100)); err != nil {
			t.Fatal(err)
		}
		if got, err := db.Account(ctx, account.ID); err != nil || !got.Banned(now) || got.Banned(now+100) || got.Blocked(now) {
			t.Errorf("Account() after a timed ban = %+v, %v", got, err)
		}
		if _, _, err := db.Session(ctx, "a", now); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("Session() after a ban error = %v; want ErrNotFound", err)
		}
		if err := errors.Join(db.SetBan(ctx, account.ID, nil), db.SetBlock(ctx, account.ID, pointer(int64(0)))); err != nil {
			t.Fatal(err)
		}
		if got, err := db.Account(ctx, account.ID); err != nil || got.Banned(now) || !got.Blocked(now+1<<30) {
			t.Errorf("Account() after a permanent block = %+v, %v", got, err)
		}
	})
}

func TestUploadsAndFiles(t *testing.T) {
	t.Parallel()
	databasetest.Each(t, func(t *testing.T, db *database.DB) {
		ctx := t.Context()
		mustStorage(t, db, "main", "external")
		account := mustAccount(t, db, "alice", database.RoleUser)
		upload := newUpload("aaaaaaaaaa", &account.ID, 1000)
		if err := db.StartUpload(ctx, upload, 1100, []database.Candidate{{Name: "main", Free: 1099}, {Name: "external", Free: 1100}}); err != nil {
			t.Fatalf("StartUpload() error = %v", err)
		}
		if upload.Storage != "external" {
			t.Errorf("storage = %q; want the first one with enough space", upload.Storage)
		}
		if err := db.StartUpload(ctx, newUpload("aaaaaaaaaa", nil, 1), 1, plenty("main")); !errors.Is(err, database.ErrDuplicate) {
			t.Errorf("StartUpload() with a used ID error = %v; want ErrDuplicate", err)
		}
		if err := db.StartUpload(ctx, newUpload("bbbbbbbbbb", nil, 200), 200, []database.Candidate{{Name: "external", Free: 1199}}); !errors.Is(err, database.ErrStorageFull) {
			t.Errorf("StartUpload() on reserved space error = %v; want ErrStorageFull", err)
		}
		for disk, want := range map[string]error{"sda": database.ErrStorageFull, "sdb": nil, "": nil} {
			// The upload on the external storage reserves 1000 bytes of its disk.
			candidates := []database.Candidate{{Name: "main", Free: 1199, Disk: disk}, {Name: "external", Free: 0, Disk: "sda"}}
			other := newUpload("other", nil, 200)
			if err := db.StartUpload(ctx, other, 200, candidates); !errors.Is(err, want) {
				t.Errorf("StartUpload() on the disk %q error = %v; want %v", disk, err, want)
			} else if err == nil {
				if _, err := db.CancelUpload(ctx, other.ID); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err := db.SavePart(ctx, &database.UploadPart{UploadID: upload.ID, Number: 1, Size: 900}); err != nil {
			t.Fatal(err)
		}
		if err := db.StartUpload(ctx, newUpload("bbbbbbbbbb", nil, 200), 200, []database.Candidate{{Name: "external", Free: 300}}); err != nil {
			t.Errorf("StartUpload() with a part already written error = %v; want nil", err)
		}
		if err := errors.Join(db.SavePart(ctx, &database.UploadPart{UploadID: upload.ID, Number: 2, Size: 1}), db.SavePart(ctx, &database.UploadPart{UploadID: upload.ID, Number: 2, Size: 100})); err != nil {
			t.Fatal(err)
		}
		if parts, err := db.UploadParts(ctx, upload.ID); err != nil || len(parts) != 2 || parts[1] != 2 {
			t.Errorf("UploadParts() = %v, %v; want [1 2]", parts, err)
		}
		if err := db.DeletePart(ctx, upload.ID, 2); err != nil {
			t.Error(err)
		}
		if err := db.SavePart(ctx, &database.UploadPart{UploadID: "missing", Number: 1, Size: 1}); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("SavePart() of a cancelled upload error = %v; want ErrNotFound", err)
		}

		file := newFile(upload)
		file.Size, file.DeletionHash, file.ExpiresAt = 900, pointer("dh"), pointer(now+100)
		if err := db.CompleteUpload(ctx, file, now, false); err != nil {
			t.Fatalf("CompleteUpload() error = %v", err)
		}
		if err := db.CompleteUpload(ctx, file, now, false); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("second CompleteUpload() error = %v; want ErrNotFound", err)
		}
		if cancelled, err := db.CancelUpload(ctx, "bbbbbbbbbb"); err != nil || cancelled.Storage != "external" {
			t.Errorf("CancelUpload() = %+v, %v", cancelled, err)
		}
		if _, err := db.CancelUpload(ctx, "bbbbbbbbbb"); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("second CancelUpload() error = %v; want ErrNotFound", err)
		}
		checkUsage(t, db, account.ID, 900, 900, 0)

		if got, err := db.FileByDeletionHash(ctx, "dh"); err != nil || got.ID != file.ID {
			t.Errorf("FileByDeletionHash() = %+v, %v", got, err)
		}
		if err := db.RenameFile(ctx, file.ID, "b.png"); err != nil {
			t.Error(err)
		}
		if files, total, err := db.Files(ctx, account.ID, database.Page{Number: 1, Size: 10}, now); err != nil || total != 1 || files[0].Name != "b.png" {
			t.Errorf("Files() = %+v, %d, %v", files, total, err)
		}
		if names, err := db.Usernames(ctx, []string{account.ID, "missing"}); err != nil || len(names) != 1 || names[account.ID] != "alice" {
			t.Errorf("Usernames() = %v, %v", names, err)
		}
		for moment, want := range map[int64]int{now + 99: 0, now + 100: 1} {
			if files, err := db.ExpiredFiles(ctx, moment, "", 10); err != nil || len(files) != want {
				t.Errorf("ExpiredFiles(%d) = %d files, %v; want %d", moment, len(files), err, want)
			}
		}
		if err := db.ExpireFiles(ctx, "another account"); err != nil {
			t.Error(err)
		}
		if files, _, err := db.Files(ctx, account.ID, database.Page{Number: 1, Size: 10}, now); err != nil || len(files) != 1 {
			t.Errorf("Files() = %+v, %v after ExpireFiles() of another account; want the file", files, err)
		}
		if err := db.ExpireFiles(ctx, account.ID); err != nil {
			t.Error(err)
		}
		if files, total, err := db.Files(ctx, account.ID, database.Page{Number: 1, Size: 10}, now); err != nil || total != 0 {
			t.Errorf("Files() = %+v, %d, %v after ExpireFiles(); want none", files, total, err)
		}
		if files, err := db.ExpiredFiles(ctx, now, "", 10); err != nil || len(files) != 1 {
			t.Errorf("ExpiredFiles() = %+v, %v after ExpireFiles(); want the file", files, err)
		}
		if err := db.DeleteFile(ctx, file.ID); err != nil {
			t.Fatal(err)
		}
		if err := db.DeleteFile(ctx, file.ID); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("second DeleteFile() error = %v; want ErrNotFound", err)
		}
		checkUsage(t, db, account.ID, 0, 0, 0)
		if days, err := db.DailyUploads(ctx, now); err != nil || len(days) != 1 || days[0].Count != 1 || days[0].Size != 900 {
			t.Errorf("DailyUploads() = %+v, %v; want the deleted file", days, err)
		}
	})
}

func checkUsage(t *testing.T, db *database.DB, accountID string, account, used, anonymous int64) {
	t.Helper()
	got, err := db.Account(t.Context(), accountID)
	if err != nil || got.StorageUsed != account {
		t.Errorf("account uses %d bytes, %v; want %d", got.StorageUsed, err, account)
	}
	storages, err := db.Storages(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var total, shared int64
	for _, storage := range storages {
		total += storage.Used
		shared += storage.AnonymousUsed
	}
	if total != used || shared != anonymous {
		t.Errorf("storages use %d bytes, %d anonymous; want %d, %d", total, shared, used, anonymous)
	}
}

func TestStorageLimits(t *testing.T) {
	t.Parallel()
	databasetest.Each(t, func(t *testing.T, db *database.DB) {
		ctx := t.Context()
		mustStorage(t, db, "main")
		user, admin := mustAccount(t, db, "user", database.RoleUser), mustAccount(t, db, "admin", database.RoleAdmin)
		_, err := db.UpdateSettings(ctx, now, func(s *database.Settings) error {
			s.UserStorage, s.TotalStorage, s.AnonymousStorage = pointer(int64(100)), pointer(int64(1000)), pointer(int64(50))
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		start := func(id string, account *string, size int64) error {
			return db.StartUpload(ctx, newUpload(id, account, size), size, plenty("main"))
		}
		if err := start("u1", &user.ID, 60); err != nil {
			t.Errorf("upload inside the limit error = %v; want nil", err)
		}
		quota, ok := errors.AsType[*database.QuotaError](start("u2", &user.ID, 41))
		if !ok || quota.Limit != 100 || quota.Used != 60 {
			t.Errorf("upload over the user limit error = %+v; want 60 of 100", quota)
		}
		user.StorageLimit = pointer(int64(500))
		if err := db.UpdateAccount(ctx, user); err != nil {
			t.Fatal(err)
		}
		if err := start("u2", &user.ID, 41); err != nil {
			t.Errorf("upload with a personal limit error = %v; want nil", err)
		}
		if err := start("a1", nil, 51); !errors.Is(err, database.ErrStorageFull) {
			t.Errorf("upload over the anonymous limit error = %v; want ErrStorageFull", err)
		}
		if err := start("d1", &admin.ID, 899); err != nil {
			t.Errorf("admin upload error = %v; want no user limit", err)
		}
		if err := start("d2", &admin.ID, 1); !errors.Is(err, database.ErrStorageFull) {
			t.Errorf("upload over the total limit error = %v; want ErrStorageFull", err)
		}
		if err := db.EnableStorage(ctx, "main", false); err != nil {
			t.Fatal(err)
		}
		if err := start("d3", &admin.ID, 0); !errors.Is(err, database.ErrStorageFull) {
			t.Errorf("upload on a disabled storage error = %v; want ErrStorageFull", err)
		}
	})
}

func TestParallelUploadsShareTheLimit(t *testing.T) {
	t.Parallel()
	databasetest.Each(t, func(t *testing.T, db *database.DB) {
		mustStorage(t, db, "main")
		account := mustAccount(t, db, "alice", database.RoleUser)
		if _, err := db.UpdateSettings(t.Context(), now, func(s *database.Settings) error { s.UserStorage = pointer(int64(50)); return nil }); err != nil {
			t.Fatal(err)
		}
		var accepted atomic.Int64
		var group sync.WaitGroup
		for i := range 20 {
			group.Go(func() {
				err := db.StartUpload(context.WithoutCancel(t.Context()), newUpload("upload"+strconv.Itoa(i), &account.ID, 10), 10, plenty("main"))
				if err == nil {
					accepted.Add(1)
				} else if _, ok := errors.AsType[*database.QuotaError](err); !ok {
					t.Errorf("StartUpload() error = %v; want a QuotaError", err)
				}
			})
		}
		group.Wait()
		if accepted.Load() != 5 {
			t.Errorf("accepted uploads = %d; want 5 of 10 bytes in 50", accepted.Load())
		}
	})
}

// TestParallelChangesOfAnAccount runs the transactions that lock an account and other rows at the same time.
// In different orders, they would wait for each other, and Postgres would stop one.
func TestParallelChangesOfAnAccount(t *testing.T) {
	t.Parallel()
	databasetest.Each(t, func(t *testing.T, db *database.DB) {
		mustStorage(t, db, "main")
		for round := range 10 {
			owner := mustAccount(t, db, fmt.Sprintf("issei%d", round), database.RoleUser)
			id := func(kind string, i int) string { return fmt.Sprintf("%s-%d-%d", kind, round, i) }
			const files = 12
			for i := range 2 * files {
				mustFile(t, db, id("file", i), &owner.ID, nil)
			}
			reset := &database.PasswordReset{AccountID: owner.ID, CodeHash: id("code", 0), CreatedAt: now, ExpiresAt: now + 60}
			session := &database.Session{ID: id("session", 0), AccountID: owner.ID, RefreshID: id("refresh", 0), CreatedAt: now, ExpiresAt: now}
			if err := errors.Join(db.SavePasswordReset(t.Context(), reset), db.CreateSession(t.Context(), session), db.SetPendingTOTP(t.Context(), owner.ID, []byte("secret"), now)); err != nil {
				t.Fatal(err)
			}
			run := func(changes map[string]func() error) {
				var group sync.WaitGroup
				for name, change := range changes {
					group.Go(func() {
						if err := change(); err != nil {
							t.Errorf("%s error = %v; want nil", name, err)
						}
					})
				}
				group.Wait()
			}
			each := func(change func(i int) error) func() error {
				return func() error {
					for i := range files {
						if err := change(i); err != nil {
							return err
						}
					}
					return nil
				}
			}
			run(map[string]func() error{
				"DeleteFile()": each(func(i int) error { return db.DeleteFile(t.Context(), id("file", i)) }),
				"StartUpload()": each(func(i int) error {
					return db.StartUpload(t.Context(), newUpload(id("upload", i), &owner.ID, 1), 1, plenty("main"))
				}),
				"DeleteExpired()": func() error { return db.DeleteExpired(t.Context(), now) },
				"SetPassword()":   func() error { return db.SetPassword(t.Context(), owner.ID, "new", "") },
			})
			run(map[string]func() error{
				"DeleteFile()":    each(func(i int) error { return db.DeleteFile(t.Context(), id("file", files+i)) }),
				"StartDeletion()": func() error { return db.StartDeletion(t.Context(), owner.ID) },
				"ResetPassword()": func() error {
					err := db.ResetPassword(t.Context(), owner.ID, reset.CodeHash, "newer", now)
					if errors.Is(err, database.ErrInvalidLink) { // the deletion came first
						return nil
					}
					return err
				},
			})
			checkUsage(t, db, owner.ID, files, int64(files*(round+1)), 0)
		}
	})
}

// TestParallelChangesOfManyRows runs statements that find the same rows with different indexes.
func TestParallelChangesOfManyRows(t *testing.T) {
	t.Parallel()
	for _, engine := range databasetest.Engines() {
		t.Run(engine.Name, func(t *testing.T) {
			t.Parallel()
			url := engine.NewURL(t)
			db := databasetest.Open(t, url)
			raw, _ := openRaw(t, url)
			mustStorage(t, db, "main")
			// The sort order of an index is the opposite of the order of the rows in their table.
			insert := func(prefix, accountID string, count, lastDate int64) {
				t.Helper()
				numbers := fmt.Sprintf("WITH RECURSIVE numbers (i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM numbers WHERE i < %d) ", count)
				for _, statement := range []string{
					fmt.Sprintf(`INSERT INTO sessions (id, account_id, refresh_id, key_thumbprint, sudo_until, created_at, expires_at)
						%s SELECT '%s' || i, '%s', '', '', 0, 0, %d - i FROM numbers`, numbers, prefix, accountID, lastDate),
					fmt.Sprintf(`INSERT INTO files (id, storage, account_id, name, extension, type, category, size, private, uploaded_at, meta_outdated)
						%s SELECT '%s' || i, 'main', '%s', '', '', '', 'other', 0, FALSE, %d - i, FALSE FROM numbers`, numbers, prefix, accountID, lastDate),
				} {
					if _, err := raw.ExecContext(t.Context(), statement); err != nil {
						t.Fatal(err)
					}
				}
			}
			// Postgres only reads an index when the table has many other rows. SQLite runs one transaction at a time.
			others, rounds := int64(20000), 20
			if engine.Name == "sqlite" {
				others, rounds = 100, 2
			}
			insert("other", mustAccount(t, db, "root", database.RoleAdmin).ID, others, now+100000)
			if _, err := raw.ExecContext(t.Context(), "ANALYZE"); err != nil {
				t.Fatal(err)
			}
			allow := func(allowed bool) error {
				_, err := db.UpdateSettings(t.Context(), now, func(settings *database.Settings) error {
					settings.UserPermanentFiles = allowed
					return nil
				})
				return err
			}
			for round := range rounds {
				owner := mustAccount(t, db, fmt.Sprintf("issei%d", round), database.RoleUser)
				insert(fmt.Sprintf("row-%d-", round), owner.ID, 100, now)
				if err := allow(true); err != nil {
					t.Fatal(err)
				}
				var group sync.WaitGroup
				for name, change := range map[string]func() error{
					"DeleteExpired()":  func() error { return db.DeleteExpired(t.Context(), now) },
					"SetPassword()":    func() error { return db.SetPassword(t.Context(), owner.ID, "new", "") },
					"UpdateSettings()": func() error { return allow(false) },
					"ExpireFiles()":    func() error { return db.ExpireFiles(t.Context(), owner.ID) },
				} {
					group.Go(func() {
						if err := change(); err != nil {
							t.Errorf("round %d: %s error = %v; want nil", round, name, err)
						}
					})
				}
				group.Wait()
				if files, err := db.ExpiredFiles(t.Context(), now, "", 5000); err != nil || len(files) != 100*(round+1) {
					t.Fatalf("round %d: ExpiredFiles() = %d files, %v; want %d", round, len(files), err, 100*(round+1))
				}
			}
		})
	}
}

func TestParallelRecoveryCodes(t *testing.T) {
	t.Parallel()
	databasetest.Each(t, func(t *testing.T, db *database.DB) {
		const requests, perRequest = 4, 2
		code := func(request, i int) string { return fmt.Sprintf("code-%d-%d", request, i) }
		// replace runs every request at the same time, next to another change, and returns how many codes are valid.
		replace := func(accountID string, other func() error) (valid int) {
			var group sync.WaitGroup
			for request := range requests {
				group.Go(func() {
					err := db.ReplaceRecoveryCodes(t.Context(), accountID, []string{code(request, 0), code(request, 1)})
					if err != nil && !errors.Is(err, database.ErrNotFound) {
						t.Errorf("ReplaceRecoveryCodes() error = %v; want nil or ErrNotFound", err)
					}
				})
			}
			if err := other(); err != nil {
				t.Error(err)
			}
			group.Wait()
			for request := range requests {
				for i := range perRequest {
					if err := db.UseRecoveryCode(t.Context(), accountID, code(request, i)); err == nil {
						valid++
					} else if !errors.Is(err, database.ErrNotFound) {
						t.Error(err)
					}
				}
			}
			return valid
		}
		for round := range 20 {
			account := mustAccount(t, db, fmt.Sprintf("rias%d", round), database.RoleUser)
			if err := db.SetTOTP(t.Context(), account.ID, []byte("secret"), 0, nil); err != nil {
				t.Fatal(err)
			}
			if valid := replace(account.ID, func() error { return nil }); valid != perRequest {
				t.Errorf("round %d: %d valid codes; want %d", round, valid, perRequest)
			}
			if valid := replace(account.ID, func() error { return db.SetTOTP(t.Context(), account.ID, nil, 0, nil) }); valid != 0 {
				t.Errorf("round %d: %d valid codes after TOTP is off; want none", round, valid)
			}
		}
	})
}

func TestParallelPasskeysShareTheLimit(t *testing.T) {
	t.Parallel()
	databasetest.Each(t, func(t *testing.T, db *database.DB) {
		account := mustAccount(t, db, "alice", database.RoleUser)
		var added atomic.Int64
		var group sync.WaitGroup
		for i := range 20 {
			group.Go(func() {
				err := db.CreatePasskey(t.Context(), newPasskey(strconv.Itoa(i), account.ID, byte(i)), 5)
				if err == nil {
					added.Add(1)
				} else if !errors.Is(err, database.ErrTooManyPasskeys) {
					t.Errorf("CreatePasskey() error = %v; want ErrTooManyPasskeys", err)
				}
			})
		}
		group.Wait()
		if added.Load() != 5 {
			t.Errorf("added passkeys = %d; want 5", added.Load())
		}
	})
}

func mustFile(t *testing.T, db *database.DB, id string, accountID *string, change func(file *database.File)) {
	t.Helper()
	upload := newUpload(id, accountID, 10)
	if err := db.StartUpload(t.Context(), upload, 1<<30, plenty("main")); err != nil {
		t.Fatalf("StartUpload(%q) error = %v", id, err)
	}
	file := newFile(upload)
	if change != nil {
		change(file)
	}
	if err := db.CompleteUpload(t.Context(), file, 0, false); err != nil {
		t.Fatalf("CompleteUpload(%q) error = %v", id, err)
	}
}

func mustAlbum(t *testing.T, db *database.DB, id, accountID string, createdAt int64) {
	t.Helper()
	album := &database.Album{ID: id, AccountID: accountID, Name: "Album " + id, CreatedAt: createdAt}
	if err := db.CreateAlbum(t.Context(), album, 10); err != nil {
		t.Fatalf("CreateAlbum(%q) error = %v", id, err)
	}
}

// checkAlbum compares the files of an album, in their order, and its counter.
func checkAlbum(t *testing.T, db *database.DB, id string, date int64, want ...string) {
	t.Helper()
	files, total, err := db.AlbumFiles(t.Context(), id, database.Page{Number: 1, Size: 50}, date)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for i := range files {
		got = append(got, files[i].ID)
	}
	album, err := db.Album(t.Context(), id, date)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) || total != int64(len(want)) || album.FileCount != int64(len(want)) {
		t.Errorf("album %s has files %v, total %d, count %d; want %v", id, got, total, album.FileCount, want)
	}
}

func TestAlbums(t *testing.T) {
	t.Parallel()
	databasetest.Each(t, func(t *testing.T, db *database.DB) {
		ctx := t.Context()
		mustStorage(t, db, "main")
		alice, bob := mustAccount(t, db, "alice", database.RoleUser), mustAccount(t, db, "bob", database.RoleUser)
		mustAlbum(t, db, "a1", alice.ID, now)
		mustAlbum(t, db, "a2", alice.ID, now+1)
		mustAlbum(t, db, "b1", bob.ID, now+2)
		if err := db.CreateAlbum(ctx, &database.Album{ID: "a1", AccountID: bob.ID}, 10); !errors.Is(err, database.ErrDuplicate) {
			t.Errorf("CreateAlbum() with a taken ID error = %v; want ErrDuplicate", err)
		}
		if err := db.CreateAlbum(ctx, &database.Album{ID: "a3", AccountID: alice.ID}, 2); !errors.Is(err, database.ErrTooManyAlbums) {
			t.Errorf("CreateAlbum() over the limit error = %v; want ErrTooManyAlbums", err)
		}
		if err := db.CreateAlbum(ctx, &database.Album{ID: "x", AccountID: "missing"}, 2); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("CreateAlbum() of a missing account error = %v; want ErrNotFound", err)
		}
		for owner, want := range map[string][]string{alice.ID: {"a2", "a1"}, bob.ID: {"b1"}, "": {"b1", "a2", "a1"}} {
			albums, total, err := db.Albums(ctx, owner, database.Page{Number: 1, Size: 50}, now)
			got := []string{}
			for i := range albums {
				got = append(got, albums[i].ID)
			}
			if err != nil || !slices.Equal(got, want) || total != int64(len(want)) {
				t.Errorf("Albums(%q) = %v, %d, %v; want %v", owner, got, total, err, want)
			}
		}

		if err := db.UpdateAlbum(ctx, bob.ID, "a1", database.AlbumChange{Name: pointer("Mine")}); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("UpdateAlbum() of another account error = %v; want ErrNotFound", err)
		}
		for _, step := range []struct {
			change database.AlbumChange
			name   string
			hash   *string
		}{
			{database.AlbumChange{Name: pointer("Summer"), PasswordHash: pointer("ignored")}, "Summer", nil},
			{database.AlbumChange{SetPassword: true, PasswordHash: pointer("hash")}, "Summer", pointer("hash")},
			{database.AlbumChange{Name: pointer("Winter")}, "Winter", pointer("hash")},
			{database.AlbumChange{SetPassword: true}, "Winter", nil},
			{database.AlbumChange{}, "Winter", nil},
		} {
			if err := db.UpdateAlbum(ctx, alice.ID, "a1", step.change); err != nil {
				t.Fatal(err)
			}
			got, err := db.Album(ctx, "a1", now)
			if err != nil || got.Name != step.name || (got.PasswordHash == nil) != (step.hash == nil) || got.PasswordHash != nil && *got.PasswordHash != *step.hash {
				t.Errorf("Album() after %+v = %+v, %v; want name %q", step.change, got, err, step.name)
			}
		}

		if err := db.DeleteAlbum(ctx, bob.ID, "a1"); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("DeleteAlbum() of another account error = %v; want ErrNotFound", err)
		}
		if err := errors.Join(db.DeleteAlbum(ctx, alice.ID, "a1"), db.DeleteAlbum(ctx, "", "b1")); err != nil {
			t.Errorf("DeleteAlbum() error = %v", err)
		}
		if _, err := db.Album(ctx, "a1", now); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("Album() after its deletion error = %v; want ErrNotFound", err)
		}
	})
}

func TestAlbumFiles(t *testing.T) {
	t.Parallel()
	databasetest.Each(t, func(t *testing.T, db *database.DB) {
		ctx := t.Context()
		mustStorage(t, db, "main")
		alice, bob := mustAccount(t, db, "alice", database.RoleUser), mustAccount(t, db, "bob", database.RoleUser)
		mustAlbum(t, db, "a", alice.ID, now)
		mustAlbum(t, db, "other", alice.ID, now)
		for _, id := range []string{"f1", "f2", "f3"} {
			mustFile(t, db, id, &alice.ID, nil)
		}
		mustFile(t, db, "sound", &alice.ID, func(file *database.File) { file.Category, file.ExpiresAt = "audio", pointer(now+100) })
		mustFile(t, db, "text", &alice.ID, func(file *database.File) { file.Category = "document" })
		mustFile(t, db, "theirs", &bob.ID, nil)
		mustFile(t, db, "anonymous", nil, nil)

		for _, step := range []struct {
			owner string
			ids   []string
			limit int
			want  error
			files []string
		}{
			{alice.ID, []string{"f3", "f1"}, 10, nil, []string{"f3", "f1"}},
			{alice.ID, []string{"f1", "sound"}, 10, nil, []string{"f3", "f1", "sound"}},
			{alice.ID, []string{"f1"}, 3, nil, []string{"f3", "f1", "sound"}},
			{alice.ID, []string{"f2"}, 3, database.ErrAlbumFull, []string{"f3", "f1", "sound"}},
			{alice.ID, []string{"f2", "text"}, 10, database.ErrNotMedia, []string{"f3", "f1", "sound"}},
			{alice.ID, []string{"f2", "theirs"}, 10, database.ErrFileMissing, []string{"f3", "f1", "sound"}},
			{alice.ID, []string{"f2", "anonymous"}, 10, database.ErrFileMissing, []string{"f3", "f1", "sound"}},
			{alice.ID, []string{"f2", "missing"}, 10, database.ErrFileMissing, []string{"f3", "f1", "sound"}},
			{bob.ID, []string{"theirs"}, 10, database.ErrNotFound, []string{"f3", "f1", "sound"}},
		} {
			if err := db.AddAlbumFiles(ctx, step.owner, "a", step.ids, step.limit); !errors.Is(err, step.want) {
				t.Errorf("AddAlbumFiles(%v) by %s error = %v; want %v", step.ids, step.owner, err, step.want)
			}
			checkAlbum(t, db, "a", now, step.files...)
		}
		checkAlbum(t, db, "a", now+100, "f3", "f1") // the sound expired
		checkAlbum(t, db, "other", now)
		if page, total, err := db.AlbumFiles(ctx, "a", database.Page{Number: 2, Size: 2}, now); err != nil || len(page) != 1 || page[0].ID != "sound" || total != 3 {
			t.Errorf("page 2 of AlbumFiles() = %v, %d, %v; want the sound, 3", page, total, err)
		}

		for _, step := range []struct{ owner, album, file string }{{bob.ID, "a", "f1"}, {alice.ID, "a", "f2"}, {alice.ID, "other", "f1"}} {
			if err := db.RemoveAlbumFile(ctx, step.owner, step.album, step.file); !errors.Is(err, database.ErrNotFound) {
				t.Errorf("RemoveAlbumFile(%v) error = %v; want ErrNotFound", step, err)
			}
		}
		if err := db.RemoveAlbumFile(ctx, alice.ID, "a", "f3"); err != nil {
			t.Fatal(err)
		}
		if err := db.AddAlbumFiles(ctx, alice.ID, "a", []string{"f3"}, 10); err != nil {
			t.Fatal(err)
		}
		checkAlbum(t, db, "a", now, "f1", "sound", "f3") // back at the end
		if err := db.DeleteFile(ctx, "f1"); err != nil {
			t.Errorf("DeleteFile() of a file in an album error = %v", err)
		}
		checkAlbum(t, db, "a", now, "sound", "f3")
		if err := db.DeleteAlbum(ctx, alice.ID, "a"); err != nil {
			t.Fatal(err)
		}
		if _, err := db.File(ctx, "f3"); err != nil {
			t.Errorf("File() after the deletion of its album error = %v; want the file", err)
		}
	})
}

func TestParallelAlbumChangesShareTheLimits(t *testing.T) {
	t.Parallel()
	databasetest.Each(t, func(t *testing.T, db *database.DB) {
		mustStorage(t, db, "main")
		account := mustAccount(t, db, "alice", database.RoleUser)
		mustAlbum(t, db, "a", account.ID, now)
		for i := range 20 {
			mustFile(t, db, "f"+strconv.Itoa(i), &account.ID, nil)
		}
		var albums, files atomic.Int64
		var group sync.WaitGroup
		for i := range 20 {
			group.Go(func() {
				err := db.CreateAlbum(t.Context(), &database.Album{ID: strconv.Itoa(i), AccountID: account.ID}, 5)
				if err == nil {
					albums.Add(1)
				} else if !errors.Is(err, database.ErrTooManyAlbums) {
					t.Errorf("CreateAlbum() error = %v; want ErrTooManyAlbums", err)
				}
			})
			group.Go(func() {
				err := db.AddAlbumFiles(t.Context(), account.ID, "a", []string{"f" + strconv.Itoa(i)}, 5)
				if err == nil {
					files.Add(1)
				} else if !errors.Is(err, database.ErrAlbumFull) {
					t.Errorf("AddAlbumFiles() error = %v; want ErrAlbumFull", err)
				}
			})
		}
		group.Wait()
		if albums.Load() != 4 || files.Load() != 5 {
			t.Errorf("%d new albums and %d files; want 4, with the first one, and 5", albums.Load(), files.Load())
		}
	})
}

func TestTurningOffPermanentFiles(t *testing.T) {
	t.Parallel()
	databasetest.Each(t, func(t *testing.T, db *database.DB) {
		ctx := t.Context()
		mustStorage(t, db, "main")
		user, admin := mustAccount(t, db, "user", database.RoleUser), mustAccount(t, db, "admin", database.RoleAdmin)
		add := func(id string, account *string, expires *int64) {
			upload := newUpload(id, account, 1)
			if err := db.StartUpload(ctx, upload, 1, plenty("main")); err != nil {
				t.Fatal(err)
			}
			file := newFile(upload)
			file.ExpiresAt = expires
			if err := db.CompleteUpload(ctx, file, now, false); err != nil {
				t.Fatal(err)
			}
		}
		add("permanent", &user.ID, nil)
		add("temporary", &user.ID, pointer(now+5))
		add("adminfile", &admin.ID, nil)
		settings, err := db.UpdateSettings(ctx, now, func(s *database.Settings) error { s.UserPermanentFiles = false; return nil })
		if err != nil || settings.UserPermanentFiles || len(settings.BlockedTypes) == 0 {
			t.Fatalf("UpdateSettings() = %+v, %v", settings, err)
		}
		outdated, err := db.OutdatedFiles(ctx, "", 10)
		if err != nil || len(outdated) != 1 || outdated[0].ID != "permanent" || *outdated[0].ExpiresAt != now+settings.UserMaxDuration {
			t.Errorf("OutdatedFiles() = %+v, %v; want only the permanent file of the user", outdated, err)
		}
		changed := outdated[0]
		changed.ExpiresAt, changed.Private = pointer(int64(1)), true
		if err := db.MetaUpdated(ctx, &changed); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("MetaUpdated() error = %v with another date; want ErrNotFound", err)
		}
		if outdated, err := db.OutdatedFiles(ctx, "", 10); err != nil || len(outdated) != 1 || outdated[0].Private {
			t.Errorf("OutdatedFiles() after another date = %+v, %v; want the same file", outdated, err)
		}
		if err := db.MetaUpdated(ctx, &outdated[0]); err != nil {
			t.Fatal(err)
		}
		if outdated, err := db.OutdatedFiles(ctx, "", 10); err != nil || len(outdated) != 0 {
			t.Errorf("OutdatedFiles() after MetaUpdated() = %d, %v; want 0", len(outdated), err)
		}
		if err := db.MetaOutdated(ctx, "missing"); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("MetaOutdated() of a missing file error = %v; want ErrNotFound", err)
		}
		if err := db.MetaOutdated(ctx, "temporary"); err != nil {
			t.Fatal(err)
		}
		private, err := db.OutdatedFiles(ctx, "", 10)
		if err != nil || len(private) != 1 || private[0].ID != "temporary" {
			t.Fatalf("OutdatedFiles() after MetaOutdated() = %+v, %v; want the file", private, err)
		}
		private[0].Private = true
		if err := db.MetaUpdated(ctx, &private[0]); err != nil {
			t.Fatal(err)
		}
		if file, err := db.File(ctx, "temporary"); err != nil || !file.Private || file.MetaOutdated {
			t.Errorf("File() after MetaUpdated() = %+v, %v; want a private file", file, err)
		}
		if err := db.RenameFile(ctx, "permanent", "new"); err != nil {
			t.Fatal(err)
		}
		if err := db.MetaUpdated(ctx, &outdated[0]); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("MetaUpdated() error = %v with the old name; want ErrNotFound", err)
		}
		if outdated, err := db.OutdatedFiles(ctx, "", 10); err != nil || len(outdated) != 1 || outdated[0].Name != "new" {
			t.Errorf("OutdatedFiles() after RenameFile() = %+v, %v; want the renamed file", outdated, err)
		}
		boom := errors.New("boom")
		if _, err := db.UpdateSettings(ctx, now, func(s *database.Settings) error { s.RegistrationMode = "open"; return boom }); !errors.Is(err, boom) {
			t.Errorf("UpdateSettings() error = %v; want the error of the change", err)
		}
		if after, err := db.Settings(ctx); err != nil || after.RegistrationMode != database.RegistrationDisabled {
			t.Errorf("Settings() after a refused change = %+v, %v", after, err)
		}

		groups, err := db.FileGroups(ctx)
		if err != nil || len(groups) != 3 {
			t.Errorf("FileGroups() = %+v, %v; want temporary, private and permanent images", groups, err)
		}
		totals, err := db.AccountTotals(ctx, now)
		if err != nil || totals.Total != 2 || totals.Banned != 0 || len(totals.Top) != 2 || totals.Top[0].ID != user.ID || totals.Top[0].Username != "" || totals.Top[0].StorageUsed != 2 {
			t.Errorf("AccountTotals() = %+v, %v", totals, err)
		}
	})
}

func TestSite(t *testing.T) {
	t.Parallel()
	databasetest.Each(t, func(t *testing.T, db *database.DB) {
		ctx := t.Context()
		mustStorage(t, db, "main")
		if err := db.SyncStorages(ctx, []database.Storage{{Name: "main", URLPath: "/moved", Enabled: true}}); err != nil {
			t.Errorf("SyncStorages() of an empty storage error = %v; want nil", err)
		}
		if err := db.StartUpload(ctx, newUpload("a", nil, 1), 1, plenty("main")); err != nil {
			t.Fatal(err)
		}
		if err := db.SyncStorages(ctx, []database.Storage{{Name: "main", URLPath: "/again", Enabled: true}}); !errors.Is(err, database.ErrStorageMoved) {
			t.Errorf("SyncStorages() of a used storage error = %v; want ErrStorageMoved", err)
		}
		if err := db.SavePage(ctx, &database.TextPage{Name: "faq", Content: "It's 100% ? \\ \x27", Enabled: true, UpdatedAt: now}); err != nil {
			t.Fatal(err)
		}
		if pages, err := db.Pages(ctx); err != nil || len(pages) != 3 || pages[0].Content != "It's 100% ? \\ \x27" {
			t.Errorf("Pages() = %+v, %v", pages, err)
		}
		if err := db.SavePage(ctx, &database.TextPage{Name: "other"}); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("SavePage() of an unknown page error = %v; want ErrNotFound", err)
		}
		first, err := db.SaveIPBlock(ctx, &database.IPBlock{ID: "1", Range: "192.0.2.0/24", Until: now + 5, CreatedAt: now})
		if err != nil {
			t.Fatal(err)
		}
		if again, err := db.SaveIPBlock(ctx, &database.IPBlock{ID: "2", Range: "192.0.2.0/24", CreatedAt: now}); err != nil || again.ID != first.ID || again.Until != 0 {
			t.Errorf("SaveIPBlock() of the same range = %+v, %v; want the first one, permanent", again, err)
		}
		if _, err := db.SaveIPBlock(ctx, &database.IPBlock{ID: "3", Range: "::1/128", Until: now + 5, CreatedAt: now}); err != nil {
			t.Fatal(err)
		}
		if err := db.DeleteExpired(ctx, now+5); err != nil {
			t.Fatal(err)
		}
		if blocks, total, err := db.IPBlocks(ctx, database.Page{Number: 1, Size: 10}, now); err != nil || total != 1 || blocks[0].ID != "1" {
			t.Errorf("IPBlocks() = %+v, %d, %v; want the permanent block", blocks, total, err)
		}
		for id, block := range map[string]database.IPBlock{"4": {Range: "192.0.0.0/16", Until: now + 9}, "5": {Range: "192.0.2.1/32", Until: now + 6}} {
			block.ID, block.CreatedAt = id, now
			if _, err := db.SaveIPBlock(ctx, &block); err != nil {
				t.Fatal(err)
			}
		}
		for _, test := range []struct {
			ranges []string
			now    int64
			want   string
		}{
			{[]string{"192.0.2.0/24", "192.0.0.0/16", "192.0.2.1/32"}, now, "1"}, // permanent
			{[]string{"192.0.2.1/32", "192.0.0.0/16"}, now, "4"},
			{[]string{"192.0.2.1/32", "192.0.0.0/16"}, now + 9, ""},
			{[]string{"192.0.2.2/32"}, now, ""},
		} {
			block, err := db.ActiveIPBlock(ctx, test.ranges, test.now)
			if test.want == "" {
				if !errors.Is(err, database.ErrNotFound) {
					t.Errorf("ActiveIPBlock(%q) = %+v, %v; want ErrNotFound", test.ranges, block, err)
				}
			} else if err != nil || block.ID != test.want {
				t.Errorf("ActiveIPBlock(%q) = %+v, %v; want the block %s", test.ranges, block, err, test.want)
			}
		}
		if err := db.DeleteIPBlock(ctx, "1"); err != nil {
			t.Error(err)
		}

		if err := db.SetMasterKeyID(ctx, "key1"); err != nil {
			t.Fatal(err)
		}
		if err := db.SetMasterKeyID(ctx, "key2"); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("second SetMasterKeyID() error = %v; want ErrNotFound", err)
		}
		account := mustAccount(t, db, "alice", database.RoleUser)
		if err := errors.Join(db.SetPendingTOTP(ctx, account.ID, []byte("old"), now+5), db.StartKeyChange(ctx, "key2")); err != nil {
			t.Fatal(err)
		}
		if err := db.CreatePasskey(ctx, newPasskey("p", account.ID, 1), 1); err != nil {
			t.Fatal(err)
		}
		mustPending(t, db, "aaaaaaaaaa", now)
		err = db.FinishKeyChange(ctx, "key2", database.KeyChange{
			Account:   func(a *database.Account) error { a.TOTPPending = append(a.TOTPPending, '!'); return nil },
			Passkey:   func(p *database.Passkey) error { p.Credential, p.Name = []byte("new"), []byte("new name"); return nil },
			Thumbnail: func(p *database.PendingThumbnail) error { p.FileKey = append(p.FileKey, '!'); return nil },
		})
		if err != nil {
			t.Fatal(err)
		}
		if pending, err := db.TakeThumbnail(ctx, now, now); err != nil || string(pending.FileKey) != "key of aaaaaaaaaa!" {
			t.Errorf("TakeThumbnail() after a key change = %+v, %v; want the new key", pending, err)
		}
		if settings, err := db.Settings(ctx); err != nil || settings.MasterKeyID != "key2" || settings.NextMasterKeyID != "" {
			t.Errorf("Settings() after a key change = %+v, %v", settings, err)
		}
		if got, err := db.Account(ctx, account.ID); err != nil || string(got.TOTPPending) != "old!" || got.TOTPSecret != nil {
			t.Errorf("Account() after a key change = %+v, %v", got, err)
		}
		if list, err := db.Passkeys(ctx, account.ID); err != nil || len(list) != 1 || string(list[0].Credential) != "new" || string(list[0].Name) != "new name" {
			t.Errorf("Passkeys() after a key change = %+v, %v; want the new values", list, err)
		}
		for i, want := range []string{"old!", ""} {
			at := now + 4 + int64(i)
			if err := db.DeleteExpired(ctx, at); err != nil {
				t.Fatal(err)
			}
			if got, err := db.Account(ctx, account.ID); err != nil || string(got.TOTPPending) != want || (got.PendingUntil == nil) != (want == "") {
				t.Errorf("Account() after DeleteExpired(%d) = %+v, %v; want the pending secret %q", at, got, err, want)
			}
		}
	})
}

func TestServerLockAfterAFailure(t *testing.T) {
	t.Parallel()
	ctx, url := t.Context(), databasetest.Engines()[1].NewURL(t)
	proxy, through := databasetest.NewProxy(t, url)
	db, other := databasetest.Open(t, through), databasetest.Open(t, url)
	lock, err := db.LockServer(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()

	// Postgres still has the lost session, with its lock.
	proxy.Lose()
	waittest.Until(t, "the lock is taken again", func() bool {
		err := lock.Check(ctx)
		if errors.Is(err, database.ErrLocked) {
			t.Fatal("Check() error = ErrLocked; want the lost session not to count as another server")
		}
		return err == nil
	})
	if _, err := other.LockServer(ctx, "a"); !errors.Is(err, database.ErrLocked) {
		t.Errorf("LockServer() of another server error = %v; want ErrLocked", err)
	}

	proxy.Stop()
	if err := lock.Check(ctx); err == nil || errors.Is(err, database.ErrLocked) {
		t.Errorf("Check() without Postgres error = %v; want a connection error", err)
	}
	var second *database.ServerLock
	waittest.Until(t, "another server takes the lock", func() bool {
		second, err = other.LockServer(ctx, "")
		return err == nil
	})
	proxy.Start(t)
	if err := lock.Check(ctx); !errors.Is(err, database.ErrLocked) {
		t.Errorf("Check() while another server has the lock error = %v; want ErrLocked", err)
	}
	second.Release()
	waittest.Until(t, "the lock is taken again", func() bool { return lock.Check(ctx) == nil })
}

// TestServerLockGroups starts servers of two groups at the same time.
func TestServerLockGroups(t *testing.T) {
	t.Parallel()
	// The locks of another database do not count.
	alone, err := databasetest.Open(t, databasetest.Engines()[1].NewURL(t)).LockServer(t.Context(), "somewhere else")
	if err != nil {
		t.Fatal(err)
	}
	defer alone.Release()
	for range 5 {
		url := databasetest.Engines()[1].NewURL(t)
		groups := []string{"a", "b"}
		servers := []*database.DB{databasetest.Open(t, url), databasetest.Open(t, url)}
		var errs [8]error
		var running sync.WaitGroup
		for i := range errs {
			running.Go(func() {
				lock, err := servers[i%2].LockServer(t.Context(), groups[i%2])
				if err == nil {
					t.Cleanup(lock.Release)
				}
				errs[i] = err
			})
		}
		running.Wait()
		var held [2]int
		for i, err := range errs {
			if err == nil {
				held[i%2]++
			} else if !errors.Is(err, database.ErrLocked) {
				t.Fatalf("LockServer() error = %v; want ErrLocked", err)
			}
		}
		if held != [2]int{4, 0} && held != [2]int{0, 4} {
			t.Fatalf("servers of each group = %v; want the 4 of one group", held)
		}
	}
}

func TestServerLock(t *testing.T) {
	t.Parallel()
	databasetest.Each(t, func(t *testing.T, db *database.DB) {
		ctx := t.Context()
		lock, err := db.LockServer(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, group := range []string{"", "a"} {
			if _, err := db.LockServer(ctx, group); !errors.Is(err, database.ErrLocked) {
				t.Errorf("LockServer(%q) while locked error = %v; want ErrLocked", group, err)
			}
		}
		if err := lock.Check(ctx); err != nil {
			t.Errorf("Check() error = %v; want nil", err)
		}
		lock.Release()
		// Postgres frees a lock a moment after the end of its connection.
		take := func(group string) (free *database.ServerLock) {
			t.Helper()
			waittest.Until(t, "the released lock is free", func() bool {
				var err error
				if free, err = db.LockServer(ctx, group); err != nil && !errors.Is(err, database.ErrLocked) {
					t.Fatalf("LockServer(%q) after a release error = %v; want nil", group, err)
				}
				return err == nil
			})
			return free
		}
		take("").Release()
		if t.Name() == "TestServerLock/sqlite" {
			return
		}
		// Half of the groups have a number that Postgres stores as a negative one.
		for _, group := range []string{"a", "b", "c", "d", "e", "f"} {
			first := take(group)
			second, err := db.LockServer(ctx, group)
			if err != nil {
				t.Fatalf("second LockServer(%q) error = %v; want nil", group, err)
			}
			second.Release()
			for _, other := range []string{"", "other"} {
				if _, err := db.LockServer(ctx, other); !errors.Is(err, database.ErrLocked) {
					t.Errorf("LockServer(%q) next to %q error = %v; want ErrLocked", other, group, err)
				}
			}
			first.Release()
		}
		cleanup, err := db.LockCleanup(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer cleanup()
		if _, err := db.LockCleanup(ctx); !errors.Is(err, database.ErrLocked) {
			t.Errorf("second LockCleanup() error = %v; want ErrLocked", err)
		}
	})
}
