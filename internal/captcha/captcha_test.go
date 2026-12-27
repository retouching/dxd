package captcha_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/internal/captcha"
	"github.com/retouching/dxd.moe/internal/config"
	"github.com/retouching/dxd.moe/internal/token"
)

const secretKey = "the secret key"

func newChecker(t *testing.T, provider string, now func() time.Time, answer http.HandlerFunc) *captcha.Checker {
	t.Helper()
	server := httptest.NewServer(answer)
	t.Cleanup(server.Close)
	counters, err := cache.Open(t.Context(), "memory://", slog.New(slog.DiscardHandler), now)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := token.NewSigner(make([]byte, 32), "https://example.com/api", now)
	if err != nil {
		t.Fatal(err)
	}
	return captcha.New(captcha.Options{
		Settings: config.Captcha{Provider: provider, SiteKey: "the site key", SecretKey: secretKey, Uploads: 3}, Session: 5 * time.Minute,
		Address: server.URL + "/siteverify", Cache: counters, Signer: signer,
	})
}

func TestRequest(t *testing.T) {
	t.Parallel()
	for provider, want := range map[string]url.Values{
		config.Turnstile: {"secret": {secretKey}, "response": {"a+b &c"}},
		config.HCaptcha:  {"secret": {secretKey}, "response": {"a+b &c"}, "sitekey": {"the site key"}},
	} {
		t.Run(provider, func(t *testing.T) {
			t.Parallel()
			checker := newChecker(t, provider, time.Now, func(w http.ResponseWriter, r *http.Request) {
				err := r.ParseForm()
				if err != nil || r.Method != http.MethodPost || r.URL.RawQuery != "" || r.PostForm.Encode() != want.Encode() {
					t.Errorf("request = %s %s with %v, %v; want a POST with %v in its body", r.Method, r.URL, r.PostForm, err, want)
				}
				_, _ = w.Write([]byte(`{"success": true, "challenge_ts": "2026-01-01T00:00:00Z", "hostname": "example.com", "error-codes": []}`))
			})
			if err := checker.Check(t.Context(), "a+b &c"); err != nil {
				t.Errorf("Check() error = %v; want nil", err)
			}
		})
	}
}

func TestAnswers(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		status int
		body   string
		want   error
	}{
		"unknown token":     {200, `{"success": false, "error-codes": ["invalid-input-response"]}`, captcha.ErrRefused},
		"used token":        {200, `{"success": false, "error-codes": ["timeout-or-duplicate"]}`, captcha.ErrRefused},
		"expired token":     {200, `{"success": false, "error-codes": ["expired-input-response"]}`, captcha.ErrRefused},
		"seen token":        {200, `{"success": false, "error-codes": ["already-seen-response"]}`, captcha.ErrRefused},
		"no reason":         {200, `{"success": false}`, captcha.ErrRefused},
		"refused with 400":  {400, `{"success": false, "error-codes": ["invalid-input-response"]}`, captcha.ErrRefused},
		"wrong secret":      {200, `{"success": false, "error-codes": ["invalid-input-secret"]}`, captcha.ErrUnavailable},
		"other site key":    {200, `{"success": false, "error-codes": ["invalid-input-response", "sitekey-secret-mismatch"]}`, captcha.ErrUnavailable},
		"internal error":    {200, `{"success": false, "error-codes": ["internal-error"]}`, captcha.ErrUnavailable},
		"success with 500":  {500, `{"success": true}`, captcha.ErrUnavailable},
		"page of a proxy":   {502, `<html>Bad gateway</html>`, captcha.ErrUnavailable},
		"empty":             {200, ``, captcha.ErrUnavailable},
		"text for a truth":  {200, `{"success": "true"}`, captcha.ErrUnavailable},
		"too long to be it": {200, `{"padding": "` + strings.Repeat("a", 64<<10) + `", "success": true}`, captcha.ErrUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checker := newChecker(t, config.Turnstile, time.Now, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			})
			err := checker.Check(t.Context(), "the token")
			if !errors.Is(err, tt.want) {
				t.Fatalf("Check() error = %v; want %v", err, tt.want)
			}
			if strings.Contains(err.Error(), secretKey) || strings.Contains(err.Error(), "the token") {
				t.Errorf("Check() error = %v; want no secret", err)
			}
		})
	}
}

