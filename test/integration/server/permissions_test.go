//go:build integration

package server_test

import (
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/retouching/dxd.moe/internal/apierror"
	"github.com/retouching/dxd.moe/internal/database"
)

// Who can use a route, as written in docs/api.md.
const (
	forEveryone    = "everyone"
	forVisitors    = "visitors"      // anonymous sessions only
	forSenders     = "senders"       // sessions, anonymous ones too, and API keys, except blocked accounts
	forAccounts    = "accounts"      // admins without TOTP too
	forMembers     = "members"       // admins need TOTP
	forAdmins      = "admins"        // with TOTP
	forUploadToken = "upload tokens" // checked by the route itself

	withSudo = " in sudo mode"
)

func permissions() map[string]string {
	return map[string]string{
		"GET /health":                               forEveryone,
		"GET /v1/config":                            forEveryone,
		"GET /v1/pages/faq":                         forEveryone,
		"POST /v1/auth/anonymous":                   forEveryone,
		"POST /v1/auth/captcha":                     forVisitors,
		"POST /v1/auth/register":                    forVisitors,
		"POST /v1/auth/login":                       forVisitors,
		"POST /v1/auth/login/two-factor":            forEveryone,
		"POST /v1/auth/passkey/options":             forVisitors,
		"POST /v1/auth/passkey":                     forEveryone,
		"POST /v1/auth/refresh":                     forEveryone,
		"POST /v1/auth/password-reset":              forVisitors,
		"POST /v1/deletions":                        forEveryone,
		"GET /v1/files/id":                          forEveryone,
		"POST /v1/files/id/token":                   forEveryone,
		"GET /v1/albums/id":                         forEveryone,
		"POST /v1/albums/id/token":                  forEveryone,
		"POST /v1/uploads":                          forSenders,
		"GET /v1/me":                                forAccounts,
		"POST /v1/auth/logout":                      forAccounts,
		"POST /v1/auth/sudo":                        forAccounts,
		"POST /v1/me/two-factor/setup":              forAccounts + withSudo,
		"POST /v1/me/two-factor/confirm":            forAccounts + withSudo,
		"POST /v1/me/two-factor/recovery-codes":     forAccounts + withSudo,
		"DELETE /v1/me/two-factor":                  forAccounts + withSudo,
		"DELETE /v1/me":                             forMembers + withSudo,
		"POST /v1/me/password":                      forMembers + withSudo,
		"GET /v1/me/passkeys":                       forMembers,
		"POST /v1/me/passkeys/options":              forMembers + withSudo,
		"POST /v1/me/passkeys":                      forMembers + withSudo,
		"PATCH /v1/me/passkeys/id":                  forMembers + withSudo,
		"DELETE /v1/me/passkeys/id":                 forMembers + withSudo,
		"GET /v1/me/api-key":                        forMembers + withSudo,
		"POST /v1/me/api-key":                       forMembers + withSudo,
		"DELETE /v1/me/api-key":                     forMembers + withSudo,
		"GET /v1/me/files":                          forMembers,
		"DELETE /v1/me/files":                       forMembers + withSudo,
		"PATCH /v1/files/id":                        forMembers,
		"DELETE /v1/files/id":                       forMembers,
		"POST /v1/files/id/password":                forMembers,
		"POST /v1/files/id/password/remove":         forMembers,
		"GET /v1/me/albums":                         forMembers,
		"GET /v1/me/albums/id":                      forMembers,
		"POST /v1/albums":                           forMembers,
		"PATCH /v1/albums/id":                       forMembers,
		"DELETE /v1/albums/id":                      forMembers,
		"POST /v1/albums/id/files":                  forMembers,
		"DELETE /v1/albums/id/files/file":           forMembers,
		"GET /v1/uploads/id":                        forUploadToken,
		"DELETE /v1/uploads/id":                     forUploadToken,
		"PUT /v1/uploads/id/parts/1":                forUploadToken,
		"POST /v1/uploads/id/complete":              forUploadToken,
		"GET /v1/admin/settings":                    forAdmins,
		"PATCH /v1/admin/settings":                  forAdmins,
		"GET /v1/admin/accounts":                    forAdmins,
		"POST /v1/admin/accounts":                   forAdmins + withSudo,
		"GET /v1/admin/accounts/id":                 forAdmins,
		"PATCH /v1/admin/accounts/id":               forAdmins + withSudo,
		"DELETE /v1/admin/accounts/id":              forAdmins + withSudo,
		"PUT /v1/admin/accounts/id/block":           forAdmins + withSudo,
		"DELETE /v1/admin/accounts/id/block":        forAdmins + withSudo,
		"PUT /v1/admin/accounts/id/ban":             forAdmins + withSudo,
		"DELETE /v1/admin/accounts/id/ban":          forAdmins + withSudo,
		"DELETE /v1/admin/accounts/id/files":        forAdmins + withSudo,
		"POST /v1/admin/accounts/id/password-reset": forAdmins + withSudo,
		"DELETE /v1/admin/accounts/id/two-factor":   forAdmins + withSudo,
		"DELETE /v1/admin/accounts/id/passkeys":     forAdmins + withSudo,
		"DELETE /v1/admin/accounts/id/api-key":      forAdmins + withSudo,
		"GET /v1/admin/invites":                     forAdmins,
		"POST /v1/admin/invites":                    forAdmins,
		"DELETE /v1/admin/invites/id":               forAdmins,
		"GET /v1/admin/files":                       forAdmins,
		"DELETE /v1/admin/files/id":                 forAdmins,
		"GET /v1/admin/albums":                      forAdmins,
		"DELETE /v1/admin/albums/id":                forAdmins,
		"GET /v1/admin/ip-blocks":                   forAdmins,
		"POST /v1/admin/ip-blocks":                  forAdmins,
		"DELETE /v1/admin/ip-blocks/id":             forAdmins,
		"GET /v1/admin/storages":                    forAdmins,
		"PATCH /v1/admin/storages/main":             forAdmins,
		"GET /v1/admin/pages":                       forAdmins,
		"PUT /v1/admin/pages/faq":                   forAdmins,
		"GET /v1/admin/stats":                       forAdmins,
	}
}

