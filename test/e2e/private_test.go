//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/retouching/dxd.moe/test/waittest"
)

func TestPrivateFile(t *testing.T) {
	t.Parallel()
	each(t, redisPrivate, func(t *testing.T, a *app) {
		a.open(t)
		visitor := a.visitor(t, "")
		visitor.token = visitor.secret(t, visitor.call(t, "POST", "/auth/anonymous", nil).must(t, http.StatusCreated).text(t, "access_token"))
		file := visitor.upload(t, "private.txt", []byte("private"), object{"visibility": "private", "password": filePassword})
		if file.url != a.private+file.id {
			t.Errorf("url = %q; want %s", file.url, a.private+file.id)
		}
		visitor.wantLocked(t, file.id, a.files[0]+file.id+".txt")
		info := visitor.call(t, "GET", "/files/"+file.id, nil).must(t, http.StatusOK)
		if info.text(t, "name") != "private.txt" || info.text(t, "url") != file.url {
			t.Errorf("file = %s; want its name and its link", info.body)
		}
		visitor.call(t, "POST", "/files/"+file.id+"/token", object{"password": "wrong password"}).refused(t, http.StatusForbidden, "file_password_wrong")
		opened := visitor.call(t, "POST", "/files/"+file.id+"/token", object{"password": filePassword}).must(t, http.StatusOK)
		visitor.secret(t, opened.text(t, "token"))
		visitor.wantFile(t, opened.text(t, "url"), []byte("private"))

		visitor.call(t, "POST", "/deletions", object{"code": file.code}).must(t, http.StatusOK)
		visitor.call(t, "GET", "/files/"+file.id, nil).refused(t, http.StatusNotFound, "not_found")
		visitor.wantNothing(t, a.files[0]+file.id+".txt")
	})
}

// TestPrivatePage types the password of a file in a browser.
func TestPrivatePage(t *testing.T) {
	t.Parallel()
	each(t, redisPrivatePage, func(t *testing.T, a *app) {
		a.open(t)
		user := a.member(t, "issei")
		file := user.upload(t, "été.txt", []byte("private"), object{"visibility": "private", "password": filePassword})
		browser := openChrome(t, a.files[0]+file.id+".txt") // leads to the page
		wait := func(what, script, want string) {
			t.Helper()
			got := ""
			waittest.Until(t, what, func() bool {
				got = browser.evaluate(t, script)
				return got == want
			})
		}
		wait("the page has the name", `document.querySelector("h1")?.textContent`, "été.txt")
		for script, want := range map[string]string{
			`location.href`: file.url, `document.title`: "été.txt", `document.getElementById("details").textContent`: "7 bytes, text/plain",
			`getComputedStyle(document.querySelector("main")).maxWidth`: "512px", `document.getElementById("links").checkVisibility()`: "false",
			`document.activeElement.id`: "password",
		} {
			if got := browser.evaluate(t, script); got != want {
				t.Errorf("%s = %q; want %q", script, got, want)
			}
		}
		submit := func(password string) {
			browser.evaluate(t, fmt.Sprintf(`document.getElementById("password").value = %q; document.getElementById("unlock").click()`, password))
		}
		submit("wrong password")
		wait("the password is refused", `document.getElementById("message").textContent`, "Wrong password")
		submit(filePassword)
		wait("the links are there", `document.getElementById("links").checkVisibility() && !document.getElementById("form").checkVisibility()`, "true")
		link, err := url.Parse(browser.evaluate(t, `document.getElementById("open").href`))
		if err != nil {
			t.Fatal(err)
		}
		user.secret(t, link.Query().Get("token"))
		user.wantFile(t, link.String(), []byte("private"))
		saved := user.get(t, browser.evaluate(t, `document.getElementById("download").href`)).must(t, http.StatusOK)
		if got := saved.header.Get("Content-Disposition"); !strings.HasPrefix(got, "attachment") {
			t.Errorf("Content-Disposition of the download link = %q; want an attachment", got)
		}

		// The same page opens a file that became public, and says when a file is gone.
		direct := user.call(t, "POST", "/files/"+file.id+"/password/remove", object{"password": filePassword}).must(t, http.StatusOK).text(t, "url")
		browser.evaluate(t, `location.reload()`)
		wait("the file is public", `document.getElementById("message")?.textContent`, "This file is public.")
		if got := browser.evaluate(t, `document.getElementById("open").href`); got != direct {
			t.Errorf("link = %q; want %q", got, direct)
		}
		user.call(t, "DELETE", "/files/"+file.id, nil).must(t, http.StatusOK)
		browser.evaluate(t, `location.reload()`)
		wait("the file is gone", `document.getElementById("message")?.textContent`, "File not found")
	})
}
