//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// loggedIn tells whether the page is one of the panel, which only opens with an account.
const loggedIn = `!!document.querySelector("nav[aria-label=Panel]")`

// TestLogin logs in with the site in a browser, with a password, a recovery code and a passkey.
func TestLogin(t *testing.T) {
	t.Parallel()
	each(t, redisLogin, func(t *testing.T, a *app) {
		browser := openChrome(t, "about:blank")
		a.open(t)
		member := a.member(t, "Issei")

		browser.watch(t, a.site+"/login")
		browser.logIn(t, member.name, "not the password")
		browser.wait(t, "the page refuses the password", `[...document.querySelectorAll("[role=alert]")].map((alert) => alert.textContent).join("")`, "Wrong username or password.")
		browser.write(t, "password", userPassword)
		browser.press(t, "Log in")
		browser.wait(t, "the panel opens", loggedIn, "true")
		browser.press(t, "Upload files")
		browser.wait(t, "the page takes files", `!!document.querySelector("input[type=file]")`, "true")

		content := []byte("a file of Issei")
		path := filepath.Join(t.TempDir(), "file.bin")
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		browser.choose(t, path)
		link := fmt.Sprintf(`document.querySelector("li a[href^='%s']")`, a.files[0])
		browser.wait(t, "the file is online", "!!"+link, "true")
		member.wantFile(t, browser.evaluate(t, link+".href"), content)
		if files := member.call(t, "GET", "/me/files", nil).must(t, http.StatusOK); !bytes.Contains(files.body, []byte(`"total":1}`)) {
			t.Errorf("files of the account = %s; want one", files.body)
		}

		browser.watch(t, a.site+"/files")
		browser.wait(t, "the session is still open in a new page, which lists the file", "!!"+link, "true")
		browser.evaluate(t, `indexedDB.open("dxd").onsuccess = ({ target }) => {
			target.result.transaction("session").objectStore("session").get("current").onsuccess = ({ target }) => {
				const { proofKey, sealKey, ...rest } = target.result;
				window.saved = [proofKey.privateKey.extractable, sealKey.extractable, ...Object.keys(rest).sort()].join(" ");
			};
		}`)
		browser.wait(t, "the browser keeps the session sealed", `window.saved`, "false false iv sealed")
		if got := browser.evaluate(t, `localStorage.length + sessionStorage.length + document.cookie`); got != "0" {
			t.Errorf("the page stores %q outside IndexedDB", got)
		}
		browser.logOut(t)

		browser.logIn(t, "root-account", rootPassword)
		browser.press(t, "Use a recovery code")
		browser.write(t, "code", a.codes[0])
		browser.press(t, "Log in")
		browser.wait(t, "the root account opens the panel", loggedIn, "true")
		browser.logOut(t)

		browser.addPasskey(t, member)
		browser.press(t, "Use a passkey")
		browser.wait(t, "the passkey opens the account", loggedIn, "true")
		browser.press(t, "Upload files")
		browser.wait(t, "the home page opens", `!!document.querySelector("input[type=file]")`, "true")
		browser.press(t, "Log out")
		browser.wait(t, "the home page stays, without the account", `document.activeElement.textContent + !!document.querySelector("input[type=file]")`, "Log intrue")
		if problems := browser.problems(t); problems != "" {
			t.Errorf("problems of the login page:\n%s", problems)
		}
	})
}

// TestRegister creates an account with the site in a browser, from the link of an invite. The code of this invite, typed by hand, then no longer works.
func TestRegister(t *testing.T) {
	t.Parallel()
	each(t, redisRegister, func(t *testing.T, a *app) {
		browser := openChrome(t, "about:blank")
		root := a.open(t)
		root.call(t, "PATCH", "/admin/settings", object{"registration_mode": "invite"}).must(t, http.StatusOK)
		var invites struct {
			Data []struct {
				URL string `json:"url"`
			} `json:"data"`
		}
		if err := json.Unmarshal(root.call(t, "POST", "/admin/invites", object{"count": 1}).must(t, http.StatusCreated).body, &invites); err != nil {
			t.Fatal(err)
		}
		link := invites.Data[0].URL
		_, code, _ := strings.Cut(link, "#")
		a.secret(t, code)

		browser.watch(t, link)
		browser.register(t, "Kiba")
		browser.wait(t, "the new account opens the panel", loggedIn, "true")
		browser.logOut(t)

		browser.watch(t, a.site)
		browser.wait(t, "the site links to the registration", `!!document.querySelector("nav a[href$='/register']")`, "true")
		browser.watch(t, a.site+"/register")
		browser.write(t, "invite", code)
		browser.register(t, "Issei")
		browser.wait(t, "the invite works once", `document.querySelector("[aria-invalid=true]")?.name`, "invite")
		if problems := browser.problems(t); problems != "" {
			t.Errorf("problems of the registration page:\n%s", problems)
		}
	})
}

