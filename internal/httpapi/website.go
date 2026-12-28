package httpapi

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/retouching/dxd/v2/internal/apierror"
	"github.com/retouching/dxd/v2/internal/config"
)

const brotli = ".br" // ends the name of the copies that "pnpm build" compresses with Brotli

// website is what one address serves from the built site, kept in memory.
type website struct {
	page   *websiteFile // what a path without an extension gets, or nil when the site is not built
	files  map[string]*websiteFile
	policy string
}

type websiteFile struct {
	content []byte
	copies  []compressed // the smallest first, and only the ones that are smaller than the content
	kind    string
	tag     string
	cache   string
}

type compressed struct {
	encoding string
	content  []byte
}

// newWebsites prepares the files of the built site for the addresses of the config. The address of the private files has its own page, and
// serves only this page and what it loads.
func newWebsites(built fs.FS, settings *config.Config) (site, private *website, err error) {
	site = &website{files: map[string]*websiteFile{}, policy: websitePolicy(settings)}
	private = &website{files: map[string]*websiteFile{}, policy: privatePolicy(settings)}
	err = fs.WalkDir(built, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || path.Ext(name) == brotli {
			return err
		}
		content, err := fs.ReadFile(built, name)
		if err != nil {
			return err
		}
		switch name {
		case "index.html":
			content = writeAddresses(content, settings, settings.Site)
		case "private.html":
			content = writeAddresses(content, settings, settings.Private)
		}
		small, err := fs.ReadFile(built, name+brotli)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		file, err := newWebsiteFile(name, content, small)
		if err != nil {
			return err
		}
		if name == "private.html" {
			private.page = file
			return nil
		}
		site.files["/"+name] = file
		if name == "index.html" {
			site.page = file
		}
		if name == "favicon.svg" || strings.HasPrefix(name, "assets/") {
			private.files["/"+name] = file
		}
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("read the site: %w", err)
	}
	return site, private, nil
}

// writeAddresses completes a built page that is served on this address.
func writeAddresses(page []byte, settings *config.Config, address config.Address) []byte {
	return []byte(strings.NewReplacer(
		"{{api}}", html.EscapeString(settings.API.String()), "{{site}}", html.EscapeString(settings.Site.String()), "{{path}}", address.Path,
		`"./`, `"`+address.Path+"/",
	).Replace(string(page)))
}

// newWebsiteFile takes the content of a file and its copy in Brotli, if it has one. It compresses the texts with gzip for the browsers that
// do not read Brotli, or only read it with HTTPS.
func newWebsiteFile(name string, content, small []byte) (*websiteFile, error) {
	sum := sha256.Sum256(content)
	file := &websiteFile{content: content, kind: kindOf(name), tag: hex.EncodeToString(sum[:16]), cache: "no-cache"}
	if strings.HasPrefix(name, "assets/") {
		file.cache = "public, max-age=31536000, immutable" // their name changes with their content
	}
	if small != nil {
		file.copies = append(file.copies, compressed{"br", small})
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
			file.copies = append(file.copies, compressed{"gzip", zipped.Bytes()})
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
	case ".svg":
		return "image/svg+xml"
	case ".webp":
		return "image/webp"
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

// privatePolicy lets the page of the private files load its own files and call the API, and nothing else.
func privatePolicy(settings *config.Config) string {
	assets := settings.Private.Join("/assets/")
	return strings.Join([]string{
		"default-src 'none'", "script-src " + assets, "style-src " + assets, "img-src " + assets + " " + settings.Private.Join("/favicon.svg"),
		"font-src " + assets, "connect-src " + settings.API.Origin(), "base-uri 'none'", "form-action 'none'", "frame-ancestors 'none'",
	}, "; ")
}

// serve answers every request on the address of the site or of the private files. The script of the page shows what the path asks for, or
// says that it does not exist.
func (s *website) serve(w http.ResponseWriter, r *http.Request, target string) error {
	header := w.Header()
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "no-referrer")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return apierror.MethodNotAllowed("GET, HEAD")
	}
	file := s.files[target]
	if file == nil && path.Ext(target) == "" {
		file = s.page
	}
	if file == nil {
		return apierror.NotFound("File")
	}
	header.Set("Content-Type", file.kind)
	header.Set("Content-Security-Policy", s.policy)
	header.Set("Cache-Control", file.cache)
	content, tag := file.content, file.tag
	if len(file.copies) > 0 {
		header.Add("Vary", "Accept-Encoding")
	}
	for _, small := range file.copies {
		if accepts(r, small.encoding) {
			header.Set("Content-Encoding", small.encoding)
			content, tag = small.content, tag+"-"+small.encoding
			break
		}
	}
	header.Set("ETag", `"`+tag+`"`)
	return sendContent(w, r, time.Time{}, bytes.NewReader(content))
}

func accepts(r *http.Request, wanted string) bool {
	for encoding := range strings.SplitSeq(strings.Join(r.Header.Values("Accept-Encoding"), ","), ",") {
		name, weight, _ := strings.Cut(encoding, ";")
		if strings.EqualFold(strings.TrimSpace(name), wanted) {
			_, value, _ := strings.Cut(weight, "=")
			number, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			return err != nil || number > 0 // 0 refuses it, also written 0.0 or 0.000
		}
	}
	return false
}
