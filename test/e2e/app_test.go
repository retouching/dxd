//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

const (
	rootPassword = "root password"
	userPassword = "user password"
	filePassword = "file password"
)

// app is the built program with its config and its data.
type app struct {
	folder  string
	site    string
	log     lines
	process *exec.Cmd
	secrets []string // must never be in the log
}

// lines keeps the output of the program.
type lines struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (l *lines) Write(data []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(data)
}

func (l *lines) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.String()
}

func freePort(t *testing.T) string {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return port
}

// newApp writes the example config, with other addresses and new keys. At the end of the test, it stops the server and checks its log.
func newApp(t *testing.T, database, cache string) *app {
	t.Helper()
	port := freePort(t)
	a := &app{folder: t.TempDir(), site: "http://localhost:" + port, secrets: []string{rootPassword, userPassword, filePassword}}
	example, err := os.ReadFile("../../dxd.example.toml")
	if err != nil {
		t.Fatal(err)
	}
	keys := a.run(t, "", "keys", "generate")
	for line := range strings.Lines(keys) {
		if _, value, found := strings.Cut(line, "_key = "); found {
			a.secret(t, strings.Trim(strings.TrimSpace(value), `"`))
		}
	}
	settings := strings.NewReplacer(
		"localhost:8080", "localhost:"+port, "127.0.0.1:8080", "127.0.0.1:"+port, "sqlite://data/dxd.db", database, "memory://", cache,
		"master_key = \"\"\ntoken_key = \"\"\n", keys, "part_size = 16", "part_size = 8",
	).Replace(string(example))
	if err := os.WriteFile(filepath.Join(a.folder, "dxd.toml"), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		a.stop(t)
		a.checkLog(t)
	})
	return a
}

// secret remembers a text that the log must never hold.
func (a *app) secret(t *testing.T, text string) string {
	t.Helper()
	if text == "" {
		t.Fatal("empty secret in the test")
	}
	a.secrets = append(a.secrets, text)
	return text
}

func (a *app) command(ctx context.Context, arguments ...string) *exec.Cmd {
	command := exec.CommandContext(ctx, program, arguments...)
	command.Dir = a.folder
	command.Stderr = &a.log
	return command
}

func (a *app) run(t *testing.T, input string, arguments ...string) string {
	t.Helper()
	command := a.command(t.Context(), arguments...)
	command.Stdin = strings.NewReader(input)
	output, err := command.Output()
	if err != nil {
		t.Fatalf("dxd %s: %v\n%s\n%s", strings.Join(arguments, " "), err, output, a.log.String())
	}
	return string(output)
}

func (a *app) start(t *testing.T) {
	t.Helper()
	process := a.command(context.WithoutCancel(t.Context()), "serve")
	if err := process.Start(); err != nil {
		t.Fatal(err)
	}
	a.process = process
	a.eventually(t, "the server answers", func() bool { return a.command(t.Context(), "healthcheck").Run() == nil })
}

// stop asks the server to end, and kills it when it does not.
func (a *app) stop(t *testing.T) {
	t.Helper()
	if a.process == nil {
		return
	}
	process := a.process
	a.process = nil
	if err := process.Process.Signal(syscall.SIGTERM); err != nil {
		t.Error(err)
	}
	timeout := time.AfterFunc(40*time.Second, func() { _ = process.Process.Kill() })
	defer timeout.Stop()
	if err := process.Wait(); err != nil {
		t.Errorf("dxd serve ended with %v\n%s", err, a.log.String())
	}
}

// eventually asks again until the answer is yes.
func (a *app) eventually(t *testing.T, what string, check func() bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for !check() {
		select {
		case <-ctx.Done():
			t.Fatalf("%s: still waiting after 30 seconds\n%s", what, a.log.String())
		case <-ticker.C:
		}
	}
}

// checkLog makes sure that no secret was written.
func (a *app) checkLog(t *testing.T) {
	t.Helper()
	log := a.log.String()
	for i, secret := range a.secrets {
		if strings.Contains(log, secret) {
			t.Errorf("the log holds the secret number %d", i)
		}
	}
	for _, part := range []string{"token=", "level=ERROR", "panic"} {
		if strings.Contains(log, part) {
			t.Errorf("the log holds %q:\n%s", part, log)
		}
	}
}
