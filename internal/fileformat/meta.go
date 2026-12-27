package fileformat

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"strings"
)

const (
	headerSize   = 128
	clearSize    = 40 // readable but authenticated part of the header
	metadataSize = 2048
	version      = 1
	magic        = "DXD"
	sealedSize   = KeySize + overhead

	// MaxName is the longest file name in bytes.
	MaxName = 255
)

// Visibility tells whether a file needs a password.
type Visibility byte

// Values of the visibility byte.
const (
	Public  Visibility = 0
	Private Visibility = 1
)

// Metadata is the encrypted description of a file.
type Metadata struct {
	Name       string `json:"name"`
	Extension  string `json:"extension"`
	Type       string `json:"type"`
	Size       int64  `json:"size"`
	UploadedAt int64  `json:"uploaded_at"`
}

// SealedKey is the file key as stored under the wrap key: padded for a public file, encrypted with the password for a private one.
type SealedKey [sealedSize]byte

// SealPublic prepares the key of a public file.
func SealPublic(key FileKey) SealedKey {
	var sealed SealedKey
	copy(sealed[:], key[:])
	return sealed
}

// SealPrivate encrypts the key of a private file with a key made from its password.
func SealPrivate(key FileKey, passwordKey []byte) (SealedKey, error) {
	aead, err := newAEAD(passwordKey)
	if err != nil {
		return SealedKey{}, err
	}
	return SealedKey(aead.Seal(nil, nil, key[:], nil)), nil //nolint:gosec // NewGCMWithRandomNonce makes the nonce itself
}

// Meta is the decrypted content of a meta object.
type Meta struct {
	Metadata

	Visibility   Visibility
	ExpiresAt    int64 // Unix seconds, 0 for a permanent file
	PasswordSalt [16]byte
	Key          SealedKey
}

// Expired tells whether the file has expired at this Unix time.
func (m *Meta) Expired(now int64) bool { return m.ExpiresAt != 0 && m.ExpiresAt <= now }

// PublicKey returns the key of a public file.
func (m *Meta) PublicKey() (FileKey, error) {
	if m.Visibility != Public {
		return FileKey{}, ErrPassword
	}
	return FileKey(m.Key[:KeySize]), nil
}

// PrivateKey opens the key of a private file with a key made from its password.
func (m *Meta) PrivateKey(passwordKey []byte) (FileKey, error) {
	aead, err := newAEAD(passwordKey)
	if err != nil {
		return FileKey{}, err
	}
	key, err := aead.Open(nil, nil, m.Key[:], nil)
	if err != nil {
		return FileKey{}, ErrPassword
	}
	return FileKey(key), nil
}

// AddPassword makes a public file private, with a key made from its password and this salt.
func (m *Meta) AddPassword(passwordKey, salt []byte) error {
	key, err := m.PublicKey()
	if err != nil {
		return err
	}
	if len(salt) != len(m.PasswordSalt) {
		return fmt.Errorf("password salt has %d bytes, want %d", len(salt), len(m.PasswordSalt))
	}
	sealed, err := SealPrivate(key, passwordKey)
	if err != nil {
		return err
	}
	m.Visibility, m.PasswordSalt, m.Key = Private, [16]byte(salt), sealed
	return nil
}

// RemovePassword makes a private file public, with a key made from its password.
func (m *Meta) RemovePassword(passwordKey []byte) error {
	key, err := m.PrivateKey(passwordKey)
	if err != nil {
		return err
	}
	m.Visibility, m.PasswordSalt, m.Key = Public, [16]byte{}, SealPublic(key)
	return nil
}

// EncodeMeta builds the meta object of a file.
func (k *MasterKey) EncodeMeta(id string, meta *Meta) ([]byte, error) {
	if len(meta.Name) > MaxName {
		return nil, fmt.Errorf("file name has %d bytes, want at most %d", len(meta.Name), MaxName)
	}
	object := make([]byte, clearSize, MetaSize)
	copy(object, magic)
	object[3] = version
	object[4] = byte(meta.Visibility)
	binary.BigEndian.PutUint64(object[8:], uint64(meta.ExpiresAt)) //nolint:gosec // expiry dates are never negative
	copy(object[16:], k.id[:])
	copy(object[24:], meta.PasswordSalt[:])
	object = append(object, k.wrap.Seal(nil, nil, meta.Key[:], headerData(object, id))...) //nolint:gosec // NewGCMWithRandomNonce makes the nonce itself

	var text bytes.Buffer
	encoder := json.NewEncoder(&text)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(meta.Metadata); err != nil {
		return nil, err
	}
	plain := bytes.TrimRight(text.Bytes(), "\n")
	if len(plain) > metadataSize {
		return nil, fmt.Errorf("metadata has %d bytes, want at most %d", len(plain), metadataSize)
	}
	plain = append(plain, strings.Repeat(" ", metadataSize-len(plain))...)
	return append(object, k.metadata.Seal(nil, nil, plain, []byte(id))...), nil //nolint:gosec // NewGCMWithRandomNonce makes the nonce itself
}

// DecodeMeta reads and authenticates a meta object.
func (k *MasterKey) DecodeMeta(id string, object []byte) (*Meta, error) {
	meta, err := k.DecodeHeader(id, object)
	if err != nil {
		return nil, err
	}
	plain, err := k.metadata.Open(nil, nil, object[headerSize:], []byte(id))
	if err != nil {
		return nil, ErrCorrupt
	}
	if err := json.Unmarshal(plain, &meta.Metadata); err != nil || meta.Size < 0 {
		return nil, ErrCorrupt
	}
	return meta, nil
}

// DecodeHeader reads and authenticates the header of a meta object only.
func (k *MasterKey) DecodeHeader(id string, object []byte) (*Meta, error) {
	if len(object) != MetaSize || string(object[:3]) != magic || object[3] != version {
		return nil, ErrCorrupt
	}
	if [4]byte(object[16:20]) != k.id {
		return nil, ErrMasterKey
	}
	clearPart := object[:clearSize]
	key, err := k.wrap.Open(nil, nil, object[clearSize:headerSize], headerData(clearPart, id))
	if err != nil {
		return nil, ErrCorrupt
	}
	meta := &Meta{
		Visibility:   Visibility(clearPart[4]),
		ExpiresAt:    int64(binary.BigEndian.Uint64(clearPart[8:16])), //nolint:gosec // checked below
		PasswordSalt: [16]byte(clearPart[24:40]),
		Key:          SealedKey(key),
	}
	if meta.ExpiresAt < 0 || meta.Visibility > Private {
		return nil, ErrCorrupt
	}
	return meta, nil
}

func headerData(clearPart []byte, id string) []byte {
	return append(bytes.Clone(clearPart[:clearSize]), id...)
}
