//go:build e2e

package e2e

import (
	"crypto/rand"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/retouching/dxd/v2/web"
)

// needSite fails when dxd was built before the site.
func needSite(t *testing.T, a *app, visitor *person) {
	t.Helper()
	if visitor.get(t, a.site+"/").status == http.StatusNotFound {
		t.Fatal("dxd was built without the site: run pnpm build in web/ first")
	}
}

// TestSite uploads a file with the site in a browser, then deletes it with its deletion link.
func TestSite(t *testing.T) {
	t.Parallel()
	each(t, redisSite, func(t *testing.T, a *app) {
		browser := openChrome(t, "about:blank")
		a.open(t)
		visitor := a.visitor(t, "")
		needSite(t, a, visitor)
		content := make([]byte, partSize+1234)
		_, _ = rand.Read(content)
		path := filepath.Join(t.TempDir(), "vidéo.bin")
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}

		browser.watch(t, a.site)
		browser.wait(t, "the page takes files", `!!document.querySelector("input[type=file]")`, "true")
		browser.choose(t, path)
		browser.wait(t, "the file is online", `!!document.querySelector("li a[href*='/delete#']")`, "true")
		for script, want := range map[string]string{
			`document.querySelector("li p").textContent.startsWith("vidéo.bin")`: "true",
			`[...document.querySelectorAll("[role=status]")].at(-1).textContent`: "1 file is online",
			`[...document.images].every((image) => image.naturalWidth > 0)`:      "true",
			`[...document.fonts].some((font) => font.status === "loaded")`:       "true",
			`localStorage.length + sessionStorage.length + document.cookie`:      "0",
		} {
			if got := browser.evaluate(t, script); got != want {
				t.Errorf("%s = %q; want %q", script, got, want)
			}
		}
		url := browser.evaluate(t, `document.querySelector("li a").href`)
		if !strings.HasPrefix(url, a.files[0]) {
			t.Errorf("link = %q; want one that starts with %s", url, a.files[0])
		}
		visitor.wantFile(t, url, content)

		deletion := browser.evaluate(t, `document.querySelector("li a[href*='/delete#']").href`)
		page, code, _ := strings.Cut(deletion, "#")
		a.secret(t, code)
		if page != a.site+"/delete" {
			t.Errorf("deletion page = %q; want %s/delete", page, a.site)
		}
		if problems := browser.problems(t); problems != "" {
			t.Errorf("problems of the home page:\n%s", problems)
		}
		browser.watch(t, deletion)
		browser.wait(t, "the page asks for a confirmation", `document.querySelector("h2")?.textContent`, "Delete this file?")
		visitor.wantFile(t, url, content)
		browser.evaluate(t, `document.querySelector("section button").click()`)
		browser.wait(t, "the file is deleted", `document.querySelector("h2")?.textContent`, "The file is deleted")
		visitor.wantNothing(t, url)

		browser.evaluate(t, fmt.Sprintf(`location.href = %q`, a.site+"/no/such/page?scene=trail&mascot=xenovia"))
		browser.wait(t, "the page says that the address does not exist", `document.querySelector("h1")?.textContent`, "404: there is no page at this address")
		browser.wait(t, "the mascot is still", `document.getAnimations().length`, "0")
		if browser.evaluate(t, `(() => {
			const figure = [...document.images].at(-1);
			const stage = figure.parentElement.getBoundingClientRect();
			return document.elementsFromPoint(stage.left - 8, stage.bottom - 8).includes(figure);
		})()`) != "false" {
			t.Error("the mascot gets out of its window")
		}
		if problems := browser.problems(t); problems != "" {
			t.Errorf("problems of the last page:\n%s", problems)
		}

		browser.call(t, "Emulation.setDeviceMetricsOverride", map[string]any{"width": 320, "height": 640, "deviceScaleFactor": 1, "mobile": true}, nil)
		browser.watch(t, a.site+"/upload-api")
		browser.wait(t, "everyone can read how to use the API", title, "Upload API")
		browser.wait(t, "the links of the site stay in the window of a phone", `(() => {
			const links = document.querySelector("nav[aria-label=Site]")?.getBoundingClientRect();
			return !!links && links.left >= 0 && links.right <= innerWidth;
		})()`, "true")
	})
}

// TestSiteTypes checks that dxd knows the type of every file that Vite builds. Browsers refuse a picture or a script without one.
func TestSiteTypes(t *testing.T) {
	t.Parallel()
	a := newApp(t, setup{database: "sqlite://data/dxd.db", cache: "memory://"})
	a.open(t)
	visitor := a.visitor(t, "")
	needSite(t, a, visitor)
	built, err := web.Files()
	if err != nil {
		t.Fatal(err)
	}
	if err := fs.WalkDir(built, "assets", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || strings.HasSuffix(name, ".br") { // a copy, which dxd sends in the place of its file
			return err
		}
		kind := visitor.get(t, a.site+"/"+name).must(t, http.StatusOK).header.Get("Content-Type")
		if kind == "" || kind == "application/octet-stream" {
			t.Errorf("type of %s = %q; want the one of its content", name, kind)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
