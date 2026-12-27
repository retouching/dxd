//go:build e2e

package e2e

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"testing"

	"github.com/retouching/dxd.moe/test/waittest"
)

const (
	title = `document.querySelector("h1")?.textContent`
	// links lists what the rows of the page open. Files of the same second have no order, so it sorts them.
	links = `[...document.querySelectorAll("main ul[aria-label] a[title]")].map((link) => link.title).sort().join(", ")`
)

// pick chooses an action in the menu of a row.
func (c *chrome) pick(t *testing.T, row, action string) {
	t.Helper()
	c.press(t, "More for "+row)
	c.press(t, action)
}

// TestPanel manages files and an album with the site in a browser, then opens the link of the album.
func TestPanel(t *testing.T) {
	t.Parallel()
	each(t, redisPanel, func(t *testing.T, a *app) {
		browser := openChrome(t, "about:blank")
		a.open(t)
		member := a.member(t, "Issei")
		a.secret(t, albumPassword)
		var picture bytes.Buffer
		if err := png.Encode(&picture, image.NewGray(image.Rect(0, 0, 40, 40))); err != nil {
			t.Fatal(err)
		}
		member.upload(t, "notes.txt", []byte("notes"), nil)
		member.upload(t, "old name.png", picture.Bytes(), nil)
		member.wantThumbnail(t)

		browser.watch(t, a.site+"/login")
		browser.logIn(t, member.name, userPassword)
		browser.wait(t, "the panel lists the files", links, "notes.txt, old name.png")
		browser.wait(t, "the page shows the thumbnail", `document.querySelector("main ul[aria-label] img")?.naturalWidth > 0`, "true")
		browser.pick(t, "old name.png", "Rename")
		browser.wait(t, "the window has its address", `/\/files\/rename\/\w+$/.test(location.pathname) && !!document.querySelector("dialog")`, "true")
		browser.evaluate(t, `history.back()`)
		browser.wait(t, "the Back button closes the window", `document.querySelector("dialog") === null && document.activeElement.ariaLabel`, "More for old name.png")
		browser.pick(t, "old name.png", "Rename")
		browser.write(t, "name", "été.png")
		browser.press(t, "Rename")
		browser.wait(t, "the file has its new name", links, "notes.txt, été.png")

		browser.pick(t, "été.png", "Add to an album")
		browser.press(t, "Create an album")
		browser.write(t, "name", "Summer")
		browser.press(t, "Create")
		browser.wait(t, "the file is in the album", `document.querySelector("dialog") === null`, "true")
		browser.press(t, "Albums1") // the name of the entry, then its number
		browser.pick(t, "Summer", "Add a password")
		browser.write(t, "password", albumPassword)
		browser.press(t, "Add the password")
		browser.wait(t, "the album is private", `document.querySelector("dialog") === null`, "true")
		browser.press(t, "Summer")
		browser.wait(t, "the album lists its file", title+" + "+`": " + `+links, "Summer: été.png")

		albums := member.call(t, "GET", "/me/albums", nil).must(t, http.StatusOK)
		id := browser.evaluate(t, `location.pathname.split("/").at(-1)`)
		if !bytes.Contains(albums.body, fmt.Appendf(nil, `"url":"%s/album/%s"`, a.site, id)) {
			t.Errorf("albums = %s; want the link of %s", albums.body, id)
		}
		if problems := browser.problems(t); problems != "" {
			t.Errorf("problems of the panel:\n%s", problems)
		}
		browser.logOut(t)

		browser.watch(t, a.site+"/album/"+id)
		browser.write(t, "password", albumPassword)
		browser.press(t, "Open the album")
		browser.wait(t, "a visitor sees the files", title+" + "+`": " + `+links, "Summer: été.png")
		browser.wait(t, "the album shows the thumbnail", `document.querySelector("main ul[aria-label] img")?.naturalWidth > 0`, "true")
		member.wantFile(t, browser.evaluate(t, `document.querySelector("main ul[aria-label] a").href`), picture.Bytes())
		if problems := browser.problems(t); problems != "" {
			t.Errorf("problems of the page of the album:\n%s", problems)
		}

		browser.watch(t, a.site+"/login")
		browser.logIn(t, member.name, userPassword)
		browser.pick(t, "notes.txt", "Delete")
		browser.press(t, "Delete")
		browser.wait(t, "the file is gone", links, "été.png")
	})
}

// wantThumbnail waits until a file of somebody has its thumbnail.
func (p *person) wantThumbnail(t *testing.T) {
	t.Helper()
	waittest.Until(t, "the server makes the thumbnail", func() bool {
		return bytes.Contains(p.call(t, "GET", "/me/files", nil).body, []byte(`"thumbnail_state":"ready"`))
	})
}
