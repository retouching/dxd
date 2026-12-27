package auth

import (
	"bytes"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/internal/config"
	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/token"
	"github.com/retouching/dxd.moe/test/authtest"
)

func newProofService(t *testing.T, now time.Time) *Service {
	t.Helper()
	clock := func() time.Time { return now }
	signer, err := token.NewSigner(bytes.Repeat([]byte{1}, 32), "https://example.com/api", clock)
	if err != nil {
		t.Fatal(err)
	}
	memory, err := cache.Open(t.Context(), "memory://", slog.New(slog.DiscardHandler), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	return &Service{signer: signer, cache: memory, api: config.Address{Scheme: "https", Host: "example.com", Path: "/api"}, now: clock}
}

func TestCheckProof(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_798_329_600, 0)
	service := newProofService(t, now)
	browser, other := authtest.NewBrowser(t), authtest.NewBrowser(t)
	const path, url = "/v1/auth/login", "https://example.com/api/v1/auth/login"

	first, err := service.checkProof(t.Context(), path, browser.Proof(t, url, now))
	if err != nil {
		t.Fatalf("checkProof() error = %v; want nil", err)
	}
	for _, same := range []string{url + "?a=1", "https://EXAMPLE.com:443/api/v1/auth/login"} {
		if got, err := service.checkProof(t.Context(), path, browser.Proof(t, same, now)); err != nil || got != first {
			t.Errorf("checkProof(%s) = %q, %v; want %q", same, got, err, first)
		}
	}
	if got, err := service.checkProof(t.Context(), path, other.Proof(t, url, now)); err != nil || got == first {
		t.Errorf("checkProof() = %q, %v with another key; want another thumbprint", got, err)
	}

	header := func(change func(map[string]any)) map[string]any {
		value := map[string]any{"typ": "dpop+jwt", "jwk": browser.JWK(t)}
		change(value)
		return value
	}
	claims := func(change func(jwt.MapClaims)) jwt.MapClaims {
		value := jwt.MapClaims{"jti": t.Name(), "htm": "POST", "htu": url, "iat": now.Unix()}
		change(value)
		return value
	}
	same := header(func(map[string]any) {})
	reused := browser.Proof(t, url, now)
	if _, err := service.checkProof(t.Context(), path, reused); err != nil {
		t.Fatal(err)
	}
	symmetric := jwt.NewWithClaims(jwt.SigningMethodHS256, claims(func(jwt.MapClaims) {}))
	symmetric.Header["typ"], symmetric.Header["jwk"] = "dpop+jwt", browser.JWK(t)
	hs256, err := symmetric.SignedString([]byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]string{
		"empty":       "",
		"reused":      reused,
		"symmetric":   hs256,
		"wrong type":  browser.Sign(t, header(func(h map[string]any) { h["typ"] = "JWT" }), claims(func(jwt.MapClaims) {})),
		"no key":      browser.Sign(t, header(func(h map[string]any) { delete(h, "jwk") }), claims(func(jwt.MapClaims) {})),
		"other key":   browser.Sign(t, header(func(h map[string]any) { h["jwk"] = other.JWK(t) }), claims(func(jwt.MapClaims) {})),
		"private key": browser.Sign(t, header(func(h map[string]any) { h["jwk"].(map[string]any)["d"] = "AA" }), claims(func(jwt.MapClaims) {})),
		"method":      browser.Sign(t, same, claims(func(c jwt.MapClaims) { c["htm"] = "GET" })),
		"other url":   browser.Proof(t, "https://example.com/api/v1/auth/refresh", now),
		"other host":  browser.Proof(t, "https://example.org/api/v1/auth/login", now),
		"no id":       browser.Sign(t, same, claims(func(c jwt.MapClaims) { delete(c, "jti") })),
		"no date":     browser.Sign(t, same, claims(func(c jwt.MapClaims) { delete(c, "iat") })),
		"too old":     browser.Proof(t, url, now.Add(-proofWindow-time.Second)),
		"too early":   browser.Proof(t, url, now.Add(proofWindow+time.Second)),
	}
	for name, proof := range tests {
		if _, err := service.checkProof(t.Context(), path, proof); !errors.Is(err, ErrProofInvalid) {
			t.Errorf("%s: checkProof() error = %v; want ErrProofInvalid", name, err)
		}
	}
}

