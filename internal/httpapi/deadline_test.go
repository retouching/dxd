package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/retouching/dxd.moe/internal/fileformat"
	"github.com/retouching/dxd.moe/internal/storage"
	"github.com/retouching/dxd.moe/test/storagetest"
)

// slowWriter sends to a client that takes 20 seconds to read each block.
type slowWriter struct {
	http.ResponseWriter
}

func (w slowWriter) Write(data []byte) (int, error) {
	time.Sleep(20 * time.Second)
	return w.ResponseWriter.Write(data)
}

func (w slowWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// slowBody takes 20 seconds to give each byte.
type slowBody struct {
	io.Reader
}

func (b slowBody) Read(p []byte) (int, error) {
	time.Sleep(20 * time.Second)
	return b.Reader.Read(p[:1])
}

// TestLongRequestsKeepTheConnection sends a request that lasts longer than answerTimeout, then another one on the same connection.
func TestLongRequestsKeepTheConnection(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		method, url, body string
		status            int
	}{
		"download":               {http.MethodGet, "http://files.example.com/", "", http.StatusOK},
		"download with a body":   {http.MethodGet, "http://files.example.com/", "{}", http.StatusOK},
		"action":                 {http.MethodPost, "http://api.example.com/slow", "", http.StatusOK},
		"action with a body":     {http.MethodPost, "http://api.example.com/slow", "{}", http.StatusOK},
		"action, body unread":    {http.MethodDelete, "http://api.example.com/slow", "{}", http.StatusOK},
		"transfer of the client": {http.MethodPut, "http://api.example.com/slow", "12345", http.StatusOK},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				h, path := newFileHandler(t, storagetest.NewMemory(), make([]byte, 3*fileformat.ChunkSize), slog.DiscardHandler)
				h.mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
					h.serveRoute(w, r, &route{access: public, free: true, handle: func(ctx context.Context, r *request) (*answer, error) {
						var err error
						switch r.Method {
						case http.MethodPost:
							if r.ContentLength > 0 {
								err = r.decode(&struct{}{})
							}
						case http.MethodPut:
							_, err = io.Copy(io.Discard, &movingBody{Reader: r.Body, writer: r.writer})
						}
						time.Sleep(2 * answerTimeout)
						return empty(), errors.Join(err, ctx.Err())
					}})
				})
				server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if err := r.Context().Err(); err != nil {
						t.Errorf("a request starts with the context error %v; want nil", err)
					}
					h.ServeHTTP(slowWriter{w}, r)
				}))
				url := tt.url
				if strings.HasSuffix(url, "/") {
					url += path[1:]
				}
				for number := range 2 {
					var body io.Reader = strings.NewReader(tt.body)
					switch {
					case tt.body == "":
						body = http.NoBody
					case tt.method == http.MethodPut:
						body = slowBody{body}
					}
					var reused bool
					ctx := httptrace.WithClientTrace(t.Context(), &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) { reused = info.Reused }})
					request, err := http.NewRequestWithContext(ctx, tt.method, url, body)
					if err != nil {
						t.Fatal(err)
					}
					request.ContentLength = int64(len(tt.body))
					request.Header.Set("Content-Type", "application/json")
					start := time.Now()
					response, err := server.Client().Do(request)
					if err != nil {
						t.Fatalf("request %d error = %v; want nil", number+1, err)
					}
					_, err = io.Copy(io.Discard, response.Body)
					if err := errors.Join(err, response.Body.Close()); err != nil || response.StatusCode != tt.status {
						t.Errorf("request %d = %d, %v; want %d", number+1, response.StatusCode, err, tt.status)
					}
					if duration := time.Since(start); duration <= answerTimeout {
						t.Errorf("request %d took %v; want more than %v", number+1, duration, answerTimeout)
					}
					if reused != (number == 1) {
						t.Errorf("request %d uses an open connection: %v; want %v", number+1, reused, number == 1)
					}
				}
			})
		})
	}
}

// brokenStorage fails to read meta objects.
type brokenStorage struct {
	storage.Backend

	broken atomic.Bool
	err    error
}

func (b *brokenStorage) ReadMeta(ctx context.Context, id string) ([]byte, error) {
	if b.broken.Load() {
		return nil, b.err
	}
	return b.Backend.ReadMeta(ctx, id)
}

func TestFileFailure(t *testing.T) {
	t.Parallel()
	var lines strings.Builder
	place := &brokenStorage{Backend: storagetest.NewMemory(), err: errors.New("disk on fire")}
	h, path := newFileHandler(t, place, nil, slog.NewTextHandler(&lines, nil))
	place.broken.Store(true)
	got := ask(t, h, http.MethodGet, "http://files.example.com"+path)
	if got.Code != http.StatusInternalServerError || strings.TrimSpace(got.Body.String()) != `{"error":{"code":"internal_error","detail":"Internal error"}}` {
		t.Errorf("GET with a broken storage = %d %q; want 500 without details", got.Code, got.Body)
	}
	if !strings.Contains(lines.String(), "disk on fire") {
		t.Errorf("log = %s; want the cause", lines.String())
	}
}

// TestClientThatLeft makes sure that a request without an answer never becomes an empty 200.
func TestClientThatLeft(t *testing.T) {
	t.Parallel()
	var lines strings.Builder
	place := &brokenStorage{Backend: storagetest.NewMemory(), err: context.Canceled}
	h, path := newFileHandler(t, place, nil, slog.NewTextHandler(&lines, nil))
	place.broken.Store(true)
	h.mux.HandleFunc("GET /left", func(w http.ResponseWriter, r *http.Request) { h.fail(w, r, context.Canceled) })
	for _, url := range []string{"https://files.example.com" + path, "https://api.example.com/left"} {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		answer := httptest.NewRecorder()
		func() {
			defer func() {
				if failure := recover(); failure != http.ErrAbortHandler { //nolint:errorlint // a panic value is not a wrapped error
					t.Errorf("GET %s ends with %v; want http.ErrAbortHandler, which closes the connection", url, failure)
				}
			}()
			h.ServeHTTP(answer, httptest.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody))
		}()
		if answer.Body.Len() > 0 {
			t.Errorf("GET %s = %q; want no answer", url, answer.Body)
		}
	}
	if strings.Contains(lines.String(), "level=ERROR") {
		t.Errorf("log = %s; want no error for a client that left", lines.String())
	}
}
