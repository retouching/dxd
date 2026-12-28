//go:build e2e

package e2e

import (
	"bytes"
	"fmt"
	"net/http"
	"testing"

	"github.com/retouching/dxd.moe/test/waittest"
)

func TestPDF(t *testing.T) {
	t.Parallel()
	each(t, redisPDF, func(t *testing.T, a *app) {
		a.open(t)
		user := a.member(t, "issei")
		url := user.upload(t, "red.pdf", redPDF(), nil).url
		if answer := user.get(t, url); answer.status != http.StatusOK || answer.header.Get("Content-Security-Policy") != "sandbox" {
			t.Fatalf("GET %s = %d %v; want the security headers", url, answer.status, answer.header)
		}
		browser := openChrome(t, url)
		waittest.Until(t, "the PDF is on the screen", func() bool { return browser.red(t) > 0.2 })
	})
}

// TestText opens a table, which Chrome downloads when it has its own type.
func TestText(t *testing.T) {
	t.Parallel()
	each(t, redisText, func(t *testing.T, a *app) {
		a.open(t)
		table := a.member(t, "issei").upload(t, "table.csv", []byte("name,power\nété,1\nhiver,2\n"), nil)
		browser := openChrome(t, table.url)
		browser.wait(t, "the table is on the screen", `document.body?.innerText.trim()`, "name,power\nété,1\nhiver,2")
	})
}

// redPDF returns a document with one red page.
func redPDF() []byte {
	const drawing = "1 0 0 rg 0 0 600 800 re f"
	objects := []string{
		"<</Type/Catalog/Pages 2 0 R>>",
		"<</Type/Pages/Kids[3 0 R]/Count 1>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 600 800]/Contents 4 0 R/Resources<<>>>>",
		fmt.Sprintf("<</Length %d>>\nstream\n%s\nendstream", len(drawing), drawing),
	}
	var document bytes.Buffer
	document.WriteString("%PDF-1.7\n")
	offsets := make([]int, len(objects))
	for i, object := range objects {
		offsets[i] = document.Len()
		fmt.Fprintf(&document, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	table := document.Len()
	fmt.Fprintf(&document, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&document, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&document, "trailer\n<</Size %d/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, table)
	return document.Bytes()
}
