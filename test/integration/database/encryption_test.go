//go:build integration

package database_test

import (
	"bytes"
	"crypto/hkdf"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"modernc.org/sqlite/vfs/xts"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/test/databasetest"
)

const address = "192.0.2.77" // a text to find on the disk

func newKey() []byte { return bytes.Repeat([]byte{8}, 32) }

func openWith(t *testing.T, path string, masterKey []byte) (*database.DB, error) {
	t.Helper()
	return database.Open(t.Context(), "sqlite://"+path, masterKey, slog.New(slog.DiscardHandler))
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// wantUnreadable looks for texts in the files of a database, which are alone in their folder.
func wantUnreadable(t *testing.T, path string, texts ...string) (names []string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		data := read(t, filepath.Join(filepath.Dir(path), entry.Name()))
		for _, text := range append(texts, "SQLite format 3", "CREATE TABLE") {
			if bytes.Contains(data, []byte(text)) {
				t.Errorf("%s holds %q; want it encrypted", entry.Name(), text)
			}
		}
		names = append(names, entry.Name())
	}
	return names
}

// inPages counts the pages that hold a text, once decrypted.
func inPages(t *testing.T, raw *sql.DB, text string) (count int) {
	t.Helper()
	if err := raw.QueryRowContext(t.Context(), "SELECT count(*) FROM sqlite_dbpage WHERE instr(data, CAST(? AS BLOB)) > 0", text).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

// TestKeyOfTheFile opens the file as the docs describe it. A change of this key would make every database unreadable. It does not run next
// to other tests, because it registers the key itself.
func TestKeyOfTheFile(t *testing.T) { //nolint:paralleltest // see above
	path := filepath.ToSlash(filepath.Join(t.TempDir(), "dxd.db"))
	db := databasetest.Open(t, "sqlite://"+path)
	mustAccount(t, db, "alice", database.RoleUser)
	key, err := hkdf.Key(sha256.New, databasetest.MasterKey(), nil, "dxd/v1/sqlite", 32)
	if err != nil {
		t.Fatal(err)
	}
	vfs, registration, err := xts.Register("", key)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", "file:///"+strings.TrimPrefix(path, "/")+"?vfs="+vfs)
	if err != nil {
		t.Fatal(err)
	}
	var name string
	if err := raw.QueryRowContext(t.Context(), "SELECT username FROM accounts").Scan(&name); err != nil || name != "alice" {
		t.Errorf("username = %q, %v; want alice", name, err)
	}
	if err := errors.Join(raw.Close(), registration.Close()); err != nil {
		t.Error(err)
	}
}

func TestEncryptedFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "dxd.db")
	db := databasetest.Open(t, "sqlite://"+path)
	mustAccount(t, db, "alice", database.RoleUser)
	wantUnreadable(t, path, "alice")

	raw, _ := databasetest.Raw(t, "sqlite://"+path, databasetest.MasterKey())
	change, err := raw.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := change.ExecContext(t.Context(), "UPDATE accounts SET username = 'robert'"); err != nil {
		t.Fatal(err)
	}
	if names := wantUnreadable(t, path, "alice", "robert"); !strings.Contains(strings.Join(names, " "), "dxd.db-journal") {
		t.Errorf("files during a change = %q; want the journal too", names)
	}
	if err := errors.Join(change.Rollback(), raw.Close(), db.Close()); err != nil {
		t.Fatal(err)
	}

	before := read(t, path)
	if _, err := openWith(t, path, newKey()); !errors.Is(err, database.ErrKey) {
		t.Errorf("Open() with another key error = %v; want ErrKey", err)
	}
	if !bytes.Equal(read(t, path), before) {
		t.Error("Open() with another key changed the file")
	}
}

