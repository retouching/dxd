//go:build e2e

package e2e

import (
	"net/http"
	"strings"
	"testing"
)

func TestPrivateFile(t *testing.T) {
	t.Parallel()
	each(t, redisPrivate, func(t *testing.T, a *app) {
		a.open(t)
		visitor := a.visitor(t, "")
		visitor.token = visitor.secret(t, visitor.call(t, "POST", "/auth/anonymous", nil).must(t, http.StatusCreated).text(t, "access_token"))
		file := visitor.upload(t, "private.txt", []byte("private"), object{"visibility": "private", "password": filePassword})
		visitor.get(t, file.url).must(t, http.StatusUnauthorized)
		unlock := func(password string) *reply {
			body := strings.NewReader(`{"password": "` + password + `"}`)
			return visitor.send(t, http.MethodPost, file.url+"/token", "", "application/json", body)
		}
		unlock("wrong password").refused(t, http.StatusForbidden, "file_password_wrong")
		token := visitor.secret(t, unlock(filePassword).must(t, http.StatusOK).text(t, "token"))
		visitor.wantFile(t, file.url+"?token="+token, []byte("private"))

		visitor.call(t, "POST", "/deletions", object{"code": file.code}).must(t, http.StatusNoContent)
		visitor.wantNothing(t, file.url)
	})
}
