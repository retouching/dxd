package httpapi

import (
	"context"
	"encoding/json"
	"unicode/utf8"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/upload"
)

type storageView struct {
	Used  int64  `json:"used"`
	Limit *int64 `json:"limit"`
}

type apiKeyView struct {
	CreatedAt int64 `json:"created_at"`
}

type meView struct {
	ID        string        `json:"id"`
	Username  string        `json:"username"`
	Role      string        `json:"role"`
	TwoFactor bool          `json:"two_factor"`
	Sudo      bool          `json:"sudo"`
	Storage   storageView   `json:"storage"`
	Limits    upload.Limits `json:"limits"`
	Blocked   *untilData    `json:"blocked"`
	APIKey    *apiKeyView   `json:"api_key"`
	CreatedAt int64         `json:"created_at"`
}

func (h *Handler) me(ctx context.Context, r *request) (*answer, error) {
	who := r.account()
	settings, err := h.Site.Settings(ctx)
	if err != nil {
		return nil, err
	}
	key, err := h.Accounts.APIKey(ctx, who.ID)
	if err != nil {
		return nil, err
	}
	view := meView{
		ID: who.ID, Username: who.Username, Role: who.Role, TwoFactor: who.HasTOTP(), Sudo: h.Auth.InSudo(r.identity.Session),
		Storage: storageView{Used: who.StorageUsed, Limit: database.AccountLimit(who, settings)},
		Limits:  upload.LimitsOf(who, settings), Blocked: h.untilView(who.Blocked, who.BlockedUntil), CreatedAt: who.CreatedAt,
	}
	if key != nil {
		view.APIKey = &apiKeyView{CreatedAt: key.CreatedAt}
	}
	return ok(view), nil
}

// untilView describes a ban or a block, or nil when it is over.
func (h *Handler) untilView(active func(now int64) bool, until *int64) *untilData {
	if !active(h.Now().Unix()) {
		return nil
	}
	view := untilOf(*until)
	return &view
}

func (h *Handler) deleteMe(ctx context.Context, r *request) (*answer, error) {
	return h.inBackground(h.Accounts.Delete(ctx, r.account().ID))
}

func (h *Handler) logout(ctx context.Context, r *request) (*answer, error) {
	return done(h.Auth.Logout(ctx, r.identity.Session))
}

func (h *Handler) sudo(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Code     string `json:"code"`
		Password string `json:"password"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	secret, field := body.Password, "password"
	if r.account().HasTOTP() {
		secret, field = body.Code, "code"
	}
	var c checks
	c.required(secret, field)
	if err := c.err(); err != nil {
		return nil, err
	}
	until, err := h.Auth.Sudo(ctx, r.client, r.identity, secret)
	if err != nil {
		return nil, err
	}
	return ok(map[string]int64{"sudo_until": until}), nil
}

func (h *Handler) changePassword(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Password string `json:"password"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	var c checks
	c.password(body.Password)
	if err := c.err(); err != nil {
		return nil, err
	}
	return done(h.Auth.ChangePassword(ctx, r.identity, body.Password))
}

func (h *Handler) setUpTwoFactor(ctx context.Context, r *request) (*answer, error) {
	setup, err := h.Auth.SetUpTwoFactor(ctx, r.account())
	if err != nil {
		return nil, err
	}
	return ok(setup), nil
}

func codesOf(codes []string, err error) (*answer, error) {
	if err != nil {
		return nil, err
	}
	return ok(map[string][]string{"recovery_codes": codes}), nil
}

func (h *Handler) confirmTwoFactor(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Code string `json:"code"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	return codesOf(h.Auth.ConfirmTwoFactor(ctx, r.client, r.account(), body.Code))
}

func (h *Handler) renewRecoveryCodes(ctx context.Context, r *request) (*answer, error) {
	return codesOf(h.Auth.RenewRecoveryCodes(ctx, r.account()))
}

func (h *Handler) disableTwoFactor(ctx context.Context, r *request) (*answer, error) {
	return done(h.Auth.DisableTwoFactor(ctx, r.account()))
}

func (h *Handler) passkeys(ctx context.Context, r *request) (*answer, error) {
	passkeys, err := h.Auth.Passkeys(ctx, r.account())
	if err != nil {
		return nil, err
	}
	return ok(passkeys), nil
}

func (h *Handler) newPasskeyOptions(ctx context.Context, r *request) (*answer, error) {
	options, err := h.Auth.NewPasskeyOptions(ctx, r.account())
	if err != nil {
		return nil, err
	}
	return ok(options), nil
}

const maxPasskeyName = 64

func (c *checks) passkeyName(name string) {
	c.body(name != "" && utf8.RuneCountInString(name) <= maxPasskeyName, "name", "length", "Must have 1 to 64 characters")
	c.noNull(name, "name")
}

func (h *Handler) addPasskey(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		ChallengeToken string          `json:"challenge_token"`
		Name           string          `json:"name"`
		Credential     json.RawMessage `json:"credential"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	var c checks
	c.passkeyName(body.Name)
	if err := c.err(); err != nil {
		return nil, err
	}
	passkey, err := h.Auth.AddPasskey(ctx, r.account(), body.ChallengeToken, body.Name, body.Credential)
	if err != nil {
		return nil, err
	}
	return created(passkey), nil
}

