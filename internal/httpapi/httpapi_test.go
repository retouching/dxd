package httpapi

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/internal/apierror"
	"github.com/retouching/dxd.moe/internal/auth"
	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/internal/config"
	"github.com/retouching/dxd.moe/internal/token"
	"github.com/retouching/dxd.moe/internal/upload"
)

func TestClientAddress(t *testing.T) {
	t.Parallel()
	proxies := []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32"), netip.MustParsePrefix("10.0.0.0/8")}
	tests := map[string]struct {
		remote    string
		forwarded []string
		want      string
	}{
		"direct":                      {"192.0.2.1:1000", nil, "192.0.2.1"},
		"header without a proxy":      {"192.0.2.1:1000", []string{"198.51.100.7"}, "192.0.2.1"},
		"one proxy":                   {"127.0.0.1:1000", []string{"198.51.100.7"}, "198.51.100.7"},
		"two proxies":                 {"127.0.0.1:1000", []string{"198.51.100.7, 10.1.2.3"}, "198.51.100.7"},
		"two headers":                 {"127.0.0.1:1000", []string{"198.51.100.7", "10.1.2.3"}, "198.51.100.7"},
		"address added by the person": {"127.0.0.1:1000", []string{"203.0.113.9, 198.51.100.7"}, "198.51.100.7"},
		"proxy without a header":      {"127.0.0.1:1000", nil, "127.0.0.1"},
		"invalid header":              {"127.0.0.1:1000", []string{"unknown"}, "127.0.0.1"},
		"only proxies":                {"127.0.0.1:1000", []string{"10.1.2.3"}, "10.1.2.3"},
		"IPv6":                        {"127.0.0.1:1000", []string{"2001:db8::1"}, "2001:db8::1"},
		"IPv4 inside IPv6":            {"[::ffff:127.0.0.1]:1000", []string{"::ffff:198.51.100.7"}, "198.51.100.7"},
		"zone":                        {"[fe80::1%eth0]:1000", nil, "fe80::1"},
	}
	for name, tt := range tests {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
		r.RemoteAddr = tt.remote
		for _, value := range tt.forwarded {
			r.Header.Add("X-Forwarded-For", value)
		}
		if got := clientAddress(r, proxies); got.String() != tt.want {
			t.Errorf("%s: clientAddress() = %v; want %s", name, got, tt.want)
		}
	}
}

func TestBearer(t *testing.T) {
	t.Parallel()
	for header, want := range map[string]string{
		"Bearer abc": "abc", "bearer  abc ": "abc", "Basic abc": "", "abc": "", "": "", "Bearer": "",
	} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
		r.Header.Set("Authorization", header)
		if got := bearer(r); got != want {
			t.Errorf("bearer(%q) = %q; want %q", header, got, want)
		}
	}
}

func TestErrorsHideTheirCause(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		err  error
		want apierror.Code
	}{
		"known":          {fmt.Errorf("context: %w", auth.ErrInvalidCredentials), apierror.CodeInvalidCredentials},
		"limit":          {&cache.LimitError{Limit: "login"}, apierror.CodeRateLimited},
		"size":           {&upload.SizeError{Limit: 5}, apierror.CodeFileTooLarge},
		"body":           {&http.MaxBytesError{Limit: 5}, apierror.CodeFileTooLarge},
		"ready to send":  {apierror.NotFound("Page"), apierror.CodeNotFound},
		"unexpected":     {errors.New("password of issei"), apierror.CodeInternalError},
		"several causes": {errors.Join(upload.ErrTypeBlocked, errors.New("disk")), apierror.CodeFileTypeBlocked},
	} {
		got := toAPIError(tt.err)
		if got.Code != tt.want || strings.Contains(got.Detail, "issei") {
			t.Errorf("%s: toAPIError() = %s %q; want %s without its cause", name, got.Code, got.Detail, tt.want)
		}
	}
	seen := map[error]bool{}
	for _, item := range known() {
		if seen[item.err] {
			t.Errorf("%v has two answers", item.err)
		}
		seen[item.err] = true
	}
}

