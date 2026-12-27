//go:build e2e

package e2e

import (
	"net/http"
	"testing"
)

func TestAccount(t *testing.T) {
	t.Parallel()
	each(t, redisAccount, func(t *testing.T, a *app) {
		root := a.open(t)
		user, visitor := a.member(t, "issei"), a.visitor(t, "")
		user.login(t, "wrong password").refused(t, http.StatusUnauthorized, "invalid_credentials")
		user.open(t, user.call(t, "POST", "/auth/refresh", object{"refresh_token": user.refresh}).must(t, http.StatusOK))

		file := user.upload(t, "last.txt", []byte("last"), nil)
		visitor.wantFile(t, file.url, []byte("last"))
		id := user.call(t, "GET", "/me", nil).must(t, http.StatusOK).text(t, "id")
		root.call(t, "PUT", "/admin/accounts/"+id+"/ban", object{"until": nil, "delete_files": true}).must(t, http.StatusOK)
		user.call(t, "GET", "/me", nil).refused(t, http.StatusUnauthorized, "unauthenticated")
		user.login(t, userPassword).refused(t, http.StatusForbidden, "account_banned")
		visitor.wantNothing(t, file.url)
	})
}
