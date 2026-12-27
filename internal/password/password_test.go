package password_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/retouching/dxd.moe/internal/password"
)

func TestHashAndVerify(t *testing.T) {
	t.Parallel()
	light := password.NewHasher(password.Params{Passes: 1, Memory: 64, Threads: 1})
	hash, err := light.Hash(t.Context(), "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=64,t=1,p=1$") {
		t.Errorf("Hash() = %q; want its costs", hash)
	}
	for text, want := range map[string]bool{"correct horse": true, "wrong horse": false, "": false} {
		match, outdated, err := light.Verify(t.Context(), hash, text)
		if err != nil || match != want || outdated {
			t.Errorf("Verify(%q) = %v, %v, %v; want %v, false, nil", text, match, outdated, err, want)
		}
	}
	strict := password.NewHasher(password.DefaultParams())
	if match, outdated, err := strict.Verify(t.Context(), hash, "correct horse"); err != nil || !match || !outdated {
		t.Errorf("Verify() with new costs = %v, %v, %v; want true, true, nil", match, outdated, err)
	}
}

func TestVerifyRefusesInvalidHashes(t *testing.T) {
	t.Parallel()
	hasher := password.NewHasher(password.DefaultParams())
	for _, hash := range []string{"", "text", "$argon2id$v=19$m=64,t=1,p=1$salt", "$argon2i$v=19$m=64,t=1,p=1$YQ$YQ", "$argon2id$v=19$m=64,t=1,p=1$YQ$YQ"} {
		if _, _, err := hasher.Verify(t.Context(), hash, "x"); err == nil {
			t.Errorf("Verify(%q) error = nil; want an error", hash)
		}
	}
}

func TestVerifyRefusesInvalidCosts(t *testing.T) {
	t.Parallel()
	hasher := password.NewHasher(password.DefaultParams())
	for costs, valid := range map[string]bool{
		"m=64,t=1,p=1": true, "m=65536,t=3,p=4": true,
		"m=64,t=0,p=1": false, "m=64,t=1,p=0": false, "m=64,t=17,p=1": false, "m=262145,t=1,p=1": false, "m=4294967295,t=1,p=1": false,
	} {
		hash := "$argon2id$v=19$" + costs + "$YWJjZGVmZ2hpamtsbW5vcA$" + strings.Repeat("A", 43)
		if match, _, err := hasher.Verify(t.Context(), hash, "x"); match || (err == nil) != valid {
			t.Errorf("Verify(%q) = %v, %v; want false, and an error: %v", hash, match, err, !valid)
		}
	}
}

func TestKeyStopsWithTheContext(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	hasher := password.NewHasher(password.Params{Passes: 1, Memory: 64, Threads: 1})
	for range 50 {
		if _, err := hasher.Key(ctx, "x", password.NewSalt()); err != nil && !errors.Is(err, context.Canceled) {
			t.Fatalf("Key() error = %v; want nil or context.Canceled", err)
		}
	}
}

func TestAlbumPasswords(t *testing.T) {
	t.Parallel()
	hasher := password.NewHasher(password.Params{Passes: 1, Memory: 64, Threads: 1})
	hash, err := hasher.HashAlbum(t.Context(), "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]bool{"correct horse": true, "wrong horse": false} {
		if match, err := hasher.VerifyAlbum(t.Context(), hash, text); err != nil || match != want {
			t.Errorf("VerifyAlbum(%q) = %v, %v; want %v, nil", text, match, err, want)
		}
	}
	if again, err := hasher.HashAlbum(t.Context(), "correct horse"); err != nil || again == hash {
		t.Errorf("HashAlbum() = %q, %v; want another salt", again, err)
	}
}
