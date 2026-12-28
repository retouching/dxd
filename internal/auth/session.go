package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/token"
)

// Identity tells who sends a request.
type Identity struct {
	Account *database.Account // nil for an anonymous session
	Session *database.Session // nil for an anonymous session or an API key
	Visitor string            // ID of an anonymous session, empty for an account
}

// Tokens are the tokens of an account session.
type Tokens struct {
	AccessToken      string `json:"access_token"`
	AccessExpiresAt  int64  `json:"access_expires_at"`
	RefreshToken     string `json:"refresh_token"`
	RefreshExpiresAt int64  `json:"refresh_expires_at"`
}

// AnonymousToken is the token of an anonymous session.
type AnonymousToken struct {
	AccessToken     string `json:"access_token"`
	AccessExpiresAt int64  `json:"access_expires_at"`
}

// Anonymous opens an anonymous session.
func (s *Service) Anonymous() (*AnonymousToken, error) {
	text, err := s.signer.Sign(token.Anonymous, token.Claims{}, AnonymousLifetime)
	if err != nil {
		return nil, err
	}
	return &AnonymousToken{AccessToken: text, AccessExpiresAt: s.now().Add(AnonymousLifetime).Unix()}, nil
}

// Visitor returns the identity of an anonymous session. It refuses the session of an account.
func (s *Service) Visitor(text string) (*Identity, error) {
	claims, err := s.signer.Parse(token.Anonymous, text)
	if err != nil {
		return nil, ErrUnauthenticated
	}
	return &Identity{Visitor: claims.ID}, nil
}

// Session returns the identity of a session token.
func (s *Service) Session(ctx context.Context, text string) (*Identity, error) {
	if visitor, err := s.Visitor(text); err == nil {
		return visitor, nil
	}
	claims, err := s.signer.Parse(token.Access, text)
	if err != nil {
		return nil, ErrUnauthenticated
	}
	now := s.now().Unix()
	session, account, err := s.db.Session(ctx, claims.Session, now)
	if errors.Is(err, database.ErrNotFound) {
		return nil, ErrUnauthenticated
	}
	if err != nil {
		return nil, err
	}
	if account.ID != claims.Subject || account.Banned(now) {
		return nil, ErrUnauthenticated
	}
	return &Identity{Account: account, Session: session}, nil
}

// APIKey returns the identity of an API key.
func (s *Service) APIKey(ctx context.Context, text string) (*Identity, error) {
	claims, err := s.signer.Parse(token.APIKey, text)
	if err != nil {
		return nil, ErrUnauthenticated
	}
	account, err := s.db.APIKeyAccount(ctx, claims.Subject, claims.ID)
	if errors.Is(err, database.ErrNotFound) {
		return nil, ErrUnauthenticated
	}
	if err != nil {
		return nil, err
	}
	if account.Banned(s.now().Unix()) {
		return nil, ErrUnauthenticated
	}
	return &Identity{Account: account}, nil
}

// CreateAPIKey creates the API key of an account. The previous one stops working.
func (s *Service) CreateAPIKey(ctx context.Context, account *database.Account) (string, error) {
	key := &database.APIKey{AccountID: account.ID, KeyID: rand.Text(), CreatedAt: s.now().Unix()}
	text, err := s.signAPIKey(key)
	if err != nil {
		return "", err
	}
	return text, s.db.SaveAPIKey(ctx, key)
}

// ReadAPIKey returns the current API key of an account.
func (s *Service) ReadAPIKey(ctx context.Context, account *database.Account) (string, error) {
	key, err := s.db.APIKey(ctx, account.ID)
	if err != nil {
		return "", err
	}
	return s.signAPIKey(key)
}

// signAPIKey returns the text of an API key. The database does not keep it, because the same record always gives the same text.
func (s *Service) signAPIKey(key *database.APIKey) (string, error) {
	return s.signer.Sign(token.APIKey, token.Claims{RegisteredClaims: jwt.RegisteredClaims{
		ID: key.KeyID, Subject: key.AccountID, IssuedAt: jwt.NewNumericDate(time.Unix(key.CreatedAt, 0)),
	}}, 0)
}

// RevokeAPIKey revokes the API key of an account.
func (s *Service) RevokeAPIKey(ctx context.Context, account *database.Account) error {
	return s.db.DeleteAPIKey(ctx, account.ID)
}

// openSession ends a valid login. Only then does a banned account learn about its ban.
func (s *Service) openSession(ctx context.Context, account *database.Account, thumbprint string) (*Tokens, error) {
	now := s.now()
	if account.Banned(now.Unix()) {
		return nil, &BannedError{Until: *account.BannedUntil}
	}
	session := &database.Session{
		ID: rand.Text(), AccountID: account.ID, RefreshID: rand.Text(), KeyThumbprint: thumbprint,
		CreatedAt: now.Unix(), ExpiresAt: now.Add(SessionLifetime).Unix(),
	}
	if err := s.db.CreateSession(ctx, session); err != nil {
		return nil, err
	}
	return s.tokens(session, session.RefreshID)
}

