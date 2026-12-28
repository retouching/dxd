//go:build integration

package auth_test

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/internal/auth"
	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/internal/config"
	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/password"
	"github.com/retouching/dxd.moe/internal/token"
	"github.com/retouching/dxd.moe/test/authtest"
	"github.com/retouching/dxd.moe/test/databasetest"
)

const (
	api    = "https://example.com/api"
	secret = "correct horse"
)

type fixture struct {
	*auth.Service

	db      *database.DB
	client  string
	seconds atomic.Int64
}

func (f *fixture) now() time.Time             { return time.Unix(1_798_329_600+f.seconds.Load(), 0) }
func (f *fixture) advance(step time.Duration) { f.seconds.Add(int64(step / time.Second)) }

func each(t *testing.T, test func(t *testing.T, f *fixture)) {
	t.Helper()
	databasetest.Each(t, func(t *testing.T, db *database.DB) {
		f := &fixture{db: db}
		log := slog.New(slog.DiscardHandler)
		memory, err := cache.Open(t.Context(), "memory://", log, f.now)
		if err != nil {
			t.Fatal(err)
		}
		signer, err := token.NewSigner(bytes.Repeat([]byte{1}, 32), api, f.now)
		if err != nil {
			t.Fatal(err)
		}
		secrets, err := auth.NewSecrets(bytes.Repeat([]byte{2}, 32))
		if err != nil {
			t.Fatal(err)
		}
		f.client = signer.ClientKey(netip.MustParseAddr("192.0.2.1"))
		f.Service, err = auth.New(t.Context(), auth.Options{
			Database: db, Cache: memory, Signer: signer, Hasher: hasher(), Secrets: secrets, Log: log, Now: f.now,
			Site: config.Address{Scheme: "https", Host: "example.com"}, API: config.Address{Scheme: "https", Host: "example.com", Path: "/api"},
		})
		if err != nil {
			t.Fatal(err)
		}
		test(t, f)
	})
}

func hasher() *password.Hasher {
	return password.NewHasher(password.Params{Passes: 1, Memory: 64, Threads: 1})
}

func (f *fixture) account(t *testing.T, name, role string) *database.Account {
	t.Helper()
	hash, err := hasher().Hash(t.Context(), secret)
	if err != nil {
		t.Fatal(err)
	}
	account := &database.Account{ID: "id-" + name, Username: name, UsernameKey: auth.UsernameKey(name), Role: role, PasswordHash: hash, CreatedAt: f.now().Unix()}
	if err := f.db.CreateAccount(t.Context(), account); err != nil {
		t.Fatal(err)
	}
	return account
}

func (f *fixture) reload(t *testing.T, account *database.Account) *database.Account {
	t.Helper()
	fresh, err := f.db.Account(t.Context(), account.ID)
	if err != nil {
		t.Fatal(err)
	}
	return fresh
}

func (f *fixture) proof(t *testing.T, browser *authtest.Browser, path string) string {
	t.Helper()
	return browser.Proof(t, api+path, f.now())
}

func (f *fixture) login(t *testing.T, browser *authtest.Browser, username, text string) (*auth.Tokens, string, error) {
	t.Helper()
	return f.Login(t.Context(), f.client, username, text, f.proof(t, browser, "/v1/auth/login"))
}

func (f *fixture) mustLogin(t *testing.T, browser *authtest.Browser, username string) *auth.Tokens {
	t.Helper()
	tokens, challenge, err := f.login(t, browser, username, secret)
	if err != nil || tokens == nil {
		t.Fatalf("Login(%q) = %v, %q, %v; want tokens", username, tokens, challenge, err)
	}
	return tokens
}

func (f *fixture) identity(t *testing.T, tokens *auth.Tokens) *auth.Identity {
	t.Helper()
	identity, err := f.Session(t.Context(), tokens.AccessToken)
	if err != nil {
		t.Fatalf("Session() error = %v; want nil", err)
	}
	return identity
}

