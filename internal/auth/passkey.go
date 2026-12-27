package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/golang-jwt/jwt/v5"

	"github.com/retouching/dxd.moe/internal/config"
	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/token"
)

// Passkey describes a passkey to its owner.
type Passkey struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	CreatedAt  int64  `json:"created_at"`
	LastUsedAt *int64 `json:"last_used_at"`
}

// PasskeyOptions starts the use or the creation of a passkey in the browser.
type PasskeyOptions struct {
	ChallengeToken string `json:"challenge_token"`
	Options        any    `json:"options"`
}

func newWebAuthn(site config.Address) (*webauthn.WebAuthn, error) {
	timeout := webauthn.TimeoutConfig{Timeout: ChallengeLifetime, TimeoutUVD: ChallengeLifetime}
	return webauthn.New(&webauthn.Config{
		RPID:          site.Hostname(),
		RPDisplayName: site.Hostname(),
		RPOrigins:     []string{site.Origin()},
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			RequireResidentKey: protocol.ResidentKeyRequired(),
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			UserVerification:   protocol.VerificationRequired,
		},
		Timeouts: webauthn.TimeoutsConfig{Login: timeout, Registration: timeout},
	})
}

// passkeyUser is an account as the webauthn library sees it.
type passkeyUser struct {
	account     *database.Account
	passkeys    []database.Passkey
	credentials []webauthn.Credential // of the passkeys, in the same order
}

func (u *passkeyUser) WebAuthnID() []byte                         { return []byte(u.account.ID) }
func (u *passkeyUser) WebAuthnName() string                       { return u.account.Username }
func (u *passkeyUser) WebAuthnDisplayName() string                { return u.account.Username }
func (u *passkeyUser) WebAuthnCredentials() []webauthn.Credential { return u.credentials }

func (s *Service) passkeyUser(ctx context.Context, account *database.Account) (*passkeyUser, error) {
	passkeys, err := s.db.Passkeys(ctx, account.ID)
	if err != nil {
		return nil, err
	}
	user := &passkeyUser{account: account, passkeys: passkeys, credentials: make([]webauthn.Credential, len(passkeys))}
	for i := range passkeys {
		data, err := s.secrets.openPasskey(&passkeys[i], passkeyCredential, passkeys[i].Credential)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &user.credentials[i]); err != nil {
			return nil, err
		}
	}
	return user, nil
}

// passkey returns the passkey of a credential, or nil.
func (u *passkeyUser) passkey(credentialID []byte) *database.Passkey {
	for i := range u.passkeys {
		if bytes.Equal(u.passkeys[i].CredentialID, credentialID) {
			return &u.passkeys[i]
		}
	}
	return nil
}

// encodeCredential returns what a login needs from a passkey. The attestation describes the device, and nothing here reads it.
func encodeCredential(credential *webauthn.Credential) ([]byte, error) {
	kept := *credential
	kept.Attestation = webauthn.CredentialAttestation{}
	return json.Marshal(kept)
}

func (s *Service) passkeyChallenge(purpose, accountID string, session *webauthn.SessionData, options any) (*PasskeyOptions, error) {
	ceremony, err := json.Marshal(session)
	if err != nil {
		return nil, err
	}
	text, err := s.signer.Sign(token.Challenge, token.Claims{
		RegisteredClaims: jwt.RegisteredClaims{Subject: accountID}, Purpose: purpose, Ceremony: ceremony,
	}, ChallengeLifetime)
	if err != nil {
		return nil, err
	}
	return &PasskeyOptions{ChallengeToken: text, Options: options}, nil
}

// usePasskeyChallenge reads a challenge, which works for one try only.
func (s *Service) usePasskeyChallenge(ctx context.Context, text, purpose, accountID string) (*webauthn.SessionData, error) {
	claims, err := s.signer.Parse(token.Challenge, text)
	if err != nil || claims.Purpose != purpose || claims.Subject != accountID {
		return nil, ErrChallengeInvalid
	}
	session := &webauthn.SessionData{}
	if err := json.Unmarshal(claims.Ceremony, session); err != nil {
		return nil, ErrChallengeInvalid
	}
	if !s.useChallenge(ctx, claims) {
		return nil, ErrChallengeInvalid
	}
	return session, nil
}

// PasskeyLoginOptions starts a passkey login.
func (s *Service) PasskeyLoginOptions() (*PasskeyOptions, error) {
	assertion, session, err := s.passkeys.BeginDiscoverableLogin()
	if err != nil {
		return nil, err
	}
	return s.passkeyChallenge(purposePasskeyLogin, "", session, assertion)
}

