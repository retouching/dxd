package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/retouching/dxd.moe/internal/account"
	"github.com/retouching/dxd.moe/internal/apierror"
	"github.com/retouching/dxd.moe/internal/auth"
	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/password"
	"github.com/retouching/dxd.moe/internal/upload"
)

func (*Handler) health(context.Context, *request) (*answer, error) {
	return ok(map[string]string{"status": "ok"}), nil
}

type uploadConfig struct {
	PartSize      int64 `json:"part_size"`
	ParallelParts int   `json:"parallel_parts"`
}

type captchaConfig struct {
	Provider string `json:"provider"`
	SiteKey  string `json:"site_key"`
	Uploads  int64  `json:"uploads"` // anonymous uploads that one captcha allows
}

type siteConfig struct {
	Captcha          *captchaConfig           `json:"captcha"` // nil without a captcha
	RegistrationMode string                   `json:"registration_mode"`
	AnonymousUploads bool                     `json:"anonymous_uploads"`
	Limits           map[string]upload.Limits `json:"limits"`
	Upload           uploadConfig             `json:"upload"`
	Pages            []string                 `json:"pages"`
}

func (h *Handler) publicConfig(ctx context.Context, _ *request) (*answer, error) {
	settings, err := h.Site.Settings(ctx)
	if err != nil {
		return nil, err
	}
	pages, err := h.Site.Pages(ctx)
	if err != nil {
		return nil, err
	}
	enabled := []string{}
	for i := range pages {
		if pages[i].Enabled {
			enabled = append(enabled, pages[i].Name)
		}
	}
	var captcha *captchaConfig
	if chosen := h.Config.Captcha; chosen != nil {
		captcha = &captchaConfig{Provider: chosen.Provider, SiteKey: chosen.SiteKey, Uploads: chosen.Uploads}
	}
	return ok(siteConfig{
		Captcha: captcha, RegistrationMode: settings.RegistrationMode, AnonymousUploads: settings.AnonymousUploads,
		Limits: map[string]upload.Limits{
			"anonymous": upload.LimitsOf(nil, settings), "user": upload.LimitsOf(&database.Account{Role: database.RoleUser}, settings),
		},
		Upload: uploadConfig{PartSize: h.Config.Upload.PartSize, ParallelParts: h.Config.Upload.ParallelParts},
		Pages:  enabled,
	}), nil
}

type pageView struct {
	Name      string `json:"name"`
	Content   string `json:"content"`
	UpdatedAt int64  `json:"updated_at"`
}

func (h *Handler) readPage(ctx context.Context, r *request) (*answer, error) {
	page, err := h.Site.Page(ctx, r.PathValue("name"))
	if err != nil {
		return nil, missing(err, "Page")
	}
	return ok(pageView{Name: page.Name, Content: page.Content, UpdatedAt: page.UpdatedAt}), nil
}

// missing says what was not found.
func missing(err error, what string) error {
	if errors.Is(err, database.ErrNotFound) {
		return apierror.NotFound(what)
	}
	return err
}

func (h *Handler) openAnonymous(ctx context.Context, r *request) (*answer, error) {
	if err := h.Cache.Take(ctx, cache.Limit{Name: "anonymous-session", Max: 60, Window: time.Hour}, r.client); err != nil {
		return nil, err
	}
	session, err := h.Auth.Anonymous()
	if err != nil {
		return nil, err
	}
	return created(session), nil
}

func (h *Handler) solveCaptcha(ctx context.Context, r *request) (*answer, error) {
	if h.Captcha == nil {
		return nil, apierror.NotFound("Captcha")
	}
	if err := h.Cache.Take(ctx, cache.Limit{Name: "captcha", Max: 60, Window: time.Hour}, r.client); err != nil {
		return nil, err
	}
	var body struct {
		Captcha string `json:"captcha"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	var c checks
	c.required(body.Captcha, "captcha")
	if err := c.err(); err != nil {
		return nil, err
	}
	return done(h.Captcha.Solve(ctx, body.Captcha, r.identity.Visitor, r.client))
}

const (
	usernameRule = "Must have 3 to 32 letters, digits, hyphens or underscores"
	passwordRule = "Must have at least 8 characters"
)

func (c *checks) password(text string) {
	c.body(password.Valid(text), "password", "length", passwordRule)
}

func (c *checks) required(text, field string) { c.body(text != "", field, "missing", "Required") }

func (h *Handler) register(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Invite   string `json:"invite"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	var c checks
	c.body(account.ValidUsername(body.Username), "username", "format", usernameRule)
	c.password(body.Password)
	if err := c.err(); err != nil {
		return nil, err
	}
	who, err := h.Accounts.Register(ctx, r.client, body.Username, body.Password, body.Invite)
	if err != nil {
		return nil, err
	}
	return created(map[string]string{"id": who.ID, "username": who.Username}), nil
}

func (h *Handler) login(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	var c checks
	c.required(body.Username, "username")
	c.required(body.Password, "password")
	if err := c.err(); err != nil {
		return nil, err
	}
	tokens, challenge, err := h.Auth.Login(ctx, r.client, body.Username, body.Password, r.Header.Get("DPoP"))
	if err != nil {
		return nil, err
	}
	if tokens == nil {
		return ok(map[string]any{"challenge_token": challenge, "challenge_expires_at": h.Now().Add(auth.ChallengeLifetime).Unix()}), nil
	}
	return ok(tokens), nil
}

func (h *Handler) loginTwoFactor(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		ChallengeToken string `json:"challenge_token"`
		Code           string `json:"code"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	return tokensOf(h.Auth.LoginTwoFactor(ctx, r.client, body.ChallengeToken, body.Code, r.Header.Get("DPoP")))
}

func tokensOf(tokens *auth.Tokens, err error) (*answer, error) {
	if err != nil {
		return nil, err
	}
	return ok(tokens), nil
}

func (h *Handler) passkeyLoginOptions(context.Context, *request) (*answer, error) {
	options, err := h.Auth.PasskeyLoginOptions()
	if err != nil {
		return nil, err
	}
	return ok(options), nil
}

func (h *Handler) loginPasskey(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		ChallengeToken string          `json:"challenge_token"`
		Credential     json.RawMessage `json:"credential"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	return tokensOf(h.Auth.LoginPasskey(ctx, r.client, body.ChallengeToken, body.Credential, r.Header.Get("DPoP")))
}

func (h *Handler) refresh(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	return tokensOf(h.Auth.Refresh(ctx, body.RefreshToken, r.Header.Get("DPoP")))
}

func (h *Handler) resetPassword(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Code     string `json:"code"`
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
	return done(h.Accounts.ResetPassword(ctx, r.client, body.Code, body.Password))
}

// done answers without data when an action succeeds.
func done(err error) (*answer, error) {
	if err != nil {
		return nil, err
	}
	return empty(), nil
}

// inBackground answers without data, and starts the background work that ends the action.
func (h *Handler) inBackground(err error) (*answer, error) {
	if err == nil {
		h.Wake()
	}
	return done(err)
}

func (h *Handler) deleteByLink(ctx context.Context, r *request) (*answer, error) {
	var body struct {
		Code string `json:"code"`
	}
	if err := r.decode(&body); err != nil {
		return nil, err
	}
	return done(h.Files.DeleteByLink(ctx, body.Code))
}