// TestReset gives a new password to an account with the site in a browser, from the link of an admin.
func TestReset(t *testing.T) {
	t.Parallel()
	each(t, redisReset, func(t *testing.T, a *app) {
		browser := openChrome(t, "about:blank")
		root, member := a.open(t), a.member(t, "Issei")
		id := member.call(t, "GET", "/me", nil).must(t, http.StatusOK).text(t, "id")
		link := root.call(t, "POST", "/admin/accounts/"+id+"/password-reset", nil).must(t, http.StatusCreated).text(t, "url")
		_, code, _ := strings.Cut(link, "#")
		a.secret(t, code)
		const chosen = "the new password of Issei"
		a.secret(t, chosen)

		browser.watch(t, a.site+"/login")
		browser.logIn(t, member.name, userPassword)
		browser.wait(t, "the panel opens", loggedIn, "true")

		browser.watch(t, link)
		browser.reset(t, chosen)
		browser.wait(t, "the password is changed", `document.querySelector("h1")?.textContent`, "Your password is changed")
		browser.press(t, "Log in")
		browser.logIn(t, member.name, chosen) // the reset closed the session of this browser
		browser.wait(t, "the new password opens the account", loggedIn, "true")

		browser.watch(t, link)
		browser.reset(t, chosen)
		browser.wait(t, "the link works once", `document.querySelector("h1")?.textContent`, "This reset link does not work")
		if problems := browser.problems(t); problems != "" {
			t.Errorf("problems of the page of a reset link:\n%s", problems)
		}
	})
}

func (c *chrome) reset(t *testing.T, password string) {
	t.Helper()
	c.write(t, "password", password)
	c.write(t, "again", password)
	c.press(t, "Change the password")
}

func (c *chrome) register(t *testing.T, name string) {
	t.Helper()
	c.write(t, "username", name)
	c.write(t, "password", userPassword)
	c.write(t, "again", userPassword)
	c.press(t, "Create the account")
}

func (c *chrome) logIn(t *testing.T, name, password string) {
	t.Helper()
	c.write(t, "username", name)
	c.write(t, "password", password)
	c.press(t, "Log in")
}

// logOut closes the session with the panel, which leads to the login page.
func (c *chrome) logOut(t *testing.T) {
	t.Helper()
	c.press(t, "Log out")
	c.wait(t, "the login page opens", `!!document.querySelector("input[name=username]")`, "true")
}

// addAuthenticator gives Chrome an authenticator that accepts everything.
func (c *chrome) addAuthenticator(t *testing.T) {
	t.Helper()
	c.call(t, "WebAuthn.enable", nil, nil)
	c.call(t, "WebAuthn.addVirtualAuthenticator", map[string]any{"options": map[string]any{
		"protocol": "ctap2", "transport": "internal", "hasResidentKey": true, "hasUserVerification": true, "isUserVerified": true,
	}}, nil)
}

// addPasskey makes a passkey with an authenticator of Chrome, for the account of somebody. The page must be one of the site.
func (c *chrome) addPasskey(t *testing.T, owner *person) {
	t.Helper()
	c.addAuthenticator(t)
	owner.call(t, "POST", "/auth/sudo", object{"password": userPassword}).must(t, http.StatusOK)
	answer := owner.call(t, "POST", "/me/passkeys/options", nil).must(t, http.StatusOK)
	options, err := json.Marshal(answer.data(t)["options"])
	if err != nil {
		t.Fatal(err)
	}
	c.evaluate(t, fmt.Sprintf(`navigator.credentials
		.create({ publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(%s.publicKey) })
		.then((made) => { window.made = JSON.stringify(made); }) && true`, options))
	c.wait(t, "Chrome makes a passkey", `!!window.made`, "true")
	owner.call(t, "POST", "/me/passkeys", object{
		"challenge_token": answer.text(t, "challenge_token"), "name": "Chrome", "credential": json.RawMessage(c.evaluate(t, `window.made`)),
	}).must(t, http.StatusCreated)
}
