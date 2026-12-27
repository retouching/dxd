//go:build integration

package server_test

import (
	"bytes"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/test/authtest"
)

func (p *person) register(t testing.TB, name, invite string) *reply {
	t.Helper()
	body := object{"username": name, "password": secret}
	if invite != "" {
		body["invite"] = invite
	}
	return p.call(t, "POST", "/v1/auth/register", body)
}

// secretOf returns the code of a link to a page of the site.
func secretOf(t testing.TB, link, page string) string {
	t.Helper()
	code, found := strings.CutPrefix(link, siteURL+page+"#")
	if !found || code == "" {
		t.Fatalf("link = %q; want %s%s#<code>", link, siteURL, page)
	}
	return code
}

func (p *person) invites(t testing.TB, count int) (ids, codes []string) {
	t.Helper()
	list, _ := p.call(t, "POST", "/v1/admin/invites", object{"count": count}).must(t, http.StatusCreated).get(t, "data").([]any)
	for _, value := range list {
		invite, _ := value.(map[string]any)
		id, _ := invite["id"].(string)
		url, _ := invite["url"].(string)
		ids, codes = append(ids, id), append(codes, secretOf(t, url, "/register"))
	}
	return ids, codes
}

func TestRegistration(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin := f.admin(t)
		f.visitor(t).register(t, "alice", "").want(t, http.StatusForbidden, "registration_closed")

		admin.settings(t, object{"registration_mode": "invite"})
		ids, codes := admin.invites(t, 4)
		f.visitor(t).register(t, "alice", "").want(t, http.StatusForbidden, "registration_closed")
		f.visitor(t).register(t, "alice", "wrong").want(t, http.StatusNotFound, "link_invalid")
		created := f.visitor(t).register(t, "alice", codes[0]).must(t, http.StatusCreated)
		if created.text(t, "data.username") != "alice" {
			t.Errorf("answer = %s; want alice", created.body)
		}
		f.visitor(t).register(t, "bob", codes[0]).want(t, http.StatusNotFound, "link_invalid")
		// A name that is already used does not waste the invite.
		f.visitor(t).register(t, "ALICE", codes[1]).want(t, http.StatusConflict, "username_taken")
		f.visitor(t).register(t, "bob", codes[1]).must(t, http.StatusCreated)
		if list := admin.call(t, "GET", "/v1/admin/invites", nil).must(t, http.StatusOK); list.number(t, "meta.total") != 2 || bytes.Contains(list.body, []byte(codes[2])) {
			t.Errorf("invites = %s; want 2 without their codes", list.body)
		}
		admin.call(t, "DELETE", "/v1/admin/invites/"+ids[2], nil).must(t, http.StatusOK)
		admin.call(t, "DELETE", "/v1/admin/invites/"+ids[2], nil).want(t, http.StatusNotFound, "not_found")
		f.visitor(t).register(t, "carol", codes[2]).want(t, http.StatusNotFound, "link_invalid")
		f.advance(15*24*time.Hour + time.Second)
		f.visitor(t).register(t, "carol", codes[3]).want(t, http.StatusNotFound, "link_invalid")

		admin.login(t).settings(t, object{"registration_mode": "open"})
		visitor := f.visitor(t)
		for _, name := range []string{"ab", strings.Repeat("a", 33), "a b", "élise", "a.b"} {
			visitor.register(t, name, "").want(t, 422, "validation_failed")
		}
		visitor.call(t, "POST", "/v1/auth/register", object{"username": "carol", "password": "short"}).want(t, 422, "validation_failed")
		visitor.register(t, "carol", "").must(t, http.StatusCreated)
		visitor.name = "Carol"
		if role := visitor.login(t).role(t); role != database.RoleUser {
			t.Errorf("role = %q; want user", role)
		}

		busy := f.visitor(t)
		for i := range 10 {
			busy.register(t, "busy-"+string(rune('a'+i)), "").must(t, http.StatusCreated)
		}
		busy.register(t, "one-more", "").want(t, http.StatusTooManyRequests, "rate_limited")
		f.advance(time.Hour - time.Second)
		// Password resets use the same counter.
		busy.call(t, "POST", "/v1/auth/password-reset", object{"code": "wrong", "password": secret}).want(t, http.StatusTooManyRequests, "rate_limited")
		f.advance(time.Second)
		busy.register(t, "one-more", "").must(t, http.StatusCreated)
	})
}