// enableTOTP turns on TOTP and returns its secret and the recovery codes.
func (f *fixture) enableTOTP(t *testing.T, account *database.Account) (string, []string) {
	t.Helper()
	setup, err := f.SetUpTwoFactor(t.Context(), account)
	if err != nil {
		t.Fatal(err)
	}
	codes, err := f.ConfirmTwoFactor(t.Context(), f.client, f.reload(t, account), authtest.Code(t, setup.Secret, f.now()))
	if err != nil {
		t.Fatal(err)
	}
	return setup.Secret, codes
}

func TestSessionLife(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		account := f.account(t, "Issei", database.RoleUser)
		browser := authtest.NewBrowser(t)
		tokens := f.mustLogin(t, browser, "ISSEI")
		if identity := f.identity(t, tokens); identity.Account.ID != account.ID {
			t.Errorf("Session() account = %q; want %q", identity.Account.ID, account.ID)
		}

		f.advance(auth.AccessLifetime)
		if _, err := f.Session(t.Context(), tokens.AccessToken); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("Session() error = %v after 15 minutes; want ErrUnauthenticated", err)
		}
		thief := authtest.NewBrowser(t)
		if _, err := f.Refresh(t.Context(), tokens.RefreshToken, f.proof(t, thief, "/v1/auth/refresh")); !errors.Is(err, auth.ErrRefreshRefused) {
			t.Errorf("Refresh() error = %v with another key; want ErrRefreshRefused", err)
		}
		renewed, err := f.Refresh(t.Context(), tokens.RefreshToken, f.proof(t, browser, "/v1/auth/refresh"))
		if err != nil {
			t.Fatalf("Refresh() error = %v; want nil", err)
		}
		if renewed.RefreshExpiresAt != tokens.RefreshExpiresAt {
			t.Errorf("Refresh() ends at %d; want %d, 7 days after the login", renewed.RefreshExpiresAt, tokens.RefreshExpiresAt)
		}
		f.identity(t, renewed)
		// Another tab sent the same token at the same time. It gets the current tokens, and none stops working.
		same, err := f.Refresh(t.Context(), tokens.RefreshToken, f.proof(t, browser, "/v1/auth/refresh"))
		if err != nil {
			t.Fatalf("Refresh() error = %v just after another one; want nil", err)
		}
		f.identity(t, same)
		if _, err := f.Refresh(t.Context(), tokens.RefreshToken, f.proof(t, thief, "/v1/auth/refresh")); !errors.Is(err, auth.ErrRefreshRefused) {
			t.Errorf("Refresh() error = %v with another key just after; want ErrRefreshRefused", err)
		}
		if renewed, err = f.Refresh(t.Context(), renewed.RefreshToken, f.proof(t, browser, "/v1/auth/refresh")); err != nil {
			t.Fatalf("Refresh() error = %v with the current token; want nil", err)
		}
		f.advance(10 * time.Second)
		if _, err := f.Refresh(t.Context(), tokens.RefreshToken, f.proof(t, browser, "/v1/auth/refresh")); !errors.Is(err, auth.ErrRefreshRefused) {
			t.Errorf("Refresh() error = %v with an old token; want ErrRefreshRefused", err)
		}
		if _, err := f.Session(t.Context(), renewed.AccessToken); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("Session() error = %v after the use of an old refresh token; want ErrUnauthenticated", err)
		}

		tokens = f.mustLogin(t, browser, "issei")
		f.advance(auth.SessionLifetime)
		if _, err := f.Refresh(t.Context(), tokens.RefreshToken, f.proof(t, browser, "/v1/auth/refresh")); !errors.Is(err, auth.ErrRefreshRefused) {
			t.Errorf("Refresh() error = %v after 7 days; want ErrRefreshRefused", err)
		}

		tokens = f.mustLogin(t, browser, "issei")
		identity := f.identity(t, tokens)
		if err := f.Logout(t.Context(), identity.Session); err != nil {
			t.Fatal(err)
		}
		if _, err := f.Session(t.Context(), tokens.AccessToken); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("Session() error = %v after a logout; want ErrUnauthenticated", err)
		}
	})
}

