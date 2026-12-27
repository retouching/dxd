//go:build e2e

package e2e

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Exit codes of the commands that need a database or a server. cmd/dxd tests the others.
func TestExitCodes(t *testing.T) {
	t.Parallel()
	a := newApp(t, setup{database: "sqlite://data/dxd.db", cache: "memory://"})
	exit := func(want int, message string, arguments ...string) {
		t.Helper()
		command := a.command(t.Context(), arguments...)
		command.Stdin = strings.NewReader("a new password\n")
		output, err := command.Output()
		code := 0
		if failure, ok := errors.AsType[*exec.ExitError](err); ok {
			code = failure.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		if text := string(output) + a.log.String(); code != want || !strings.Contains(text, message) {
			t.Errorf("dxd %s = %d, %q; want %d and %q", strings.Join(arguments, " "), code, text, want, message)
		}
	}
	exit(1, "migrate up", "serve")
	exit(0, "pending 00001_initial.sql", "migrate", "status")
	exit(0, "applied 00001_initial.sql", "migrate", "up")
	exit(0, "nothing to apply", "migrate", "up")
	exit(1, "root account does not exist", "root", "password")
	exit(1, "refused", "healthcheck") // the words around it depend on the system
}

// A new file goes to the first enabled storage. Links of the others keep working.
func TestStorages(t *testing.T) {
	t.Parallel()
	each(t, redisStorages, func(t *testing.T, a *app) {
		root := a.open(t)
		user := a.member(t, "issei")
		first := user.upload(t, "a.txt", []byte("first"), nil)
		if !strings.HasPrefix(first.url, a.files[0]+first.id) {
			t.Errorf("url = %q; want it to start with %s", first.url, a.files[0])
		}
		user.wantFile(t, first.url, []byte("first"))
		if len(a.files) == 1 {
			return
		}
		root.call(t, "PATCH", "/admin/storages/main", object{"enabled": false})
		second := user.upload(t, "b.txt", []byte("second"), nil)
		if !strings.HasPrefix(second.url, a.files[1]+second.id) {
			t.Errorf("url = %q; want it to start with %s", second.url, a.files[1])
		}
		user.wantFile(t, second.url, []byte("second"))
		user.wantFile(t, first.url, []byte("first"))
		if entries, err := os.ReadDir(filepath.Join(a.folder, "data", "external")); err != nil || len(entries) == 0 {
			t.Errorf("folder of the second storage = %v, %v; want the file", entries, err)
		}
	})
}