// refusal returns the error that a kind of person must get, or nothing when the route lets them in.
func refusal(who, rule string) apierror.Code {
	level, sudo := strings.CutSuffix(rule, withSudo)
	switch {
	case level == forEveryone:
		return ""
	case level == forUploadToken:
		return apierror.CodeUploadRefused
	case level == forVisitors && who == "anonymous":
		return ""
	case who == "nobody" || who == "banned" || level == forVisitors:
		return apierror.CodeUnauthenticated
	case who == "anonymous" && level != forSenders:
		return apierror.CodePermissionMissing
	case who == "anonymous":
		return ""
	case level == forAdmins && (who == "user" || who == "blocked"):
		return apierror.CodePermissionMissing
	case who == "admin without TOTP" && level != forAccounts:
		return apierror.CodeTwoFactorRequired
	case who == "blocked" && level == forSenders:
		return apierror.CodeUploadBlocked
	case sudo:
		return apierror.CodeSudoRequired
	}
	return ""
}

func TestPermissions(t *testing.T) {
	t.Parallel()
	people := map[string]func(t *testing.T, f *fixture) *person{
		"nobody":    func(t *testing.T, f *fixture) *person { t.Helper(); return f.visitor(t) },
		"anonymous": func(t *testing.T, f *fixture) *person { t.Helper(); return f.anonymous(t) },
		"user":      func(t *testing.T, f *fixture) *person { t.Helper(); return f.member(t, database.RoleUser) },
		"admin":     func(t *testing.T, f *fixture) *person { t.Helper(); return f.member(t, database.RoleAdmin).login(t) },
		"admin without TOTP": func(t *testing.T, f *fixture) *person {
			t.Helper()
			return f.withoutTOTP(t, database.RoleAdmin)
		},
		"blocked": func(t *testing.T, f *fixture) *person {
			t.Helper()
			p := f.member(t, database.RoleUser)
			if _, err := f.services.Accounts.Block(t.Context(), p.id, 0); err != nil {
				t.Fatal(err)
			}
			return p
		},
		"banned": func(t *testing.T, f *fixture) *person {
			t.Helper()
			p := f.member(t, database.RoleUser)
			if _, err := f.services.Accounts.Ban(t.Context(), p.id, 0, false); err != nil {
				t.Fatal(err)
			}
			return p
		},
	}
	refusals := []string{
		string(apierror.CodeUnauthenticated), string(apierror.CodePermissionMissing), string(apierror.CodeTwoFactorRequired),
		string(apierror.CodeSudoRequired), string(apierror.CodeUploadRefused), string(apierror.CodeUploadBlocked),
		string(apierror.CodeInternalError),
	}
	each(t, func(t *testing.T, f *fixture) {
		check := func(t *testing.T, p *person, who, route, want string) {
			t.Helper()
			method, path, _ := strings.Cut(route, " ")
			body := object{}
			if route == "POST /v1/uploads" {
				body = object{"name": "a.txt", "size": 5, "visibility": "public", "duration": oneDay} // the block is checked after the body
			}
			got := p.call(t, method, path, body).code(t)
			if got != want && (want != "" || slices.Contains(refusals, got)) {
				t.Errorf("%s: %s = %q; want %q", who, route, got, want)
			}
		}
		for route, rule := range permissions() {
			for who, create := range people {
				want := string(refusal(who, rule))
				p := create(t, f)
				check(t, p, who, route, want)
				if want != string(apierror.CodeSudoRequired) {
					continue
				}
				want = ""
				if route == "DELETE /v1/me/two-factor" && strings.HasPrefix(who, "admin") {
					want = string(apierror.CodePermissionMissing) // admins cannot turn it off
				}
				check(t, p.sudo(t), who+" in sudo mode", route, want)
			}
		}
	})
}