func TestLoginLimits(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		f.account(t, "issei", database.RoleUser)
		browser := authtest.NewBrowser(t)
		for _, username := range []string{"issei", "unknown"} {
			for range 10 {
				if _, _, err := f.login(t, browser, username, "wrong password"); !errors.Is(err, auth.ErrInvalidCredentials) {
					t.Fatalf("Login(%q) error = %v; want ErrInvalidCredentials", username, err)
				}
			}
			var limit *cache.LimitError
			if _, _, err := f.login(t, browser, username, secret); !errors.As(err, &limit) {
				t.Errorf("Login(%q) error = %v after 10 failures; want a LimitError", username, err)
			}
		}
		other := "another client"
		if _, _, err := f.Login(t.Context(), other, "issei", secret, f.proof(t, browser, "/v1/auth/login")); err != nil {
			t.Errorf("Login() error = %v from another address; want nil", err)
		}
		for range 60 {
			f.mustLoginFrom(t, browser, "success never counts", "issei")
		}
		f.advance(15*time.Minute - time.Second)
		var limit *cache.LimitError
		if _, _, err := f.login(t, browser, "issei", secret); !errors.As(err, &limit) || limit.RetryAfter != time.Second {
			t.Errorf("Login() error = %v one second before the end; want a LimitError", err)
		}
		f.advance(time.Second)
		f.mustLogin(t, browser, "issei")
	})
}

func TestAddressLoginLimit(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		f.account(t, "issei", database.RoleUser)
		browser := authtest.NewBrowser(t)
		for i := range 50 {
			if _, _, err := f.login(t, browser, fmt.Sprintf("name-%d", i), secret); !errors.Is(err, auth.ErrInvalidCredentials) {
				t.Fatalf("Login() number %d error = %v; want ErrInvalidCredentials", i+1, err)
			}
		}
		var limit *cache.LimitError
		if _, _, err := f.login(t, browser, "issei", secret); !errors.As(err, &limit) || limit.Limit != "login-address" {
			t.Errorf("Login() error = %v after 50 failures on other accounts; want a LimitError", err)
		}
		f.mustLoginFrom(t, browser, "another client", "issei")
		f.advance(15*time.Minute - time.Second)
		if _, _, err := f.login(t, browser, "issei", secret); !errors.As(err, &limit) || limit.RetryAfter != time.Second {
			t.Errorf("Login() error = %v one second before the end; want a LimitError", err)
		}
		f.advance(time.Second)
		f.mustLogin(t, browser, "issei")
	})
}

func TestParallelRefreshes(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		f.account(t, "issei", database.RoleUser)
		browser := authtest.NewBrowser(t)
		tokens := f.mustLogin(t, browser, "issei")
		results := make([]*auth.Tokens, 8)
		var group sync.WaitGroup
		for i := range results {
			proof := f.proof(t, browser, "/v1/auth/refresh")
			group.Go(func() {
				var err error
				if results[i], err = f.Refresh(t.Context(), tokens.RefreshToken, proof); err != nil {
					t.Errorf("Refresh() number %d error = %v; want nil", i, err)
				}
			})
		}
		group.Wait()
		for i, renewed := range results {
			if renewed == nil {
				continue
			}
			f.identity(t, renewed)
			if _, err := f.Refresh(t.Context(), renewed.RefreshToken, f.proof(t, browser, "/v1/auth/refresh")); err != nil {
				t.Errorf("Refresh() error = %v with the tokens of the request %d; want nil", err, i)
			}
		}
	})
}

