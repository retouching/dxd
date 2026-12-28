package httpapi

import (
	"compress/gzip"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/retouching/dxd/v2/internal/config"
)

const (
	indexHTML      = `<!doctype html><meta name="dxd-api" content="{{api}}"><meta name="dxd-path" content="{{path}}"><script src="./assets/index-1.js"></script>`
	privateHTML    = `<!doctype html><meta name="dxd-api" content="{{api}}"><meta name="dxd-site" content="{{site}}"><script src="./assets/private-6.js"></script>`
	script         = "console.log('kawaii', 'kawaii', 'kawaii', 'kawaii', 'kawaii', 'kawaii', 'kawaii', 'kawaii', 'kawaii', 'kawaii')"
	scriptInBrotli = "the script in Brotli" // dxd sends it without reading it
)

// builtSite is a small copy of what Vite builds.
func builtSite() fstest.MapFS {
	return fstest.MapFS{
		".gitkeep": {}, "index.html": {Data: []byte(indexHTML)}, "private.html": {Data: []byte(privateHTML)}, "favicon.svg": {Data: []byte("<svg/>")},
		"assets/index-1.js": {Data: []byte(script)}, "assets/index-1.js.br": {Data: []byte(scriptInBrotli)}, "assets/index-2.css": {Data: []byte("a{}")}, "assets/rias-3.webp": {Data: []byte("picture")},
		"assets/private-6.js": {Data: []byte("open()")}, "assets/title-4.woff2": {Data: []byte("font")}, "assets/model-5.bin": {Data: []byte("data")},
	}
}

func askWith(t *testing.T, h http.Handler, url, header, value string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, url, http.NoBody)
	request.Header.Set(header, value)
	answer := httptest.NewRecorder()
	h.ServeHTTP(answer, request)
	return answer
}

func TestSiteKnowsItsAddresses(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct{ site, api, open, want string }{
		"one domain": {
			"https://example.com", "https://example.com/api", "https://example.com",
			`<!doctype html><meta name="dxd-api" content="https://example.com/api"><meta name="dxd-path" content=""><script src="/assets/index-1.js"></script>`,
		},
		"a folder": {
			"https://example.com/host", "https://example.com/host/api", "https://example.com/host/",
			`<!doctype html><meta name="dxd-api" content="https://example.com/host/api"><meta name="dxd-path" content="/host"><script src="/host/assets/index-1.js"></script>`,
		},
		"its own domain": {
			"https://example.com", "https://api.example.com", "https://example.com/delete",
			`<!doctype html><meta name="dxd-api" content="https://api.example.com"><meta name="dxd-path" content=""><script src="/assets/index-1.js"></script>`,
		},
	} {
		h := newHandler(t, test.site, test.api, "https://files.example.com", "https://private.example.com", slog.DiscardHandler)
		if got := ask(t, h, http.MethodGet, test.open); got.Code != http.StatusOK || got.Body.String() != test.want {
			t.Errorf("site on %s = %d %s; want %s", name, got.Code, got.Body, test.want)
		}
		if got := ask(t, h, http.MethodGet, test.site+"/assets/index-1.js"); got.Code != http.StatusOK || got.Body.String() != script {
			t.Errorf("script on %s = %d %s; want it", name, got.Code, got.Body)
		}
	}
}

