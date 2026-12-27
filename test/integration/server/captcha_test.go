//go:build integration

package server_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
	databasetest.Open(t, url)
	f := newFixture(t, url, "memory://")
	f.captcha = "[captcha]\nprovider = \"" + provider + "\"\nsite_key = \"the site key\"\nsecret_key = \"the secret key\"\n"
	f.provider = service.URL
	f.start(t)
	return f
}

func TestCaptcha(t *testing.T) {
	t.Parallel()
	for _, provider := range []string{"turnstile", "hcaptcha"} {
		t.Run(provider, func(t *testing.T) {
			t.Parallel()
			f := withCaptcha(t, provider)
			visitor := f.visitor(t)
			site := visitor.call(t, "GET", "/v1/config", nil).must(t, http.StatusOK)
			if site.text(t, "data.captcha.provider") != provider || site.text(t, "data.captcha.site_key") != "the site key" || strings.Contains(string(site.body), "the secret key") {
				t.Errorf("config = %s; want %s with its site key only", site.body, provider)
			}

			open := func(body any) *reply { return visitor.call(t, "POST", "/v1/auth/anonymous", body) }
			open(nil).want(t, 422, "validation_failed")
			open(object{}).want(t, 422, "validation_failed")
			open(object{"captcha": "wrong"}).want(t, http.StatusForbidden, "captcha_refused")
			open(object{"captcha": "down"}).want(t, http.StatusServiceUnavailable, "service_unavailable")
			session := open(object{"captcha": "good"}).must(t, http.StatusCreated).text(t, "data.access_token")
			open(object{"captcha": "good"}).want(t, http.StatusForbidden, "captcha_refused") // it works once

			// The session is the only way to a login.
			name := "someone"
			if _, err := f.services.Accounts.Create(t.Context(), name, secret, database.RoleUser, nil); err != nil {
				t.Fatal(err)
			}
			body := object{"username": name, "password": secret}
			visitor.call(t, "POST", "/v1/auth/login", body).want(t, http.StatusUnauthorized, "unauthenticated")
			visitor.token = session
			visitor.token = visitor.call(t, "POST", "/v1/auth/login", body).must(t, http.StatusOK).text(t, "data.access_token")
			visitor.call(t, "GET", "/v1/me", nil).must(t, http.StatusOK)
		})
	}
}

func TestWithoutCaptcha(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		visitor := f.visitor(t)
		if site := visitor.call(t, "GET", "/v1/config", nil).must(t, http.StatusOK); site.get(t, "data.captcha") != nil {
			t.Errorf("config = %s; want a null captcha", site.body)
		}
		visitor.call(t, "POST", "/v1/auth/anonymous", nil).must(t, http.StatusCreated)
	})
}
