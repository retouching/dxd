package server

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/retouching/dxd.moe/internal/config"
	"github.com/retouching/dxd.moe/internal/database"
)

// pipes is a listener in memory.
type pipes struct {
	connections chan net.Conn
	closed      chan struct{}
}

func (p *pipes) Accept() (net.Conn, error) {
	select {
	case connection := <-p.connections:
		return connection, nil
	case <-p.closed:
		return nil, net.ErrClosed
	}
}

func (p *pipes) Close() error {
	close(p.closed)
	return nil
}

func (*pipes) Addr() net.Addr { return &net.TCPAddr{} }

func (p *pipes) dial() net.Conn {
	client, server := net.Pipe()
	p.connections <- server
	return client
}

// fakeLock answers with one error after the other, then with the last one.
type fakeLock struct {
	errors []error
	checks int
}

func (l *fakeLock) Check(context.Context) error {
	err := l.errors[min(l.checks, len(l.errors)-1)]
	l.checks++
	return err
}

type idle struct{}

func (idle) Run(ctx context.Context) { <-ctx.Done() }

// run starts a server in a synctest bubble. The channel gets the result of Run.
func run(ctx context.Context, lock *fakeLock, log io.Writer) (*pipes, <-chan error) {
	settings := &config.Config{
		Site: config.Address{Scheme: "https", Host: "example.com"}, API: config.Address{Scheme: "https", Host: "example.com", Path: "/api"},
		Files: config.Address{Scheme: "https", Host: "files.example.com"}, Private: config.Address{Scheme: "https", Host: "example.com", Path: "/p"},
	}
	site := &Server{
		accounts: &Accounts{config: settings, options: Options{Log: slog.New(slog.NewTextHandler(log, nil))}}, background: []worker{idle{}, idle{}}, lock: lock,
		handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "hello") }),
	}
	listener, done := &pipes{connections: make(chan net.Conn), closed: make(chan struct{})}, make(chan error, 1)
	go func() { done <- site.Run(ctx, listener) }()
	return listener, done
}

func TestStartLogsTheAddresses(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		var log strings.Builder
		_, done := run(ctx, &fakeLock{errors: []error{nil}}, &log)
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Run() error = %v; want nil", err)
		}
		if want := "site=https://example.com api=https://example.com/api files=https://files.example.com private=https://example.com/p listen="; !strings.Contains(log.String(), want) {
			t.Errorf("log = %s; want %s", log.String(), want)
		}
	})
}

func TestRunKeepsItsLock(t *testing.T) {
	t.Parallel()
	failure := errors.New("no connection")
	for name, test := range map[string]struct {
		checks []error
		after  time.Duration // when Run stops by itself, or 0
		logged []string
	}{
		"held":                    {checks: []error{nil}},
		"lost, then taken again":  {checks: []error{nil, failure, failure, nil}, logged: []string{"database lock lost", "database lock taken again"}},
		"taken by another server": {checks: []error{nil, failure, database.ErrLocked}, after: 3 * lockInterval, logged: []string{"database lock lost"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				var log strings.Builder
				start := time.Now()
				_, done := run(ctx, &fakeLock{errors: test.checks}, &log)
				if test.after == 0 {
					time.Sleep(10*lockInterval + time.Second)
					cancel()
					if err := <-done; err != nil {
						t.Errorf("Run() error = %v; want nil", err)
					}
				} else {
					stop := time.AfterFunc(2*test.after, cancel)
					defer stop.Stop()
					if err := <-done; !errors.Is(err, database.ErrLocked) || time.Since(start) != test.after {
						t.Errorf("Run() error = %v after %v; want ErrLocked after %v", err, time.Since(start), test.after)
					}
				}
				for _, message := range []string{"database lock lost", "database lock taken again"} {
					want := 0
					for _, logged := range test.logged {
						if logged == message {
							want = 1
						}
					}
					if got := strings.Count(log.String(), message); got != want {
						t.Errorf("%q was logged %d times; want %d", message, got, want)
					}
				}
			})
		})
	}
}

func TestIdleConnectionsAreClosed(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		send  string
		after time.Duration
	}{
		"nothing sent":           {"", headerTimeout},
		"headers without end":    {"GET / HTTP/1.1\r\nHost: example.com\r\n", headerTimeout},
		"one request, then idle": {"GET / HTTP/1.1\r\nHost: example.com\r\n\r\n", idleTimeout},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				listener, done := run(ctx, &fakeLock{errors: []error{nil}}, io.Discard)
				client, start := listener.dial(), time.Now()
				if _, err := io.WriteString(client, test.send); err != nil {
					t.Fatal(err)
				}
				reader := bufio.NewReader(client)
				if strings.HasSuffix(test.send, "\r\n\r\n") {
					answer, err := http.ReadResponse(reader, nil)
					if err != nil {
						t.Fatal(err)
					}
					if body, err := io.ReadAll(answer.Body); err != nil || string(body) != "hello" {
						t.Errorf("body = %q, %v; want hello", body, err)
					}
					_ = answer.Body.Close()
				}
				if _, err := io.Copy(io.Discard, reader); err != nil {
					t.Errorf("read error = %v; want the end of the connection", err)
				}
				if got := time.Since(start); got != test.after {
					t.Errorf("connection closed after %v; want %v", got, test.after)
				}
				cancel()
				if err := <-done; err != nil {
					t.Errorf("Run() error = %v; want nil", err)
				}
			})
		})
	}
}
