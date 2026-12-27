//go:build integration || e2e

// Package databasetest gives an empty database of each engine to tests.
package databasetest

import (
	"context"
	"crypto/rand"
	"database/sql"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib" // Postgres driver

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/test/proxytest"
	"github.com/retouching/dxd.moe/test/servicetest"
)

const postgresAddress = "127.0.0.1:55432"

// PostgresURL is the address of the server of test/compose.yaml.
const PostgresURL = "postgres://postgres:test@" + postgresAddress + "/postgres?sslmode=disable"

// NewProxy starts a proxy to Postgres. It returns the URL of a database through this proxy.
func NewProxy(t testing.TB, url string) (proxy *proxytest.Proxy, through string) {
	t.Helper()
	proxy = proxytest.New(t, postgresAddress)
	return proxy, strings.Replace(url, postgresAddress, proxy.Address(), 1)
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

// Open connects to a database and migrates it.
func Open(t testing.TB, url string) *database.DB {
	t.Helper()
	db, err := database.Open(t.Context(), url, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("open the database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Migrate(t.Context()); err != nil {
		t.Fatalf("migrate the database: %v", err)
	}
	return db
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