func address(t testing.TB, text string) config.Address {
	t.Helper()
	scheme, rest, _ := strings.Cut(text, "://")
	host, path, found := strings.Cut(rest, "/")
	if found {
		path = "/" + path
	}
	return config.Address{Scheme: scheme, Host: host, Path: path}
}

// newHandler returns a handler that only needs memory: enough for unknown routes and errors.
func newHandler(t testing.TB, site, api, files, private string, log slog.Handler) *Handler {
	t.Helper()
	signer, err := token.NewSigner(make([]byte, 32), api, nil)
	if err != nil {
		t.Fatal(err)
	}
	memory, err := cache.Open(t.Context(), "memory://", slog.New(slog.DiscardHandler), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	h, err := New(t.Context(), Options{
		Config:  &config.Config{Site: address(t, site), API: address(t, api), Files: address(t, files), Private: address(t, private)},
		Website: builtSite(), Signer: signer, Cache: memory, Log: slog.New(log),
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func ask(t *testing.T, h http.Handler, method, url string) *httptest.ResponseRecorder {
	t.Helper()
	answer := httptest.NewRecorder()
	h.ServeHTTP(answer, httptest.NewRequestWithContext(t.Context(), method, url, http.NoBody))
	return answer
}

func TestOneDomain(t *testing.T) {
	t.Parallel()
	h := newHandler(t, "https://example.com", "https://example.com/api", "https://example.com/f", "https://example.com/p", slog.DiscardHandler)
	if got, want := ask(t, h, http.MethodGet, "https://example.com/api/health"), `{"data":{"status":"ok"}}`; got.Code != http.StatusOK || strings.TrimSpace(got.Body.String()) != want {
		t.Errorf("GET /api/health = %d %q; want %q", got.Code, got.Body, want)
	}
	for _, url := range []string{"https://example.com", "https://example.com/", "https://example.com/apis", "https://example.com/health"} {
		if got := ask(t, h, http.MethodGet, url); got.Code != http.StatusOK || !strings.HasPrefix(got.Body.String(), "<!doctype html>") {
			t.Errorf("GET %s = %d %s; want the site", url, got.Code, got.Body)
		}
	}
	for _, url := range []string{"https://other.example.com/", "https://other.example.com/api/health", "https://example.com:8443/api/health"} {
		if got := ask(t, h, http.MethodGet, url); got.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d; want 404", url, got.Code)
		}
	}
	if got := ask(t, h, http.MethodGet, "https://example.com/api"); got.Code != http.StatusNotFound || !strings.Contains(got.Body.String(), "not_found") {
		t.Errorf("GET /api = %d %s; want the 404 of the API", got.Code, got.Body)
	}
	if got := ask(t, h, http.MethodPost, "https://example.com/f/aaaaaaaaaa"); got.Code != http.StatusMethodNotAllowed || got.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("POST on a file = %d; want the 405 of the files", got.Code)
	}
}

func TestEveryAnswerIsJSON(t *testing.T) {
	t.Parallel()
	h := newHandler(t, "https://example.com", "https://example.com/api", "https://example.com/f", "https://example.com/p", slog.DiscardHandler)
	for name, test := range map[string]struct {
		data   any
		status int
		want   string
	}{
		"without data":      {nil, http.StatusOK, `{"data":null}`},
		"that has no JSON":  {func() {}, http.StatusInternalServerError, `{"error":{"code":"internal_error","detail":"Internal error"}}`},
		"with an empty map": {map[string]any{}, http.StatusOK, `{"data":{}}`},
	} {
		got := httptest.NewRecorder()
		h.write(got, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.com/api", http.NoBody), ok(test.data))
		if text := strings.TrimSpace(got.Body.String()); got.Code != test.status || text != test.want || got.Header().Get("Content-Type") != "application/json" {
			t.Errorf("answer %s = %d %s; want %d %s", name, got.Code, text, test.status, test.want)
		}
	}
}

func TestPrivatePage(t *testing.T) {
	t.Parallel()
	h := newHandler(t, "https://example.com", "https://api.example.com/api", "https://example.com/f", "https://example.com/p", slog.DiscardHandler)
	got := ask(t, h, http.MethodGet, "https://example.com/p/k2m9x4qd7a")
	content := got.Body.String()
	if got.Code != http.StatusOK || !strings.Contains(content, `<main data-api="https://api.example.com/api">`) || strings.Contains(content, "{{") {
		t.Errorf("GET of the page = %d %s; want the page with the address of the API", got.Code, content)
	}
	hash := func(element string) string {
		sum := sha256.Sum256([]byte(regexp.MustCompile(`(?s)<` + element + `>(.+)</` + element + `>`).FindStringSubmatch(content)[1]))
		return element + "-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	}
	for name, want := range map[string]string{
		"Content-Type": "text/html; charset=utf-8", "X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer", "Cache-Control": "no-cache",
		"Content-Security-Policy": "default-src 'none'; " + hash("script") + "; " + hash("style") +
			"; connect-src https://api.example.com; base-uri 'none'; form-action 'none'; frame-ancestors 'none'",
	} {
		if value := got.Header().Get(name); value != want {
			t.Errorf("%s = %q; want %q", name, value, want)
		}
	}
	for _, path := range []string{"", "/", "/short", "/K2M9X4QD7A", "/k2m9x4qd7a.png", "/k2m9x4qd7a/", "/k2m9x4qd7a/token"} {
		if got := ask(t, h, http.MethodGet, "https://example.com/p"+path); got.Code != http.StatusNotFound {
			t.Errorf("GET /p%s = %d; want 404", path, got.Code)
		}
	}
	if got := ask(t, h, http.MethodPost, "https://example.com/p/k2m9x4qd7a"); got.Code != http.StatusMethodNotAllowed || got.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("POST on the page = %d, Allow %q; want 405 with GET, HEAD", got.Code, got.Header().Get("Allow"))
	}
}

func TestLogNamesUnknownHosts(t *testing.T) {
	t.Parallel()
	for url, want := range map[string]string{
		"http://127.0.0.1:8080/api/health":       "unknown_host=127.0.0.1:8080",
		"http://localhost/api/health":            "unknown_host=localhost",
		"http://localhost:8080/api/health":       "",
		"http://LOCALHOST:8080/favicon.ico":      "",
		"http://files.localhost:8080/aaaaaaaaaa": "",
		"http://private.localhost:8080/aaaaaaaa": "",
		"http://api.localhost:8080/api/health":   "unknown_host=api.localhost:8080",
	} {
		var lines strings.Builder
		h := newHandler(t, "http://localhost:8080", "http://localhost:8080/api", "http://files.localhost:8080", "http://private.localhost:8080", slog.NewTextHandler(&lines, nil))
		ask(t, h, http.MethodPost, url)
		if log := lines.String(); !strings.Contains(log, "msg=request") || !strings.Contains(log, want) || (want == "") == strings.Contains(log, "unknown_host") {
			t.Errorf("log of %s = %s; want %q", url, log, want)
		}
	}
}

func TestPanicGivesAnAnswer(t *testing.T) {
	t.Parallel()
	var lines strings.Builder
	h := newHandler(t, "https://example.com", "https://example.com/api", "https://example.com/f", "https://example.com/p", LogHandler(slog.NewTextHandler(&lines, nil)))
	h.Uploads = nil // this route now panics
	got := ask(t, h, http.MethodGet, "https://example.com/api/v1/uploads/id?token=secret-token")
	if got.Code != http.StatusInternalServerError || !strings.Contains(got.Body.String(), `"internal_error"`) || strings.Contains(got.Body.String(), "nil pointer") {
		t.Errorf("answer = %d %s; want an error without details", got.Code, got.Body)
	}
	id := got.Header().Get("X-Request-ID")
	if count := strings.Count(lines.String(), "request_id="+id); id == "" || count != 2 {
		t.Errorf("log = %s; want the panic and the request, with the ID %s", lines.String(), id)
	}
	if strings.Contains(lines.String(), "secret-token") {
		t.Errorf("log = %s; want no query", lines.String())
	}
}
