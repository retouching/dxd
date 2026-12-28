package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/token"
)

const (
	totpPeriod    = 30
	totpDigits    = 6
	recoveryCodes = 10
)

// TwoFactorSetup is a TOTP secret to add to an authenticator app.
type TwoFactorSetup struct {
	Secret    string `json:"secret"`
	URL       string `json:"url"`
	ExpiresAt int64  `json:"expires_at"`
}

// SetUpTwoFactor creates a TOTP secret. It becomes active once confirmed with a code, within SetupLifetime.
func (s *Service) SetUpTwoFactor(ctx context.Context, account *database.Account) (*TwoFactorSetup, error) {
	if err := editable(account); err != nil {
		return nil, err
	}
	if account.HasTOTP() {
		return nil, ErrTwoFactorAlreadySetUp
	}
	return s.newTOTP(ctx, account)
}

// SetUpRootTwoFactor creates a TOTP secret for the root account, and replaces the current one once confirmed.
func (s *Service) SetUpRootTwoFactor(ctx context.Context) (*TwoFactorSetup, error) {
	root, err := s.db.RootAccount(ctx)
	if err != nil {
		return nil, err
	}
	return s.newTOTP(ctx, root)
}

func (s *Service) newTOTP(ctx context.Context, account *database.Account) (*TwoFactorSetup, error) {
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer: s.issuer, AccountName: account.Username, Period: totpPeriod, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1,
	})
	if err != nil {
		return nil, err
	}
	until := s.now().Add(SetupLifetime).Unix()
	if err := s.db.SetPendingTOTP(ctx, account.ID, s.secrets.seal(account.ID, key.Secret()), until); err != nil {
		return nil, err
	}
	return &TwoFactorSetup{Secret: key.Secret(), URL: key.URL(), ExpiresAt: until}, nil
}

// ConfirmTwoFactor turns on TOTP and returns the recovery codes.
func (s *Service) ConfirmTwoFactor(ctx context.Context, client string, account *database.Account, code string) ([]string, error) {
	if err := editable(account); err != nil {
		return nil, err
	}
	if account.HasTOTP() {
		return nil, ErrTwoFactorAlreadySetUp
	}
	success, err := s.attempt(ctx, client, account.UsernameKey)
	if err != nil {
		return nil, err
	}
	codes, err := s.confirmTOTP(ctx, account, code)
	if !errors.Is(err, ErrInvalidCode) {
		success()
	}
	return codes, err
}

// ConfirmRootTwoFactor turns on TOTP for the root account and returns the recovery codes.
func (s *Service) ConfirmRootTwoFactor(ctx context.Context, code string) ([]string, error) {
	root, err := s.db.RootAccount(ctx)
	if err != nil {
		return nil, err
	}
	return s.confirmTOTP(ctx, root, code)
}

func (s *Service) confirmTOTP(ctx context.Context, account *database.Account, code string) ([]string, error) {
	if account.PendingUntil == nil || *account.PendingUntil <= s.now().Unix() {
		return nil, ErrTwoFactorSetupMissing
	}
	secret, err := s.secrets.open(account.ID, account.TOTPPending)
	if err != nil {
		return nil, err
	}
	step, err := s.matchStep(secret, normalizeCode(code), 0)
	if err != nil {
		return nil, err
	}
	codes, hashes := newRecoveryCodes()
	return codes, s.db.SetTOTP(ctx, account.ID, account.TOTPPending, step, hashes)
}

// RenewRecoveryCodes replaces the recovery codes.
func (s *Service) RenewRecoveryCodes(ctx context.Context, account *database.Account) ([]string, error) {
	if err := editable(account); err != nil {
		return nil, err
	}
	if !account.HasTOTP() {
		return nil, ErrTwoFactorSetupMissing
	}
	codes, hashes := newRecoveryCodes()
	err := s.db.ReplaceRecoveryCodes(ctx, account.ID, hashes)
	if errors.Is(err, database.ErrNotFound) { // turned off in the meantime
		return nil, ErrTwoFactorSetupMissing
	}
	return codes, err
}

// DisableTwoFactor turns off TOTP for a user. Admins need it.
func (s *Service) DisableTwoFactor(ctx context.Context, account *database.Account) error {
	if err := editable(account); err != nil {
		return err
	}
	if account.IsAdmin() {
		return ErrTwoFactorNeeded
	}
	return s.db.SetTOTP(ctx, account.ID, nil, 0, nil)
}

func newRecoveryCodes() (codes, hashes []string) {
	for range recoveryCodes {
		code, hash := token.NewCode()
		codes, hashes = append(codes, code), append(hashes, hash)
	}
	return codes, hashes
}

// checkCode accepts a TOTP code or a recovery code, each only once.
func (s *Service) checkCode(ctx context.Context, account *database.Account, code string) error {
	code = normalizeCode(code)
	if len(code) != totpDigits {
		return usedOnce(s.db.UseRecoveryCode(ctx, account.ID, token.HashCode(code)))
	}
	secret, err := s.secrets.open(account.ID, account.TOTPSecret)
	if err != nil {
		return err
	}
	step, err := s.matchStep(secret, code, account.TOTPLastStep)
	if err != nil {
		return err
	}
	return usedOnce(s.db.UseTOTPStep(ctx, account.ID, step))
}

func usedOnce(err error) error {
	if errors.Is(err, database.ErrNotFound) {
		return ErrInvalidCode
	}
	return err
}

// matchStep returns the period of a code: the current one, or one of its neighbors for clocks that are a bit off.
func (s *Service) matchStep(secret, code string, last int64) (int64, error) {
	current := s.now().Unix() / totpPeriod
	for step := current - 1; step <= current+1; step++ {
		want, err := totp.GenerateCodeCustom(secret, time.Unix(step*totpPeriod, 0), totp.ValidateOpts{
			Period: totpPeriod, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1,
		})
		if err != nil {
			return 0, err
		}
		if step > last && subtle.ConstantTimeCompare([]byte(code), []byte(want)) == 1 {
			return step, nil
		}
	}
	return 0, ErrInvalidCode
}

func normalizeCode(code string) string {
	return strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(code))
}
