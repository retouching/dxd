//go:build e2e

// Package e2e tests the built program over HTTP. Each file holds the journeys of one subject.
package e2e

import (
	"context"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/retouching/dxd.moe/test/cachetest"
	"github.com/retouching/dxd.moe/test/databasetest"
)

// The databases of Redis used by the journeys. Two journeys never share one.
const (
	redisPrivatePage = 7 + iota
	redisRoot
	redisAccount
	redisUpload
	redisShareX
	redisPrivate
	redisPDF
	redisText
	redisStorages
	redisAlbum
	redisSite
	redisLogin
	redisRegister
	redisReset
	redisPanel
	redisSettings
	redisAdmin
)

var program string //nolint:gochecknoglobals // TestMain builds it once, before the tests

func TestMain(m *testing.M) {
	folder, err := os.MkdirTemp("", "dxd-e2e-")
	if err != nil {
		log.Fatal(err)
	}
	program = filepath.Join(folder, "dxd"+extension)
	command := exec.CommandContext(context.Background(), "go", "build", "-o", program, "../../cmd/dxd")
	command.Env = append(os.Environ(), "CGO_ENABLED=0")
	output, err := command.CombinedOutput()
	code := 1
	if err != nil {
		log.Printf("go build: %v\n%s", err, output)
	} else {
		code = m.Run()
	}
	_ = os.RemoveAll(folder)
	os.Exit(code)
}

// each runs a journey with SQLite, the memory cache and one domain, then with Postgres, Redis and several domains.
// Each run has its own server.
func each(t *testing.T, redis int, journey func(t *testing.T, a *app)) {
	t.Helper()
	t.Run("sqlite", func(t *testing.T) {
		t.Parallel()
		journey(t, newApp(t, setup{database: "sqlite://data/dxd.db", cache: "memory://"}))
	})
	t.Run("postgres", func(t *testing.T) {
		t.Parallel()
		journey(t, newApp(t, setup{database: databasetest.Engines()[1].NewURL(t), cache: cachetest.Empty(t, redis), domains: true}))
	})
}
