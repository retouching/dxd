// Package token signs and checks the tokens of dxd.
package token

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// ErrInvalid is returned for every token that cannot be used, whatever the reason.
var ErrInvalid = errors.New("invalid token")

const keySize = 32

// Kind is a kind of token. Each kind has its own key.
type Kind string

// Kinds of tokens.
const (
	Anonymous Kind = "dxd-anon+jwt"
	Access    Kind = "dxd-access+jwt"
	Refresh   Kind = "dxd-refresh+jwt"
	Challenge Kind = "dxd-challenge+jwt"
	APIKey    Kind = "dxd-apikey+jwt" //nolint:gosec // a type of token, not a key
	Upload    Kind = "dxd-upload+jwt"
	Download  Kind = "dxd-file+jwt"
	Album     Kind = "dxd-album+jwt"
)

func kinds() []Kind {
	return []Kind{Anonymous, Access, Refresh, Challenge, APIKey, Upload, Download, Album}
}

// Claims is the content of a token. Its holder can read it.
type Claims struct {
	jwt.RegisteredClaims

	// Session is the session of an access or refresh token.
	Session string `json:"sid,omitempty"`
	// Purpose is the login step of a challenge.
	Purpose string `json:"purpose,omitempty"`
	// Thumbprint identifies the browser key that must finish a challenge.
	Thumbprint string `json:"jkt,omitempty"`
	// Ceremony is the state of a passkey challenge.
	Ceremony json.RawMessage `json:"ceremony,omitempty"`
	// Address is an HMAC of the IP address of a download token.
	Address string `json:"adr,omitempty"`
	// FileKey is the encrypted file key of a download token.
	FileKey []byte `json:"fk,omitempty"`
	// Lock identifies the password that gave the token, so the token stops working with it.
	Lock string `json:"lck,omitempty"`
}

// Signer signs and checks tokens.
type Signer struct {
	audience string
	now      func() time.Time
	keys     map[Kind][]byte
	values   []byte
	sealer   cipher.AEAD
}

// NewSigner derives the keys of each kind of token. The audience is the address of the API.
func NewSigner(tokenKey []byte, audience string, now func() time.Time) (*Signer, error) {
	signer := &Signer{audience: audience, now: now, keys: map[Kind][]byte{}}
	for _, kind := range kinds() {
		key, err := hkdf.Key(sha256.New, tokenKey, nil, "dxd/token/"+string(kind), keySize)
		if err != nil {
			return nil, err
		}
		signer.keys[kind] = key
	}
	var err error
	if signer.values, err = hkdf.Key(sha256.New, tokenKey, nil, "dxd/token/values", keySize); err != nil {
		return nil, err
	}
	sealing, err := hkdf.Key(sha256.New, tokenKey, nil, "dxd/token/file-key", keySize)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(sealing)
	if err != nil {
		return nil, err
	}
	if signer.sealer, err = cipher.NewGCMWithRandomNonce(block); err != nil {
		return nil, err
	}
	return signer, nil
}

// Sign returns a token. A zero lifetime gives a token that never expires. The same claims, with an ID and an issue time, always give the same token.
func (s *Signer) Sign(kind Kind, claims Claims, lifetime time.Duration) (string, error) {
	now := s.now()
	claims.Audience = jwt.ClaimStrings{s.audience}
	if claims.IssuedAt == nil {
		claims.IssuedAt = jwt.NewNumericDate(now)
	}
	if lifetime > 0 {
		claims.ExpiresAt = jwt.NewNumericDate(now.Add(lifetime))
	}
	if claims.ID == "" {
		claims.ID = rand.Text()
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	token.Header["typ"] = string(kind)
	signed, err := token.SignedString(s.keys[kind])
	if err != nil {
		return "", fmt.Errorf("sign %s: %w", kind, err)
	}
	return signed, nil
}

// Parse checks the signature, the kind, the audience and the expiry of a token.
func (s *Signer) Parse(kind Kind, text string) (*Claims, error) {
	options := []jwt.ParserOption{
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithAudience(s.audience), jwt.WithTimeFunc(s.now),
	}
	if kind != APIKey {
		options = append(options, jwt.WithExpirationRequired())
	}
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(text, claims, func(token *jwt.Token) (any, error) {
		if typ, _ := token.Header["typ"].(string); typ != string(kind) {
			return nil, ErrInvalid
		}
		return s.keys[kind], nil
	}, options...)
	if err != nil || claims.IssuedAt == nil || claims.ID == "" {
		return nil, ErrInvalid
	}
	return claims, nil
}

// Fingerprint returns an HMAC of a value, to compare or count it without storing it.
func (s *Signer) Fingerprint(purpose, value string) string {
	mac := hmac.New(sha256.New, s.values)
	_, _ = fmt.Fprintf(mac, "%d:%s:%s", len(purpose), purpose, value)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// ClientKey identifies an IP address in counters. IPv6 addresses count per /64 block, since one connection has at least one full block.
func (s *Signer) ClientKey(address netip.Addr) string {
	address = address.Unmap().WithZone("")
	bits := address.BitLen()
	if address.Is6() {
		bits = 64
	}
	block, err := address.Prefix(bits)
	if err != nil {
		return s.Fingerprint("client", "unknown")
	}
	return s.Fingerprint("client", block.String())
}

// SealFileKey encrypts a file key for a download token.
func (s *Signer) SealFileKey(id string, key []byte) []byte {
	return s.sealer.Seal(nil, nil, key, []byte(id)) //nolint:gosec // NewGCMWithRandomNonce makes the nonce itself
}

// OpenFileKey decrypts the file key of a download token.
func (s *Signer) OpenFileKey(id string, sealed []byte) ([]byte, error) {
	key, err := s.sealer.Open(nil, nil, sealed, []byte(id))
	if err != nil {
		return nil, ErrInvalid
	}
	return key, nil
}