func TestLoginLimits(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		user, attacker := f.member(t, database.RoleUser), f.visitor(t)
		guess := func(p *person, name, password string) *reply {
			return p.call(t, "POST", "/v1/auth/login", object{"username": name, "password": password})
		}
		unknown := guess(f.visitor(t), "nobody-here", secret)
		wrong := guess(attacker, user.name, "wrong password")
		wrong.want(t, http.StatusUnauthorized, "invalid_credentials")
		if !bytes.Equal(unknown.body, wrong.body) || unknown.status != wrong.status {
			t.Errorf("unknown username = %s, wrong password = %s; want the same answer", unknown.body, wrong.body)
		}
		for range 9 {
			guess(attacker, user.name, "wrong password").want(t, http.StatusUnauthorized, "invalid_credentials")
		}
		guess(attacker, user.name, secret).want(t, http.StatusTooManyRequests, "rate_limited")
		guess(f.visitor(t), user.name, secret).must(t, http.StatusOK)
		f.advance(15 * time.Minute)
		guess(attacker, user.name, secret).must(t, http.StatusOK)
	})
}

func TestTwoFactorJourney(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		user, admin := f.member(t, database.RoleUser), f.admin(t)
		codes := user.setUpTOTP(t)
		if len(codes) != 10 {
			t.Fatalf("%d recovery codes; want 10", len(codes))
		}
		user.login(t)
		challenge := user.call(t, "POST", "/v1/auth/login", object{"username": user.name, "password": secret}).must(t, http.StatusOK)
		if challenge.get(t, "data.access_token") != nil {
			t.Fatal("the password alone opened a session")
		}
		body := object{"challenge_token": challenge.text(t, "data.challenge_token"), "code": codes[0]}
		user.call(t, "POST", "/v1/auth/login/two-factor", object{"challenge_token": body["challenge_token"], "code": "000000"}).
			want(t, http.StatusUnauthorized, "invalid_code")
		user.call(t, "POST", "/v1/auth/login/two-factor", body).must(t, http.StatusOK)
		again := user.call(t, "POST", "/v1/auth/login", object{"username": user.name, "password": secret}).must(t, http.StatusOK)
		user.call(t, "POST", "/v1/auth/login/two-factor", object{"challenge_token": again.text(t, "data.challenge_token"), "code": codes[0]}).
			want(t, http.StatusUnauthorized, "invalid_code")

		admin.call(t, "DELETE", "/v1/admin/accounts/"+user.id+"/two-factor", nil).must(t, http.StatusOK)
		user.totp = ""
		user.login(t).setUpTOTP(t)
		user.sudo(t).call(t, "DELETE", "/v1/me/two-factor", nil).must(t, http.StatusOK)
		user.totp = ""
		user.login(t)
	})
}

// addPasskey adds a passkey named Phone and returns its ID. It needs sudo mode.
func (p *person) addPasskey(t *testing.T, device *authtest.Authenticator) string {
	t.Helper()
	options := p.call(t, "POST", "/v1/me/passkeys/options", nil).must(t, http.StatusOK)
	return p.call(t, "POST", "/v1/me/passkeys", object{
		"challenge_token": options.text(t, "data.challenge_token"), "name": "Phone", "credential": device.Create(t, options.get(t, "data.options")),
	}).must(t, http.StatusCreated).text(t, "data.id")
}

func (p *person) usePasskey(t *testing.T, device *authtest.Authenticator) *reply {
	t.Helper()
	options := p.call(t, "POST", "/v1/auth/passkey/options", nil).must(t, http.StatusOK)
	return p.call(t, "POST", "/v1/auth/passkey", object{
		"challenge_token": options.text(t, "data.challenge_token"), "credential": device.Get(t, options.get(t, "data.options")),
	})
}