func TestOldPasswordHash(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		account, browser := f.account(t, "issei", database.RoleUser), authtest.NewBrowser(t)
		old, err := password.NewHasher(password.Params{Passes: 2, Memory: 64, Threads: 1}).Hash(t.Context(), secret)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.db.SetPassword(t.Context(), account.ID, old, ""); err != nil {
			t.Fatal(err)
		}
		if _, _, err := f.login(t, browser, "issei", "wrong password"); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("Login() error = %v; want ErrInvalidCredentials", err)
		}
		if got := f.reload(t, account).PasswordHash; got != old {
			t.Errorf("hash = %q after a wrong password; want no change", got)
		}
		f.mustLogin(t, browser, "issei")
		upgraded := f.reload(t, account).PasswordHash
		if !strings.HasPrefix(upgraded, "$argon2id$v=19$m=64,t=1,p=1$") {
			t.Errorf("hash = %q after a login; want the new costs", upgraded)
		}
		f.mustLogin(t, browser, "issei")
		if got := f.reload(t, account).PasswordHash; got != upgraded {
			t.Errorf("hash = %q after another login; want no change", got)
		}
		// A password changed in the meantime stays.
		if err := f.db.UpgradePasswordHash(t.Context(), account.ID, old, "other"); err != nil {
			t.Fatal(err)
		}
		if got := f.reload(t, account).PasswordHash; got != upgraded {
			t.Errorf("hash = %q after the upgrade of an old one; want no change", got)
		}
	})
}

func TestPasskeyLimit(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		account := f.account(t, "issei", database.RoleUser)
		options, err := f.NewPasskeyOptions(t.Context(), account)
		if err != nil {
			t.Fatal(err)
		}
		for range auth.MaxPasskeys {
			options, err := f.NewPasskeyOptions(t.Context(), account)
			if err != nil {
				t.Fatal(err)
			}
			device := authtest.NewAuthenticator(t, "https://example.com", "example.com")
			if _, err := f.AddPasskey(t.Context(), account, options.ChallengeToken, "Phone", device.Create(t, options.Options)); err != nil {
				t.Fatal(err)
			}
		}
		device := authtest.NewAuthenticator(t, "https://example.com", "example.com")
		if _, err := f.AddPasskey(t.Context(), account, options.ChallengeToken, "Phone", device.Create(t, options.Options)); !errors.Is(err, auth.ErrTooManyPasskeys) {
			t.Errorf("AddPasskey() error = %v; want ErrTooManyPasskeys", err)
		}
		if _, err := f.NewPasskeyOptions(t.Context(), account); !errors.Is(err, auth.ErrTooManyPasskeys) {
			t.Errorf("NewPasskeyOptions() error = %v; want ErrTooManyPasskeys", err)
		}
	})
}

func (f *fixture) mustLoginFrom(t *testing.T, browser *authtest.Browser, client, username string) {
	t.Helper()
	if _, _, err := f.Login(t.Context(), client, username, secret, f.proof(t, browser, "/v1/auth/login")); err != nil {
		t.Fatalf("Login(%q) error = %v; want nil", username, err)
	}
}

func TestBannedAccount(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		account := f.account(t, "issei", database.RoleUser)
		browser := authtest.NewBrowser(t)
		tokens := f.mustLogin(t, browser, "issei")
		key, err := f.CreateAPIKey(t.Context(), account)
		if err != nil {
			t.Fatal(err)
		}
		until := f.now().Add(time.Hour).Unix()
		if err := f.db.SetBan(t.Context(), account.ID, &until); err != nil {
			t.Fatal(err)
		}
		if _, err := f.Session(t.Context(), tokens.AccessToken); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("Session() error = %v; want ErrUnauthenticated", err)
		}
		if _, err := f.APIKey(t.Context(), key); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("APIKey() error = %v; want ErrUnauthenticated", err)
		}
		if _, _, err := f.login(t, browser, "issei", "wrong password"); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("Login() error = %v with a wrong password; want ErrInvalidCredentials", err)
		}
		var banned *auth.BannedError
		if _, _, err := f.login(t, browser, "issei", secret); !errors.As(err, &banned) || banned.Until != until {
			t.Errorf("Login() error = %v; want a BannedError until %d", err, until)
		}
		f.advance(time.Hour)
		f.mustLogin(t, browser, "issei")
	})
}