// LoginPasskey ends a passkey login. It needs no password or TOTP code.
func (s *Service) LoginPasskey(ctx context.Context, client, challenge string, credential []byte, proof string) (*Tokens, error) {
	thumbprint, err := s.checkProof(ctx, "/v1/auth/passkey", proof)
	if err != nil {
		return nil, err
	}
	session, err := s.usePasskeyChallenge(ctx, challenge, purposePasskeyLogin, "")
	if err != nil {
		return nil, err
	}
	if err := s.cache.Take(ctx, addressLimit(), client); err != nil {
		return nil, err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(credential)
	if err != nil {
		return nil, ErrPasskeyRefused
	}
	var user *passkeyUser
	var failure error // the library hides the errors of this function
	_, used, err := s.passkeys.ValidatePasskeyLogin(func(_, userHandle []byte) (webauthn.User, error) {
		var account *database.Account
		if account, failure = s.db.Account(ctx, string(userHandle)); failure != nil {
			return nil, failure
		}
		if user, failure = s.passkeyUser(ctx, account); failure != nil {
			return nil, failure
		}
		return user, nil
	}, *session, parsed)
	if failure != nil && !errors.Is(failure, database.ErrNotFound) {
		return nil, failure
	}
	if err != nil {
		return nil, ErrPasskeyRefused
	}
	passkey := user.passkey(used.ID)
	if passkey == nil {
		return nil, ErrPasskeyRefused
	}
	if used.Authenticator.CloneWarning {
		s.log.WarnContext(ctx, "passkey refused, its counter went back", slog.String("account", passkey.AccountID))
		return nil, ErrPasskeyRefused
	}
	data, err := encodeCredential(used)
	if err != nil {
		return nil, err
	}
	if err := s.db.UsePasskey(ctx, passkey.ID, s.secrets.sealPasskey(passkey, passkeyCredential, data), s.now().Unix()); err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, ErrPasskeyRefused
		}
		return nil, err
	}
	s.cache.Refund(ctx, addressLimit(), client)
	return s.openSession(ctx, user.account, thumbprint)
}

// Passkeys returns the passkeys of an account.
func (s *Service) Passkeys(ctx context.Context, account *database.Account) ([]Passkey, error) {
	stored, err := s.db.Passkeys(ctx, account.ID)
	if err != nil {
		return nil, err
	}
	passkeys := make([]Passkey, len(stored))
	for i := range stored {
		name, err := s.secrets.openPasskey(&stored[i], passkeyName, stored[i].Name)
		if err != nil {
			return nil, err
		}
		passkeys[i] = Passkey{ID: stored[i].ID, Name: string(name), CreatedAt: stored[i].CreatedAt, LastUsedAt: stored[i].LastUsedAt}
	}
	return passkeys, nil
}

// NewPasskeyOptions starts the creation of a passkey.
func (s *Service) NewPasskeyOptions(ctx context.Context, account *database.Account) (*PasskeyOptions, error) {
	if err := editable(account); err != nil {
		return nil, err
	}
	user, err := s.passkeyUser(ctx, account)
	if err != nil {
		return nil, err
	}
	if len(user.credentials) >= MaxPasskeys {
		return nil, ErrTooManyPasskeys
	}
	exclusions := make([]protocol.CredentialDescriptor, len(user.credentials))
	for i := range user.credentials {
		exclusions[i] = user.credentials[i].Descriptor()
	}
	creation, session, err := s.passkeys.BeginRegistration(user, webauthn.WithExclusions(exclusions))
	if err != nil {
		return nil, err
	}
	return s.passkeyChallenge(purposePasskeyRegister, account.ID, session, creation)
}

// AddPasskey adds the passkey created by the browser.
func (s *Service) AddPasskey(ctx context.Context, account *database.Account, challenge, name string, credential []byte) (*Passkey, error) {
	if err := editable(account); err != nil {
		return nil, err
	}
	session, err := s.usePasskeyChallenge(ctx, challenge, purposePasskeyRegister, account.ID)
	if err != nil {
		return nil, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(credential)
	if err != nil {
		return nil, ErrPasskeyInvalid
	}
	created, err := s.passkeys.CreateCredential(&passkeyUser{account: account}, *session, parsed)
	if err != nil {
		return nil, ErrPasskeyInvalid
	}
	data, err := encodeCredential(created)
	if err != nil {
		return nil, err
	}
	passkey := &database.Passkey{ID: rand.Text(), AccountID: account.ID, CredentialID: created.ID, CreatedAt: s.now().Unix()}
	passkey.Credential = s.secrets.sealPasskey(passkey, passkeyCredential, data)
	passkey.Name = s.secrets.sealPasskey(passkey, passkeyName, []byte(name))
	err = s.db.CreatePasskey(ctx, passkey, MaxPasskeys)
	if errors.Is(err, database.ErrDuplicate) {
		return nil, ErrPasskeyInvalid
	}
	if err != nil {
		return nil, err
	}
	return &Passkey{ID: passkey.ID, Name: name, CreatedAt: passkey.CreatedAt}, nil
}

// RenamePasskey changes the name of a passkey.
func (s *Service) RenamePasskey(ctx context.Context, account *database.Account, id, name string) error {
	passkey := &database.Passkey{ID: id, AccountID: account.ID}
	return s.db.RenamePasskey(ctx, account.ID, id, s.secrets.sealPasskey(passkey, passkeyName, []byte(name)))
}

// DeletePasskey removes a passkey.
func (s *Service) DeletePasskey(ctx context.Context, account *database.Account, id string) error {
	return s.db.DeletePasskey(ctx, account.ID, id)
}
