//go:build e2e

package e2e

import (
	"bytes"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/retouching/dxd/v2/test/authtest"
)

const (
	window = `[...document.querySelectorAll("dialog h2")].at(-1)?.textContent ?? "no window"`
	shown  = `document.querySelector("dialog pre")?.textContent`
	// example is the text of the example of the page of the API
	example = `document.querySelector("main pre").textContent`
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
		command := browser.evaluate(t, example)
		photo, video := []byte("a photo"), bytes.Repeat([]byte("a video"), partSize/7+1000)
		sent := runExample(t, command, key, "sh", "example.sh", "photo.png", photo)
		browser.press(t, "JavaScript")
		browser.wait(t, "the page shows the example in JavaScript", example+`.includes("await fetch(")`, "true")
		again := runExample(t, browser.evaluate(t, example), key, "node", "example.mjs", "photo.png", photo)
		large := runExample(t, browser.evaluate(t, `[...document.querySelectorAll("main pre")].at(-1).textContent`), key, "node", "example.mjs", "video.mp4", video)
		member.wantFile(t, sent, photo)
		member.wantFile(t, again, photo)
		member.wantFile(t, large, video)
		browser.follow(t, "/account/sharex")
		browser.press(t, "Replace the key")
		browser.press(t, "Replace it")
		browser.wait(t, "the page gives a config, with a new API key", window, "Your config is ready")
		member.send(t, http.MethodPost, member.api+"/v1/uploads", key, "application/json", strings.NewReader("{}")).refused(t, http.StatusUnauthorized, "unauthenticated")
		browser.press(t, "Close")

		browser.follow(t, "/account/delete-files")
		browser.press(t, "Delete them all")
		browser.wait(t, "the files are deleted", window, "no window")
		member.wantGone(t, file.url)
		member.wantGone(t, sent)
		member.wantGone(t, again)
		member.wantGone(t, large)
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

// fileLink is the address of a file in what an example prints: the answer of the server, or this address alone.
var fileLink = regexp.MustCompile(`https?://[^\s"]+`)

// runExample runs an example of the page of the API as people do, beside the file that it sends, and returns the address of the file.
func runExample(t *testing.T, text, key, program, name, file string, content []byte) string {
	t.Helper()
	folder := t.TempDir()
	for name, content := range map[string][]byte{file: content, name: []byte(strings.ReplaceAll(text, "YOUR_API_KEY", key))} {
		if err := os.WriteFile(filepath.Join(folder, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	command := exec.CommandContext(t.Context(), program, name)
	command.Dir = folder
	output, err := command.CombinedOutput()
	url := fileLink.FindString(string(output))
	if err != nil || url == "" {
		t.Fatalf("%s: %v\n%s", name, err, output)
	}
	return url
}
