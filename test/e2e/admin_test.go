//go:build e2e

package e2e

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const (
	body = `document.querySelector("main").textContent`
	said = `document.body.textContent.includes(%q)` // the panel says what an action did
)

// TestAdmin manages the site with its pages for admins in a browser.
func TestAdmin(t *testing.T) {
	t.Parallel()
	each(t, redisAdmin, func(t *testing.T, a *app) {
		browser := openChrome(t, "about:blank")
		root := a.open(t)
		member, other := a.member(t, "Issei"), a.member(t, "Asia")

		browser.watch(t, a.site+"/admin/accounts")
		browser.logIn(t, "root-account", rootPassword)
		browser.press(t, "Use a recovery code")
		browser.write(t, "code", a.codes[0])
		browser.press(t, "Log in")
		browser.wait(t, "the panel comes back to the accounts", title+` + `+loggedIn, "Accountstrue") // the login page also has a link to create an account
		browser.manageAccounts(t, a, member)
		browser.manageContent(t, root, other)
		browser.manageSettings(t, a, other)
		browser.manageAddresses(t, a)
		browser.manageStorages(t, a, other)
		browser.follow(t, "/admin")
		browser.wait(t, "the overview counts the accounts", `/4 accounts, 0 with blocked uploads and 0 banned/.test(`+body+`)`, "true")
		browser.managePages(t)

		if problems := browser.problems(t); problems != "" {
			t.Errorf("problems of the pages of admins:\n%s", problems)
		}
		browser.watch(t, a.site+"/faq")
		browser.wait(t, "a visitor reads the page", title+` + ": " + document.querySelector("main h2")?.textContent`, "FAQ: Who can upload?")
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

// manageContent finds the files of one account among the ones of everyone, then deletes one.
func (c *chrome) manageContent(t *testing.T, root, owner *person) {
	t.Helper()
	root.upload(t, "rules.txt", []byte("rules"), nil)
	file := owner.upload(t, "notes.txt", []byte("notes"), nil)
	c.follow(t, "/admin/files")
	c.wait(t, "the list has the files of everyone", links, "notes.txt, rules.txt")
	c.press(t, "Filter by account")
	c.click(t, "the account in the window", fmt.Sprintf(`[...document.querySelectorAll("dialog li a")].find((link) => link.textContent.startsWith(%q))`, owner.name))
	c.wait(t, "the page of the account lists its files", title+` + ": " + `+links, owner.name+": notes.txt")
	c.press(t, "Albums0")
	c.wait(t, "the account has no album", `/This account has no album yet/.test(`+body+`)`, "true")
	c.press(t, "Files1")
	c.pick(t, "notes.txt", "Delete")
	c.press(t, "Delete")
	c.wait(t, "the account has no file", `/This account has no file yet/.test(`+body+`)`, "true")
	owner.wantGone(t, file.url)
	c.follow(t, "/admin/files")
	c.wait(t, "the file of somebody else stays", links, "rules.txt")
}

// manageSettings limits the storage of users, changes the blocked types and closes the registration to people without an invite. It then creates two invites and revokes one.
func (c *chrome) manageSettings(t *testing.T, a *app, member *person) {
	t.Helper()
	c.follow(t, "/admin/settings")
	c.take(t, "With an invite")
	c.write(t, "user_storage", "2")
	c.press(t, "Remove bat")
	c.write(t, "blocked_types", ".APK")
	c.press(t, "Save")
	c.wait(t, "the settings are saved", fmt.Sprintf(said, "The settings are saved."), "true")
	if got := member.call(t, "GET", "/me", nil).must(t, http.StatusOK).body; !bytes.Contains(got, []byte(`"limit":2000000`)) {
		t.Errorf("account = %s; want 2 MB of storage", got)
	}
	member.upload(t, "run.bat", []byte("echo"), nil)
	member.call(t, "POST", "/uploads", object{"name": "game.apk", "size": 1, "visibility": "public", "duration": oneDay}).refused(t, http.StatusUnprocessableEntity, "file_type_blocked")

	c.follow(t, "/admin/invites")
	c.press(t, "Create invites")
	c.write(t, "count", "2")
	c.press(t, "Create")
	c.wait(t, "the page shows the invites", window, "2 invites are ready")
	invites := strings.Fields(c.evaluate(t, shown))
	c.press(t, "Close")
	c.click(t, "the button that revokes an invite", `document.querySelector("main a[href*='/revoke/']")`)
	c.press(t, "Revoke")
	c.wait(t, "the invite is revoked", window, "no window")
	created := 0
	for _, invite := range invites {
		_, code, _ := strings.Cut(invite, "#")
		answer := member.visit(t, "/auth/register", object{"username": "Akeno", "password": userPassword, "invite": a.secret(t, code)})
		if answer.status == http.StatusCreated {
			created++
		}
	}
	if len(invites) != 2 || created != 1 {
		t.Errorf("%d of %d invites create an account; want 1 of 2", created, len(invites))
	}
}

// manageAddresses blocks the address of the test, then lets it upload again.
func (c *chrome) manageAddresses(t *testing.T, a *app) {
	t.Helper()
	visitor := a.visitor(t, "")
	file := object{"name": "a.txt", "size": 1, "visibility": "public", "duration": oneDay}
	c.follow(t, "/admin/blocks")
	c.press(t, "Block an address")
	c.write(t, "range", "127.0.0.1")
	c.press(t, "Block")
	c.wait(t, "the address is blocked", window, "no window")
	visitor.visit(t, "/uploads", file).refused(t, http.StatusForbidden, "upload_blocked")
	c.click(t, "the button that unblocks the address", `document.querySelector("main a[href*='/remove/']")`)
	c.press(t, "Unblock")
	c.wait(t, "no address is blocked", `/No address is blocked/.test(`+body+`)`, "true")
	visitor.visit(t, "/uploads", file).must(t, http.StatusCreated)
}

// manageStorages turns the first storage off, so new files go to the second one if there is one, then turns it on again.
func (c *chrome) manageStorages(t *testing.T, a *app, member *person) {
	t.Helper()
	c.follow(t, "/admin/storages")
	c.press(t, "Turn off: main")
	if len(a.files) == 1 {
		c.wait(t, "the page warns that nobody can upload", `/Every storage is off/.test(`+body+`)`, "true")
	} else {
		c.wait(t, "the storage is off", fmt.Sprintf(said, "main takes no new file."), "true")
		if file := member.upload(t, "b.txt", []byte("second"), nil); !strings.HasPrefix(file.url, a.files[1]) {
			t.Errorf("url = %q; want it to start with %s", file.url, a.files[1])
		}
	}
	c.press(t, "Turn on: main")
	c.wait(t, "the storage is on", fmt.Sprintf(said, "main takes new files."), "true")
	if file := member.upload(t, "c.txt", []byte("first"), nil); !strings.HasPrefix(file.url, a.files[0]+file.id) {
		t.Errorf("url = %q; want it to start with %s", file.url, a.files[0])
	}
}

// managePages writes the FAQ of the site and puts it online.
func (c *chrome) managePages(t *testing.T) {
	t.Helper()
	c.follow(t, "/admin/pages")
	c.press(t, "Edit: FAQ")
	c.click(t, "the box that puts the page online", `document.querySelector("main input[type=checkbox]")`)
	c.write(t, "content", "# Who can upload?\n\nEveryone.")
	c.press(t, "Save")
	c.wait(t, "the page is online", fmt.Sprintf(said, "FAQ is online."), "true")
}
