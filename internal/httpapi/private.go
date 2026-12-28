package httpapi

import (
	"context"
	"errors"
	"log/slog"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/download"
	"github.com/retouching/dxd.moe/internal/files"
	"github.com/retouching/dxd.moe/internal/upload"
)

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