func TestSiteFiles(t *testing.T) {
	t.Parallel()
	h := newHandler(t, "https://example.com", "https://example.com/api", "https://example.com/f", "https://example.com/p", slog.DiscardHandler)
	const forever = "public, max-age=31536000, immutable"
	for path, test := range map[string]struct {
		status      int
		kind, cache string
	}{
		"/":                     {http.StatusOK, "text/html; charset=utf-8", "no-cache"},
		"/index.html":           {http.StatusOK, "text/html; charset=utf-8", "no-cache"},
		"/album/p7w3n8rt5c":     {http.StatusOK, "text/html; charset=utf-8", "no-cache"},
		"/delete":               {http.StatusOK, "text/html; charset=utf-8", "no-cache"},
		"/no/such/page":         {http.StatusOK, "text/html; charset=utf-8", "no-cache"},
		"/favicon.svg":          {http.StatusOK, "image/svg+xml", "no-cache"},
		"/assets/index-1.js":    {http.StatusOK, "text/javascript; charset=utf-8", forever},
		"/assets/index-2.css":   {http.StatusOK, "text/css; charset=utf-8", forever},
		"/assets/rias-3.webp":   {http.StatusOK, "image/webp", forever},
		"/assets/title-4.woff2": {http.StatusOK, "font/woff2", forever},
		"/assets/model-5.bin":   {http.StatusOK, "application/octet-stream", forever},
		"/assets/old-9.js":      {http.StatusNotFound, "application/json", "no-store"},
		"/assets/index-1.js.br": {http.StatusNotFound, "application/json", "no-store"},
		"/favicon.ico":          {http.StatusNotFound, "application/json", "no-store"},
		"/private.html":         {http.StatusNotFound, "application/json", "no-store"}, // the address of the private files serves it
		"/.gitkeep":             {http.StatusNotFound, "application/json", "no-store"},
	} {
		got := ask(t, h, http.MethodGet, "https://example.com"+path)
		header := got.Header()
		if got.Code != test.status || header.Get("Content-Type") != test.kind || header.Get("Cache-Control") != test.cache {
			t.Errorf("GET %s = %d %q %q; want %d %q %q", path, got.Code, header.Get("Content-Type"), header.Get("Cache-Control"), test.status, test.kind, test.cache)
		}
		if header.Get("X-Content-Type-Options") != "nosniff" || header.Get("Referrer-Policy") != "no-referrer" {
			t.Errorf("headers of %s = %v; want nosniff and no-referrer", path, header)
		}
	}
	if got := ask(t, h, http.MethodHead, "https://example.com/"); got.Code != http.StatusOK || got.Body.Len() != 0 {
		t.Errorf("HEAD of the site = %d %s; want no content", got.Code, got.Body)
	}
	if got := ask(t, h, http.MethodPost, "https://example.com/"); got.Code != http.StatusMethodNotAllowed || got.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("POST on the site = %d, Allow %q; want 405 with GET, HEAD", got.Code, got.Header().Get("Allow"))
	}
}

func TestSiteIsNotSentTwice(t *testing.T) {
	t.Parallel()
	h := newHandler(t, "https://example.com", "https://example.com/api", "https://example.com/f", "https://example.com/p", slog.DiscardHandler)
	const url = "https://example.com/"
	tag := ask(t, h, http.MethodGet, url).Header().Get("ETag")
	if got := askWith(t, h, url, "If-None-Match", tag); tag == "" || got.Code != http.StatusNotModified || got.Body.Len() != 0 {
		t.Errorf("second GET with the tag %s = %d %s; want 304", tag, got.Code, got.Body)
	}
	if got := askWith(t, h, url, "If-None-Match", `"old"`); got.Code != http.StatusOK {
		t.Errorf("GET with an old tag = %d; want 200", got.Code)
	}
}

