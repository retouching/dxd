//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestPrivateFile(t *testing.T) {
	t.Parallel()
	each(t, redisPrivate, func(t *testing.T, a *app) {
		a.open(t)
		visitor := a.visitor(t, "")
		visitor.token = visitor.openAnonymous(t)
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
		browser := openChrome(t, "about:blank")
		browser.watch(t, a.files[0]+file.id+".txt") // leads to the page
		link := func(name string) string {
			return fmt.Sprintf(`[...document.querySelectorAll("a")].find((link) => link.textContent === %q)?.href`, name)
		}
		browser.wait(t, "the page has the name", `document.querySelector("h1")?.textContent`, "été.txt")
		for script, want := range map[string]string{
			`location.href`: file.url, `document.title`: "été.txt", `document.querySelector("section p").textContent`: "7 bytes, text/plain",
			`getComputedStyle(document.querySelector("section")).borderTopWidth`: "2px", `!!` + link("Open"): "false", link("Home"): a.site + "/",
			`document.activeElement.name`: "password", `localStorage.length + sessionStorage.length + document.cookie`: "0",
		} {
			if got := browser.evaluate(t, script); got != want {
				t.Errorf("%s = %q; want %q", script, got, want)
			}
		}
		browser.wait(t, "the mascot is there", `[...document.images].length > 0 && [...document.images].every((image) => image.naturalWidth > 0)`, "true")
		browser.write(t, "password", "wrong password")
		browser.press(t, "Unlock")
		browser.wait(t, "the password is refused", `[...document.querySelectorAll("[role=alert]")].at(-1)?.textContent`, "This password is wrong.")
		browser.write(t, "password", filePassword)
		browser.press(t, "Unlock")
		browser.wait(t, "the links are there", `!!`+link("Open")+` && !document.querySelector("form")`, "true")
		opened := browser.evaluate(t, link("Open"))
		address, err := url.Parse(opened)
		if err != nil {
			t.Fatal(err)
		}
		user.secret(t, address.Query().Get("token"))
		user.wantFile(t, opened, []byte("private"))
		saved := user.get(t, browser.evaluate(t, link("Download"))).must(t, http.StatusOK)
		if got := saved.header.Get("Content-Disposition"); !strings.HasPrefix(got, "attachment") {
			t.Errorf("Content-Disposition of the download link = %q; want an attachment", got)
		}
		if problems := browser.problems(t); problems != "" {
			t.Errorf("problems of the page:\n%s", problems)
		}

		// The same page opens a file that became public, and says when a file is gone.
		direct := user.call(t, "POST", "/files/"+file.id+"/password/remove", object{"password": filePassword}).must(t, http.StatusOK).text(t, "url")
		browser.evaluate(t, `location.reload()`)
		browser.wait(t, "the file is public", link("Open"), direct)
		user.call(t, "DELETE", "/files/"+file.id, nil).must(t, http.StatusOK)
		browser.evaluate(t, `location.reload()`)
		browser.wait(t, "the file is gone", `document.querySelector("h1")?.textContent`, "This file does not exist")
	})
}