func TestPasskeyJourney(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		user := f.member(t, database.RoleUser).sudo(t)
		device := authtest.NewAuthenticator(t, siteURL, "example.com")
		id := user.addPasskey(t, device)
		user.call(t, "PATCH", "/v1/me/passkeys/"+id, object{"name": "Key"}).must(t, http.StatusOK)
		user.call(t, "PATCH", "/v1/me/passkeys/unknown", object{"name": "Key"}).want(t, http.StatusNotFound, "not_found")

		visitor := f.visitor(t)
		login := func() *reply { return visitor.usePasskey(t, device) }
		visitor.token = login().must(t, http.StatusOK).text(t, "data.access_token")
		if name := visitor.call(t, "GET", "/v1/me", nil).text(t, "data.username"); name != user.name {
			t.Errorf("username = %q; want %q", name, user.name)
		}
		if list := user.call(t, "GET", "/v1/me/passkeys", nil).must(t, http.StatusOK); !bytes.Contains(list.body, []byte(`"name":"Key"`)) {
			t.Errorf("passkeys = %s; want the new name", list.body)
		}
		user.call(t, "DELETE", "/v1/me/passkeys/"+id, nil).must(t, http.StatusOK)
		login().want(t, http.StatusUnauthorized, "passkey_refused")
	})
}

func TestSessionJourney(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		user := f.member(t, database.RoleUser)
		renew := func(p *person, token string) *reply {
			return p.call(t, "POST", "/v1/auth/refresh", object{"refresh_token": token})
		}
		f.advance(15*time.Minute + time.Second)
		user.call(t, "GET", "/v1/me", nil).want(t, http.StatusUnauthorized, "unauthenticated")
		thief := f.visitor(t)
		renew(thief, user.refresh).want(t, http.StatusUnauthorized, "refresh_refused")
		renewed := renew(user, user.refresh).must(t, http.StatusOK)
		used := user.refresh
		user.token, user.refresh = renewed.text(t, "data.access_token"), renewed.text(t, "data.refresh_token")
		user.call(t, "GET", "/v1/me", nil).must(t, http.StatusOK)
		// Two tabs can send the same token together. Later, a token used twice may be stolen, so the session ends.
		renewed = renew(user, used).must(t, http.StatusOK)
		if renewed.text(t, "data.refresh_token") == used {
			t.Error("refresh_token = the used one; want the current one")
		}
		f.advance(10 * time.Second)
		renew(user, used).want(t, http.StatusUnauthorized, "refresh_refused")
		user.call(t, "GET", "/v1/me", nil).want(t, http.StatusUnauthorized, "unauthenticated")

		user.login(t).call(t, "POST", "/v1/auth/logout", nil).must(t, http.StatusOK)
		user.call(t, "GET", "/v1/me", nil).want(t, http.StatusUnauthorized, "unauthenticated")

		user.login(t)
		for range 7 {
			f.advance(23 * time.Hour)
			answer := renew(user, user.refresh).must(t, http.StatusOK)
			user.refresh = answer.text(t, "data.refresh_token")
		}
		f.advance(7 * time.Hour)
		renew(user, user.refresh).want(t, http.StatusUnauthorized, "refresh_refused")
		user.call(t, "POST", "/v1/auth/login", nil).want(t, 422, "validation_failed")

		// Sudo mode ends after 10 minutes.
		user.login(t).sudo(t).call(t, "DELETE", "/v1/me/files", nil).must(t, http.StatusOK)
		f.advance(10*time.Minute + time.Second)
		user.call(t, "DELETE", "/v1/me/files", nil).want(t, http.StatusForbidden, "sudo_required")
	})
}

func TestPasswordChanges(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin, user := f.admin(t), f.member(t, database.RoleUser)
		other := *user
		other.browser = authtest.NewBrowser(t)
		other.login(t)
		user.sudo(t).call(t, "POST", "/v1/me/password", object{"password": "a new password"}).must(t, http.StatusOK)
		user.call(t, "GET", "/v1/me", nil).must(t, http.StatusOK)
		other.call(t, "GET", "/v1/me", nil).want(t, http.StatusUnauthorized, "unauthenticated")
		login := func(password string) *reply {
			return f.visitor(t).call(t, "POST", "/v1/auth/login", object{"username": user.name, "password": password})
		}
		login(secret).want(t, http.StatusUnauthorized, "invalid_credentials")
		login("a new password").must(t, http.StatusOK)

		link := func() string {
			answer := admin.call(t, "POST", "/v1/admin/accounts/"+user.id+"/password-reset", nil).must(t, http.StatusCreated)
			return secretOf(t, answer.text(t, "data.url"), "/reset")
		}
		reset := func(code string) *reply {
			return f.visitor(t).call(t, "POST", "/v1/auth/password-reset", object{"code": code, "password": "reset password"})
		}
		replaced := link()
		code := link()
		reset(replaced).want(t, http.StatusNotFound, "link_invalid")
		reset(code).must(t, http.StatusOK)
		reset(code).want(t, http.StatusNotFound, "link_invalid")
		login("reset password").must(t, http.StatusOK)
		user.call(t, "GET", "/v1/me", nil).want(t, http.StatusUnauthorized, "unauthenticated")
		late := link()
		f.advance(24*time.Hour + time.Second)
		reset(late).want(t, http.StatusNotFound, "link_invalid")
	})
}