func TestTwoFactor(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		account := f.account(t, "issei", database.RoleUser)
		if _, err := f.ConfirmTwoFactor(t.Context(), f.client, account, "123456"); !errors.Is(err, auth.ErrTwoFactorSetupMissing) {
			t.Errorf("ConfirmTwoFactor() error = %v; want ErrTwoFactorSetupMissing", err)
		}
		key, recovery := f.enableTOTP(t, account)
		if len(recovery) != 10 {
			t.Fatalf("%d recovery codes; want 10", len(recovery))
		}
		if _, err := f.SetUpTwoFactor(t.Context(), f.reload(t, account)); !errors.Is(err, auth.ErrTwoFactorAlreadySetUp) {
			t.Errorf("SetUpTwoFactor() error = %v; want ErrTwoFactorAlreadySetUp", err)
		}

		browser := authtest.NewBrowser(t)
		start := func() string {
			tokens, challenge, err := f.login(t, browser, "issei", secret)
			if err != nil || tokens != nil || challenge == "" {
				t.Fatalf("Login() = %v, %q, %v; want a challenge", tokens, challenge, err)
			}
			return challenge
		}
		finish := func(b *authtest.Browser, challenge, code string) error {
			_, err := f.LoginTwoFactor(t.Context(), f.client, challenge, code, f.proof(t, b, "/v1/auth/login/two-factor"))
			return err
		}
		challenge := start()
		if err := finish(browser, challenge, authtest.Code(t, key, f.now())); !errors.Is(err, auth.ErrInvalidCode) {
			t.Errorf("code already used to confirm: error = %v; want ErrInvalidCode", err)
		}
		f.advance(30 * time.Second)
		code := authtest.Code(t, key, f.now())
		if err := finish(authtest.NewBrowser(t), challenge, code); !errors.Is(err, auth.ErrChallengeInvalid) {
			t.Errorf("other browser: error = %v; want ErrChallengeInvalid", err)
		}
		if err := finish(browser, challenge, code); err != nil {
			t.Fatalf("LoginTwoFactor() error = %v; want nil", err)
		}
		if err := finish(browser, challenge, recovery[0]); !errors.Is(err, auth.ErrChallengeInvalid) {
			t.Errorf("used challenge: error = %v; want ErrChallengeInvalid", err)
		}
		challenge = start()
		if err := finish(browser, challenge, recovery[0]); !errors.Is(err, auth.ErrInvalidCode) {
			t.Errorf("used recovery code: error = %v; want ErrInvalidCode", err)
		}
		if err := finish(browser, challenge, recovery[1]); err != nil {
			t.Errorf("recovery code: error = %v; want nil", err)
		}
		challenge = start()
		f.advance(auth.ChallengeLifetime)
		if err := finish(browser, challenge, recovery[2]); !errors.Is(err, auth.ErrChallengeInvalid) {
			t.Errorf("expired challenge: error = %v; want ErrChallengeInvalid", err)
		}
		renewed, err := f.RenewRecoveryCodes(t.Context(), f.reload(t, account))
		if err != nil {
			t.Fatal(err)
		}
		if err := finish(browser, start(), recovery[2]); !errors.Is(err, auth.ErrInvalidCode) {
			t.Errorf("replaced recovery code: error = %v; want ErrInvalidCode", err)
		}
		if err := finish(browser, start(), renewed[0]); err != nil {
			t.Errorf("new recovery code: error = %v; want nil", err)
		}
		if err := f.DisableTwoFactor(t.Context(), f.reload(t, account)); err != nil {
			t.Fatal(err)
		}
		f.mustLogin(t, browser, "issei")

		admin := f.account(t, "rias", database.RoleAdmin)
		f.enableTOTP(t, admin)
		if err := f.DisableTwoFactor(t.Context(), f.reload(t, admin)); !errors.Is(err, auth.ErrTwoFactorNeeded) {
			t.Errorf("DisableTwoFactor() error = %v for an admin; want ErrTwoFactorNeeded", err)
		}
	})
}

