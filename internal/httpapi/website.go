package httpapi

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/retouching/dxd.moe/internal/config"
)

const indexPath = "/index.html"

// website is the site, kept in memory.
type website struct {
	files  map[string]*websiteFile
	policy string
}

type websiteFile struct {
	content []byte
	zipped  []byte // nil when it would not be smaller
	kind    string
	tag     string
	cache   string
}

// newWebsite prepares the files of the built site for the addresses of the config.
func newWebsite(built fs.FS, settings *config.Config) (*website, error) {
	site := &website{files: map[string]*websiteFile{}, policy: websitePolicy(settings)}
	err := fs.WalkDir(built, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			return err
		}
		content, err := fs.ReadFile(built, name)
		if err != nil {
			return err
		}
		if "/"+name == indexPath {
			content = []byte(strings.NewReplacer(
				"{{api}}", html.EscapeString(settings.API.String()), "{{path}}", settings.Site.Path, `"./`, `"`+settings.Site.Path+"/",
			).Replace(string(content)))
		}
		site.files["/"+name], err = newWebsiteFile(name, content)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read the site: %w", err)
	}
	return site, nil
}

func newWebsiteFile(name string, content []byte) (*websiteFile, error) {
	sum := sha256.Sum256(content)
	file := &websiteFile{content: content, kind: kindOf(name), tag: hex.EncodeToString(sum[:16]), cache: "no-cache"}
	if strings.HasPrefix(name, "assets/") {
		file.cache = "public, max-age=31536000, immutable" // their name changes with their content
	}
	if strings.HasPrefix(file.kind, "text/") || strings.HasPrefix(file.kind, "image/svg") {
		var zipped bytes.Buffer
		writer, err := gzip.NewWriterLevel(&zipped, gzip.BestCompression)
		if err != nil {
			return nil, err
		}
		if _, err := writer.Write(content); err != nil {
			return nil, err
		}
		if err := writer.Close(); err != nil {
			return nil, err
		}
		if zipped.Len() < len(content) {
			file.zipped = zipped.Bytes()
		}
	}
	return file, nil
}

// kindOf returns the type of a file of the site. The registry of Windows can give a wrong one for scripts, which browsers then refuse.
func kindOf(name string) string {
	switch path.Ext(name) {
	case ".html":
		return "text/html; charset=utf-8"
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".md":
		return "text/plain; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".woff2":
		return "font/woff2"
	}
	return "application/octet-stream"
}

// websitePolicy lets the site load its own files, show the thumbnails of public files, call the API and show the captcha of the config, and
// nothing else.
func websitePolicy(settings *config.Config) string {
	assets := settings.Site.Join("/assets/")
	scripts, styles, calls, frames := []string{assets}, []string{assets}, []string{settings.API.Origin()}, []string{"'none'"}
	if settings.Captcha != nil {
		switch settings.Captcha.Provider {
		case config.Turnstile:
			const provider = "https://challenges.cloudflare.com"
			scripts, frames = append(scripts, provider), []string{provider}
		case config.HCaptcha:
			provider := []string{"https://hcaptcha.com", "https://*.hcaptcha.com"}
			scripts, styles, calls, frames = append(scripts, provider...), append(styles, provider...), append(calls, provider...), provider
		}
	}
	return strings.Join([]string{
		"default-src 'none'", "script-src " + strings.Join(scripts, " "), "style-src " + strings.Join(styles, " "),
		"img-src " + assets + " " + settings.Site.Join("/favicon.svg") + " " + settings.Files.Join("/"), "font-src " + assets, "connect-src " + strings.Join(calls, " "),
		"frame-src " + strings.Join(frames, " "), "base-uri 'none'", "form-action 'none'", "frame-ancestors 'none'",
	}, "; ")
}

// built tells whether the program holds the site.
func (s *website) built() bool { return s.files[indexPath] != nil }

// serveSite answers every request on the address of the site. The script of the page shows the right one, or says that it does not exist.
func (h *Handler) serveSite(w http.ResponseWriter, r *http.Request, target string) {
	header := w.Header()
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "no-referrer")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		header.Set("Allow", "GET, HEAD")
		plainError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	file := h.website.files[target]
	if file == nil && path.Ext(target) == "" {
		file = h.website.files[indexPath]
	}
	if file == nil {
		plainError(w, http.StatusNotFound, "Not found")
		return
	}
	header.Set("Content-Type", file.kind)
	header.Set("Content-Security-Policy", h.website.policy)
	header.Set("Cache-Control", file.cache)
	content, tag := file.content, file.tag
	if file.zipped != nil {
		header.Add("Vary", "Accept-Encoding")
		if acceptsGzip(r) {
			header.Set("Content-Encoding", "gzip")
			content, tag = file.zipped, tag+"-gzip"
		}
	}
	header.Set("ETag", `"`+tag+`"`)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(content))
}

func acceptsGzip(r *http.Request) bool {
	for encoding := range strings.SplitSeq(strings.Join(r.Header.Values("Accept-Encoding"), ","), ",") {
		name, weight, _ := strings.Cut(encoding, ";")
		if strings.EqualFold(strings.TrimSpace(name), "gzip") {
			_, value, _ := strings.Cut(weight, "=")
			number, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			return err != nil || number > 0 // 0 refuses it, also written 0.0 or 0.000
		}
	}
	return false
}
