package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/retouching/dxd.moe/internal/config"
)

const (
	proofType   = "dpop+jwt"
	proofWindow = 5 * time.Minute

	coordinateSize = 32
	maxProofID     = 128
)

type proofClaims struct {
	Method string `json:"htm"`
	URL    string `json:"htu"`
	jwt.RegisteredClaims
}

// checkProof checks a DPoP proof (RFC 9449) for a POST on this API path, and returns the thumbprint of its key.
func (s *Service) checkProof(ctx context.Context, path, proof string) (thumbprint string, err error) {
	claims := &proofClaims{}
	_, err = jwt.ParseWithClaims(proof, claims, func(parsed *jwt.Token) (any, error) {
		if typ, _ := parsed.Header["typ"].(string); typ != proofType {
			return nil, ErrProofInvalid
		}
		var key *ecdsa.PublicKey
		key, thumbprint, err = proofKey(parsed.Header["jwk"])
		return key, err
	}, jwt.WithValidMethods([]string{jwt.SigningMethodES256.Alg()}), jwt.WithTimeFunc(s.now))
	if err != nil || claims.IssuedAt == nil || claims.ID == "" || len(claims.ID) > maxProofID {
		return "", ErrProofInvalid
	}
	if claims.Method != http.MethodPost || !sameURL(claims.URL, s.api.Join(path)) {
		return "", ErrProofInvalid
	}
	if age := s.now().Sub(claims.IssuedAt.Time); age > proofWindow || age < -proofWindow {
		return "", ErrProofInvalid
	}
	if !s.cache.Add(ctx, "proof:"+s.signer.Fingerprint("proof", thumbprint+":"+claims.ID), 2*proofWindow) {
		return "", ErrProofInvalid
	}
	return thumbprint, nil
}

// proofKey reads the P-256 public key of a proof, and its thumbprint (RFC 7638).
func proofKey(header any) (*ecdsa.PublicKey, string, error) {
	jwk, _ := header.(map[string]any)
	x, _ := jwk["x"].(string)
	y, _ := jwk["y"].(string)
	if _, private := jwk["d"]; private || jwk["kty"] != "EC" || jwk["crv"] != "P-256" {
		return nil, "", ErrProofInvalid
	}
	point := []byte{4} // uncompressed point
	for _, text := range []string{x, y} {
		coordinate, err := base64.RawURLEncoding.Strict().DecodeString(text)
		if err != nil || len(coordinate) != coordinateSize {
			return nil, "", ErrProofInvalid
		}
		point = append(point, coordinate...)
	}
	key, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), point)
	if err != nil {
		return nil, "", ErrProofInvalid
	}
	// The members are in alphabetical order, and base64url needs no escaping.
	sum := sha256.Sum256([]byte(`{"crv":"P-256","kty":"EC","x":"` + x + `","y":"` + y + `"}`))
	return key, base64.RawURLEncoding.EncodeToString(sum[:]), nil
}

// sameURL compares two addresses without their query and fragment.
func sameURL(got, want string) bool {
	return normalizeURL(got) == normalizeURL(want)
}

func normalizeURL(text string) string {
	address, err := url.Parse(text)
	if err != nil {
		return ""
	}
	return address.Scheme + "://" + config.NormalizeHost(address.Scheme, address.Host) + address.EscapedPath()
}
