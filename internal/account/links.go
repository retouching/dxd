package account

import (
	"context"
	"crypto/rand"
	"errors"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/token"
)

// Link is a secret link created by an admin. It is shown once.
type Link struct {
	ID        string `json:"id,omitempty"`
	URL       string `json:"url"`
	CreatedAt int64  `json:"created_at"`
	ExpiresAt int64  `json:"expires_at"`
}

// CreateInvites creates links that each allow one registration.
func (s *Service) CreateInvites(ctx context.Context, count int) ([]Link, error) {
	now := s.now()
	links, invites := make([]Link, count), make([]database.Invite, count)
	for i := range invites {
		code, hash := token.NewCode()
		invites[i] = database.Invite{ID: rand.Text(), CodeHash: hash, CreatedAt: now.Unix(), ExpiresAt: now.Add(InviteLifetime).Unix()}
		// The code is in the fragment, which browsers never send to the server.
		links[i] = Link{ID: invites[i].ID, URL: s.site.Join("/register#" + code), CreatedAt: invites[i].CreatedAt, ExpiresAt: invites[i].ExpiresAt}
	}
	return links, s.db.CreateInvites(ctx, invites)
}

// Invites returns a page of unused invites and their number.
func (s *Service) Invites(ctx context.Context, page database.Page) ([]database.Invite, int64, error) {
	return s.db.Invites(ctx, page, s.now().Unix())
}

// CancelInvite cancels an invite.
func (s *Service) CancelInvite(ctx context.Context, id string) error {
	err := s.db.DeleteInvite(ctx, id)
	if errors.Is(err, database.ErrNotFound) {
		return ErrInviteNotFound
	}
	return err
}

// CreateResetLink creates a link that changes the password once. It replaces the previous one.
func (s *Service) CreateResetLink(ctx context.Context, id string) (*Link, error) {
	if _, err := s.editable(ctx, id); err != nil {
		return nil, err
	}
	now := s.now()
	code, hash := token.NewCode()
	reset := &database.PasswordReset{AccountID: id, CodeHash: hash, CreatedAt: now.Unix(), ExpiresAt: now.Add(ResetLifetime).Unix()}
	if err := s.db.SavePasswordReset(ctx, reset); err != nil {
		return nil, err
	}
	return &Link{URL: s.site.Join("/reset#" + code), CreatedAt: reset.CreatedAt, ExpiresAt: reset.ExpiresAt}, nil
}

// ResetPassword uses a reset link. It closes every session of the account and does not turn off TOTP.
func (s *Service) ResetPassword(ctx context.Context, client, code, text string) error {
	if err := s.cache.Take(ctx, publicLimit(), client); err != nil {
		return err
	}
	now, hash := s.now().Unix(), token.HashCode(code)
	account, err := s.db.PasswordResetAccount(ctx, hash, now)
	if err != nil {
		return translate(err)
	}
	if account.Role == database.RoleRoot {
		return ErrInvalidLink
	}
	passwordHash, err := s.hasher.Hash(ctx, text)
	if err != nil {
		return err
	}
	return translate(s.db.ResetPassword(ctx, account.ID, hash, passwordHash, now))
}

// CreateRoot creates the root account.
func (s *Service) CreateRoot(ctx context.Context, username, text string) error {
	_, err := s.db.RootAccount(ctx)
	if err == nil {
		return ErrRootExists
	}
	if !errors.Is(err, database.ErrNotFound) {
		return err
	}
	_, err = s.Create(ctx, username, text, database.RoleRoot, nil)
	return err
}

// SetRootPassword changes the password of the root account and closes its sessions.
func (s *Service) SetRootPassword(ctx context.Context, text string) error {
	root, err := s.db.RootAccount(ctx)
	if errors.Is(err, database.ErrNotFound) {
		return ErrRootMissing
	}
	if err != nil {
		return err
	}
	hash, err := s.hasher.Hash(ctx, text)
	if err != nil {
		return err
	}
	return s.db.SetPassword(ctx, root.ID, hash, "")
}
