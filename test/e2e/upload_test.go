//go:build e2e

package e2e

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// TestUpload stops the server in the middle of an upload, then deletes files.
func TestUpload(t *testing.T) {
	t.Parallel()
	each(t, redisUpload, func(t *testing.T, a *app) {
		a.open(t)
		user, visitor := a.member(t, "issei"), a.visitor(t, "")
		small := user.upload(t, "hello.txt", []byte("hello"), object{"duration": nil})
		visitor.wantFile(t, small.url, []byte("hello"))

		content := make([]byte, 2*partSize+1234)
		_, _ = rand.Read(content)
		upload := user.begin(t, "large.bin", content, nil)
		upload.part(t, 1)
		upload.part(t, 3)
		a.stop(t)
		a.start(t)
		status := upload.send(t, http.MethodGet, upload.url(""), upload.token, "", http.NoBody).must(t, http.StatusOK)
		if parts := fmt.Sprint(status.data(t)["parts"]); parts != "[1 3]" {
			t.Fatalf("parts after the restart = %s; want [1 3]", parts)
		}
		upload.part(t, 2)
		large := upload.complete(t)
		visitor.wantFile(t, large.url, content)

		user.call(t, "DELETE", "/files/"+small.id, nil).must(t, http.StatusNoContent)
		visitor.wantNothing(t, small.url)
		visitor.wantFile(t, large.url, content)
		user.call(t, "POST", "/auth/sudo", object{"password": userPassword}).must(t, http.StatusOK)
		user.call(t, "DELETE", "/me/files", nil).must(t, http.StatusNoContent)
		visitor.wantNothing(t, large.url)
	})
}

func TestShareX(t *testing.T) {
	t.Parallel()
	each(t, redisShareX, func(t *testing.T, a *app) {
		a.open(t)
		user := a.member(t, "issei")
		user.call(t, "POST", "/auth/sudo", object{"password": userPassword}).must(t, http.StatusOK)
		key := user.secret(t, user.call(t, "POST", "/me/api-key", nil).must(t, http.StatusCreated).text(t, "api_key"))
		content := make([]byte, 1000)
		_, _ = rand.Read(content)
		form := "--limit\r\nContent-Disposition: form-data; name=\"file\"; filename=\"screen.png\"\r\n\r\n" + string(content) + "\r\n--limit--\r\n"
		answer := user.send(t, http.MethodPost, a.site+"/api/v1/sharex?duration=86400", key, "multipart/form-data; boundary=limit", strings.NewReader(form))
		user.wantFile(t, answer.must(t, http.StatusCreated).text(t, "url"), content)
	})
}
