// Package auth handles logins, sessions, TOTP, passkeys and API keys.
package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/internal/config"
	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/password"
	"github.com/retouching/dxd.moe/internal/token"
)

// Errors of the login and of the account security.
var (
	ErrUnauthenticated       = errors.New("no valid session")
	ErrInvalidCredentials    = errors.New("wrong username or password")
	ErrChallengeInvalid      = errors.New("login step expired or already used")
	ErrInvalidCode           = errors.New("wrong or used code")
	ErrPasskeyRefused        = errors.New("passkey refused")
	ErrPasskeyInvalid        = errors.New("passkey cannot be added")
	ErrTooManyPasskeys       = database.ErrTooManyPasskeys
	ErrRefreshRefused        = errors.New("refresh refused")
	ErrProofInvalid          = errors.New("invalid DPoP proof")
	ErrTwoFactorAlreadySetUp = errors.New("totp is already active")
	ErrTwoFactorSetupMissing = errors.New("totp is not set up, or its setup expired")
	ErrTwoFactorNeeded       = errors.New("admins cannot turn off totp")
	ErrRootProtected         = errors.New("the root account is managed from the cli")
)

// BannedError is returned after a valid login on a banned account.
type BannedError struct {
	Until int64 // Unix seconds, 0 for a permanent ban
}

// Error says that the account is banned.
func (*BannedError) Error() string { return "account banned" }

// Lifetimes of the tokens and of sudo mode.
const (
	AnonymousLifetime = 5 * time.Minute
	AccessLifetime    = 15 * time.Minute
	SessionLifetime   = 7 * 24 * time.Hour
	SudoLifetime      = 10 * time.Minute
	ChallengeLifetime = 5 * time.Minute
	SetupLifetime     = 5 * time.Minute // of a TOTP secret that is not confirmed

	// refreshGrace is how long a replaced refresh token still works, for two tabs that refresh together.
	refreshGrace = 10 * time.Second
)

// MaxPasskeys is the number of passkeys that an account can have.
const MaxPasskeys = 20

// Service handles logins and sessions.
type Service struct {
	db        *database.DB
	cache     *cache.Cache
	signer    *token.Signer
	hasher    *password.Hasher
	secrets   *Secrets
	passkeys  *webauthn.WebAuthn
	api       config.Address
	issuer    string
	dummyHash string
	log       *slog.Logger
	now       func() time.Time
}

// Options are the parts that a Service needs.
type Options struct {
	Database *database.DB
	Cache    *cache.Cache
	Signer   *token.Signer
	Hasher   *password.Hasher
	Secrets  *Secrets
	Site     config.Address
	API      config.Address
	Log      *slog.Logger
	Now      func() time.Time
}

// New returns a service.
func New(ctx context.Context, options Options) (*Service, error) {
	passkeys, err := newWebAuthn(options.Site)
	if err != nil {
		return nil, fmt.Errorf("set up passkeys: %w", err)
	}
	// Unknown usernames are compared with this hash, so they take as long as the others.
	dummyHash, err := options.Hasher.Hash(ctx, rand.Text())
	if err != nil {
		return nil, err
	}
	return &Service{
		db: options.Database, cache: options.Cache, signer: options.Signer, hasher: options.Hasher, secrets: options.Secrets,
		passkeys: passkeys, api: options.API, issuer: options.Site.Hostname(), dummyHash: dummyHash, log: options.Log, now: options.Now,
	}, nil
}

func accountLimit() cache.Limit {
	return cache.Limit{Name: "login-account", Max: 10, Window: 15 * time.Minute}
}

func addressLimit() cache.Limit {
	return cache.Limit{Name: "login-address", Max: 50, Window: 15 * time.Minute}
}

// attempt counts one try before the secret is checked, so parallel requests cannot go over the limit.
// The returned function takes it back after a success.
func (s *Service) attempt(ctx context.Context, client, usernameKey string) (success func(), err error) {
	pair := s.signer.Fingerprint("login", client+":"+usernameKey)
	if err := s.cache.Take(ctx, accountLimit(), pair); err != nil {
		return nil, err
	}
	if err := s.cache.Take(ctx, addressLimit(), client); err != nil {
		s.cache.Refund(ctx, accountLimit(), pair)
		return nil, err
	}
	return func() {
		s.cache.Refund(ctx, accountLimit(), pair)
		s.cache.Refund(ctx, addressLimit(), client)
	}, nil
}

func editable(account *database.Account) error {
	if account.Role == database.RoleRoot {
		return ErrRootProtected
	}
	return nil
}