func TestTwoFactorSetupExpires(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		account := f.account(t, "issei", database.RoleUser)
		confirm := func(wait time.Duration) error {
			setup, err := f.SetUpTwoFactor(t.Context(), account)
			if err != nil {
				t.Fatal(err)
			}
			if want := f.now().Add(auth.SetupLifetime).Unix(); setup.ExpiresAt != want {
				t.Errorf("SetUpTwoFactor() expires at %d; want %d", setup.ExpiresAt, want)
			}
			f.advance(wait)
			_, err = f.ConfirmTwoFactor(t.Context(), f.client, f.reload(t, account), authtest.Code(t, setup.Secret, f.now()))
			return err
		}
		if err := confirm(auth.SetupLifetime); !errors.Is(err, auth.ErrTwoFactorSetupMissing) {
			t.Errorf("ConfirmTwoFactor() error = %v after the setup expired; want ErrTwoFactorSetupMissing", err)
		}
		if err := confirm(auth.SetupLifetime - time.Second); err != nil {
			t.Errorf("ConfirmTwoFactor() error = %v just before the setup expires; want nil", err)
		}
		if got := f.reload(t, account); !got.HasTOTP() || got.TOTPPending != nil || got.PendingUntil != nil {
			t.Errorf("account = %+v after ConfirmTwoFactor; want TOTP and no pending secret", got)
		}
	})
}

func TestSudo(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		account := f.account(t, "issei", database.RoleUser)
		browser := authtest.NewBrowser(t)
		tokens := f.mustLogin(t, browser, "issei")
		identity := f.identity(t, tokens)
		if f.InSudo(identity.Session) {
			t.Error("InSudo() = true after a login; want false")
		}
		if _, err := f.Sudo(t.Context(), f.client, identity, "wrong password"); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("Sudo() error = %v; want ErrInvalidCredentials", err)
		}
		if _, err := f.Sudo(t.Context(), f.client, identity, secret); err != nil {
			t.Fatal(err)
		}
		if !f.InSudo(f.identity(t, tokens).Session) {
			t.Error("InSudo() = false; want true")
		}
		f.advance(auth.SudoLifetime)
		if f.InSudo(f.identity(t, tokens).Session) {
			t.Error("InSudo() = true after 10 minutes; want false")
		}

		key, _ := f.enableTOTP(t, account)
		f.advance(30 * time.Second)
		identity = f.identity(t, tokens)
		if _, err := f.Sudo(t.Context(), f.client, identity, secret); !errors.Is(err, auth.ErrInvalidCode) {
			t.Errorf("Sudo() error = %v with a password and TOTP on; want ErrInvalidCode", err)
		}
		if _, err := f.Sudo(t.Context(), f.client, identity, authtest.Code(t, key, f.now())); err != nil {
			t.Errorf("Sudo() error = %v; want nil", err)
		}
	})
}

func TestPasswordChange(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		f.account(t, "issei", database.RoleUser)
		browser := authtest.NewBrowser(t)
		first, second := f.mustLogin(t, browser, "issei"), f.mustLogin(t, browser, "issei")
		if err := f.ChangePassword(t.Context(), f.identity(t, first), "another password"); err != nil {
			t.Fatal(err)
		}
		f.identity(t, first)
		if _, err := f.Session(t.Context(), second.AccessToken); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("Session() error = %v for the other session; want ErrUnauthenticated", err)
		}
		if _, _, err := f.login(t, browser, "issei", secret); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("Login() error = %v with the old password; want ErrInvalidCredentials", err)
		}
		if _, _, err := f.login(t, browser, "issei", "another password"); err != nil {
			t.Errorf("Login() error = %v with the new password; want nil", err)
		}
	})
}

