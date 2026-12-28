//go:build integration

package server_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/test/databasetest"
)

// withCaptcha starts a server with a captcha. The provider accepts the tokens that start with "good", and is broken for "down".
func withCaptcha(t *testing.T, provider string) *fixture {
	t.Helper()
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		answer := `{"success": false, "error-codes": ["invalid-input-response"]}`
		switch text := r.PostForm.Get("response"); {
		case r.PostForm.Get("secret") != "the secret key":
			answer = `{"success": false, "error-codes": ["invalid-input-secret"]}`
		case strings.HasPrefix(text, "good"):
			answer = `{"success": true}`
		case text == "down":
			w.WriteHeader(http.StatusBadGateway)
			answer = "Bad gateway"
		}
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(service.Close)
	url := databasetest.Engines()[0].NewURL(t)
	databasetest.Migrate(t, url)
	f := newFixture(t, url, "memory://")
	f.captcha = "[captcha]\nprovider = \"" + provider + "\"\nsite_key = \"the site key\"\nsecret_key = \"the secret key\"\nuploads = 3\n"
	f.provider = service.URL
	f.start(t)
	f.allowAnonymous(t)
	return f
}

// solve sends a captcha to the anonymous session of a person.
func (p *person) solve(t testing.TB, text string) *reply {
	t.Helper()
	return p.call(t, "POST", "/v1/auth/captcha", object{"captcha": text})
}

func TestCaptcha(t *testing.T) {
	t.Parallel()
	for _, provider := range []string{"turnstile", "hcaptcha"} {
		t.Run(provider, func(t *testing.T) {
			t.Parallel()
			f := withCaptcha(t, provider)
			site := f.visitor(t).call(t, "GET", "/v1/config", nil).must(t, http.StatusOK)
			if site.text(t, "data.captcha.provider") != provider || site.text(t, "data.captcha.site_key") != "the site key" || site.number(t, "data.captcha.uploads") != 3 ||
				strings.Contains(string(site.body), "the secret key") {
				t.Errorf("config = %s; want %s with its site key and 3 uploads only", site.body, provider)
			}

			f.visitor(t).solve(t, "good").want(t, http.StatusUnauthorized, "unauthenticated")
			visitor := f.anonymous(t) // the session needs no captcha
			visitor.call(t, "POST", "/v1/auth/captcha", nil).want(t, 422, "validation_failed")
			visitor.call(t, "POST", "/v1/auth/captcha", object{}).want(t, 422, "validation_failed")
			visitor.solve(t, "wrong").want(t, http.StatusForbidden, "captcha_refused")
			visitor.solve(t, "down").want(t, http.StatusServiceUnavailable, "service_unavailable")
			visitor.begin(t, "a.txt", nil, nil).want(t, http.StatusForbidden, "captcha_required")
			visitor.solve(t, "good").must(t, http.StatusOK)
			visitor.begin(t, "a.txt", nil, nil).must(t, http.StatusCreated)
			visitor.solve(t, "good").want(t, http.StatusForbidden, "captcha_refused") // it works once
		})
	}
}

func TestCaptchaBeforeLogin(t *testing.T) {
	t.Parallel()
	f := withCaptcha(t, "turnstile")
	names := map[string]string{database.RoleUser: "someone", database.RoleAdmin: "an_admin"}
	for role, name := range names {
		if _, err := f.services.Accounts.Create(t.Context(), name, secret, role, nil); err != nil {
			t.Fatal(err)
		}
	}
	for role, name := range names {
		visitor := f.anonymous(t)
		login := object{"username": name, "password": secret}
		for path, body := range map[string]object{
			"/v1/auth/login": login, "/v1/auth/register": {"username": "newcomer", "password": secret}, "/v1/auth/passkey/options": {},
			"/v1/auth/password-reset": {"code": "code", "password": secret},
		} {
			visitor.call(t, "POST", path, body).want(t, http.StatusForbidden, "captcha_required")
		}
		visitor.solve(t, "good "+role).must(t, http.StatusOK)
		// One captcha is enough for several tries, until the end of the session.
		visitor.call(t, "POST", "/v1/auth/login", object{"username": name, "password": "wrong"}).want(t, http.StatusUnauthorized, "invalid_credentials")
		account := *visitor
		account.token = visitor.call(t, "POST", "/v1/auth/login", login).must(t, http.StatusOK).text(t, "data.access_token")
		account.call(t, "GET", "/v1/me", nil).must(t, http.StatusOK)

		visitor.token = visitor.openAnonymous(t)
		visitor.call(t, "POST", "/v1/auth/login", login).want(t, http.StatusForbidden, "captcha_required")
	}
}

