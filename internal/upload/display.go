package upload

import (
	"cmp"
	"mime"
	"strings"

	"github.com/gabriel-vasile/mimetype"
)

// Display tells how to send a stored file of this type to a browser: the type to announce, and whether the browser can show the file.
// The other files are downloads, videos and sounds too. Browsers only show a few types of texts, so the others are announced as plain
// text. An uploaded page then never runs.
func Display(kind string) (announced string, shown bool) {
	base, params, _ := mime.ParseMediaType(kind)
	switch base {
	case "":
		return typeBinary, false
	case "image/apng", "image/avif", "image/bmp", "image/gif", "image/jpeg", "image/png", "image/svg+xml", "image/webp", "image/x-icon", "application/pdf":
		return kind, true
	case "text/css", "text/javascript":
		return kind, true // a page that loads them refuses plain text
	}
	if !isText(base) {
		return kind, false
	}
	return mime.FormatMediaType(typeText, map[string]string{"charset": cmp.Or(params["charset"], "utf-8")}), true
}

// isText tells whether people can read a file of this type as a text.
func isText(base string) bool {
	kind, _, _ := strings.Cut(base, "/")
	switch {
	case kind == categoryImage, base == "text/rtf", base == "application/rtf", base == "application/warc": // their text is not for people
		return false
	case kind == "text":
		return true
	}
	for _, known := range textTypes() {
		if known == base {
			return true
		}
	}
	for current := mimetype.Lookup(base); current != nil; current = current.Parent() {
		if current.Is(typeText) {
			return true
		}
	}
	return false
}
