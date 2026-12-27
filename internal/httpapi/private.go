package httpapi

import (
	"context"
	"crypto/sha256"
	_ "embed" // the page of private files
	"encoding/base64"
	"errors"
	"html"
	"log/slog"
	"net/http"
	"strings"

	"github.com/retouching/dxd.moe/internal/config"
	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/download"
	"github.com/retouching/dxd.moe/internal/fileformat"
	"github.com/retouching/dxd.moe/internal/files"
	"github.com/retouching/dxd.moe/internal/upload"
)

//go:embed private.html
var privateHTML string

// page is an HTML page of dxd, with the policy that lets it run its own script only.
type page struct {
	content string
	policy  string
}

func newPrivatePage(api config.Address) page {
	content := strings.ReplaceAll(privateHTML, "{{api}}", html.EscapeString(api.String()))
	return page{content: content, policy: strings.Join([]string{
		"default-src 'none'", "script-src " + hashOf(content, "script"), "style-src " + hashOf(content, "style"), "connect-src " + api.Origin(),
		"base-uri 'none'", "form-action 'none'", "frame-ancestors 'none'",
	}, "; ")}
}

// hashOf returns the hash of the element with this tag. The browser then refuses any other one.
func hashOf(content, tag string) string {
	_, rest, _ := strings.Cut(content, "<"+tag+">")
	element, _, _ := strings.Cut(rest, "</"+tag+">")
	sum := sha256.Sum256([]byte(element))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

// servePrivate answers every request on the address of the private files. The page is the same for every ID: it asks the API about the file.
func (h *Handler) servePrivate(w http.ResponseWriter, r *http.Request, path string) {
	header := w.Header()
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "no-referrer")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		header.Set("Allow", "GET, HEAD")
		plainError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if !fileformat.ValidID(strings.TrimPrefix(path, "/")) {
		plainError(w, http.StatusNotFound, "File not found")
		return
	}
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Content-Security-Policy", h.privatePage.policy)
	header.Set("Cache-Control", "no-cache")
	_, _ = w.Write([]byte(h.privatePage.content)) // the client left
}

// openFile describes a file to anyone who has its ID. It works without the database, like a download.
func (h *Handler) openFile(ctx context.Context, r *request) (*answer, error) {
	file, err := h.Downloads.FindByID(ctx, r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	stored := &database.File{
		ID: file.ID, Storage: file.Storage, Name: file.Name, Extension: file.Extension, Type: file.Type, Category: upload.Category(file.Type),
		Size: file.Size, Private: file.Private, UploadedAt: file.UploadedAt,
	}
	if file.ExpiresAt != 0 {
		stored.ExpiresAt = &file.ExpiresAt
	}
	if stored.Thumbnail, err = h.Downloads.HasThumbnail(ctx, file); err != nil {
		return nil, err
	}
	if !stored.Thumbnail && stored.IsMedia() {
		// Only the database knows whether the thumbnail is still to make. Without it, the file is described as if it had none.
		stored.Thumbnail, stored.ThumbnailPending, err = h.Files.Thumbnail(ctx, file.ID)
		if err != nil && !errors.Is(err, files.ErrNotFound) && ctx.Err() == nil {
			h.Log.ErrorContext(ctx, "state of a thumbnail not read", slog.String("file", file.ID), slog.Any("error", err))
		}
	}
	return ok(h.fileView(stored)), nil
}

type fileTokenView struct {
	*download.Token

	URL          string  `json:"url"`
	ThumbnailURL *string `json:"thumbnail_url"`
}

func (h *Handler) createFileToken(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Password string `json:"password"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	file, err := h.Downloads.FindByID(ctx, r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	token, err := h.Downloads.NewToken(ctx, file, r.address, body.Password)
	if err != nil {
		return nil, err
	}
	view := fileTokenView{Token: token, URL: h.Config.FileURL(file.Storage, file.ID, file.Extension)}
	if found, err := h.Downloads.HasThumbnail(ctx, file); err != nil {
		return nil, err
	} else if found {
		thumbnail := thumbnailURL(view.URL) + "&token=" + token.Token
		view.ThumbnailURL = &thumbnail
	}
	view.URL += "?token=" + token.Token
	return ok(view), nil
}