func TestBlockAndBan(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin, user := f.admin(t), f.member(t, database.RoleUser)
		kept := user.upload(t, "a.txt", []byte("hello"), nil)
		key := user.apiKey(t)
		account := "/v1/admin/accounts/" + user.id
		until := f.now().Add(time.Hour).Unix()

		running := user.started(t, "b.txt", []byte("hello"), nil)
		admin.call(t, "PUT", account+"/block", object{}).want(t, 422, "validation_failed")
		admin.call(t, "PUT", account+"/block", object{"until": f.now().Unix()}).want(t, 422, "validation_failed")
		blocked := admin.call(t, "PUT", account+"/block", object{"until": until}).must(t, http.StatusOK)
		if blocked.number(t, "data.blocked.until") != until {
			t.Errorf("account = %s; want blocked until %d", blocked.body, until)
		}
		running.part(t, 1).want(t, http.StatusUnauthorized, "upload_refused")
		refused := user.begin(t, "c.txt", nil, nil)
		refused.want(t, http.StatusForbidden, "upload_blocked")
		if refused.number(t, "error.data.until") != until {
			t.Errorf("answer = %s; want until %d", refused.body, until)
		}
		user.shareX(t, key, "", "c.txt", nil).want(t, http.StatusForbidden, "upload_blocked")
		if me := user.call(t, "GET", "/v1/me", nil).must(t, http.StatusOK); me.number(t, "data.blocked.until") != until {
			t.Errorf("me = %s; want blocked until %d", me.body, until)
		}
		admin.call(t, "DELETE", account+"/block", nil).must(t, http.StatusOK)
		running = user.started(t, "d.txt", []byte("hello"), nil)

		admin.call(t, "PUT", account+"/ban", object{"until": until}).must(t, http.StatusOK)
		running.part(t, 1).want(t, http.StatusUnauthorized, "upload_refused")
		user.call(t, "GET", "/v1/me", nil).want(t, http.StatusUnauthorized, "unauthenticated")
		user.call(t, "POST", "/v1/auth/refresh", object{"refresh_token": user.refresh}).want(t, http.StatusUnauthorized, "refresh_refused")
		user.shareX(t, key, "", "c.txt", nil).want(t, http.StatusUnauthorized, "unauthenticated")
		banned := user.call(t, "POST", "/v1/auth/login", object{"username": user.name, "password": secret})
		banned.want(t, http.StatusForbidden, "account_banned")
		if banned.number(t, "error.data.until") != until {
			t.Errorf("answer = %s; want until %d", banned.body, until)
		}
		f.visitor(t).call(t, "POST", "/v1/auth/login", object{"username": user.name, "password": "wrong password"}).
			want(t, http.StatusUnauthorized, "invalid_credentials")
		f.visitor(t).download(t, kept.url).must(t, http.StatusOK)
		f.advance(time.Hour)
		user.login(t)

		admin.login(t).sudo(t)
		admin.call(t, "PUT", account+"/ban", object{"until": nil, "delete_files": true}).must(t, http.StatusOK)
		f.clean(t)
		if got := f.visitor(t).download(t, kept.url); got.status != http.StatusNotFound {
			t.Errorf("GET = %d after a ban that deletes the files; want 404", got.status)
		}
		admin.call(t, "DELETE", account+"/ban", nil).must(t, http.StatusOK)
		user.login(t)
	})
}

