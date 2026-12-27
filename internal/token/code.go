package token

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// NewCode returns a random code for a link or a recovery code, with the hash to store.
func NewCode() (code, hash string) {
	code = rand.Text()
	return code, HashCode(code)
}

// HashCode returns the hash of a code. Codes are random, so a fast hash is enough.
func HashCode(code string) string {
	sum := sha256.Sum256([]byte(code))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
