//go:build e2e

package e2e

import (
	"net/http"
	"strings"
	"testing"
)

const body = `document.querySelector("main").textContent`

// TestAdmin manages the site with its pages for admins in a browser.
func TestAdmin(t *testing.T) {
	t.Parallel()
	each(t, redisAdmin, func(t *testing.T, a *app) {
		browser := openChrome(t, "about:blank")
		a.open(t)
		member := a.member(t, "Issei")

		browser.watch(t, a.site+"/admin/accounts")
		browser.logIn(t, "root-account", rootPassword)
		browser.press(t, "Use a recovery code")
		browser.write(t, "code", a.codes[0])
		browser.press(t, "Log in")
		browser.wait(t, "the panel comes back to the accounts", title+` + `+loggedIn, "Accountstrue") // the login page also has a link to create an account
		browser.manageAccounts(t, a, member)

		if problems := browser.problems(t); problems != "" {
			t.Errorf("problems of the pages of admins:\n%s", problems)
		}
	})
}

// manageAccounts creates an account, then blocks, resets, bans and deletes another one.
func (c *chrome) manageAccounts(t *testing.T, a *app, member *person) {
	t.Helper()
	c.press(t, "Create an account")
	c.write(t, "username", "Kiba")
	c.write(t, "password", userPassword)
	c.write(t, "again", userPassword)
	c.write(t, "storage", "1500") // in MB
	c.press(t, "Create")
	c.write(t, "sudo", a.codes[1])
	c.press(t, "Confirm")
	c.wait(t, "the page of the new account opens", title, "Kiba")
	c.wait(t, "the account has its storage", `/0 bytes of 1.5 GB used/.test(`+body+`)`, "true")
	a.visitor(t, "Kiba").login(t, userPassword).must(t, http.StatusOK)

	c.follow(t, "/admin/accounts")
	c.pick(t, member.name, "Block uploads")
	c.press(t, "Block")
	c.wait(t, "the uploads are blocked", window, "no window")
	member.call(t, "POST", "/uploads", object{"name": "a.txt", "size": 1, "visibility": "public", "duration": oneDay}).refused(t, http.StatusForbidden, "upload_blocked")
	c.press(t, "Reset")
	c.press(t, "Create")
	c.wait(t, "the page shows the reset link", window, "The reset link is ready")
	_, code, _ := strings.Cut(c.evaluate(t, shown), "#")
	const chosen = "the new password of Issei"
	a.secret(t, chosen)
	member.visit(t, "/auth/password-reset", object{"code": a.secret(t, code), "password": chosen}).must(t, http.StatusOK)
	c.press(t, "Close")
	c.press(t, "Ban")
	c.press(t, "Ban")
	c.wait(t, "the account is banned", `/Banned until/.test(`+body+`)`, "true")
	member.login(t, chosen).refused(t, http.StatusForbidden, "account_banned")
	c.wait(t, "no window is open", window, "no window")
	c.click(t, "the button that deletes the account", `document.querySelector("a[href$='/delete']")`)
	c.press(t, "Delete it")
	c.wait(t, "the list comes back without the account", title+` + /Issei/.test(`+body+`)`, "Accountsfalse")
	member.login(t, chosen).refused(t, http.StatusUnauthorized, "invalid_credentials")
}
