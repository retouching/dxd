//go:build integration

package server_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/retouching/dxd.moe/internal/config"
	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/password"
	"github.com/retouching/dxd.moe/internal/server"
	"github.com/retouching/dxd.moe/test/authtest"
	"github.com/retouching/dxd.moe/test/cachetest"
	"github.com/retouching/dxd.moe/test/databasetest"
)

const (
	siteURL    = "https://example.com"
	apiURL     = "https://api.example.com"
	filesURL   = "https://files.example.com"
	privateURL = "https://private.example.com"

	secret   = "correct horse"
	megabyte = 1 << 20
)

// fixture is a running dxd with its own database, folders and clock.
type fixture struct {
	*server.Server

	services *server.Services
	config   *config.Config
	client   *http.Client
	url      string // database
	cache    string
	folders  [2]string
	keys     [2]string // master key and token key
	seconds  atomic.Int64
	address  atomic.Int64
	listener net.Listener // of the test server, on a free port by default
	ffmpeg   string       // path of the program, empty for most tests
	captcha  string       // section of the config, empty for most tests
	provider string       // address of the captcha provider
	clamav   string       // section of the config, empty for most tests
	scanWait time.Duration
	http     *httptest.Server
}

func each(t *testing.T, test func(t *testing.T, f *fixture)) {
	t.Helper()
	for _, engine := range databasetest.Engines() {
		t.Run(engine.Name, func(t *testing.T) {
			t.Parallel()
			url := engine.NewURL(t)
			databasetest.Migrate(t, url)
			f := newFixture(t, url, "memory://")
			f.start(t)
			f.allowAnonymous(t)
			test(t, f)
		})
	}
}