// TestTokenWorksOnce has a provider that accepts the same token several times, as Turnstile can during a few seconds.
func TestTokenWorksOnce(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_800_000_000, 0)
	checker := newChecker(t, config.Turnstile, func() time.Time { return now }, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"success": true}`))
	})
	check := func(text string, want error) {
		t.Helper()
		if err := checker.Check(t.Context(), text); !errors.Is(err, want) {
			t.Errorf("Check(%q) error = %v; want %v", text, err, want)
		}
	}
	check("first", nil)
	check("first", captcha.ErrRefused)
	check("second", nil)
	now = now.Add(5*time.Minute - time.Second) // the lifetime of a Turnstile token
	check("first", captcha.ErrRefused)
}

// TestSecretStaysWithTheProvider has a provider that redirects to another server.
func TestSecretStaysWithTheProvider(t *testing.T) {
	t.Parallel()
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("the other server got a request")
		_, _ = w.Write([]byte(`{"success": true}`))
	}))
	t.Cleanup(other.Close)
	checker := newChecker(t, config.HCaptcha, time.Now, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	})
	if err := checker.Check(t.Context(), "the token"); !errors.Is(err, captcha.ErrUnavailable) {
		t.Errorf("Check() error = %v; want %v", err, captcha.ErrUnavailable)
	}
}

func TestVisitorLeaves(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	checker := newChecker(t, config.Turnstile, time.Now, func(_ http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm() // the server only sees a closed connection once it has read the body
		cancel()
		<-r.Context().Done()
	})
	if err := checker.Check(ctx, "the token"); !errors.Is(err, context.Canceled) {
		t.Errorf("Check() error = %v; want %v", err, context.Canceled)
	}
}

// solving returns a checker whose provider accepts every token except "wrong", and the clock of its cache.
func solving(t *testing.T) (checker *captcha.Checker, now *time.Time) {
	t.Helper()
	clock := time.Unix(1_800_000_000, 0)
	return newChecker(t, config.Turnstile, func() time.Time { return clock }, func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		answer := `{"success": true}`
		if r.PostForm.Get("response") == "wrong" {
			answer = `{"success": false}`
		}
		_, _ = w.Write([]byte(answer))
	}), &clock
}

func TestUploads(t *testing.T) {
	t.Parallel()
	checker, now := solving(t)
	count := func(client string, want error) {
		t.Helper()
		if err := checker.CountUpload(t.Context(), client); !errors.Is(err, want) {
			t.Errorf("CountUpload(%q) error = %v; want %v", client, err, want)
		}
	}
	solve := func(text string, want error) {
		t.Helper()
		if err := checker.Solve(t.Context(), text, "session", "client"); !errors.Is(err, want) {
			t.Errorf("Solve(%q) error = %v; want %v", text, err, want)
		}
	}
	count("client", captcha.ErrRequired) // before the first upload
	solve("wrong", captcha.ErrRefused)
	count("client", captcha.ErrRequired)

	solve("first", nil)
	count("other", captcha.ErrRequired)
	for range 3 {
		count("client", nil)
	}
	count("client", captcha.ErrRequired)

	// A new captcha gives 3 uploads, never more, even when the previous one still allows some.
	solve("second", nil)
	count("client", nil)
	solve("third", nil)
	for range 3 {
		count("client", nil)
	}
	count("client", captcha.ErrRequired)

	solve("fourth", nil)
	*now = now.Add(24*time.Hour - time.Second)
	count("client", nil)
	*now = now.Add(time.Second)
	count("client", captcha.ErrRequired)
}

func TestUploadsAtTheSameTime(t *testing.T) {
	t.Parallel()
	checker, _ := solving(t)
	if err := checker.Solve(t.Context(), "the token", "session", "client"); err != nil {
		t.Fatalf("Solve() error = %v; want nil", err)
	}
	var group sync.WaitGroup
	var allowed atomic.Int64
	for range 20 {
		group.Go(func() {
			if checker.CountUpload(t.Context(), "client") == nil {
				allowed.Add(1)
			}
		})
	}
	group.Wait()
	if got := allowed.Load(); got != 3 {
		t.Errorf("%d uploads allowed; want 3", got)
	}
}

func TestSession(t *testing.T) {
	t.Parallel()
	checker, now := solving(t)
	check := func(session string, want error) {
		t.Helper()
		if err := checker.CheckSession(t.Context(), session); !errors.Is(err, want) {
			t.Errorf("CheckSession(%q) error = %v; want %v", session, err, want)
		}
	}
	check("session", captcha.ErrRequired)
	if err := checker.Solve(t.Context(), "wrong", "session", "client"); !errors.Is(err, captcha.ErrRefused) {
		t.Errorf("Solve() error = %v; want %v", err, captcha.ErrRefused)
	}
	check("session", captcha.ErrRequired)
	if err := checker.Solve(t.Context(), "the token", "session", "client"); err != nil {
		t.Errorf("Solve() error = %v; want nil", err)
	}
	check("session", nil)
	check("other", captcha.ErrRequired)
	*now = now.Add(5*time.Minute - time.Second)
	check("session", nil)
	*now = now.Add(time.Second)
	check("session", captcha.ErrRequired)
}

func TestSiteWithoutCaptcha(t *testing.T) {
	t.Parallel()
	var checker *captcha.Checker
	if err := errors.Join(checker.CheckSession(t.Context(), "session"), checker.CountUpload(t.Context(), "client")); err != nil {
		t.Errorf("error = %v; want nil without a captcha", err)
	}
}