func TestAPIKey(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		account := f.account(t, "issei", database.RoleUser)
		if _, err := f.ReadAPIKey(t.Context(), account); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("ReadAPIKey() error = %v without a key; want ErrNotFound", err)
		}
		first, err := f.CreateAPIKey(t.Context(), account)
		if err != nil {
			t.Fatal(err)
		}
		second, err := f.CreateAPIKey(t.Context(), account)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.APIKey(t.Context(), first); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("APIKey() error = %v with a replaced key; want ErrUnauthenticated", err)
		}
		f.advance(5 * 365 * 24 * time.Hour)
		if again, err := f.ReadAPIKey(t.Context(), account); err != nil || again != second {
			t.Errorf("ReadAPIKey() = %q, %v; want the last key", again, err)
		}
		identity, err := f.APIKey(t.Context(), second)
		if err != nil || identity.Account.ID != account.ID {
			t.Errorf("APIKey() = %v, %v; want the account", identity, err)
		}
		if _, err := f.Session(t.Context(), second); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("Session() error = %v with an API key; want ErrUnauthenticated", err)
		}
		if err := f.db.DeleteAPIKey(t.Context(), account.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.APIKey(t.Context(), second); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("APIKey() error = %v with a revoked key; want ErrUnauthenticated", err)
		}
		if _, err := f.ReadAPIKey(t.Context(), account); !errors.Is(err, database.ErrNotFound) {
			t.Errorf("ReadAPIKey() error = %v with a revoked key; want ErrNotFound", err)
		}
	})
}