func TestSiteIsCompressed(t *testing.T) {
	t.Parallel()
	h := newHandler(t, "https://example.com", "https://example.com/api", "https://example.com/f", "https://example.com/p", slog.DiscardHandler)
	const url = "https://example.com/assets/index-1.js"
	tags := map[string]string{}
	for encodings, want := range map[string]string{
		"": "", "deflate": "", "gzip": "gzip", "deflate, GZIP;q=0.5": "gzip", "gzip;q=0": "", "gzip;q=0.0": "", "gzip; Q=0.000": "", "gzip;q=0.001": "gzip",
		"br": "br", "gzip, deflate, br, zstd": "br", "BR;q=1, gzip;q=0.5": "br", "gzip, br;q=0": "gzip", "gzip; q=0, br": "br", "br;q=0, gzip;q=0": "",
	} {
		got := askWith(t, h, url, "Accept-Encoding", encodings)
		header := got.Header()
		if header.Get("Content-Encoding") != want || header.Get("Vary") != "Accept-Encoding" || header.Get("Content-Type") != "text/javascript; charset=utf-8" {
			t.Errorf("headers with %q = %v; want the encoding %q", encodings, header, want)
			continue
		}
		content := got.Body.String()
		if want == "gzip" {
			reader, err := gzip.NewReader(got.Body)
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(reader)
			if err != nil {
				t.Fatal(err)
			}
			content = string(data)
		}
		if expected := map[string]string{"": script, "gzip": script, "br": scriptInBrotli}[want]; content != expected {
			t.Errorf("content with %q = %s; want %s", encodings, content, expected)
		}
		tags[want] = header.Get("ETag")
	}
	if tags[""] == tags["gzip"] || tags[""] == tags["br"] || tags["gzip"] == tags["br"] {
		t.Errorf("tags = %v; want one for each content", tags)
	}
	for _, path := range []string{"rias-3.webp", "index-2.css"} { // a picture, and a text that gzip makes longer
		if got := askWith(t, h, "https://example.com/assets/"+path, "Accept-Encoding", "gzip, br"); got.Header().Get("Content-Encoding") != "" {
			t.Errorf("%s is compressed; want it as it is", path)
		}
	}
}

func TestSitePolicy(t *testing.T) {
	t.Parallel()
	const end = "; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
	const files = "img-src https://example.com/host/assets/ https://example.com/host/favicon.svg https://files.example.com/f/; font-src https://example.com/host/assets/; "
	const provider = " https://hcaptcha.com https://*.hcaptcha.com"
	for name, test := range map[string]struct {
		captcha *config.Captcha
		want    string
	}{
		"without a captcha": {nil, "default-src 'none'; script-src https://example.com/host/assets/; style-src https://example.com/host/assets/; " + files +
			"connect-src https://api.example.com; frame-src 'none'" + end},
		"with Turnstile": {
			&config.Captcha{Provider: config.Turnstile}, "default-src 'none'; script-src https://example.com/host/assets/ https://challenges.cloudflare.com; " +
				"style-src https://example.com/host/assets/; " + files + "connect-src https://api.example.com; frame-src https://challenges.cloudflare.com" + end,
		},
		"with hCaptcha": {
			&config.Captcha{Provider: config.HCaptcha}, "default-src 'none'; script-src https://example.com/host/assets/" + provider +
				"; style-src https://example.com/host/assets/" + provider + "; " + files + "connect-src https://api.example.com" + provider + "; frame-src" + provider + end,
		},
	} {
		site, private, err := newWebsites(builtSite(), &config.Config{
			Site: address(t, "https://example.com/host"), API: address(t, "https://api.example.com/v"), Files: address(t, "https://files.example.com/f"),
			Private: address(t, "https://private.example.com/p"), Captcha: test.captcha,
		})
		if err != nil {
			t.Fatal(err)
		}
		if site.policy != test.want {
			t.Errorf("policy %s = %s; want %s", name, site.policy, test.want)
		}
		const want = "default-src 'none'; script-src https://private.example.com/p/assets/; style-src https://private.example.com/p/assets/; " +
			"img-src https://private.example.com/p/assets/ https://private.example.com/p/favicon.svg; font-src https://private.example.com/p/assets/; " +
			"connect-src https://api.example.com" + end
		if private.policy != want {
			t.Errorf("policy of the private files %s = %s; want %s", name, private.policy, want)
		}
		for address, site := range map[string]*website{"/": site, "/k2m9x4qd7a": private} {
			answer := httptest.NewRecorder()
			err := site.serve(answer, httptest.NewRequestWithContext(t.Context(), http.MethodGet, address, http.NoBody), address)
			if got := answer.Header().Get("Content-Security-Policy"); err != nil || got != site.policy {
				t.Errorf("Content-Security-Policy of %s = %q, %v; want %q", address, got, err, site.policy)
			}
		}
	}
}

