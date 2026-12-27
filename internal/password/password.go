// Package password hashes passwords with Argon2id.
package password

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// SaltSize is the size of a salt in bytes.
const SaltSize = 16

const keySize = 32

// Params are the costs of Argon2id.
type Params struct {
	Passes  uint32
	Memory  uint32 // KiB
	Threads uint8
}

// DefaultParams returns the costs used for accounts and private files.
func DefaultParams() Params { return Params{Passes: 3, Memory: 64 * 1024, Threads: 4} }

// Highest costs accepted in a stored hash.
const (
	maxPasses = 16
	maxMemory = 256 * 1024 // KiB
)

// Hasher limits how many hashes run at once, since each one takes 64 MiB.
type Hasher struct {
	params Params
	slots  chan struct{}
	files  chan struct{} // the slots that file and album passwords can use, one less than all of them
}

// NewHasher returns a hasher for these costs.
func NewHasher(params Params) *Hasher {
	slots := max(2, runtime.GOMAXPROCS(0)/int(params.Threads))
	return &Hasher{params: params, slots: make(chan struct{}, slots), files: make(chan struct{}, slots-1)}
}

// Key derives a 32-byte key from the password of a file.
func (h *Hasher) Key(ctx context.Context, password string, salt []byte) ([]byte, error) {
	release, err := h.reserve(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return h.derive(ctx, password, salt, h.params)
}

// reserve takes one of the slots of file and album passwords. It leaves one slot free, so logins never wait for them.
func (h *Hasher) reserve(ctx context.Context) (release func(), err error) {
	select {
	case h.files <- struct{}{}:
		return func() { <-h.files }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// HashAlbum returns a hash of the password of an album to store, with its costs and its salt.
func (h *Hasher) HashAlbum(ctx context.Context, password string) (string, error) {
	release, err := h.reserve(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	return h.Hash(ctx, password)
}

// VerifyAlbum compares a password with the stored hash of an album.
func (h *Hasher) VerifyAlbum(ctx context.Context, hash, password string) (match bool, err error) {
	release, err := h.reserve(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	match, _, err = h.Verify(ctx, hash, password)
	return match, err
}

func (h *Hasher) derive(ctx context.Context, password string, salt []byte, params Params) ([]byte, error) {
	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
		return argon2.IDKey([]byte(password), salt, params.Passes, params.Memory, params.Threads, keySize), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// NewSalt returns a random salt.
func NewSalt() []byte {
	salt := make([]byte, SaltSize)
	_, _ = rand.Read(salt) // crypto/rand.Read never returns an error
	return salt
}

// Hash returns a hash to store, with its costs and its salt.
func (h *Hasher) Hash(ctx context.Context, password string) (string, error) {
	salt := NewSalt()
	key, err := h.derive(ctx, password, salt, h.params)
	if err != nil {
		return "", err
	}
	encoding := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, h.params.Memory, h.params.Passes, h.params.Threads,
		encoding.EncodeToString(salt), encoding.EncodeToString(key)), nil
}

// Verify compares a password with a stored hash. It also says if the hash uses old costs.
func (h *Hasher) Verify(ctx context.Context, hash, password string) (match, outdated bool, err error) {
	params, salt, want, err := parse(hash)
	if err != nil {
		return false, false, err
	}
	got, err := h.derive(ctx, password, salt, params)
	if err != nil {
		return false, false, err
	}
	return subtle.ConstantTimeCompare(got, want) == 1, params != h.params, nil
}

func parse(hash string) (params Params, salt, key []byte, err error) {
	invalid := errors.New("invalid password hash")
	var version int
	var encoded string
	if _, err = fmt.Sscanf(hash, "$argon2id$v=%d$m=%d,t=%d,p=%d$%s", &version, &params.Memory, &params.Passes, &params.Threads, &encoded); err != nil || version != argon2.Version {
		return Params{}, nil, nil, invalid
	}
	// The hash comes from the database. IDKey panics when a cost is 0, and high costs would use all the memory.
	if params.Passes < 1 || params.Passes > maxPasses || params.Memory > maxMemory || params.Threads < 1 {
		return Params{}, nil, nil, invalid
	}
	for i := range len(encoded) {
		if encoded[i] != '$' {
			continue
		}
		var saltErr, keyErr error
		salt, saltErr = base64.RawStdEncoding.DecodeString(encoded[:i])
		key, keyErr = base64.RawStdEncoding.DecodeString(encoded[i+1:])
		if saltErr != nil || keyErr != nil || len(key) != keySize {
			break
		}
		return params, salt, key, nil
	}
	return Params{}, nil, nil, invalid
}

// MinLength is the minimum number of characters of a password.
const MinLength = 8

// Valid tells whether a new password is long enough.
func Valid(text string) bool { return utf8.RuneCountInString(text) >= MinLength }