func TestPasskeys(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		account := f.account(t, "issei", database.RoleUser)
		f.enableTOTP(t, account)
		browser := authtest.NewBrowser(t)
		device := authtest.NewAuthenticator(t, "https://example.com", "example.com")

		add := func(device *authtest.Authenticator) error {
			options, err := f.NewPasskeyOptions(t.Context(), account)
			if err != nil {
				t.Fatal(err)
			}
			_, err = f.AddPasskey(t.Context(), account, options.ChallengeToken, "Phone", device.Create(t, options.Options))
			return err
		}
		if err := add(device); err != nil {
			t.Fatalf("AddPasskey() error = %v; want nil", err)
		}
		if err := add(device); !errors.Is(err, auth.ErrPasskeyInvalid) {
			t.Errorf("AddPasskey() error = %v for the same passkey; want ErrPasskeyInvalid", err)
		}
		if err := add(authtest.NewAuthenticator(t, "https://example.org", "example.com")); !errors.Is(err, auth.ErrPasskeyInvalid) {
			t.Errorf("AddPasskey() error = %v from another site; want ErrPasskeyInvalid", err)
		}

		login := func(device *authtest.Authenticator) error {
			options, err := f.PasskeyLoginOptions()
			if err != nil {
				t.Fatal(err)
			}
			answer := device.Get(t, options.Options)
			tokens, err := f.LoginPasskey(t.Context(), f.client, options.ChallengeToken, answer, f.proof(t, browser, "/v1/auth/passkey"))
			if err != nil {
				return err
			}
			if got := f.identity(t, tokens).Account.ID; got != account.ID {
				t.Errorf("LoginPasskey() account = %q; want %q", got, account.ID)
			}
			_, err = f.LoginPasskey(t.Context(), f.client, options.ChallengeToken, answer, f.proof(t, browser, "/v1/auth/passkey"))
			if !errors.Is(err, auth.ErrChallengeInvalid) {
				t.Errorf("LoginPasskey() error = %v the second time; want ErrChallengeInvalid", err)
			}
			return nil
		}
		device.Counter = 5
		if err := login(device); err != nil {
			t.Fatalf("LoginPasskey() error = %v; want nil", err)
		}
		device.Counter = 4
		if err := login(device); !errors.Is(err, auth.ErrPasskeyRefused) {
			t.Errorf("LoginPasskey() error = %v with a lower counter; want ErrPasskeyRefused", err)
		}
		device.Counter, device.Unverified = 6, true
		if err := login(device); !errors.Is(err, auth.ErrPasskeyRefused) {
			t.Errorf("LoginPasskey() error = %v without user verification; want ErrPasskeyRefused", err)
		}
		device.Unverified = false
		for _, user := range []string{"", "unknown", "\x00", "\xff"} {
			unknown := authtest.NewAuthenticator(t, "https://example.com", "example.com")
			unknown.User = []byte(user)
			if err := login(unknown); !errors.Is(err, auth.ErrPasskeyRefused) {
				t.Errorf("LoginPasskey() error = %v with an unknown passkey of the account %q; want ErrPasskeyRefused", err, user)
			}
		}

		passkeys, err := f.Passkeys(t.Context(), account)
		if err != nil || len(passkeys) != 1 || passkeys[0].Name != "Phone" || passkeys[0].LastUsedAt == nil {
			t.Fatalf("Passkeys() = %+v, %v; want one used passkey", passkeys, err)
		}
		stored, err := f.db.Passkeys(t.Context(), account.ID)
		if err != nil || len(stored) != 1 {
			t.Fatalf("stored passkeys = %+v, %v; want one", stored, err)
		}
		if bytes.Contains(stored[0].Name, []byte("Phone")) || bytes.Contains(stored[0].Credential, []byte("publicKey")) {
			t.Errorf("stored passkey = %q, %q; want encrypted values", stored[0].Name, stored[0].Credential)
		}
		if err := f.DeletePasskey(t.Context(), account, passkeys[0].ID); err != nil {
			t.Fatal(err)
		}
		if err := login(device); !errors.Is(err, auth.ErrPasskeyRefused) {
			t.Errorf("LoginPasskey() error = %v with a removed passkey; want ErrPasskeyRefused", err)
		}
	})
}

func TestRootAccount(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		root := f.account(t, "root", database.RoleRoot)
		identity := f.identity(t, f.mustLogin(t, authtest.NewBrowser(t), "root"))
		for name, call := range map[string]func() error{
			"SetUpTwoFactor":     func() error { _, err := f.SetUpTwoFactor(t.Context(), root); return err },
			"ConfirmTwoFactor":   func() error { _, err := f.ConfirmTwoFactor(t.Context(), f.client, root, "123456"); return err },
			"RenewRecoveryCodes": func() error { _, err := f.RenewRecoveryCodes(t.Context(), root); return err },
			"DisableTwoFactor":   func() error { return f.DisableTwoFactor(t.Context(), root) },
			"NewPasskeyOptions":  func() error { _, err := f.NewPasskeyOptions(t.Context(), root); return err },
			"AddPasskey":         func() error { _, err := f.AddPasskey(t.Context(), root, "", "", nil); return err },
			"ChangePassword":     func() error { return f.ChangePassword(t.Context(), identity, "another password") },
		} {
			if err := call(); !errors.Is(err, auth.ErrRootProtected) {
				t.Errorf("%s() error = %v for root; want ErrRootProtected", name, err)
			}
		}
		setup, err := f.SetUpRootTwoFactor(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.ConfirmRootTwoFactor(t.Context(), authtest.Code(t, setup.Secret, f.now())); err != nil {
			t.Fatal(err)
		}
		if !f.reload(t, root).HasTOTP() {
			t.Error("HasTOTP() = false after ConfirmRootTwoFactor; want true")
		}
	})
}