func TestPrivatePage(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct{ site, api, private, want string }{
		"one domain": {
			"https://example.com", "https://example.com/api", "https://example.com/p",
			`<!doctype html><meta name="dxd-api" content="https://example.com/api"><meta name="dxd-site" content="https://example.com"><script src="/p/assets/private-6.js"></script>`,
		},
		"its own domain": {
			"https://example.com/host", "https://api.example.com", "https://private.example.com",
			`<!doctype html><meta name="dxd-api" content="https://api.example.com"><meta name="dxd-site" content="https://example.com/host"><script src="/assets/private-6.js"></script>`,
		},
	} {
		h := newHandler(t, test.site, test.api, "https://files.example.com", test.private, slog.DiscardHandler)
		// The script of the page says that a file does not exist, or that the link has no ID.
		for _, path := range []string{"/k2m9x4qd7a", "/", "/short", "/k2m9x4qd7a/token"} {
			got := ask(t, h, http.MethodGet, test.private+path)
			if got.Code != http.StatusOK || got.Body.String() != test.want {
				t.Errorf("GET %s on %s = %d %s; want %s", path, name, got.Code, got.Body, test.want)
			}
			for header, want := range map[string]string{
				"Content-Type": "text/html; charset=utf-8", "X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer", "Cache-Control": "no-cache",
			} {
				if value := got.Header().Get(header); value != want {
					t.Errorf("%s of %s on %s = %q; want %q", header, path, name, value, want)
				}
			}
		}
		for path, want := range map[string]int{
			"/assets/private-6.js": http.StatusOK, "/favicon.svg": http.StatusOK, "/assets/old-9.js": http.StatusNotFound, "/k2m9x4qd7a.png": http.StatusNotFound,
			"/index.html": http.StatusNotFound, "/private.html": http.StatusNotFound,
		} {
			if got := ask(t, h, http.MethodGet, test.private+path); got.Code != want {
				t.Errorf("GET %s on %s = %d; want %d", path, name, got.Code, want)
			}
		}
		if got := ask(t, h, http.MethodPost, test.private+"/k2m9x4qd7a"); got.Code != http.StatusMethodNotAllowed || got.Header().Get("Allow") != "GET, HEAD" {
			t.Errorf("POST on %s = %d, Allow %q; want 405 with GET, HEAD", name, got.Code, got.Header().Get("Allow"))
		}
	}
}

// TestProgramWithoutSite covers a program built before the site: the rest still works.
func TestProgramWithoutSite(t *testing.T) {
	t.Parallel()
	var lines strings.Builder
	complete := newHandler(t, "https://example.com", "https://example.com/api", "https://example.com/f", "https://example.com/p", slog.DiscardHandler)
	options := complete.Options
	options.Website, options.Log = fstest.MapFS{".gitkeep": {}}, slog.New(slog.NewTextHandler(&lines, nil))
	h, err := New(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(lines.String(), "level=WARN") || !strings.Contains(lines.String(), "the site is not in this program") {
		t.Errorf("log = %s; want a warning", lines.String())
	}
	for _, path := range []string{"/", "/p/k2m9x4qd7a"} {
		if got := ask(t, h, http.MethodGet, "https://example.com"+path); got.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d; want 404", path, got.Code)
		}
	}
	if got := ask(t, h, http.MethodGet, "https://example.com/api/health"); got.Code != http.StatusOK {
		t.Errorf("GET /api/health = %d; want 200", got.Code)
	}
}

type brokenFiles struct{}

func (brokenFiles) Open(string) (fs.File, error) { return nil, fs.ErrPermission }

func TestSiteCannotBeRead(t *testing.T) {
	t.Parallel()
	if _, _, err := newWebsites(brokenFiles{}, &config.Config{}); err == nil {
		t.Error("newWebsites with files that cannot be read gives no error")
	}
}
