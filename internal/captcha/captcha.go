// Package captcha asks Cloudflare Turnstile or hCaptcha whether a visitor solved the captcha of the site.
package captcha

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/internal/config"
	"github.com/retouching/dxd.moe/internal/token"
)

// Errors of a check.
var (
	// ErrRequired means that the visitor must solve a captcha before this action.
	ErrRequired = errors.New("captcha required")
	// ErrRefused means that the visitor must solve a new captcha.
	ErrRefused = errors.New("captcha refused")
	// ErrUnavailable means that the provider gave no verdict. The captcha is then not valid.
	ErrUnavailable = errors.New("captcha not checked")
)

const (
	// timeout is the longest wait for the provider.
	timeout = 10 * time.Second
	// maxAnswer is the most that dxd reads of the answer of the provider.
	maxAnswer = 64 * 1024
	// lifetime is how long a used token is remembered. A Turnstile token lasts 5 minutes, and one of hCaptcha 2 minutes.
	lifetime = 5 * time.Minute
	// uploadLifetime is how long the uploads that a captcha allows can wait.
	uploadLifetime = 24 * time.Hour
)

// addressOf returns where a provider checks its tokens.
func addressOf(provider string) string {
	if provider == config.HCaptcha {
		return "https://api.hcaptcha.com/siteverify"
	}
	return "https://challenges.cloudflare.com/turnstile/v0/siteverify"
}

// Checker checks the tokens of one provider, and remembers what each solved captcha allows. A nil Checker is a site without a captcha.
type Checker struct {
	settings config.Captcha
	session  time.Duration
	address  string
	client   *http.Client
	cache    *cache.Cache
	signer   *token.Signer
}

// Options are the parts that a Checker needs.
type Options struct {
	Settings config.Captcha
	Session  time.Duration // how long an anonymous session lasts
	Address  string        // replaces the address of the provider, for tests
	Cache    *cache.Cache
	Signer   *token.Signer
}

// New returns a checker.
func New(options Options) *Checker {
	address := options.Address
	if address == "" {
		address = addressOf(options.Settings.Provider)
	}
	client := &http.Client{
		Timeout: timeout,
		// The secret key only goes to the address of the provider.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &Checker{settings: options.Settings, session: options.Session, address: address, client: client, cache: options.Cache, signer: options.Signer}
}

// Solve checks a captcha. It then lets an anonymous session start logins, and allows the next anonymous uploads of a client.
// They replace the ones that a previous captcha of this client still allowed.
func (c *Checker) Solve(ctx context.Context, text, session, client string) error {
	if err := c.Check(ctx, text); err != nil {
		return err
	}
	c.cache.Set(ctx, sessionKey(session), []byte{1}, c.session)
	c.cache.Set(ctx, uploadsKey(client), []byte(rand.Text()), uploadLifetime)
	return nil
}

func sessionKey(session string) string { return "captcha-session:" + session }
func uploadsKey(client string) string  { return "captcha-uploads:" + client }

// CheckSession returns ErrRequired if nobody solved a captcha in this anonymous session.
func (c *Checker) CheckSession(ctx context.Context, session string) error {
	if c == nil {
		return nil
	}
	if _, solved := c.cache.Get(ctx, sessionKey(session)); !solved {
		return ErrRequired
	}
	return nil
}

// CountUpload counts an anonymous upload of a client. It returns ErrRequired when the last captcha of this client allows no more.
func (c *Checker) CountUpload(ctx context.Context, client string) error {
	if c == nil {
		return nil
	}
	solved, found := c.cache.Get(ctx, uploadsKey(client))
	if !found {
		return ErrRequired
	}
	// Each captcha has its own counter, so a new one starts again from zero.
	limit := cache.Limit{Name: "captcha-uploads", Max: c.settings.Uploads, Window: uploadLifetime}
	if err := c.cache.Take(ctx, limit, string(solved)); err != nil {
		return ErrRequired
	}
	return nil
}

// verdict is the answer of both providers.
type verdict struct {
	Success bool     `json:"success"`
	Errors  []string `json:"error-codes"`
}

// Check returns nil once for each solved captcha. The text is the token that the captcha gave to the browser.
func (c *Checker) Check(ctx context.Context, text string) error {
	result, err := c.ask(ctx, text)
	switch {
	case err != nil:
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	case !result.Success && fromVisitor(result.Errors):
		return ErrRefused
	case !result.Success:
		return fmt.Errorf("%w: %s answers %q", ErrUnavailable, c.settings.Provider, result.Errors)
	}
	// Turnstile can accept the same token again for a few seconds.
	if !c.cache.Add(ctx, "captcha:"+c.signer.Fingerprint("captcha", text), lifetime) {
		return ErrRefused
	}
	return nil
}

// fromVisitor tells whether a refusal comes from the token. The other errors come from the config or from the provider.
func fromVisitor(codes []string) bool {
	for _, code := range codes {
		switch code {
		case "missing-input-response", "invalid-input-response", "timeout-or-duplicate", "expired-input-response", "already-seen-response":
		default:
			return false
		}
	}
	return true
}

func (c *Checker) ask(ctx context.Context, text string) (_ *verdict, err error) {
	form := url.Values{"secret": {c.settings.SecretKey.Reveal()}, "response": {text}}
	if c.settings.Provider == config.HCaptcha {
		form.Set("sitekey", c.settings.SiteKey) // otherwise, the token of an easier captcha of the same account works too
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.address, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := c.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, response.Body.Close()) }()
	result := &verdict{}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxAnswer)).Decode(result); err != nil {
		return nil, fmt.Errorf("answer %d: %w", response.StatusCode, err)
	}
	if result.Success && response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("answer %d", response.StatusCode)
	}
	return result, nil
}