func TestManageAccounts(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin := f.admin(t)
		created := admin.call(t, "POST", "/v1/admin/accounts", object{"username": "Dave", "password": secret, "role": "user", "storage_limit": 10}).
			must(t, http.StatusCreated)
		dave := f.visitor(t)
		dave.name, dave.id = "dave", created.text(t, "data.id")
		dave.login(t).begin(t, "a.txt", make([]byte, 11), nil).want(t, http.StatusForbidden, "quota_exceeded")
		account := "/v1/admin/accounts/" + dave.id
		admin.call(t, "POST", "/v1/admin/accounts", object{"username": "dave", "password": secret, "role": "user"}).want(t, http.StatusConflict, "username_taken")
		admin.call(t, "POST", "/v1/admin/accounts", object{"username": "erin", "password": secret, "role": "root"}).want(t, 422, "validation_failed")
		updated := admin.call(t, "PATCH", account, object{"username": "David", "role": "admin", "storage_limit": nil}).must(t, http.StatusOK)
		if updated.text(t, "data.username") != "David" || updated.text(t, "data.role") != "admin" || updated.get(t, "data.storage_limit") != nil {
			t.Errorf("account = %s; want the changes", updated.body)
		}
		if name := admin.call(t, "GET", account, nil).must(t, http.StatusOK).text(t, "data.username"); name != "David" {
			t.Errorf("username = %q; want David", name)
		}
		dave.call(t, "GET", "/v1/me/files", nil).want(t, http.StatusForbidden, "two_factor_required")
		admin.call(t, "PATCH", account, object{"username": admin.name}).want(t, http.StatusConflict, "username_taken")
		admin.call(t, "PATCH", account, object{"role": "user"}).must(t, http.StatusOK)

		dave.name = "david"
		file := dave.login(t).upload(t, "a.txt", []byte("hello"), nil)
		running := dave.started(t, "b.txt", []byte("hello"), nil)
		admin.call(t, "DELETE", account+"/files", nil).must(t, http.StatusOK)
		f.clean(t)
		if got := dave.download(t, file.url); got.status != http.StatusNotFound {
			t.Errorf("GET = %d after the flush; want 404", got.status)
		}
		file = stored{url: running.complete(t).must(t, http.StatusCreated).text(t, "data.url")}
		admin.call(t, "DELETE", account, nil).must(t, http.StatusOK)
		admin.call(t, "GET", account, nil).want(t, http.StatusNotFound, "not_found")
		f.clean(t)
		if got := dave.download(t, file.url); got.status != http.StatusNotFound {
			t.Errorf("GET = %d after the deletion of the account; want 404", got.status)
		}
		dave.call(t, "GET", "/v1/me", nil).want(t, http.StatusUnauthorized, "unauthenticated")
		admin.call(t, "GET", account, nil).want(t, http.StatusNotFound, "not_found")

		erin := f.member(t, database.RoleUser)
		erin.upload(t, "a.txt", []byte("hello"), nil)
		erin.sudo(t).call(t, "DELETE", "/v1/me", nil).must(t, http.StatusOK)
		erin.call(t, "POST", "/v1/auth/login", object{"username": erin.name, "password": secret}).want(t, http.StatusUnauthorized, "invalid_credentials")
		f.clean(t)
		if count, used := f.objects(t), f.used(t); count != 0 || used != 0 {
			t.Errorf("%d objects and %d bytes left; want nothing", count, used)
		}
	})
}

func TestRootIsProtected(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		if err := f.services.Accounts.CreateRoot(t.Context(), "root-account", secret); err != nil {
			t.Fatal(err)
		}
		root := f.visitor(t)
		root.name = "root-account"
		root.login(t).setUpTOTP(t)
		root.login(t).sudo(t)
		root.id = root.call(t, "GET", "/v1/me", nil).text(t, "data.id")
		admin := f.admin(t)
		for _, p := range []*person{admin, root} {
			for route, body := range map[string]object{
				"PATCH ": {"username": "renamed"}, "DELETE ": nil, "PUT /block": {"until": nil}, "DELETE /block": nil, "PUT /ban": {"until": nil}, "DELETE /ban": nil,
				"DELETE /files": nil, "POST /password-reset": nil, "DELETE /two-factor": nil, "DELETE /passkeys": nil, "DELETE /api-key": nil,
			} {
				method, path, _ := strings.Cut(route, " ")
				p.call(t, method, "/v1/admin/accounts/"+root.id+path, body).want(t, http.StatusForbidden, "root_protected")
			}
		}
		for _, route := range []string{
			"POST /v1/me/two-factor/recovery-codes", "DELETE /v1/me/two-factor", "POST /v1/me/two-factor/setup", "POST /v1/me/passkeys/options", "DELETE /v1/me",
		} {
			method, path, _ := strings.Cut(route, " ")
			root.call(t, method, path, nil).want(t, http.StatusForbidden, "root_protected")
		}
		root.call(t, "POST", "/v1/me/password", object{"password": "a new password"}).want(t, http.StatusForbidden, "root_protected")
		// Everything else works as for an admin.
		root.call(t, "GET", "/v1/admin/stats", nil).must(t, http.StatusOK)
		root.upload(t, "a.txt", []byte("hello"), object{"duration": nil})
	})
}