func TestSecrets(t *testing.T) {
	t.Parallel()
	first, err := NewSecrets(bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewSecrets(bytes.Repeat([]byte{2}, 32))
	if err != nil {
		t.Fatal(err)
	}
	account := &database.Account{ID: "account", TOTPSecret: first.seal("account", "SECRET")}
	if _, err := first.open("other", account.TOTPSecret); err == nil {
		t.Error("open() accepted the secret of another account")
	}
	if err := first.Reencrypt(account, second); err != nil {
		t.Fatal(err)
	}
	if got, err := second.open("account", account.TOTPSecret); err != nil || got != "SECRET" {
		t.Errorf("open() = %q, %v after Reencrypt; want SECRET", got, err)
	}
	if err := first.Reencrypt(account, second); err == nil {
		t.Error("Reencrypt() accepted a secret encrypted with another key")
	}
}

func TestPasskeySecrets(t *testing.T) {
	t.Parallel()
	first, err := NewSecrets(bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewSecrets(bytes.Repeat([]byte{2}, 32))
	if err != nil {
		t.Fatal(err)
	}
	passkey := &database.Passkey{ID: "passkey", AccountID: "account"}
	passkey.Credential = first.sealPasskey(passkey, passkeyCredential, []byte("key"))
	passkey.Name = first.sealPasskey(passkey, passkeyName, []byte("Phone"))
	for name, test := range map[string]struct {
		passkey database.Passkey
		field   string
	}{
		"another account": {database.Passkey{ID: "passkey", AccountID: "other"}, passkeyCredential},
		"another passkey": {database.Passkey{ID: "other", AccountID: "account"}, passkeyCredential},
		"another field":   {*passkey, passkeyName},
	} {
		if _, err := first.openPasskey(&test.passkey, test.field, passkey.Credential); err == nil {
			t.Errorf("openPasskey() accepted the credential of %s", name)
		}
	}
	if err := first.ReencryptPasskey(passkey, second); err != nil {
		t.Fatal(err)
	}
	if got, err := second.openPasskey(passkey, passkeyCredential, passkey.Credential); err != nil || string(got) != "key" {
		t.Errorf("openPasskey() = %q, %v after ReencryptPasskey; want key", got, err)
	}
	if got, err := second.openPasskey(passkey, passkeyName, passkey.Name); err != nil || string(got) != "Phone" {
		t.Errorf("openPasskey() = %q, %v after ReencryptPasskey; want Phone", got, err)
	}
	if err := first.ReencryptPasskey(passkey, second); err == nil {
		t.Error("ReencryptPasskey() accepted a passkey encrypted with another key")
	}
}

func TestMatchStep(t *testing.T) {
	t.Parallel()
	const secret = "JBSWY3DPEHPK3PXP"
	now := time.Unix(1_798_329_600, 0)
	service := newProofService(t, now)
	current := now.Unix() / totpPeriod
	tests := []struct {
		shift time.Duration
		last  int64
		valid bool
	}{
		{0, 0, true},
		{-30 * time.Second, 0, true},
		{30 * time.Second, 0, true},
		{-60 * time.Second, 0, false},
		{60 * time.Second, 0, false},
		{0, current, false},
		{30 * time.Second, current, true},
	}
	for _, tt := range tests {
		code := authtest.Code(t, secret, now.Add(tt.shift))
		step, err := service.matchStep(secret, code, tt.last)
		if (err == nil) != tt.valid {
			t.Errorf("matchStep(code at %v, last %d) = %d, %v; want valid %v", tt.shift, tt.last, step, err, tt.valid)
		}
	}
}
