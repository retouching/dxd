package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/retouching/dxd.moe/internal/download"
)

const tokenSuffix = "/token"

// serveFile answers every request on the address of the files.
func (h *Handler) serveFile(w http.ResponseWriter, r *http.Request, path string) {
	header := w.Header()
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "no-referrer")
	if h.allowSite(w, r, "GET, HEAD, POST", "Content-Type, Range") {
		return
	}
	name, wantsToken := strings.CutSuffix(path, tokenSuffix)
	switch {
	case wantsToken && r.Method == http.MethodPost:
		h.createDownloadToken(w, r, name)
	case wantsToken:
		header.Set("Allow", http.MethodPost)
		plainError(w, http.StatusMethodNotAllowed, "Method not allowed")
	case r.Method == http.MethodGet || r.Method == http.MethodHead:
		if err := h.sendFile(w, r, path); err != nil {
			h.failFile(w, r, err)
		}
	default:
		header.Set("Allow", "GET, HEAD")
		plainError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

func (h *Handler) createDownloadToken(w http.ResponseWriter, r *http.Request, path string) {
	address := clientAddress(r, h.Config.Server.TrustedProxies)
	checked := &request{Request: r, writer: w, address: address}
	result, err := h.downloadToken(r.Context(), checked, path)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.write(w, r, result)
}

func (h *Handler) downloadToken(ctx context.Context, r *request, path string) (*answer, error) {
	var body struct {
		Password string `json:"password"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	file, err := h.Downloads.Find(ctx, path)
	if err != nil {
		return nil, err
	}
	created, err := h.Downloads.NewToken(ctx, file, r.address, body.Password)
	if err != nil {
		return nil, err
	}
	return ok(created), nil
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
	content, err := h.Downloads.Open(ctx, file, clientAddress(r, h.Config.Server.TrustedProxies), query.Get("token"))
	if errors.Is(err, download.ErrTokenRequired) {
		askToken(w, query.Has("token"))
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
	header := w.Header()
	header.Set("Content-Type", servedType(file.Type))
	header.Set("Content-Disposition", disposition(file.Name, query.Get("download") == "1"))
	header.Set("Content-Security-Policy", "sandbox")
	header.Set("ETag", `"`+file.ID+`"`) // the content of an ID never changes
	if file.Private {
		header.Set("Cache-Control", "private, no-store")
	} else {
		header.Set("Cache-Control", "no-cache") // a deleted file must stop working at once
	}
	http.ServeContent(w, r, "", time.Unix(file.UploadedAt, 0), sent)
	return nil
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

// askToken answers that a private file needs a download token.
func askToken(w http.ResponseWriter, refused bool) {
	challenge := "Bearer"
	if refused {
		challenge = `Bearer error="invalid_token"`
	}
	w.Header().Set("WWW-Authenticate", challenge)
	plainError(w, http.StatusUnauthorized, "This file needs a password")
}
