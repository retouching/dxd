package auth

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/golang-jwt/jwt/v5"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/token"
)

// Steps that a challenge token can finish.
const (
	purposeTwoFactor       = "two-factor"
	purposePasskeyLogin    = "passkey-login"
	purposePasskeyRegister = "passkey-register"
)

// UsernameKey returns the form used to compare usernames.
func UsernameKey(username string) string { return strings.ToLower(username) }

// Login checks a username and a password. It returns tokens, or a challenge token when the account has TOTP.
func (s *Service) Login(ctx context.Context, client, username, password, proof string) (tokens *Tokens, challenge string, err error) {
	thumbprint, err := s.checkProof(ctx, "/v1/auth/login", proof)
	if err != nil {
		return nil, "", err
	}
	key := UsernameKey(username)
	success, err := s.attempt(ctx, client, key)
	if err != nil {
		return nil, "", err
	}
	account, err := s.db.AccountByUsername(ctx, key)
	if errors.Is(err, database.ErrNotFound) {
		if _, _, err := s.hasher.Verify(ctx, s.dummyHash, password); err != nil {
			return nil, "", err
		}
		return nil, "", ErrInvalidCredentials
	}
	if err != nil {
		return nil, "", err
	}
	if err := s.checkPassword(ctx, account, password); err != nil {
		return nil, "", err
	}
	success()
	if account.HasTOTP() {
		challenge, err = s.signer.Sign(token.Challenge, token.Claims{
			RegisteredClaims: jwt.RegisteredClaims{Subject: account.ID}, Purpose: purposeTwoFactor, Thumbprint: thumbprint,
		}, ChallengeLifetime)
		return nil, challenge, err
	}
	tokens, err = s.openSession(ctx, account, thumbprint)
	return tokens, "", err
}

func (s *Service) checkPassword(ctx context.Context, account *database.Account, password string) error {
	match, outdated, err := s.hasher.Verify(ctx, account.PasswordHash, password)
	if err != nil {
		return err
	}
	if !match {
		return ErrInvalidCredentials
	}
	if !outdated {
		return nil
	}
	hash, err := s.hasher.Hash(ctx, password)
	if err != nil {
		return err
	}
	if err := s.db.UpgradePasswordHash(ctx, account.ID, account.PasswordHash, hash); err != nil {
		s.log.WarnContext(ctx, "password hash not updated", slog.Any("error", err))
	}
	return nil
}

// LoginTwoFactor ends a login with a TOTP or recovery code.
func (s *Service) LoginTwoFactor(ctx context.Context, client, challenge, code, proof string) (*Tokens, error) {
	thumbprint, err := s.checkProof(ctx, "/v1/auth/login/two-factor", proof)
	if err != nil {
		return nil, err
	}
	claims, err := s.signer.Parse(token.Challenge, challenge)
	if err != nil || claims.Purpose != purposeTwoFactor || claims.Thumbprint != thumbprint {
		return nil, ErrChallengeInvalid
	}
	account, err := s.db.Account(ctx, claims.Subject)
	if errors.Is(err, database.ErrNotFound) || (err == nil && !account.HasTOTP()) {
		return nil, ErrChallengeInvalid
	}
	if err != nil {
		return nil, err
	}
	success, err := s.attempt(ctx, client, account.UsernameKey)
	if err != nil {
		return nil, err
	}
	if err := s.checkCode(ctx, account, code); err != nil {
		return nil, err
	}
	success()
	// A wrong code does not end the challenge, so people can type it again.
	if !s.useChallenge(ctx, claims) {
		return nil, ErrChallengeInvalid
	}
	return s.openSession(ctx, account, thumbprint)
}

// useChallenge tells whether a challenge is used for the first time.
func (s *Service) useChallenge(ctx context.Context, claims *token.Claims) bool {
	return s.cache.Add(ctx, "challenge:"+s.signer.Fingerprint("challenge", claims.ID), ChallengeLifetime)
}
