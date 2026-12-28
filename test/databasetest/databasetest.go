//go:build integration || e2e

// Package databasetest gives an empty database of each engine to tests.
package databasetest

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"log/slog"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib" // Postgres driver
	_ "modernc.org/sqlite"             // SQLite driver

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/test/proxytest"
	"github.com/retouching/dxd.moe/test/servicetest"
)

const postgresAddress = "127.0.0.1:55432"

// PostgresURL is the address of the server of test/compose.yaml.
const PostgresURL = "postgres://postgres:test@" + postgresAddress + "/postgres?sslmode=disable"

// MasterKey encrypts the SQLite databases of the tests.
func MasterKey() []byte { return bytes.Repeat([]byte{7}, 32) }

// NewProxy starts a proxy to Postgres. It returns the URL of a database through this proxy.
func NewProxy(t testing.TB, address string) (proxy *proxytest.Proxy, through string) {
	t.Helper()
	proxy = proxytest.New(t, postgresAddress)
	return proxy, strings.Replace(address, postgresAddress, proxy.Address(), 1)
}

// Engine is a database engine under test.
type Engine struct {
	Name string
	// NewURL returns the URL of a new empty database.
	NewURL func(t testing.TB) string
}

// Engines returns both engines.
func Engines() []Engine {
	return []Engine{{Name: "sqlite", NewURL: newSQLite}, {Name: "postgres", NewURL: newPostgres}}
}

// Each runs a test on a migrated database of each engine.
func Each(t *testing.T, test func(t *testing.T, db *database.DB)) {
	t.Helper()
	for _, engine := range Engines() {
		t.Run(engine.Name, func(t *testing.T) {
			t.Parallel()
			test(t, Open(t, engine.NewURL(t)))
		})
	}
}

// Open connects to a database and migrates it, as "dxd migrate up" does.
func Open(t testing.TB, address string) *database.DB {
	t.Helper()
	if _, err := database.Encrypt(t.Context(), address, MasterKey(), ""); err != nil {
		t.Fatalf("encrypt the database: %v", err)
	}
	db, err := database.Open(t.Context(), address, MasterKey(), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("open the database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Migrate(t.Context()); err != nil {
		t.Fatalf("migrate the database: %v", err)
	}
	return db
}

// Migrate migrates a database, then closes it. Windows does not replace the file of an open database, so a test that encrypts one or
// changes its key uses it in the place of Open.
func Migrate(t testing.TB, address string) {
	t.Helper()
	if err := Open(t, address).Close(); err != nil {
		t.Fatalf("close the database: %v", err)
	}
}

// Raw connects to a database without the queries of the package under test. The driver is "sqlite" or "pgx".
func Raw(t testing.TB, address string, masterKey []byte) (raw *sql.DB, driver string) {
	t.Helper()
	path, ok := strings.CutPrefix(address, "sqlite://")
	if !ok {
		return connect(t, "pgx", address), "pgx"
	}
	vfs, forget, err := database.RegisterKey(masterKey)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { // after the end of the connection
		if err := forget(); err != nil {
			t.Error(err)
		}
	})
	return connect(t, "sqlite", fileURL(path, url.Values{"vfs": {vfs}, "_pragma": {"busy_timeout(5000)"}})), "sqlite"
}

// RawPlain connects to a database that dxd did not encrypt, as it was before.
func RawPlain(t testing.TB, address string) (raw *sql.DB, driver string) {
	t.Helper()
	if path, ok := strings.CutPrefix(address, "sqlite://"); ok {
		return connect(t, "sqlite", fileURL(path, url.Values{"_pragma": {"journal_mode(WAL)"}})), "sqlite"
	}
	return connect(t, "pgx", address), "pgx"
}

// fileURL returns the address of an SQLite file. A Windows path needs a slash before its drive.
func fileURL(path string, settings url.Values) string {
	return "file:///" + strings.TrimPrefix(filepath.ToSlash(path), "/") + "?" + settings.Encode()
}

func connect(t testing.TB, driver, source string) *sql.DB {
	t.Helper()
	raw, err := sql.Open(driver, source)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	return raw
}

func newSQLite(t testing.TB) string {
	t.Helper()
	return "sqlite://" + filepath.Join(t.TempDir(), "dxd.db")
}

func newPostgres(t testing.TB) string {
	t.Helper()
	servicetest.Need(t)
	admin, err := sql.Open("pgx", PostgresURL)
	if err != nil {
		t.Fatal(err)
	}
	name := "test_" + strings.ToLower(rand.Text())
	if _, err := admin.ExecContext(t.Context(), "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create a Postgres database, is test/compose.yaml running? %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.ExecContext(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
		_ = admin.Close()
	})
	return strings.Replace(PostgresURL, "/postgres?", "/"+name+"?", 1)
}