func TestCaptchaEveryFewUploads(t *testing.T) {
	t.Parallel()
	f := withCaptcha(t, "turnstile")
	visitor := f.anonymous(t)
	visitor.solve(t, "good 1").must(t, http.StatusOK)
	visitor.upload(t, "a.txt", []byte("hello"), nil)
	// A refused file does not count. The next session of the same address goes on with the same captcha.
	visitor.begin(t, "setup.exe", nil, nil).want(t, 422, "file_type_blocked")
	f.advance(5*time.Minute + time.Second)
	visitor.token = visitor.openAnonymous(t)
	visitor.sendForm(t, visitor.token, "?duration=86400", field{"file", "b.txt", []byte("hello")}).must(t, http.StatusCreated)
	visitor.begin(t, "c.txt", nil, object{"visibility": "private", "password": secret}).must(t, http.StatusCreated)
	visitor.begin(t, "d.txt", nil, nil).want(t, http.StatusForbidden, "captcha_required")
	visitor.sendForm(t, visitor.token, "?duration=86400", field{"file", "d.txt", []byte("hello")}).want(t, http.StatusForbidden, "captcha_required")
	f.anonymous(t).begin(t, "e.txt", nil, nil).want(t, http.StatusForbidden, "captcha_required") // from another address
	visitor.solve(t, "good 2").must(t, http.StatusOK)
	visitor.begin(t, "d.txt", nil, nil).must(t, http.StatusCreated)

	// An upload that waits for a captcha does not count in the limit per hour. Once this limit is reached, a captcha changes nothing.
	_, err := f.services.Site.UpdateSettings(t.Context(), func(settings *database.Settings) error {
		settings.AnonymousUploadLimit = 1
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	limited := f.anonymous(t)
	for range 3 {
		limited.begin(t, "a.txt", nil, nil).want(t, http.StatusForbidden, "captcha_required")
	}
	limited.solve(t, "good 3").must(t, http.StatusOK)
	limited.begin(t, "a.txt", nil, nil).must(t, http.StatusCreated)
	limited.begin(t, "b.txt", nil, nil).want(t, http.StatusTooManyRequests, "rate_limited")
}

func TestCaptchaSparesAccounts(t *testing.T) {
	t.Parallel()
	f := withCaptcha(t, "turnstile")
	user := f.anonymous(t)
	user.name = "someone"
	if _, err := f.services.Accounts.Create(t.Context(), user.name, secret, database.RoleUser, nil); err != nil {
		t.Fatal(err)
	}
	user.solve(t, "good").must(t, http.StatusOK)
	user.token = user.call(t, "POST", "/v1/auth/login", object{"username": user.name, "password": secret}).must(t, http.StatusOK).text(t, "data.access_token")
	key := user.apiKey(t)
	user.ip = f.visitor(t).ip // an address without a captcha
	for range 5 {
		user.begin(t, "a.txt", nil, nil).must(t, http.StatusCreated)
		user.shareX(t, key, "", "a.txt", []byte("hello")).must(t, http.StatusCreated)
	}
}

func TestCaptchaLimit(t *testing.T) {
	t.Parallel()
	f := withCaptcha(t, "turnstile")
	p := f.anonymous(t)
	for range 60 {
		p.solve(t, "wrong").want(t, http.StatusForbidden, "captcha_refused")
	}
	p.solve(t, "good").want(t, http.StatusTooManyRequests, "rate_limited")
	f.anonymous(t).solve(t, "good").must(t, http.StatusOK)
	f.advance(time.Hour - time.Second)
	p.token = p.openAnonymous(t)
	p.solve(t, "good again").want(t, http.StatusTooManyRequests, "rate_limited")
	f.advance(time.Second)
	p.solve(t, "good again").must(t, http.StatusOK)
}

func TestWithoutCaptcha(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		visitor := f.anonymous(t)
		if site := visitor.call(t, "GET", "/v1/config", nil).must(t, http.StatusOK); site.get(t, "data.captcha") != nil {
			t.Errorf("config = %s; want a null captcha", site.body)
		}
		visitor.solve(t, "good").want(t, http.StatusNotFound, "not_found")
		visitor.begin(t, "a.txt", nil, nil).must(t, http.StatusCreated)
	})
}
