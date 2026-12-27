package httpapi

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"github.com/retouching/dxd.moe/internal/download"
)

// serveFile answers every request on the address of the files.
func (h *Handler) serveFile(w http.ResponseWriter, r *http.Request, path string) {
	header := w.Header()
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "no-referrer")
	if h.allowSite(w, r, "GET, HEAD", "Range") {
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		header.Set("Allow", "GET, HEAD")
		plainError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if err := h.sendFile(w, r, path); err != nil {
		h.failFile(w, r, err)
	}
}

func (h *Handler) failFile(w http.ResponseWriter, r *http.Request, err error) {
	ctx := r.Context()
	if errors.Is(err, download.ErrNotFound) {
		plainError(w, http.StatusNotFound, "File not found")
		return
	}
	hangUp(ctx, err)
	h.Log.ErrorContext(ctx, "file not sent", slog.Any("error", err))
	plainError(w, http.StatusInternalServerError, "Internal error")
}

func (h *Handler) sendFile(w http.ResponseWriter, r *http.Request, path string) error {
	ctx := r.Context()
	file, err := h.Downloads.Find(ctx, path)
	if err != nil {
		return err
	}
	query := r.URL.Query()
	if query.Get("thumbnail") == "1" {
		return h.sendThumbnail(w, r, file)
	}
	content, err := h.Downloads.Open(ctx, file, clientAddress(r, h.Config.Server.TrustedProxies), query.Get("token"))
	if errors.Is(err, download.ErrTokenRequired) {
		h.askToken(w, r, file, query.Has("token"))
		return nil
	}
	if err != nil {
		return err
	}
	sent := &movingContent{ReadSeeker: content, writer: w}
	defer func() {
		if err := errors.Join(sent.err, content.Close()); err != nil {
			h.Log.ErrorContext(ctx, "file sent in part", slog.String("file", file.ID), slog.Any("error", err))
		}
	}()
	w.Header().Set("Content-Type", servedType(file.Type))
	w.Header().Set("Content-Disposition", disposition(file.Name, query.Get("download") == "1"))
	setFileHeaders(w.Header(), file, file.ID) // the content of an ID never changes
	http.ServeContent(w, r, "", time.Unix(file.UploadedAt, 0), sent)
	return nil
}

// sendThumbnail sends the small image of a file.
func (h *Handler) sendThumbnail(w http.ResponseWriter, r *http.Request, file *download.File) error {
	query := r.URL.Query()
	image, err := h.Downloads.Thumbnail(r.Context(), file, clientAddress(r, h.Config.Server.TrustedProxies), query.Get("token"))
	if errors.Is(err, download.ErrTokenRequired) {
		h.askToken(w, r, file, query.Has("token"))
		return nil
	}
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", http.DetectContentType(image))
	w.Header().Set("Content-Disposition", "inline")
	setFileHeaders(w.Header(), file, file.ID+"-thumbnail")
	http.ServeContent(w, r, "", time.Unix(file.UploadedAt, 0), bytes.NewReader(image))
	return nil
}

// setFileHeaders sets the headers of a file and of its thumbnail. The tag names a content that never changes.
func setFileHeaders(header http.Header, file *download.File, tag string) {
	header.Set("Content-Security-Policy", "sandbox")
	header.Set("ETag", `"`+tag+`"`)
	if file.Private {
		header.Set("Cache-Control", "private, no-store")
	} else {
		header.Set("Cache-Control", "no-cache") // a deleted file must stop working at once
	}
}

// movingContent gives more time to a transfer while its data leaves.
type movingContent struct {
	io.ReadSeeker

	writer http.ResponseWriter
	err    error
}

func (c *movingContent) Read(p []byte) (int, error) {
	extend(c.writer, transferTimeout, transferTimeout)
	n, err := c.ReadSeeker.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		c.err = err
	}
	return n, err
}

// servedType gives the type sent to browsers, which must never run an uploaded page.
func servedType(kind string) string {
	base, _, _ := mime.ParseMediaType(kind)
	switch base {
	case "text/html", "application/xhtml+xml":
		return "text/plain; charset=utf-8"
	case "":
		return "application/octet-stream"
	}
	return kind
}

func disposition(name string, attachment bool) string {
	kind := "inline"
	if attachment {
		kind = "attachment"
	}
	if text := mime.FormatMediaType(kind, map[string]string{"filename": name}); text != "" {
		return text
	}
	return kind
}

// askToken answers a request for a private file without a valid token. A link without any token leads to the page that asks for
// the password: the file was public before, or someone wrote the link by hand.
func (h *Handler) askToken(w http.ResponseWriter, r *http.Request, file *download.File, refused bool) {
	page := h.Config.PrivateURL(file.ID)
	if !refused {
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, page, http.StatusFound) //nolint:gosec // the config gives the address, and the ID is checked
		return
	}
	w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
	plainError(w, http.StatusUnauthorized, "This link expired or belongs to another IP address. Get a new one at "+page)
}
