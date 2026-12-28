//go:build e2e

package e2e

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/retouching/dxd/test/authtest"
)

const (
	window = `[...document.querySelectorAll("dialog h2")].at(-1)?.textContent ?? "no window"`
	shown  = `document.querySelector("dialog pre")?.textContent`
)

// TestSettings changes everything that an account can change about itself, with the site in a browser.
func TestSettings(t *testing.T) {
	t.Parallel()
	each(t, redisSettings, func(t *testing.T, a *app) {
		browser := openChrome(t, "about:blank")
		root, member := a.open(t), a.member(t, "Issei")
		file := member.upload(t, "notes.txt", []byte("notes"), nil)
		const chosen = "the new password of Issei"
		a.secret(t, chosen)

		browser.watch(t, a.site+"/account/password")
		browser.logIn(t, member.name, userPassword)
		browser.wait(t, "the site comes back to the window of the address", window, "Change your password") // the login page has a password field too
		browser.write(t, "password", chosen)
		browser.write(t, "again", chosen)
		browser.press(t, "Change it")
		browser.write(t, "sudo", userPassword)
		browser.press(t, "Confirm")
		browser.wait(t, "the password is changed", window, "no window")
		member.call(t, "GET", "/me", nil).refused(t, http.StatusUnauthorized, "unauthenticated")

		browser.follow(t, "/account/two-factor")
		browser.press(t, "Start")
		browser.wait(t, "the page shows the secret of the app", "!!"+shown, "true")
		secret := a.secret(t, browser.evaluate(t, shown))
		browser.write(t, "code", authtest.Code(t, secret, time.Now()))
		browser.press(t, "Turn it on")
		browser.wait(t, "two-factor login is on", window, "Save your recovery codes")
		codes := strings.Fields(browser.evaluate(t, shown))
		if len(codes) != 10 {
			t.Fatalf("the page shows %d recovery codes; want 10", len(codes))
		}
		for _, code := range codes {
			a.secret(t, code)
		}
		browser.press(t, "I saved them")

		browser.addAuthenticator(t)
		browser.follow(t, "/account/passkeys")
		browser.press(t, "Add a passkey")
		browser.write(t, "name", "Chrome")
		browser.press(t, "Continue")
		browser.wait(t, "the page lists the passkey", `!!document.querySelector("[aria-label='More for Chrome']")`, "true")

		browser.follow(t, "/account")
		browser.follow(t, "/account/sharex")
		browser.press(t, "Get the config")
		browser.wait(t, "the page gives a config, with the first API key", window, "Your config is ready")
		browser.wait(t, "the link of the config has the focus", `document.activeElement.textContent`, "Download the config")
		browser.press(t, "Close")
		browser.follow(t, "/account/api-key")
		browser.press(t, "Show the key")
		browser.wait(t, "the page shows the API key", window, "Your API key")
		key := a.secret(t, browser.evaluate(t, shown))
		browser.follow(t, "/upload-api")
		browser.wait(t, "the site explains what to do with the key", title, "Upload API")
		_, command, _ := strings.Cut(browser.evaluate(t, `document.querySelector("main pre").textContent`), `curl "`)
		address, _, _ := strings.Cut(command, `"`)
		sent := member.sendWithKey(t, address, key, "screenshot.txt", []byte("screenshot"))
		member.wantFile(t, sent, []byte("screenshot"))
		browser.follow(t, "/account/sharex")
		browser.press(t, "Replace the key")
		browser.press(t, "Replace it")
		browser.wait(t, "the page gives a config, with a new API key", window, "Your config is ready")
		member.send(t, http.MethodPost, address, key, "application/json", strings.NewReader("{}")).refused(t, http.StatusUnauthorized, "unauthenticated")
		browser.press(t, "Close")

		browser.follow(t, "/account/delete-files")
		browser.press(t, "Delete them all")
		browser.wait(t, "the files are deleted", window, "no window")
		member.wantGone(t, file.url)
		member.wantGone(t, sent)
		browser.logOut(t)

		browser.press(t, "Use a passkey")
		browser.follow(t, "/account")
		browser.follow(t, "/account/delete")
		browser.press(t, "Delete it")
		browser.write(t, "sudo", codes[0])
		browser.press(t, "Confirm")
		browser.wait(t, "the account is deleted and its session is over", `location.pathname + !!document.querySelector("input[type=file]")`, "/true")
		member.login(t, chosen).refused(t, http.StatusUnauthorized, "invalid_credentials")

		admin := a.member(t, "Rias")
		id := admin.call(t, "GET", "/me", nil).must(t, http.StatusOK).text(t, "id")
		root.call(t, "PATCH", "/admin/accounts/"+id, object{"role": "admin"}).must(t, http.StatusOK)
		browser.watch(t, a.site+"/login")
		browser.logIn(t, admin.name, userPassword)
		browser.wait(t, "an admin sets up two-factor login first", title, "Two-factor login needed")
		if problems := browser.problems(t); problems != "" {
			t.Errorf("problems of the page of the account:\n%s", problems)
		}
	})
}

// sendWithKey uploads a file as ShareX does, to the address of the uploads with its options, and returns the one of the file.
func (p *person) sendWithKey(t *testing.T, address, key, name string, content []byte) string {
	t.Helper()
	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	part, err := writer.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return p.send(t, http.MethodPost, address, key, writer.FormDataContentType(), &form).must(t, http.StatusCreated).text(t, "url")
}