func (s *Service) tokens(session *database.Session, refreshID string) (*Tokens, error) {
	left := time.Unix(session.ExpiresAt, 0).Sub(s.now())
	accessLifetime := min(AccessLifetime, left)
	claims := token.Claims{RegisteredClaims: jwt.RegisteredClaims{Subject: session.AccountID}, Session: session.ID}
	access, err := s.signer.Sign(token.Access, claims, accessLifetime)
	if err != nil {
		return nil, err
	}
	claims.ID = refreshID
	claims.Thumbprint = session.KeyThumbprint
	refresh, err := s.signer.Sign(token.Refresh, claims, left)
	if err != nil {
		return nil, err
	}
	return &Tokens{
		AccessToken: access, AccessExpiresAt: s.now().Add(accessLifetime).Unix(),
		RefreshToken: refresh, RefreshExpiresAt: session.ExpiresAt,
	}, nil
}

// Refresh replaces the tokens of a session. The use of an old refresh token closes the session, except just after its replacement:
// two tabs of a browser can send the same token, and both then get the current one.
func (s *Service) Refresh(ctx context.Context, refreshToken, proof string) (*Tokens, error) {
	claims, err := s.signer.Parse(token.Refresh, refreshToken)
	if err != nil {
		return nil, ErrRefreshRefused
	}
	thumbprint, err := s.checkProof(ctx, "/v1/auth/refresh", proof)
	if err != nil {
		return nil, ErrRefreshRefused
	}
	now := s.now().Unix()
	session, account, err := s.db.Session(ctx, claims.Session, now)
	if errors.Is(err, database.ErrNotFound) {
		return nil, ErrRefreshRefused
	}
	if err != nil {
		return nil, err
	}
	if thumbprint != session.KeyThumbprint || account.ID != claims.Subject || account.Banned(now) {
		return nil, ErrRefreshRefused
	}
	refreshID, replaced := rand.Text(), "refreshed:"+s.signer.Fingerprint("refresh", claims.ID)
	if claims.ID == session.RefreshID {
		// Written before the change, so the other tab finds it.
		s.cache.Set(ctx, replaced, []byte{1}, refreshGrace)
	}
	err = s.db.RotateSession(ctx, session.ID, claims.ID, refreshID)
	if errors.Is(err, database.ErrNotFound) {
		if _, recent := s.cache.Get(ctx, replaced); recent {
			return s.currentTokens(ctx, session.ID)
		}
		s.log.WarnContext(ctx, "old refresh token used, session closed")
		if err := s.db.DeleteSession(ctx, session.ID); err != nil {
			return nil, err
		}
		return nil, ErrRefreshRefused
	}
	if err != nil {
		return nil, err
	}
	return s.tokens(session, refreshID)
}

// currentTokens returns tokens with the refresh ID that another request just saved.
func (s *Service) currentTokens(ctx context.Context, sessionID string) (*Tokens, error) {
	session, _, err := s.db.Session(ctx, sessionID, s.now().Unix())
	if errors.Is(err, database.ErrNotFound) {
		return nil, ErrRefreshRefused
	}
	if err != nil {
		return nil, err
	}
	return s.tokens(session, session.RefreshID)
}

// Logout closes a session.
func (s *Service) Logout(ctx context.Context, session *database.Session) error {
	return s.db.DeleteSession(ctx, session.ID)
}

// InSudo tells whether sensitive actions are allowed.
func (s *Service) InSudo(session *database.Session) bool {
	return session != nil && session.SudoUntil > s.now().Unix()
}

// Sudo opens sudo mode with a code when the account has TOTP, otherwise with its password. It returns when it ends.
func (s *Service) Sudo(ctx context.Context, client string, identity *Identity, secret string) (int64, error) {
	success, err := s.attempt(ctx, client, identity.Account.UsernameKey)
	if err != nil {
		return 0, err
	}
	if identity.Account.HasTOTP() {
		err = s.checkCode(ctx, identity.Account, secret)
	} else {
		err = s.checkPassword(ctx, identity.Account, secret)
	}
	if err != nil {
		return 0, err
	}
	success()
	until := s.now().Add(SudoLifetime).Unix()
	return until, s.db.SetSudo(ctx, identity.Session.ID, until)
}

// ChangePassword replaces the password of an account and closes its other sessions.
func (s *Service) ChangePassword(ctx context.Context, identity *Identity, newPassword string) error {
	if err := editable(identity.Account); err != nil {
		return err
	}
	hash, err := s.hasher.Hash(ctx, newPassword)
	if err != nil {
		return err
	}
	return s.db.SetPassword(ctx, identity.Account.ID, hash, identity.Session.ID)
}