func TestAPIKeyPermissions(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		user := f.member(t, database.RoleUser)
		key := user.apiKey(t)
		send := func() *reply { return user.shareX(t, key, "", "a.txt", []byte("hello")) }
		send().must(t, http.StatusCreated)
		for route, rule := range permissions() {
			if rule == forEveryone || rule == forSenders || rule == forUploadToken {
				continue
			}
			method, path, _ := strings.Cut(route, " ")
			if got := user.callWith(t, key, method, path, object{}).code(t); got != string(apierror.CodeUnauthenticated) {
				t.Errorf("API key: %s = %q; want unauthenticated", route, got)
			}
		}
		if _, err := f.services.Accounts.Block(t.Context(), user.id, 0); err != nil {
			t.Fatal(err)
		}
		send().want(t, http.StatusForbidden, "upload_blocked")
		if _, err := f.services.Accounts.Ban(t.Context(), user.id, 0, false); err != nil {
			t.Fatal(err)
		}
		send().want(t, http.StatusUnauthorized, "unauthenticated")
	})
}

// patterns returns the pattern of every route of the API.
func patterns(t *testing.T) []string {
	t.Helper()
	source, err := os.ReadFile("../../../internal/httpapi/routes.go")
	if err != nil {
		t.Fatal(err)
	}
	list := []string{}
	for _, match := range regexp.MustCompile(`pattern: "([^"]+)"`).FindAllStringSubmatch(string(source), -1) {
		list = append(list, match[1])
	}
	return list
}

func TestEveryRouteHasAPermissionTest(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	routes := map[string]bool{}
	for _, pattern := range patterns(t) {
		mux.HandleFunc(pattern, func(http.ResponseWriter, *http.Request) {})
		routes[pattern] = false
	}
	for route := range permissions() {
		method, path, _ := strings.Cut(route, " ")
		_, pattern := mux.Handler(newRequest(t, method, path, http.NoBody))
		if pattern == "" {
			t.Errorf("tested route %q does not exist", route)
		}
		routes[pattern] = true
	}
	for pattern, tested := range routes {
		if !tested {
			t.Errorf("route %q has no permission test", pattern)
		}
	}
}