func TestPages(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin, visitor := f.admin(t), f.visitor(t)
		visitor.call(t, "GET", "/v1/pages/faq", nil).want(t, http.StatusNotFound, "not_found")
		admin.call(t, "PUT", "/v1/admin/pages/faq", object{"content": "# FAQ\n", "enabled": true}).must(t, http.StatusOK)
		if content := visitor.call(t, "GET", "/v1/pages/faq", nil).must(t, http.StatusOK).text(t, "data.content"); content != "# FAQ\n" {
			t.Errorf("content = %q; want the saved text", content)
		}
		pages, _ := visitor.call(t, "GET", "/v1/config", nil).must(t, http.StatusOK).get(t, "data.pages").([]any)
		if !slices.Equal(pages, []any{"faq"}) {
			t.Errorf("enabled pages = %v; want faq", pages)
		}
		admin.call(t, "PUT", "/v1/admin/pages/faq", object{"content": "draft", "enabled": false}).must(t, http.StatusOK)
		visitor.call(t, "GET", "/v1/pages/faq", nil).want(t, http.StatusNotFound, "not_found")
		if list := admin.call(t, "GET", "/v1/admin/pages", nil).must(t, http.StatusOK); !bytes.Contains(list.body, []byte(`"content":"draft"`)) {
			t.Errorf("pages = %s; want the disabled page too", list.body)
		}
		admin.call(t, "PUT", "/v1/admin/pages/about", object{"content": "", "enabled": true}).want(t, http.StatusNotFound, "not_found")
		admin.call(t, "PUT", "/v1/admin/pages/faq", object{"content": strings.Repeat("a", 100_001), "enabled": true}).want(t, 422, "validation_failed")
	})
}

func TestSettings(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin, visitor := f.admin(t), f.visitor(t)
		for _, change := range []object{
			{"registration_mode": "closed"}, {"registration_mode": nil}, {"anonymous_uploads": nil}, {"anonymous_max_duration": 8 * oneDay},
			{"user_max_duration": oneDay - 1}, {"admin_max_duration": nil}, {"user_max_size": 0}, {"total_storage": -1}, {"anonymous_upload_limit": 0},
			{"blocked_types": nil}, {"blocked_types": []string{"a b"}}, {"unknown": 1}, {"user_max_size": "10"},
		} {
			admin.call(t, "PATCH", "/v1/admin/settings", change).want(t, 422, "validation_failed")
		}
		admin.settings(t, object{"user_max_size": nil, "anonymous_max_size": 10, "blocked_types": []string{"exe", ".EXE", "image/PNG"}, "registration_mode": "open"})
		answer := admin.call(t, "GET", "/v1/admin/settings", nil).must(t, http.StatusOK)
		types, _ := answer.get(t, "data.blocked_types").([]any)
		if !slices.Equal(types, []any{"exe", "image/png"}) {
			t.Errorf("blocked_types = %v; want them in lowercase, once", types)
		}
		public := visitor.call(t, "GET", "/v1/config", nil).must(t, http.StatusOK)
		if public.text(t, "data.registration_mode") != "open" || public.number(t, "data.limits.anonymous.max_size") != 10 || public.get(t, "data.limits.user.max_size") != nil {
			t.Errorf("config = %s; want the new settings", public.body)
		}
		if public.number(t, "data.upload.part_size") != partSize || public.number(t, "data.upload.parallel_parts") != 4 {
			t.Errorf("config = %s; want the part size of the server", public.body)
		}
	})
}
