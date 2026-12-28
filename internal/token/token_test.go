package token_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/retouching/dxd.moe/internal/token"
)

const audience = "https://example.com/api"

func signer(t *testing.T, key byte, aud string, now time.Time) *token.Signer {
	t.Helper()
	s, err := token.NewSigner(bytes.Repeat([]byte{key}, 32), aud, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func claims(subject string) token.Claims {
	return token.Claims{RegisteredClaims: jwt.RegisteredClaims{Subject: subject}, Session: "session"}
}

func TestSignAndParse(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_798_329_600, 0)
	s := signer(t, 1, audience, now)
	text, err := s.Sign(token.Access, claims("account"), 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Parse(token.Access, text)
	if err != nil || got.Subject != "account" || got.Session != "session" || got.ID == "" {
		t.Fatalf("Parse() = %+v, %v; want the signed claims", got, err)
	}
	tests := map[string]struct {
		signer *token.Signer
		kind   token.Kind
		text   string
	}{
		"other kind":     {s, token.Refresh, text},
		"other key":      {signer(t, 2, audience, now), token.Access, text},
		"other audience": {signer(t, 1, "https://example.org/api", now), token.Access, text},
		"expired":        {signer(t, 1, audience, now.Add(15*time.Minute)), token.Access, text},
		"edited":         {s, token.Access, text[:len(text)-3] + "AAA"},
		"empty":          {s, token.Access, ""},
	}
	for name, tt := range tests {
		if _, err := tt.signer.Parse(tt.kind, tt.text); !errors.Is(err, token.ErrInvalid) {
			t.Errorf("%s: Parse() error = %v; want ErrInvalid", name, err)
		}
	}
}

func TestParseRefusesOtherAlgorithms(t *testing.T) {
	t.Parallel()
	now := time.Now()
	s := signer(t, 1, audience, now)
	content := claims("account")
	content.Audience, content.ID = jwt.ClaimStrings{audience}, "id"
	content.IssuedAt, content.ExpiresAt = jwt.NewNumericDate(now), jwt.NewNumericDate(now.Add(time.Hour))
	for _, method := range []jwt.SigningMethod{jwt.SigningMethodNone, jwt.SigningMethodHS512} {
		forged := jwt.NewWithClaims(method, content)
		forged.Header["typ"] = string(token.Access)
		var key any = bytes.Repeat([]byte{1}, 32)
		if method == jwt.SigningMethodNone {
			key = jwt.UnsafeAllowNoneSignatureType
		}
		text, err := forged.SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Parse(token.Access, text); !errors.Is(err, token.ErrInvalid) {
			t.Errorf("Parse() of a token signed with %s error = %v; want ErrInvalid", method.Alg(), err)
		}
	}
}

func TestOnlyAPIKeysNeverExpire(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_798_329_600, 0)
	s, later := signer(t, 1, audience, now), signer(t, 1, audience, now.AddDate(20, 0, 0))
	key, err := s.Sign(token.APIKey, claims("account"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := later.Parse(token.APIKey, key); err != nil {
		t.Errorf("Parse() of an old API key error = %v; want nil", err)
	}
	endless, err := s.Sign(token.Access, claims("account"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Parse(token.Access, endless); !errors.Is(err, token.ErrInvalid) {
		t.Errorf("Parse() of an access token without expiry error = %v; want ErrInvalid", err)
	}
}

func TestSameClaimsGiveTheSameToken(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_798_329_600, 0)
	same := claims("account")
	same.ID, same.IssuedAt = "id", jwt.NewNumericDate(now)
	want, err := signer(t, 1, audience, now).Sign(token.APIKey, same, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := signer(t, 1, audience, now.AddDate(1, 0, 0)).Sign(token.APIKey, same, 0); err != nil || got != want {
		t.Errorf("Sign() a year later = %q, %v; want %q", got, err, want)
	}
}

func TestFingerprint(t *testing.T) {
	t.Parallel()
	s := signer(t, 1, audience, time.Now())
	got := s.Fingerprint("ip", "192.0.2.1")
	if got != s.Fingerprint("ip", "192.0.2.1") {
		t.Error("Fingerprint() must be stable")
	}
	for _, other := range []string{s.Fingerprint("ip", "192.0.2.2"), s.Fingerprint("name", "192.0.2.1"), signer(t, 2, audience, time.Now()).Fingerprint("ip", "192.0.2.1")} {
		if got == other {
			t.Error("Fingerprint() must depend on the purpose, the value and the key")
		}
	}
}

func TestFileKeyIsHidden(t *testing.T) {
	t.Parallel()
	s := signer(t, 1, audience, time.Now())
	key := bytes.Repeat([]byte{42}, 32)
	sealed := s.SealFileKey("k2m9x4qd7a", key)
	text, err := s.Sign(token.Download, token.Claims{FileKey: sealed}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.Split(text, ".")[1])
	if err != nil || bytes.Contains(payload, []byte(base64.StdEncoding.EncodeToString(key))) {
		t.Errorf("token payload = %s, %v; want no plain file key", payload, err)
	}
	if got, err := s.OpenFileKey("k2m9x4qd7a", sealed); err != nil || !bytes.Equal(got, key) {
		t.Errorf("OpenFileKey() = %v, %v; want the file key", got, err)
	}
	if _, err := s.OpenFileKey("zzzzzzzzzz", sealed); !errors.Is(err, token.ErrInvalid) {
		t.Errorf("OpenFileKey() with another file error = %v; want ErrInvalid", err)
	}
}

func TestClientKey(t *testing.T) {
	t.Parallel()
	s := signer(t, 1, audience, time.Unix(0, 0))
	tests := []struct {
		first, second string
		same          bool
	}{
		{"192.0.2.1", "192.0.2.1", true},
		{"192.0.2.1", "::ffff:192.0.2.1", true},
		{"192.0.2.1", "192.0.2.2", false},
		{"2001:db8::1", "2001:db8::ffff:1", true},
		{"2001:db8:0:1::1", "2001:db8:0:2::1", false},
	}
	for _, tt := range tests {
		first, second := s.ClientKey(netip.MustParseAddr(tt.first)), s.ClientKey(netip.MustParseAddr(tt.second))
		if (first == second) != tt.same {
			t.Errorf("ClientKey(%s) == ClientKey(%s) is %v; want %v", tt.first, tt.second, first == second, tt.same)
		}
		if strings.Contains(first, tt.first) {
			t.Errorf("ClientKey(%s) = %q; want no address", tt.first, first)
		}
	}
}

func TestCode(t *testing.T) {
	t.Parallel()
	code, hash := token.NewCode()
	if other, _ := token.NewCode(); other == code {
		t.Error("NewCode() returned the same code twice")
	}
	if token.HashCode(code) != hash || token.HashCode(code+"A") == hash {
		t.Errorf("HashCode(%q) does not match NewCode()", code)
	}
}
