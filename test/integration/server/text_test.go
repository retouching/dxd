//go:build integration

package server_test

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/retouching/dxd.moe/internal/database"
)

// TestNullCharacters sends null characters in every path and in the texts of the bodies. A query with one of them fails.
func TestNullCharacters(t *testing.T) {
	t.Parallel()
	value := regexp.MustCompile(`\{[a-z]+\}`)
	each(t, func(t *testing.T, f *fixture) {
		admin := f.member(t, database.RoleAdmin).login(t).sudo(t)
		for _, pattern := range patterns(t) {
			if !value.MatchString(pattern) {
				continue
			}
			for _, text := range []string{"%00", "%00aaaaaaaaa"} {
				method, path, _ := strings.Cut(value.ReplaceAllString(pattern, text), " ")
				if got := admin.call(t, method, path, object{}); got.status != http.StatusNotFound || got.code(t) != "not_found" {
					t.Errorf("%s %s = %d %s; want 404 not_found", method, path, got.status, got.body)
				}
			}
		}

		visitor := f.anonymous(t)
		for _, sent := range []struct {
			who          *person
			method, path string
			body         object
			code         string
		}{
			{visitor, "POST", "/v1/auth/login", object{"username": "a\x00", "password": secret}, "invalid_credentials"},
			{visitor, "POST", "/v1/auth/login", object{"username": admin.name + "\x00", "password": secret}, "invalid_credentials"},
			{visitor, "POST", "/v1/auth/login", object{"username": admin.name, "password": "a\x00"}, "invalid_credentials"},
			{visitor, "POST", "/v1/auth/login/two-factor", object{"challenge_token": "a\x00", "code": "a\x00"}, "challenge_invalid"},
			{visitor, "POST", "/v1/auth/register", object{"username": "a\x00aa", "password": secret, "invite": "a\x00"}, "validation_failed"},
			{visitor, "POST", "/v1/auth/refresh", object{"refresh_token": "a\x00"}, "refresh_refused"},
			{visitor, "POST", "/v1/auth/password-reset", object{"code": "a\x00", "password": secret}, "link_invalid"},
			{visitor, "POST", "/v1/deletions", object{"code": "a\x00"}, "link_invalid"},
			{admin, "POST", "/v1/auth/sudo", object{"code": "a\x00"}, "invalid_code"},
			{admin, "PATCH", "/v1/me/passkeys/id", object{"name": "a\x00"}, "validation_failed"},
			{admin, "POST", "/v1/uploads", object{"name": "a\x00.txt", "size": 5, "visibility": "public", "duration": oneDay}, "validation_failed"},
			{admin, "POST", "/v1/albums", object{"name": "a\x00", "visibility": "public"}, "validation_failed"},
			{admin, "POST", "/v1/admin/accounts", object{"username": "a\x00aa", "password": secret, "role": "user", "storage_limit": nil}, "validation_failed"},
			{admin, "PATCH", "/v1/admin/accounts/" + admin.id, object{"username": "a\x00aa"}, "validation_failed"},
			{admin, "PATCH", "/v1/admin/settings", object{"blocked_types": []string{"a\x00"}}, "validation_failed"},
			{admin, "POST", "/v1/admin/ip-blocks", object{"range": "a\x00", "until": nil}, "validation_failed"},
			{admin, "PUT", "/v1/admin/pages/faq", object{"content": "a\x00", "enabled": true}, "validation_failed"},
		} {
			if got := sent.who.call(t, sent.method, sent.path, sent.body); got.code(t) != sent.code {
				t.Errorf("%s %s with %q = %d %s; want %s", sent.method, sent.path, sent.body, got.status, got.body, sent.code)
			}
		}
	})
}
