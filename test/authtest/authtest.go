// Package authtest plays the part of a browser in tests: DPoP proofs, TOTP codes and passkeys.
package authtest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/pquerna/otp/totp"
)

// Browser holds the key of a browser.
type Browser struct {
	key *ecdsa.PrivateKey
}

// NewBrowser returns a browser with a new key.
func NewBrowser(t testing.TB) *Browser {
	t.Helper()
	return &Browser{key: newKey(t)}
}

func newKey(t testing.TB) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func coordinates(t testing.TB, key *ecdsa.PrivateKey) (x, y []byte) {
	t.Helper()
	point, err := key.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return point[1:33], point[33:]
}

// JWK returns the public key of the browser.
func (b *Browser) JWK(t testing.TB) map[string]any {
	t.Helper()
	x, y := coordinates(t, b.key)
	encoding := base64.RawURLEncoding
	return map[string]any{"kty": "EC", "crv": "P-256", "x": encoding.EncodeToString(x), "y": encoding.EncodeToString(y)}
}

// Proof returns a DPoP proof for a POST on this address.
func (b *Browser) Proof(t testing.TB, url string, now time.Time) string {
	t.Helper()
	return b.Sign(t, map[string]any{"typ": "dpop+jwt", "jwk": b.JWK(t)}, jwt.MapClaims{"jti": rand.Text(), "htm": "POST", "htu": url, "iat": now.Unix()})
}

// Sign signs any header and claims with the key of the browser.
func (b *Browser) Sign(t testing.TB, header map[string]any, claims jwt.MapClaims) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	for name, value := range header {
		token.Header[name] = value
	}
	text, err := token.SignedString(b.key)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// Code returns the TOTP code of a secret.
func Code(t testing.TB, secret string, at time.Time) string {
	t.Helper()
	code, err := totp.GenerateCode(secret, at)
	if err != nil {
		t.Fatal(err)
	}
	return code
}

// Authenticator is a passkey in software.
type Authenticator struct {
	Origin     string
	RelyingID  string
	Counter    uint32
	Unverified bool   // answers without checking the person
	User       []byte // ID of the account, which Create sets

	id     []byte
	secret *ecdsa.PrivateKey
}

// NewAuthenticator returns a passkey for a site.
func NewAuthenticator(t testing.TB, origin, relyingID string) *Authenticator {
	t.Helper()
	return &Authenticator{Origin: origin, RelyingID: relyingID, id: []byte(rand.Text()), secret: newKey(t)}
}

const (
	flagPresent  = 0x01
	flagVerified = 0x04
	flagAttested = 0x40
)

func (a *Authenticator) data(flags byte) []byte {
	if !a.Unverified {
		flags |= flagVerified
	}
	sum := sha256.Sum256([]byte(a.RelyingID))
	data := append(sum[:], flags|flagPresent)
	return binary.BigEndian.AppendUint32(data, a.Counter)
}

func (a *Authenticator) clientData(t testing.TB, kind, challenge string) []byte {
	t.Helper()
	return marshal(t, map[string]any{"type": kind, "challenge": challenge, "origin": a.Origin, "crossOrigin": false})
}

func marshal(t testing.TB, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func options(t testing.TB, value any) (challenge, userID string) {
	t.Helper()
	parsed := struct {
		PublicKey struct {
			Challenge string `json:"challenge"`
			User      struct {
				ID string `json:"id"`
			} `json:"user"`
		} `json:"publicKey"`
	}{}
	if err := json.Unmarshal(marshal(t, value), &parsed); err != nil {
		t.Fatal(err)
	}
	return parsed.PublicKey.Challenge, parsed.PublicKey.User.ID
}

// Create answers to the options of a new passkey.
func (a *Authenticator) Create(t testing.TB, creation any) json.RawMessage {
	t.Helper()
	challenge, userID := options(t, creation)
	user, err := base64.RawURLEncoding.DecodeString(userID)
	if err != nil {
		t.Fatal(err)
	}
	a.User = user
	x, y := coordinates(t, a.secret)
	data := a.data(flagAttested)
	data = append(data, make([]byte, 16)...) // AAGUID
	data = binary.BigEndian.AppendUint16(data, uint16(len(a.id)))
	data = append(data, a.id...)
	// COSE key in CBOR: {1: 2, 3: -7, -1: 1, -2: x, -3: y}.
	data = append(data, 0xa5, 0x01, 0x02, 0x03, 0x26, 0x20, 0x01, 0x21, 0x58, 32)
	data = append(append(append(data, x...), 0x22, 0x58, 32), y...)
	// Attestation object in CBOR: {"fmt": "none", "attStmt": {}, "authData": data}.
	object := append([]byte{0xa3, 0x63}, "fmt\x64none\x67attStmt\xa0\x68authData\x58"...)
	object = append(append(object, byte(len(data))), data...)
	return a.answer(t, map[string]any{"clientDataJSON": a.clientData(t, "webauthn.create", challenge), "attestationObject": object})
}

// Get answers to the options of a login.
func (a *Authenticator) Get(t testing.TB, assertion any) json.RawMessage {
	t.Helper()
	challenge, _ := options(t, assertion)
	client := a.clientData(t, "webauthn.get", challenge)
	data := a.data(0)
	hash := sha256.Sum256(client)
	digest := sha256.Sum256(append(append([]byte{}, data...), hash[:]...))
	signature, err := ecdsa.SignASN1(rand.Reader, a.secret, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return a.answer(t, map[string]any{"clientDataJSON": client, "authenticatorData": data, "signature": signature, "userHandle": a.User})
}

func (a *Authenticator) answer(t testing.TB, response map[string]any) json.RawMessage {
	t.Helper()
	encoding := base64.RawURLEncoding
	for name, value := range response {
		if data, ok := value.([]byte); ok {
			response[name] = encoding.EncodeToString(data)
		}
	}
	id := encoding.EncodeToString(a.id)
	return marshal(t, map[string]any{"id": id, "rawId": id, "type": "public-key", "clientExtensionResults": map[string]any{}, "response": response})
}