func (h *Handler) renamePasskey(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Name string `json:"name"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	var c checks
	c.passkeyName(body.Name)
	if err := c.err(); err != nil {
		return nil, err
	}
	return done(missing(h.Auth.RenamePasskey(ctx, r.account(), r.PathValue("id"), body.Name), "Passkey"))
}

func (h *Handler) deletePasskey(ctx context.Context, r *request) (*answer, error) {
	return done(missing(h.Auth.DeletePasskey(ctx, r.account(), r.PathValue("id")), "Passkey"))
}

func (h *Handler) readAPIKey(ctx context.Context, r *request) (*answer, error) {
	key, err := h.Auth.ReadAPIKey(ctx, r.account())
	if err != nil {
		return nil, missing(err, "API key")
	}
	return ok(map[string]string{"api_key": key}), nil
}

func (h *Handler) createAPIKey(ctx context.Context, r *request) (*answer, error) {
	key, err := h.Auth.CreateAPIKey(ctx, r.account())
	if err != nil {
		return nil, err
	}
	return created(map[string]string{"api_key": key}), nil
}

func (h *Handler) revokeAPIKey(ctx context.Context, r *request) (*answer, error) {
	return done(h.Auth.RevokeAPIKey(ctx, r.account()))
}

type fileView struct {
	ID             string  `json:"id"`
	URL            string  `json:"url"`
	ThumbnailState string  `json:"thumbnail_state"`
	ThumbnailURL   *string `json:"thumbnail_url"` // nil for a private file: its address needs a token
	Name           string  `json:"name"`
	Extension      string  `json:"extension"`
	Type           string  `json:"type"`
	Category       string  `json:"category"`
	Inline         bool    `json:"inline"` // browsers show the file, and download the other ones
	Size           int64   `json:"size"`
	Visibility     string  `json:"visibility"`
	UploadedAt     int64   `json:"uploaded_at"`
	ExpiresAt      *int64  `json:"expires_at"`
	DeletionURL    string  `json:"deletion_url,omitempty"`
}

const (
	visibilityPublic  = "public"
	visibilityPrivate = "private"

	thumbnailReady   = "ready"
	thumbnailPending = "pending" // the server must still make it
	thumbnailNone    = "none"
)

func (h *Handler) fileView(file *database.File) fileView {
	visibility, url := visibilityPublic, h.Config.FileURL(file.Storage, file.ID, file.Extension)
	if file.Private {
		visibility, url = visibilityPrivate, h.Config.PrivateURL(file.ID)
	}
	_, shown := upload.Display(file.Type)
	view := fileView{
		ID: file.ID, URL: url, ThumbnailState: thumbnailNone, Name: file.Name, Extension: file.Extension, Type: file.Type,
		Category: file.Category, Inline: shown, Size: file.Size, Visibility: visibility, UploadedAt: file.UploadedAt, ExpiresAt: file.ExpiresAt,
	}
	switch {
	case file.Thumbnail:
		view.ThumbnailState = thumbnailReady
	case file.ThumbnailPending:
		view.ThumbnailState = thumbnailPending
	}
	if file.Thumbnail && !file.Private {
		thumbnail := thumbnailURL(url)
		view.ThumbnailURL = &thumbnail
	}
	return view
}

// thumbnailURL returns the address of the thumbnail of a file, from the address of its content.
func thumbnailURL(url string) string { return url + "?thumbnail=1" }

func (h *Handler) myFiles(ctx context.Context, r *request) (*answer, error) {
	page, err := r.search()
	if err != nil {
		return nil, err
	}
	stored, total, err := h.Files.List(ctx, r.account().ID, page)
	if err != nil {
		return nil, err
	}
	views := make([]fileView, len(stored))
	for i := range stored {
		views[i] = h.fileView(&stored[i])
	}
	return list(views, page, total), nil
}

func (h *Handler) deleteMyFiles(ctx context.Context, r *request) (*answer, error) {
	return h.inBackground(h.Files.ExpireAccountFiles(ctx, r.account().ID))
}

const nameRule = "Must have 1 to 255 bytes, without slashes or control characters, and not end with a dot or a space"

func (h *Handler) renameFile(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Name string `json:"name"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	var c checks
	c.body(upload.ValidName(body.Name), "name", "format", nameRule)
	if err := c.err(); err != nil {
		return nil, err
	}
	return h.changedFile(h.Files.Rename(ctx, r.account().ID, r.PathValue("id"), body.Name))
}

func (h *Handler) changedFile(file *database.File, err error) (*answer, error) {
	if err != nil {
		return nil, err
	}
	return ok(h.fileView(file)), nil
}

func (h *Handler) addFilePassword(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Password string `json:"password"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	var c checks
	c.password(body.Password)
	if err := c.err(); err != nil {
		return nil, err
	}
	return h.changedFile(h.Files.AddPassword(ctx, r.client, r.account().ID, r.PathValue("id"), body.Password))
}

func (h *Handler) removeFilePassword(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Password string `json:"password"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	var c checks
	c.required(body.Password, "password")
	if err := c.err(); err != nil {
		return nil, err
	}
	return h.changedFile(h.Files.RemovePassword(ctx, r.client, r.account().ID, r.PathValue("id"), body.Password))
}

func (h *Handler) deleteFile(ctx context.Context, r *request) (*answer, error) {
	return done(h.Files.Delete(ctx, r.account().ID, r.PathValue("id")))
}
