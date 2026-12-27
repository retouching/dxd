// Package account manages accounts, invites, bans and blocks.
package account

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/retouching/dxd.moe/internal/auth"
	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/internal/config"
	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/token"
)

// Errors of the account management.
var (
	ErrNotFound           = errors.New("account not found")
	ErrInviteNotFound     = errors.New("invite not found")
	ErrUsernameTaken      = errors.New("username already used")
	ErrRegistrationClosed = errors.New("registration is closed or needs an invite")
	ErrInvalidLink        = errors.New("link unknown, used or expired")
	ErrRootProtected      = errors.New("the root account is managed from the cli")
	ErrRootExists         = errors.New("the root account already exists")
	ErrRootMissing        = errors.New("the root account does not exist")
)

// Lifetimes of the links created by admins.
const (
	InviteLifetime = 15 * 24 * time.Hour
	ResetLifetime  = 24 * time.Hour
)

// Permanent is the end of a ban or a block without an end.
const Permanent int64 = 0

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{3,32}$`)

// ValidUsername tells whether a username has 3 to 32 letters, digits, hyphens or underscores.
func ValidUsername(username string) bool { return usernamePattern.MatchString(username) }

type uploads interface {
	// CancelAccount cancels the unfinished uploads of an account.
	CancelAccount(ctx context.Context, accountID string) error
}

type files interface {
	// ExpireAccountFiles makes every file of an account expire, so the background work deletes them.
	ExpireAccountFiles(ctx context.Context, accountID string) error
	// DeleteAccountFiles deletes every file of an account.
	DeleteAccountFiles(ctx context.Context, accountID string) error
}

type settings interface {
	// Settings returns the settings of the site.
	Settings(ctx context.Context) (*database.Settings, error)
}

type hasher interface {
	// Hash returns the hash of a password.
	Hash(ctx context.Context, password string) (string, error)
}

// Service manages accounts.
type Service struct {
	db       *database.DB
	cache    *cache.Cache
	hasher   hasher
	settings settings
	uploads  uploads
	files    files
	site     config.Address
	now      func() time.Time
}

// Options are the parts that a Service needs.
type Options struct {
	Database *database.DB
	Cache    *cache.Cache
	Hasher   hasher
	Settings settings
	Uploads  uploads
	Files    files
	Site     config.Address
	Now      func() time.Time
}

// New returns a service.
func New(options Options) *Service {
	return &Service{
		db: options.Database, cache: options.Cache, hasher: options.Hasher, settings: options.Settings, uploads: options.Uploads,
		files: options.Files, site: options.Site, now: options.Now,
	}
}

// publicLimit counts the registrations and password resets of an IP address.
func publicLimit() cache.Limit { return cache.Limit{Name: "register", Max: 10, Window: time.Hour} }

// Register creates a user account, if the registration mode allows it.
func (s *Service) Register(ctx context.Context, client, username, text, invite string) (*database.Account, error) {
	if err := s.cache.Take(ctx, publicLimit(), client); err != nil {
		return nil, err
	}
	current, err := s.settings.Settings(ctx)
	if err != nil {
		return nil, err
	}
	invited := current.RegistrationMode == database.RegistrationInvite
	if !invited && current.RegistrationMode != database.RegistrationOpen || invited && invite == "" {
		return nil, ErrRegistrationClosed
	}
	if invited {
		if err := s.db.CheckInvite(ctx, token.HashCode(invite), s.now().Unix()); err != nil {
			return nil, translate(err)
		}
	}
	account, err := s.newAccount(ctx, username, text, database.RoleUser)
	if err != nil {
		return nil, err
	}
	if invited {
		err = s.db.CreateInvitedAccount(ctx, account, token.HashCode(invite))
	} else {
		err = s.db.CreateAccount(ctx, account)
	}
	return account, translate(err)
}

// Create adds a user or an admin, in every registration mode.
func (s *Service) Create(ctx context.Context, username, text, role string, storageLimit *int64) (*database.Account, error) {
	account, err := s.newAccount(ctx, username, text, role)
	if err != nil {
		return nil, err
	}
	account.StorageLimit = storageLimit
	return account, translate(s.db.CreateAccount(ctx, account))
}

// newAccount hashes the password last, since it is the slowest step.
func (s *Service) newAccount(ctx context.Context, username, text, role string) (*database.Account, error) {
	_, err := s.db.AccountByUsername(ctx, auth.UsernameKey(username))
	if err == nil {
		return nil, ErrUsernameTaken
	}
	if !errors.Is(err, database.ErrNotFound) {
		return nil, err
	}
	hash, err := s.hasher.Hash(ctx, text)
	if err != nil {
		return nil, err
	}
	return &database.Account{
		ID: rand.Text(), Username: username, UsernameKey: auth.UsernameKey(username), Role: role, PasswordHash: hash, CreatedAt: s.now().Unix(),
	}, nil
}

func translate(err error) error {
	switch {
	case errors.Is(err, database.ErrDuplicate):
		return ErrUsernameTaken
	case errors.Is(err, database.ErrInvalidLink):
		return ErrInvalidLink
	case errors.Is(err, database.ErrNotFound):
		return ErrNotFound
	}
	return err
}

// List returns a page of accounts and their number.
func (s *Service) List(ctx context.Context, page database.Page) ([]database.Account, int64, error) {
	return s.db.Accounts(ctx, page)
}

// Get returns an account. An account being deleted no longer exists.
func (s *Service) Get(ctx context.Context, id string) (*database.Account, error) {
	account, err := s.db.Account(ctx, id)
	if err != nil {
		return nil, translate(err)
	}
	if account.Deleting {
		return nil, ErrNotFound
	}
	return account, nil
}

// editable returns an account that the site can edit.
func (s *Service) editable(ctx context.Context, id string) (*database.Account, error) {
	account, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if account.Role == database.RoleRoot {
		return nil, ErrRootProtected
	}
	return account, nil
}

// Update changes the username, role or storage limit of an account.
func (s *Service) Update(ctx context.Context, id string, change func(*database.Account)) (*database.Account, error) {
	account, err := s.editable(ctx, id)
	if err != nil {
		return nil, err
	}
	change(account)
	account.UsernameKey = auth.UsernameKey(account.Username)
	return account, translate(s.db.UpdateAccount(ctx, account))
}

// Block stops the uploads of an account until this Unix time, or forever with Permanent.
func (s *Service) Block(ctx context.Context, id string, until int64) (*database.Account, error) {
	ctx = context.WithoutCancel(ctx) // a block without the end of the uploads would be incomplete
	account, err := s.editable(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.db.SetBlock(ctx, id, &until); err != nil {
		return nil, translate(err)
	}
	account.BlockedUntil = &until
	return account, s.uploads.CancelAccount(ctx, id)
}

// Unblock allows the uploads of an account again.
func (s *Service) Unblock(ctx context.Context, id string) error {
	if _, err := s.editable(ctx, id); err != nil {
		return err
	}
	return translate(s.db.SetBlock(ctx, id, nil))
}

// Ban closes the sessions of an account and refuses its logins until this Unix time, or forever with Permanent.
// The background work deletes the files.
func (s *Service) Ban(ctx context.Context, id string, until int64, deleteFiles bool) (*database.Account, error) {
	ctx = context.WithoutCancel(ctx)
	if _, err := s.editable(ctx, id); err != nil {
		return nil, err
	}
	if err := s.db.SetBan(ctx, id, &until); err != nil {
		return nil, translate(err)
	}
	if err := s.uploads.CancelAccount(ctx, id); err != nil {
		return nil, err
	}
	if deleteFiles {
		if err := s.files.ExpireAccountFiles(ctx, id); err != nil {
			return nil, err
		}
	}
	return s.Get(ctx, id)
}

// Unban allows the logins of an account again.
func (s *Service) Unban(ctx context.Context, id string) error {
	if _, err := s.editable(ctx, id); err != nil {
		return err
	}
	return translate(s.db.SetBan(ctx, id, nil))
}

// Delete closes an account for good. FinishDeletions then deletes its files.
func (s *Service) Delete(ctx context.Context, id string) error {
	if _, err := s.editable(ctx, id); err != nil {
		return err
	}
	return translate(s.db.StartDeletion(ctx, id))
}

func (s *Service) finishDeletion(ctx context.Context, id string) error {
	if err := s.uploads.CancelAccount(ctx, id); err != nil {
		return err
	}
	if err := s.files.DeleteAccountFiles(ctx, id); err != nil {
		return err
	}
	if err := s.db.DeleteAccount(ctx, id); !errors.Is(err, database.ErrNotFound) {
		return err
	}
	return nil // another request ended the same deletion
}

// FinishDeletions deletes the files, then the accounts, of the deletions that started.
func (s *Service) FinishDeletions(ctx context.Context) error {
	ids, err := s.db.DeletingAccounts(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range ids {
		if err := s.finishDeletion(ctx, id); err != nil {
			errs = append(errs, fmt.Errorf("account %s: %w", id, err))
		}
	}
	return errors.Join(errs...)
}

// DeleteFiles makes every file of an account expire, so the background work deletes them.
func (s *Service) DeleteFiles(ctx context.Context, id string) error {
	if _, err := s.editable(ctx, id); err != nil {
		return err
	}
	return s.files.ExpireAccountFiles(ctx, id)
}

// RemoveTwoFactor turns off TOTP.
func (s *Service) RemoveTwoFactor(ctx context.Context, id string) error {
	if _, err := s.editable(ctx, id); err != nil {
		return err
	}
	return translate(s.db.SetTOTP(ctx, id, nil, 0, nil))
}

// RemovePasskeys removes every passkey.
func (s *Service) RemovePasskeys(ctx context.Context, id string) error {
	if _, err := s.editable(ctx, id); err != nil {
		return err
	}
	return s.db.DeletePasskeys(ctx, id)
}

// RevokeAPIKey revokes the API key.
func (s *Service) RevokeAPIKey(ctx context.Context, id string) error {
	if _, err := s.editable(ctx, id); err != nil {
		return err
	}
	return s.db.DeleteAPIKey(ctx, id)
}

// APIKey returns the API key of an account, or nil when it has none.
func (s *Service) APIKey(ctx context.Context, id string) (*database.APIKey, error) {
	key, err := s.db.APIKey(ctx, id)
	if errors.Is(err, database.ErrNotFound) {
		return nil, nil //nolint:nilnil // no key is a normal answer
	}
	return key, err
}