// allowAnonymous turns on anonymous uploads, which are off on a new site.
func (f *fixture) allowAnonymous(t *testing.T) {
	t.Helper()
	_, err := f.services.Site.UpdateSettings(t.Context(), func(settings *database.Settings) error {
		settings.AnonymousUploads = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// twoServers starts two servers on the same Postgres, Redis and storages.
func twoServers(t *testing.T, redis int) (first, second *fixture) {
	t.Helper()
	url := databasetest.Engines()[1].NewURL(t)
	databasetest.Migrate(t, url)
	first = newFixture(t, url, cachetest.Empty(t, redis))
	second = newFixture(t, url, first.cache)
	second.folders, second.keys = first.folders, first.keys
	second.address.Store(10_000)
	first.start(t)
	second.start(t)
	first.allowAnonymous(t)
	return first, second
}

func randomKey() string {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return base64.StdEncoding.EncodeToString(key)
}

func newFixture(t *testing.T, url, cacheURL string) *fixture {
	t.Helper()
	f := &fixture{url: url, cache: cacheURL, folders: [2]string{t.TempDir(), t.TempDir()}, keys: [2]string{base64.StdEncoding.EncodeToString(databasetest.MasterKey()), randomKey()}}
	f.seconds.Store(time.Now().Unix())
	return f
}

func (f *fixture) load(t *testing.T) *config.Config {
	t.Helper()
	settings, err := config.Parse(fmt.Appendf(nil, `
[site]
url = %q
[api]
url = %q
[files]
url = %q
[private]
url = %q
[server]
listen = "127.0.0.1:8080"
trusted_proxies = ["127.0.0.1/32"]
log_level = "info"
[database]
url = %q
[cache]
url = %q
[security]
master_key = %q
token_key = %q
[upload]
part_size = 8
parallel_parts = 4
resume = "24h"
[thumbnails]
ffmpeg = %q
%s
[[storages]]
name = "main"
type = "local"
path = %q
url_path = "/"
[[storages]]
name = "external"
type = "local"
path = %q
url_path = "/b"
`, siteURL, apiURL, filesURL, privateURL, f.url, f.cache, f.keys[0], f.keys[1], f.ffmpeg, f.captcha+f.clamav, f.folders[0], f.folders[1]), nil)
	if err != nil {
		t.Fatal(err)
	}
	return settings
}

func (f *fixture) now() time.Time             { return time.Unix(f.seconds.Load(), 0) }
func (f *fixture) advance(step time.Duration) { f.seconds.Add(int64(step / time.Second)) }

func (f *fixture) options() server.Options {
	return server.Options{
		Version: "test", Log: slog.New(slog.DiscardHandler), Now: f.now, Hashing: password.Params{Passes: 1, Memory: 64, Threads: 1}, CaptchaAddress: f.provider,
		ScanWait: f.scanWait,
		Website:  fstest.MapFS{"index.html": {Data: []byte("the site")}, "private.html": {Data: []byte("the page of a private file")}},
	}
}

func (f *fixture) start(t *testing.T) {
	t.Helper()
	f.config = f.load(t)
	opened, err := server.Open(t.Context(), f.config, f.options())
	if err != nil {
		t.Fatalf("Open() error = %v; want nil", err)
	}
	f.Server, f.services = opened, opened.Services()
	f.http = httptest.NewUnstartedServer(nil)
	f.http.Config = f.services.HTTP // the handler, with the settings of Run
	if f.listener != nil {
		_ = f.http.Listener.Close()
		f.http.Listener = f.listener
	}
	f.http.Start()
	f.client = clientOf(f.http)
	t.Cleanup(func() { f.stop(t) })
}

// clientOf sends every address to the test server.
func clientOf(site *httptest.Server) *http.Client {
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", site.Listener.Addr().String())
	}}
	return &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (f *fixture) stop(t *testing.T) {
	t.Helper()
	if f.http == nil {
		return
	}
	f.client.CloseIdleConnections()
	f.http.Close()
	f.http = nil
	if err := f.Close(); err != nil {
		t.Errorf("Close() error = %v; want nil", err)
	}
}

func (f *fixture) db() *database.DB { return f.services.Database }

// person is someone who sends requests from their own IP address.
type person struct {
	*fixture

	proxy   *http.Client // nil to send requests straight to the test server
	name    string
	ip      string
	browser *authtest.Browser
	token   string
	refresh string
	totp    string // secret
	id      string
}

// visitor returns a person without a session, with a new IP address.
func (f *fixture) visitor(t *testing.T) *person {
	t.Helper()
	number := f.address.Add(1)
	return &person{fixture: f, ip: fmt.Sprintf("198.51.%d.%d", number/250, number%250+1), browser: authtest.NewBrowser(t)}
}

// reply is a received answer.
type reply struct {
	status int
	header http.Header
	body   []byte
}

// code returns the code of an error, or nothing.
func (r *reply) code(t testing.TB) string {
	t.Helper()
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if len(r.body) > 0 {
		if err := json.Unmarshal(r.body, &body); err != nil {
			t.Fatalf("answer %q is not JSON: %v", r.body, err)
		}
	}
	return body.Error.Code
}

// get returns a value of the answer, such as data.id.
func (r *reply) get(t testing.TB, path string) any {
	t.Helper()
	var value any
	if err := json.Unmarshal(r.body, &value); err != nil {
		t.Fatalf("answer %q is not JSON: %v", r.body, err)
	}
	for name := range strings.SplitSeq(path, ".") {
		object, ok := value.(map[string]any)
		if !ok {
			t.Fatalf("answer %s has no %s", r.body, path)
		}
		value = object[name]
	}
	return value
}

func (r *reply) text(t testing.TB, path string) string {
	t.Helper()
	text, ok := r.get(t, path).(string)
	if !ok {
		t.Fatalf("answer %s has no text %s", r.body, path)
	}
	return text
}

func (r *reply) number(t testing.TB, path string) int64 {
	t.Helper()
	number, ok := r.get(t, path).(float64)
	if !ok {
		t.Fatalf("answer %s has no number %s", r.body, path)
	}
	return int64(number)
}

// send sends a request. Every answer of the API must be JSON, except to a browser that asks what it can send.
func (p *person) send(t testing.TB, request *http.Request) *reply {
	t.Helper()
	fromAPI := strings.HasPrefix(request.URL.String(), apiURL+"/") && request.Method != http.MethodOptions
	request.Header.Set("X-Forwarded-For", p.ip)
	request.URL.Scheme = "http"
	client := p.client
	if p.proxy != nil {
		client = p.proxy
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", request.Method, request.URL, err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("%s %s: %v", request.Method, request.URL, err)
	}
	if fromAPI && (response.Header.Get("Content-Type") != "application/json" || !json.Valid(body)) {
		t.Errorf("%s %s = %d %q; want JSON", request.Method, request.URL, response.StatusCode, body)
	}
	return &reply{status: response.StatusCode, header: response.Header, body: body}
}

func newRequest(t testing.TB, method, url string, body io.Reader) *http.Request {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	return request
}

type object map[string]any

// call sends JSON to the API with the token of the person.
func (p *person) call(t testing.TB, method, path string, body any) *reply {
	t.Helper()
	return p.callWith(t, p.token, method, path, body)
}

// visit sends JSON to a route that needs an anonymous session, with a new one.
func (p *person) visit(t testing.TB, path string, body any) *reply {
	t.Helper()
	return p.callWith(t, p.openAnonymous(t), "POST", path, body)
}

func (p *person) openAnonymous(t testing.TB) string {
	t.Helper()
	return p.callWith(t, "", "POST", "/v1/auth/anonymous", nil).must(t, http.StatusCreated).text(t, "data.access_token")
}

func (p *person) callWith(t testing.TB, token, method, path string, body any) *reply {
	t.Helper()
	var reader io.Reader = http.NoBody
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	request := newRequest(t, method, apiURL+path, reader)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if strings.HasPrefix(path, "/v1/auth/") {
		request.Header.Set("DPoP", p.browser.Proof(t, apiURL+path, p.now()))
	}
	return p.send(t, request)
}

// must checks the status of an answer.
func (r *reply) must(t testing.TB, status int) *reply {
	t.Helper()
	if r.status != status {
		t.Fatalf("status = %d, body %s; want %d", r.status, r.body, status)
	}
	return r
}

// want checks the status and the code of an error.
func (r *reply) want(t testing.TB, status int, code string) *reply {
	t.Helper()
	if r.status != status || r.code(t) != code {
		t.Errorf("answer = %d %s; want %d %s", r.status, r.body, status, code)
	}
	return r
}

func (p *person) login(t testing.TB) *person {
	t.Helper()
	answer := p.visit(t, "/v1/auth/login", object{"username": p.name, "password": secret}).must(t, http.StatusOK)
	if p.totp != "" {
		p.advance(30 * time.Second) // a code works once
		answer = p.call(t, "POST", "/v1/auth/login/two-factor", object{
			"challenge_token": answer.text(t, "data.challenge_token"), "code": authtest.Code(t, p.totp, p.now()),
		}).must(t, http.StatusOK)
	}
	p.token, p.refresh = answer.text(t, "data.access_token"), answer.text(t, "data.refresh_token")
	return p
}

func (p *person) sudo(t testing.TB) *person {
	t.Helper()
	body := object{"password": secret}
	if p.totp != "" {
		p.advance(30 * time.Second)
		body = object{"code": authtest.Code(t, p.totp, p.now())}
	}
	p.call(t, "POST", "/v1/auth/sudo", body).must(t, http.StatusOK)
	return p
}

// anonymous returns a person with an anonymous session.
func (f *fixture) anonymous(t *testing.T) *person {
	t.Helper()
	p := f.visitor(t)
	p.token = p.openAnonymous(t)
	return p
}

// member returns a logged in account. Admins have TOTP.
func (f *fixture) member(t *testing.T, role string) *person {
	t.Helper()
	p := f.withoutTOTP(t, role)
	if role != database.RoleUser {
		p.setUpTOTP(t)
	}
	return p
}

func (f *fixture) withoutTOTP(t *testing.T, role string) *person {
	t.Helper()
	p := f.visitor(t)
	p.name = "u" + strings.ToLower(rand.Text()[:12])
	who, err := f.services.Accounts.Create(t.Context(), p.name, secret, role, nil)
	if err != nil {
		t.Fatal(err)
	}
	p.id = who.ID
	return p.login(t)
}

func (p *person) setUpTOTP(t testing.TB) []any {
	t.Helper()
	if p.role(t) == database.RoleRoot {
		setup, err := p.services.Auth.SetUpRootTwoFactor(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.services.Auth.ConfirmRootTwoFactor(t.Context(), authtest.Code(t, setup.Secret, p.now())); err != nil {
			t.Fatal(err)
		}
		p.totp = setup.Secret
		return nil
	}
	p.sudo(t)
	key := p.call(t, "POST", "/v1/me/two-factor/setup", nil).must(t, http.StatusOK).text(t, "data.secret")
	answer := p.call(t, "POST", "/v1/me/two-factor/confirm", object{"code": authtest.Code(t, key, p.now())}).must(t, http.StatusOK)
	p.totp = key
	codes, _ := answer.get(t, "data.recovery_codes").([]any)
	return codes
}

func (p *person) role(t testing.TB) string {
	t.Helper()
	return p.call(t, "GET", "/v1/me", nil).must(t, http.StatusOK).text(t, "data.role")
}