func TestDeletedRowsLeaveTheDatabase(t *testing.T) {
	t.Parallel()
	url := "sqlite://" + filepath.Join(t.TempDir(), "dxd.db")
	db := databasetest.Open(t, url)
	raw, _ := databasetest.Raw(t, url, databasetest.MasterKey())
	mustStorage(t, db, "main")
	ids := make([]string, 120) // enough for SQLite to move rows between pages
	for i := range ids {
		ids[i] = fmt.Sprintf("file%d", i)
		mustFile(t, db, ids[i], nil, func(file *database.File) {
			file.IP, file.Name = pointer(address), strings.Repeat("n", i%200)+".txt"
		})
	}
	if inPages(t, raw, address) == 0 {
		t.Fatal("no address in the database before the deletion; want some")
	}
	for _, id := range ids {
		if err := db.DeleteFile(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	if count := inPages(t, raw, address); count != 0 {
		t.Errorf("%d pages hold an address after the deletion; want 0", count)
	}
}

func TestEncrypt(t *testing.T) {
	t.Parallel()
	ctx, folder := t.Context(), t.TempDir()
	path := filepath.Join(folder, "dxd.db")
	url := "sqlite://" + path
	encrypt := func(keyID string) (bool, error) {
		return database.Encrypt(ctx, url, databasetest.MasterKey(), keyID)
	}
	if done, err := encrypt("key1"); done || err != nil {
		t.Errorf("Encrypt() without a file = %t, %v; want nothing to do", done, err)
	}
	// A server that holds the lock of the database, before the file of an older version takes the place of its file.
	first := databasetest.Open(t, url)
	lock, err := first.LockServer(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(first.Close(), os.Remove(path)); err != nil {
		t.Fatal(err)
	}

	raw := migrateTo(t, url, 3)
	for _, query := range []string{
		"UPDATE settings SET master_key_id = 'key1'",
		"INSERT INTO ip_blocks VALUES ('deleted', '" + address + "/32', 0, 0), ('kept', '198.51.100.0/24', 0, 0)",
		"DELETE FROM ip_blocks WHERE id = 'deleted'",
	} {
		if _, err := raw.ExecContext(ctx, query); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	if err := errors.Join(raw.Close(), os.Chmod(path, 0o600)); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	plain := read(t, path)
	if !bytes.Contains(plain, []byte(address)) {
		t.Fatal("no address on the disk before the encryption; want one")
	}
	for _, left := range []string{path + ".new", path + ".new-journal"} {
		if err := os.WriteFile(left, []byte("left by an interruption"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := openWith(t, path, databasetest.MasterKey()); !errors.Is(err, database.ErrNotEncrypted) {
		t.Errorf("Open() before the encryption error = %v; want ErrNotEncrypted", err)
	}
	if done, err := encrypt("key1"); done || !errors.Is(err, database.ErrLocked) {
		t.Errorf("Encrypt() next to a server = %t, %v; want ErrLocked", done, err)
	}
	lock.Release()
	if done, err := encrypt("key2"); done || !errors.Is(err, database.ErrKey) {
		t.Errorf("Encrypt() with another key = %t, %v; want ErrKey", done, err)
	}
	if !bytes.Equal(read(t, path), plain) {
		t.Fatal("a refused Encrypt() changed the file")
	}
	if done, err := encrypt("key1"); !done || err != nil {
		t.Fatalf("Encrypt() = %t, %v; want it done", done, err)
	}
	if done, err := encrypt("key1"); done || err != nil {
		t.Errorf("second Encrypt() = %t, %v; want nothing to do", done, err)
	}
	if names := strings.Join(wantUnreadable(t, path, address, "198.51.100.0"), " "); names != "dxd.db dxd.db.lock" {
		t.Errorf("files after the encryption = %s; want the database and its lock", names)
	}
	if got, err := os.Stat(path); err != nil || got.Mode() != info.Mode() {
		t.Errorf("mode after the encryption = %v, %v; want %v", got.Mode(), err, info.Mode())
	}

	db := databasetest.Open(t, url)
	if block, err := db.ActiveIPBlock(ctx, []string{"198.51.100.0/24"}, now); err != nil || block.ID != "kept" {
		t.Errorf("ActiveIPBlock() after the encryption = %+v, %v; want the block", block, err)
	}
	encrypted, _ := databasetest.Raw(t, url, databasetest.MasterKey())
	if count := inPages(t, encrypted, address); count != 0 {
		t.Errorf("%d pages hold a deleted address after the encryption; want 0", count)
	}
}

func TestEncryptBehindALink(t *testing.T) {
	t.Parallel()
	path, link := filepath.Join(t.TempDir(), "dxd.db"), filepath.Join(t.TempDir(), "link.db")
	if err := os.Symlink(path, link); err != nil {
		t.Skipf("this system refuses links: %v", err) // Windows asks for a permission
	}
	if err := migrateTo(t, "sqlite://"+path, 3).Close(); err != nil {
		t.Fatal(err)
	}
	databasetest.Open(t, "sqlite://"+link)
	wantUnreadable(t, path)
	if info, err := os.Lstat(link); err != nil || info.Mode()&fs.ModeSymlink == 0 {
		t.Errorf("link after the encryption = %v, %v; want it kept", info, err)
	}
}

func TestKeyChangeOfTheFile(t *testing.T) {
	t.Parallel()
	ctx, path := t.Context(), filepath.Join(t.TempDir(), "dxd.db")
	db := databasetest.Open(t, "sqlite://"+path)
	account := mustAccount(t, db, "alice", database.RoleUser)
	if err := errors.Join(db.SetPendingTOTP(ctx, account.ID, []byte("secret"), now), db.StartKeyChange(ctx, "key2")); err != nil {
		t.Fatal(err)
	}
	keep := func(*database.Account) error { return nil }
	change := func(db *database.DB, account func(*database.Account) error) error {
		return db.FinishKeyChange(ctx, newKey(), "key2", database.KeyChange{
			Account:   account,
			Passkey:   func(*database.Passkey) error { return nil },
			Thumbnail: func(*database.PendingThumbnail) error { return nil },
		})
	}
	failure := errors.New("failure")
	if err := change(db, func(*database.Account) error { return failure }); !errors.Is(err, failure) {
		t.Fatalf("FinishKeyChange() error = %v; want the failure", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if names := strings.Join(wantUnreadable(t, path), " "); names != "dxd.db" {
		t.Errorf("files after a failure = %s; want the database alone", names)
	}
	if _, err := openWith(t, path, newKey()); !errors.Is(err, database.ErrKey) {
		t.Errorf("Open() with the new key after a failure error = %v; want ErrKey", err)
	}

	db, err := openWith(t, path, databasetest.MasterKey())
	if err != nil {
		t.Fatalf("Open() with the current key after a failure error = %v; want nil", err)
	}
	if settings, err := db.Settings(ctx); err != nil || settings.NextMasterKeyID != "key2" {
		t.Errorf("Settings() after a failure = %+v, %v; want the change to be unfinished", settings, err)
	}
	if err := errors.Join(change(db, keep), db.Close()); err != nil {
		t.Fatalf("FinishKeyChange() again error = %v; want nil", err)
	}
	if _, err := openWith(t, path, databasetest.MasterKey()); !errors.Is(err, database.ErrKey) {
		t.Errorf("Open() with the old key error = %v; want ErrKey", err)
	}
	if db, err = openWith(t, path, newKey()); err != nil {
		t.Fatalf("Open() with the new key error = %v; want nil", err)
	}
	if got, err := db.Account(ctx, account.ID); err != nil || got.Username != "alice" {
		t.Errorf("Account() after the change = %+v, %v; want alice", got, err)
	}
	if err := db.Close(); err != nil {
		t.Error(err)
	}
}
