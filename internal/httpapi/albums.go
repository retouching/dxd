package httpapi

import (
	"context"

	"github.com/retouching/dxd.moe/internal/album"
	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/password"
)

const maxAlbumRequest = 100 // files added at once

type albumView struct {
	ID         string `json:"id"`
	URL        string `json:"url"`
	Name       string `json:"name"`
	Visibility string `json:"visibility"`
	FileCount  int64  `json:"file_count"`
	CreatedAt  int64  `json:"created_at"`
}

func (h *Handler) albumView(a *database.Album) albumView {
	visibility := visibilityPublic
	if a.PasswordHash != nil {
		visibility = visibilityPrivate
	}
	return albumView{
		ID: a.ID, URL: h.Config.Site.Join("/album/" + a.ID), Name: a.Name, Visibility: visibility, FileCount: a.FileCount, CreatedAt: a.CreatedAt,
	}
}

func (h *Handler) changedAlbum(a *database.Album, err error) (*answer, error) {
	if err != nil {
		return nil, err
	}
	return ok(h.albumView(a)), nil
}

type openAlbumView struct {
	albumView

	Files []fileView `json:"files"`
}

func (h *Handler) openedAlbum(contents *album.Contents, page database.Page, err error) (*answer, error) {
	if err != nil {
		return nil, err
	}
	view := openAlbumView{albumView: h.albumView(contents.Album), Files: make([]fileView, len(contents.Files))}
	for i := range contents.Files {
		view.Files[i] = h.fileView(&contents.Files[i])
	}
	return list(view, page, contents.Total), nil
}

const albumNameRule = "Must have 1 to 100 characters, without control characters"

func (h *Handler) createAlbum(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Name       string  `json:"name"`
		Visibility string  `json:"visibility"`
		Password   *string `json:"password"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	private := body.Visibility == visibilityPrivate
	var c checks
	c.body(album.ValidName(body.Name), "name", "format", albumNameRule)
	c.body(private || body.Visibility == visibilityPublic, "visibility", "choice", "Must be public or private")
	if private {
		c.body(body.Password != nil && password.Valid(*body.Password), "password", "length", passwordRule)
	} else {
		c.body(body.Password == nil, "password", "unexpected", "Only private albums have a password")
	}
	if err := c.err(); err != nil {
		return nil, err
	}
	added, err := h.Albums.Create(ctx, r.client, r.account().ID, body.Name, body.Password)
	if err != nil {
		return nil, err
	}
	return created(h.albumView(added)), nil
}

func (h *Handler) myAlbums(ctx context.Context, r *request) (*answer, error) {
	page, err := r.search()
	if err != nil {
		return nil, err
	}
	albums, total, err := h.Albums.List(ctx, r.account().ID, page)
	if err != nil {
		return nil, err
	}
	views := make([]albumView, len(albums))
	for i := range albums {
		views[i] = h.albumView(&albums[i])
	}
	return list(views, page, total), nil
}

func (h *Handler) myAlbum(ctx context.Context, r *request) (*answer, error) {
	page, err := r.page()
	if err != nil {
		return nil, err
	}
	contents, err := h.Albums.OpenOwn(ctx, r.account().ID, r.PathValue("id"), page)
	return h.openedAlbum(contents, page, err)
}

func (h *Handler) openAlbum(ctx context.Context, r *request) (*answer, error) {
	page, err := r.page()
	if err != nil {
		return nil, err
	}
	contents, err := h.Albums.Open(ctx, r.PathValue("id"), bearer(r.Request), page)
	return h.openedAlbum(contents, page, err)
}

func (h *Handler) createAlbumToken(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Password string `json:"password"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	token, err := h.Albums.NewToken(ctx, r.client, r.PathValue("id"), body.Password)
	if err != nil {
		return nil, err
	}
	return ok(token), nil
}

func (h *Handler) updateAlbum(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Name     *string          `json:"name"`
		Password optional[string] `json:"password"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	var c checks
	c.body(body.Name == nil || album.ValidName(*body.Name), "name", "format", albumNameRule)
	c.body(body.Password.value == nil || password.Valid(*body.Password.value), "password", "length", passwordRule)
	if err := c.err(); err != nil {
		return nil, err
	}
	return h.changedAlbum(h.Albums.Update(ctx, r.client, r.account().ID, r.PathValue("id"), album.Change{
		Name: body.Name, SetPassword: body.Password.set, Password: body.Password.value,
	}))
}

func (h *Handler) deleteAlbum(ctx context.Context, r *request) (*answer, error) {
	return done(h.Albums.Delete(ctx, r.account().ID, r.PathValue("id")))
}

func (h *Handler) addAlbumFiles(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Files []string `json:"files"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	var c checks
	c.body(len(body.Files) >= 1 && len(body.Files) <= maxAlbumRequest, "files", "length", "Must have 1 to 100 file IDs")
	if err := c.err(); err != nil {
		return nil, err
	}
	return h.changedAlbum(h.Albums.AddFiles(ctx, r.account().ID, r.PathValue("id"), body.Files))
}

func (h *Handler) removeAlbumFile(ctx context.Context, r *request) (*answer, error) {
	return done(h.Albums.RemoveFile(ctx, r.account().ID, r.PathValue("id"), r.PathValue("file")))
}

type adminAlbumView struct {
	albumView

	Account ownerView `json:"account"`
}

func (h *Handler) allAlbums(ctx context.Context, r *request) (*answer, error) {
	page, err := r.search()
	if err != nil {
		return nil, err
	}
	accountID, err := r.owner()
	if err != nil {
		return nil, err
	}
	albums, total, err := h.Albums.List(ctx, accountID, page)
	if err != nil {
		return nil, err
	}
	owners, err := h.Albums.Owners(ctx, albums)
	if err != nil {
		return nil, err
	}
	views := make([]adminAlbumView, len(albums))
	for i := range albums {
		owner := albums[i].AccountID
		views[i] = adminAlbumView{albumView: h.albumView(&albums[i]), Account: ownerView{ID: owner, Username: owners[owner]}}
	}
	return list(views, page, total), nil
}

func (h *Handler) deleteAnyAlbum(ctx context.Context, r *request) (*answer, error) {
	return done(h.Albums.DeleteAny(ctx, r.PathValue("id")))
}
