package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"errors"

	"github.com/retouching/dxd.moe/internal/database"
)

const totpInfo = "dxd/v1/totp"

var errSecret = errors.New("totp secret encrypted with another master key")

// Secrets encrypts the TOTP secrets in the database.
type Secrets struct {
	aead cipher.AEAD
}

// NewSecrets derives the key of the TOTP secrets from the master key.
func NewSecrets(masterKey []byte) (*Secrets, error) {
	key, err := hkdf.Key(sha256.New, masterKey, nil, totpInfo, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &Secrets{aead: aead}, nil
}

func (s *Secrets) seal(accountID, secret string) []byte {
	return s.aead.Seal(nil, nil, []byte(secret), []byte(accountID)) //nolint:gosec // NewGCMWithRandomNonce makes the nonce itself
}

func (s *Secrets) open(accountID string, sealed []byte) (string, error) {
	secret, err := s.aead.Open(nil, nil, sealed, []byte(accountID))
	if err != nil {
		return "", errSecret
	}
	return string(secret), nil
}

// Reencrypt encrypts the secrets of an account with another master key.
func (s *Secrets) Reencrypt(account *database.Account, next *Secrets) error {
	for _, sealed := range []*[]byte{&account.TOTPSecret, &account.TOTPPending} {
		if len(*sealed) == 0 {
			continue
		}
		secret, err := s.open(account.ID, *sealed)
		if err != nil {
			return err
		}
		*sealed = next.seal(account.ID, secret)
	}
	return nil
}
