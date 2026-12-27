// Package fileformat encrypts and decrypts stored files. The format is described in docs/file-format.md.
package fileformat

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
)

const (
	// KeySize is the size of every key in bytes.
	KeySize = 32
	// ChunkSize is the size of a plain chunk in bytes.
	ChunkSize = 64 * 1024
	// MetaSize is the size of a meta object in bytes.
	MetaSize = headerSize + metadataSize + overhead

	overhead       = 28 // nonce and tag
	encryptedChunk = ChunkSize + overhead

	idSize     = 10
	idAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

	wrapInfo     = "dxd/v1/wrap"
	metadataInfo = "dxd/v1/metadata"
	contentInfo  = "dxd/v1/content"
	keyIDInfo    = "dxd/v1/key-id"
)

var (
	// ErrCorrupt is returned when an object is damaged, was edited, or uses another key.
	ErrCorrupt = errors.New("corrupt object")
	// ErrPassword is returned when the password key does not open a private file.
	ErrPassword = errors.New("wrong file password")
	// ErrMasterKey is returned when a meta object uses another master key.
	ErrMasterKey = errors.New("object uses another master key")
)

// NewID returns a random file ID.
func NewID() string {
	id := make([]byte, idSize)
	size := big.NewInt(int64(len(idAlphabet)))
	for i := range id {
		n, _ := rand.Int(rand.Reader, size) // crypto/rand.Reader never returns an error
		id[i] = idAlphabet[n.Int64()]
	}
	return string(id)
}

// ValidID tells whether the text has the format of a file ID.
func ValidID(id string) bool {
	if len(id) != idSize {
		return false
	}
	for i := range len(id) {
		if (id[i] < 'a' || id[i] > 'z') && (id[i] < '0' || id[i] > '9') {
			return false
		}
	}
	return true
}

// FileKey is the random key of one file.
type FileKey [KeySize]byte

// NewFileKey returns a random file key.
func NewFileKey() FileKey {
	var key FileKey
	_, _ = rand.Read(key[:]) // crypto/rand.Read never returns an error
	return key
}

// LogValue hides the key in logs.
func (FileKey) LogValue() slog.Value { return slog.StringValue("[redacted]") }

// String hides the key in formatted text.
func (FileKey) String() string { return "[redacted]" }

// GoString hides the key in formatted text.
func (FileKey) GoString() string { return "[redacted]" }

// MasterKey holds the keys derived from the master key.
type MasterKey struct {
	id       [4]byte
	wrap     cipher.AEAD
	metadata cipher.AEAD
}

// NewMasterKey derives the keys of a 32-byte master key.
func NewMasterKey(raw []byte) (*MasterKey, error) {
	if len(raw) != KeySize {
		return nil, fmt.Errorf("master key has %d bytes, want %d", len(raw), KeySize)
	}
	id, err := hkdf.Key(sha256.New, raw, nil, keyIDInfo, len(MasterKey{}.id))
	if err != nil {
		return nil, err
	}
	key := &MasterKey{id: [4]byte(id)}
	if key.wrap, err = derive(raw, wrapInfo); err != nil {
		return nil, err
	}
	if key.metadata, err = derive(raw, metadataInfo); err != nil {
		return nil, err
	}
	return key, nil
}

// ID identifies the master key without revealing it.
func (k *MasterKey) ID() [4]byte { return k.id }

// WrapKey encrypts a file key for the time of its upload.
func (k *MasterKey) WrapKey(id string, key FileKey) []byte {
	return k.wrap.Seal(nil, nil, key[:], []byte("upload/"+id)) //nolint:gosec // NewGCMWithRandomNonce makes the nonce itself
}

// UnwrapKey decrypts the result of WrapKey.
func (k *MasterKey) UnwrapKey(id string, wrapped []byte) (FileKey, error) {
	key, err := k.wrap.Open(nil, nil, wrapped, []byte("upload/"+id))
	if err != nil || len(key) != KeySize {
		return FileKey{}, ErrCorrupt
	}
	return FileKey(key), nil
}

func derive(secret []byte, info string) (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, secret, nil, info, KeySize)
	if err != nil {
		return nil, err
	}
	return newAEAD(key)
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}
