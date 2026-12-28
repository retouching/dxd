package httpapi

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"github.com/retouching/dxd.moe/internal/apierror"
	"github.com/retouching/dxd.moe/internal/download"
)

// serveFile answers every request on the address of the files.
func (h *Handler) serveFile(w http.ResponseWriter, r *http.Request, path string) error {
	header := w.Header()
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "no-referrer")
	if h.allowSite(w, r, "GET, HEAD", "Range") {
		return nil
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return apierror.MethodNotAllowed("GET, HEAD")
	}
	return h.sendFile(w, r, path)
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
		return h.askToken(w, r, file, query.Has("token"))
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
	return sendContent(w, r, time.Unix(file.UploadedAt, 0), sent)
}

// sendThumbnail sends the small image of a file.
func (h *Handler) sendThumbnail(w http.ResponseWriter, r *http.Request, file *download.File) error {
	query := r.URL.Query()
	image, err := h.Downloads.Thumbnail(r.Context(), file, clientAddress(r, h.Config.Server.TrustedProxies), query.Get("token"))
	if errors.Is(err, download.ErrTokenRequired) {
		return h.askToken(w, r, file, query.Has("token"))
	}
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", http.DetectContentType(image))
	w.Header().Set("Content-Disposition", "inline")
	setFileHeaders(w.Header(), file, file.ID+"-thumbnail")
	return sendContent(w, r, time.Unix(file.UploadedAt, 0), bytes.NewReader(image))
}

// sendContent sends the content, or the part of it that the request asks for.
func sendContent(w http.ResponseWriter, r *http.Request, modified time.Time, content io.ReadSeeker) error {
	sent := &contentWriter{ResponseWriter: w}
	http.ServeContent(sent, r, "", modified, content)
	switch sent.refused {
	case 0:
		return nil
	case http.StatusRequestedRangeNotSatisfiable:
		w.Header().Del("Content-Disposition") // the answer is no longer the file
		return apierror.New(apierror.CodeRangeNotSatisfiable, "The file does not have this range")
	default:
		return fmt.Errorf("send the content: status %d", sent.refused)
	}
}

// contentWriter keeps the errors that http.ServeContent writes as plain text, to send them like the other ones.
type contentWriter struct {
	http.ResponseWriter

	refused int
}

func (c *contentWriter) WriteHeader(status int) {
	if status == http.StatusRequestedRangeNotSatisfiable || status >= http.StatusInternalServerError {
		c.refused = status
		return
	}
	c.ResponseWriter.WriteHeader(status)
}

func (c *contentWriter) Write(data []byte) (int, error) {
	if c.refused != 0 {
		return len(data), nil
	}
	return c.ResponseWriter.Write(data)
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
func (h *Handler) askToken(w http.ResponseWriter, r *http.Request, file *download.File, refused bool) error {
	page := h.Config.PrivateURL(file.ID)
	if refused {
		return apierror.New(apierror.CodeFileTokenInvalid, "This link expired or belongs to another IP address").
			WithData(pageData{Page: page}).WithHeader("WWW-Authenticate", `Bearer error="invalid_token"`)
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header()["Content-Type"] = nil            // without it, Redirect writes an HTML page
	http.Redirect(w, r, page, http.StatusFound) //nolint:gosec // the config gives the address, and the ID is checked
	return nil
}

type pageData struct {
	Page string `json:"page"`
}
