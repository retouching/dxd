//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/test/waittest"
)

const (
	rootPassword = "root password"
	userPassword = "user password"
	filePassword = "file password"
)

// app is the built program with its config and its data.
type app struct {
	program string
	folder  string
	site    string
	api     string
	files   []string // start of the file links of each storage
	private string   // start of the links of private files
	client  *http.Client
	log     lines
	process *exec.Cmd
	secrets []string // must never be in the log
	codes   []string // recovery codes of the root account, after open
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

// lastPort starts at a place that the clock gives, so that two runs of the tests at the same time seldom meet.
var lastPort atomic.Int64 //nolint:gochecknoglobals // two servers never get the same port

// freePort chooses a port below 32768. Systems give the ones above to outgoing connections, which could take the port before the server starts.
func freePort(t *testing.T) string {
	t.Helper()
	lastPort.CompareAndSwap(0, 10_000+time.Now().UnixMicro()%15_000)
	for range 100 {
		port := strconv.FormatInt(lastPort.Add(1), 10)
		listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:"+port)
		if err == nil {
			_ = listener.Close()
			return port
		}
	}
	t.Fatal("no free port")
	return ""
}

// setup is a kind of installation.
type setup struct {
	database, cache string
	domains         bool // the site, the API, the files and the private files have their own domain, and there are two storages
}

const secondStorage = `
[[storages]]
name = "external"
type = "local"
path = "data/external"
url_path = "/b"
`

// newApp writes the example config, with other addresses and new keys. At the end of the test, it stops the server and checks its log.
func newApp(t *testing.T, chosen setup) *app {
	t.Helper()
	port := freePort(t)
	site := "http://localhost:" + port
	a := &app{
		program: program, folder: t.TempDir(), site: site, api: site + "/api", files: []string{site + "/f/"}, private: site + "/p/",
		secrets: []string{rootPassword, userPassword, filePassword},
	}
	// No name server is asked for the domains of the test.
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", "127.0.0.1:"+port)
	}}
	a.client = &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	t.Cleanup(transport.CloseIdleConnections)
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
	text := string(example)
	if chosen.domains {
		a.api, a.files = "http://api.localhost:"+port, []string{"http://files.localhost:" + port + "/", "http://files.localhost:" + port + "/b/"}
		a.private = "http://private.localhost:" + port + "/"
		text = strings.NewReplacer(
			"localhost:8080/api", "api.localhost:8080", "localhost:8080/f", "files.localhost:8080", "localhost:8080/p", "private.localhost:8080",
		).Replace(text) + secondStorage
	}
	settings := strings.NewReplacer(
		"localhost:8080", "localhost:"+port, "127.0.0.1:8080", "127.0.0.1:"+port, "sqlite://data/dxd.db", chosen.database, "memory://", chosen.cache,
		"master_key = \"\"\ntoken_key = \"\"\n", keys, "part_size = 16", "part_size = 8",
	).Replace(text)
	if err := os.WriteFile(filepath.Join(a.folder, "dxd.toml"), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		a.stop(t)
		a.checkLog(t)
		if t.Failed() {
			t.Logf("log of dxd:\n%s", a.log.String())
		}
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
	command := exec.CommandContext(ctx, a.program, arguments...)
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
	separate(process)
	if err := process.Start(); err != nil {
		t.Fatal(err)
	}
	a.process = process
	waittest.Until(t, "the server answers", func() bool { return a.command(t.Context(), "healthcheck").Run() == nil })
}

// stop asks the server to end, and kills it when it does not.
func (a *app) stop(t *testing.T) {
	t.Helper()
	if a.process == nil {
		return
	}
	process := a.process
	a.process = nil
	if err := interrupt(process.Process); err != nil {
		t.Error(err)
	}
	timeout := time.AfterFunc(40*time.Second, func() { _ = process.Process.Kill() })
	defer timeout.Stop()
	if err := process.Wait(); err != nil {
		t.Errorf("dxd serve ended with %v\n%s", err, a.log.String())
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
