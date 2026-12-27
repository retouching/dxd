package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"errors"

	"github.com/retouching/dxd.moe/internal/database"
)

const (
	totpInfo    = "dxd/v1/totp"
	passkeyInfo = "dxd/v1/passkey" //nolint:gosec // the purpose of a key, not a key
)

// Encrypted fields of a passkey. Each one is authenticated with its name, so two fields cannot be swapped.
const (
	passkeyCredential = "credential"
	passkeyName       = "name"
)

var errSecret = errors.New("secret encrypted with another master key")

// Secrets encrypts the TOTP secrets and the passkeys in the database.
type Secrets struct {
	totp    cipher.AEAD
	passkey cipher.AEAD
}

// NewSecrets derives the keys of the TOTP secrets and of the passkeys from the master key.
func NewSecrets(masterKey []byte) (*Secrets, error) {
	totp, err := newAEAD(masterKey, totpInfo)
	if err != nil {
		return nil, err
	}
	passkey, err := newAEAD(masterKey, passkeyInfo)
	if err != nil {
		return nil, err
	}
	return &Secrets{totp: totp, passkey: passkey}, nil
}

func newAEAD(masterKey []byte, info string) (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, masterKey, nil, info, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (s *Secrets) seal(accountID, secret string) []byte {
	return s.totp.Seal(nil, nil, []byte(secret), []byte(accountID)) //nolint:gosec // NewGCMWithRandomNonce makes the nonce itself
}

func (s *Secrets) open(accountID string, sealed []byte) (string, error) {
	secret, err := s.totp.Open(nil, nil, sealed, []byte(accountID))
	if err != nil {
		return "", errSecret
	}
	return string(secret), nil
}

// passkeyData ties an encrypted field to its passkey and to its account. A passkey moved to another account cannot be read.
func passkeyData(passkey *database.Passkey, field string) []byte {
	return []byte(field + "/" + passkey.AccountID + "/" + passkey.ID)
}

func (s *Secrets) sealPasskey(passkey *database.Passkey, field string, value []byte) []byte {
	return s.passkey.Seal(nil, nil, value, passkeyData(passkey, field)) //nolint:gosec // NewGCMWithRandomNonce makes the nonce itself
}

func (s *Secrets) openPasskey(passkey *database.Passkey, field string, sealed []byte) ([]byte, error) {
	value, err := s.passkey.Open(nil, nil, sealed, passkeyData(passkey, field))
	if err != nil {
		return nil, errSecret
	}
	return value, nil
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

// ReencryptPasskey encrypts a passkey with another master key.
func (s *Secrets) ReencryptPasskey(passkey *database.Passkey, next *Secrets) error {
	credential, err := s.openPasskey(passkey, passkeyCredential, passkey.Credential)
	if err != nil {
		return err
	}
	name, err := s.openPasskey(passkey, passkeyName, passkey.Name)
	if err != nil {
		return err
	}
	passkey.Credential = next.sealPasskey(passkey, passkeyCredential, credential)
	passkey.Name = next.sealPasskey(passkey, passkeyName, name)
	return nil
}
