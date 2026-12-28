package database

import (
	"context"
	"errors"
	"strings"

	"github.com/uptrace/bun"
)

// ErrInvalidLink is returned when a code is unknown, used or expired.
var ErrInvalidLink = errors.New("invalid link")

// CreateAccount adds an account. It returns ErrDuplicate when the username is taken.
func (db *DB) CreateAccount(ctx context.Context, account *Account) error {
	return insertAccount(ctx, db.bun, account)
}

func insertAccount(ctx context.Context, tx bun.IDB, account *Account) error {
	err := changed(tx.NewInsert().Model(account).On("CONFLICT (username_key) DO NOTHING").Exec(ctx))
	if errors.Is(err, ErrNotFound) {
		return ErrDuplicate
	}
	return err
}

// CheckInvite returns ErrInvalidLink when an invite is unknown, used or expired.
func (db *DB) CheckInvite(ctx context.Context, codeHash string, now int64) error {
	valid, err := db.bun.NewSelect().Model((*Invite)(nil)).Where("code_hash = ?", codeHash).Where("expires_at > ?", now).Exists(ctx)
	if err == nil && !valid {
		return ErrInvalidLink
	}
	return err
}

// CreateInvitedAccount adds an account and uses its invite.
func (db *DB) CreateInvitedAccount(ctx context.Context, account *Account, inviteHash string) error {
	return db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		err := changed(tx.NewDelete().Model((*Invite)(nil)).Where("code_hash = ?", inviteHash).Where("expires_at > ?", account.CreatedAt).Exec(ctx))
		if errors.Is(err, ErrNotFound) {
			return ErrInvalidLink
		}
		if err != nil {
			return err
		}
		return insertAccount(ctx, tx, account)
	})
}

// Account returns an account.
func (db *DB) Account(ctx context.Context, id string) (*Account, error) {
	if strings.Contains(id, "\x00") {
		return nil, ErrNotFound // the ID that a passkey gives can be any bytes, and Bun refuses this one in a query
	}
	account := &Account{}
	if err := db.bun.NewSelect().Model(account).Where("id = ?", id).Scan(ctx); err != nil {
		return nil, found(err)
	}
	return account, nil
}

// AccountByUsername returns an account from its lowercase username.
func (db *DB) AccountByUsername(ctx context.Context, key string) (*Account, error) {
	if strings.Contains(key, "\x00") {
		return nil, ErrNotFound // no username has a null character, and Bun refuses it in a query
	}
	account := &Account{}
	if err := db.bun.NewSelect().Model(account).Where("username_key = ?", key).Scan(ctx); err != nil {
		return nil, found(err)
	}
	return account, nil
}

// RootAccount returns the root account.
func (db *DB) RootAccount(ctx context.Context) (*Account, error) {
	account := &Account{}
	if err := db.bun.NewSelect().Model(account).Where("role = ?", RoleRoot).Scan(ctx); err != nil {
		return nil, found(err)
	}
	return account, nil
}

// Accounts returns a page of the accounts that match its search, by username, and their number.
// The accounts being deleted are not in it.
func (db *DB) Accounts(ctx context.Context, page Page) ([]Account, int64, error) {
	accounts := []Account{}
	query := db.bun.NewSelect().Model(&accounts).Where("NOT deleting").Order("username_key")
	total, err := page.apply(page.search(query, "username_key")).ScanAndCount(ctx)
	return accounts, total, err
}

// UpdateAccount saves the username, role and storage limit of an account. It returns ErrDuplicate when the username is taken,
// and ErrNotFound when the account is being deleted: its username is free again.
func (db *DB) UpdateAccount(ctx context.Context, account *Account) error {
	err := db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		taken, err := tx.NewSelect().Model((*Account)(nil)).Where("username_key = ?", account.UsernameKey).Where("id <> ?", account.ID).Exists(ctx)
		if err != nil {
			return err
		}
		if taken {
			return ErrDuplicate
		}
		return changed(tx.NewUpdate().Model(account).Column("username", "username_key", "role", "storage_limit").WherePK().
			Where("NOT deleting").Exec(ctx))
	})
	if duplicate(err) { // the username was taken after the check
		return ErrDuplicate
	}
	return err
}

// StartDeletion bans an account for good, makes its files expire and deletes the rest of what it has. Its username is free again.
// The row stays until DeleteAccount, because the files need it.
func (db *DB) StartDeletion(ctx context.Context, id string) error {
	return db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		// No username has a slash.
		err := changed(tx.NewUpdate().Model((*Account)(nil)).Set("banned_until = 0").Set("deleting = TRUE").
			Set("username = ''").Set("username_key = ?", "/"+id).Where("id = ?", id).Exec(ctx))
		if err != nil {
			return err
		}
		if err := db.closeSessions(ctx, tx, id, ""); err != nil {
			return err
		}
		for _, model := range []any{(*Passkey)(nil), (*APIKey)(nil), (*PasswordReset)(nil), (*Album)(nil)} {
			if _, err := tx.NewDelete().Model(model).Where("account_id = ?", id).Exec(ctx); err != nil {
				return err
			}
		}
		return db.expireFiles(ctx, tx, id)
	})
}

// DeletingAccounts returns the IDs of the accounts whose deletion started and did not end.
func (db *DB) DeletingAccounts(ctx context.Context) ([]string, error) {
	ids := []string{}
	err := db.bun.NewSelect().Model((*Account)(nil)).Column("id").Where("deleting").Scan(ctx, &ids)
	return ids, err
}

// DeleteAccount removes an account that has no more files or uploads.
func (db *DB) DeleteAccount(ctx context.Context, id string) error {
	return changed(db.bun.NewDelete().Model((*Account)(nil)).Where("id = ?", id).Exec(ctx))
}

// SetPassword replaces the password of an account and closes its sessions, except one.
func (db *DB) SetPassword(ctx context.Context, accountID, hash, keepSession string) error {
	return db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		return db.setPassword(ctx, tx, accountID, hash, keepSession)
	})
}

func (db *DB) setPassword(ctx context.Context, tx bun.IDB, accountID, hash, keepSession string) error {
	if err := changed(tx.NewUpdate().Model((*Account)(nil)).Set("password_hash = ?", hash).Where("id = ?", accountID).Exec(ctx)); err != nil {
		return err
	}
	return db.closeSessions(ctx, tx, accountID, keepSession)
}

// UpgradePasswordHash saves the same password with new costs.
func (db *DB) UpgradePasswordHash(ctx context.Context, accountID, oldHash, newHash string) error {
	_, err := db.bun.NewUpdate().Model((*Account)(nil)).Set("password_hash = ?", newHash).
		Where("id = ?", accountID).Where("password_hash = ?", oldHash).Exec(ctx)
	return err
}

// SavePasswordReset replaces the reset link of an account.
func (db *DB) SavePasswordReset(ctx context.Context, reset *PasswordReset) error {
	_, err := db.bun.NewInsert().Model(reset).
		On("CONFLICT (account_id) DO UPDATE").Set("code_hash = EXCLUDED.code_hash").
		Set("created_at = EXCLUDED.created_at").Set("expires_at = EXCLUDED.expires_at").Exec(ctx)
	return err
}

// PasswordResetAccount returns the account of a valid reset link.
func (db *DB) PasswordResetAccount(ctx context.Context, codeHash string, now int64) (*Account, error) {
	account := &Account{}
	err := db.bun.NewSelect().Model(account).
		Where("id = (?)", db.bun.NewSelect().Model((*PasswordReset)(nil)).Column("account_id").Where("code_hash = ?", codeHash).Where("expires_at > ?", now)).
		Scan(ctx)
	if err = found(err); errors.Is(err, ErrNotFound) {
		return nil, ErrInvalidLink
	}
	return account, err
}

// ResetPassword uses a reset link and closes the sessions of its account.
func (db *DB) ResetPassword(ctx context.Context, accountID, codeHash, passwordHash string, now int64) error {
	return db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		err := db.setPassword(ctx, tx, accountID, passwordHash, "")
		if err == nil {
			err = changed(tx.NewDelete().Model((*PasswordReset)(nil)).
				Where("account_id = ?", accountID).Where("code_hash = ?", codeHash).Where("expires_at > ?", now).Exec(ctx))
		}
		if errors.Is(err, ErrNotFound) {
			return ErrInvalidLink
		}
		return err
	})
}

// SetBlock blocks the uploads of an account, or allows them again with nil.
func (db *DB) SetBlock(ctx context.Context, accountID string, until *int64) error {
	return changed(db.bun.NewUpdate().Model((*Account)(nil)).Set("blocked_until = ?", until).Where("id = ?", accountID).Exec(ctx))
}

// SetBan bans an account and closes its sessions, or ends the ban with nil. An account that is being deleted stays banned.
func (db *DB) SetBan(ctx context.Context, accountID string, until *int64) error {
	return db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		if err := changed(tx.NewUpdate().Model((*Account)(nil)).Set("banned_until = ?", until).Where("id = ?", accountID).Where("NOT deleting").Exec(ctx)); err != nil {
			return err
		}
		if until == nil {
			return nil
		}
		return db.closeSessions(ctx, tx, accountID, "")
	})
}

// SetPendingTOTP keeps a TOTP secret until it is confirmed, or until this time.
func (db *DB) SetPendingTOTP(ctx context.Context, accountID string, secret []byte, until int64) error {
	return changed(db.bun.NewUpdate().Model((*Account)(nil)).Set("totp_pending = ?", secret).Set("totp_pending_until = ?", until).
		Where("id = ?", accountID).Exec(ctx))
}

// SetTOTP turns on TOTP and replaces the recovery codes, or turns it off with a nil secret.
func (db *DB) SetTOTP(ctx context.Context, accountID string, secret []byte, step int64, codeHashes []string) error {
	return db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		err := changed(tx.NewUpdate().Model((*Account)(nil)).Set("totp_secret = ?", secret).Set("totp_pending = NULL").
			Set("totp_pending_until = NULL").Set("totp_last_step = ?", step).Where("id = ?", accountID).Exec(ctx))
		if err != nil {
			return err
		}
		return replaceRecoveryCodes(ctx, tx, accountID, codeHashes)
	})
}

// ReplaceRecoveryCodes replaces the recovery codes of an account. It returns ErrNotFound when TOTP is off.
func (db *DB) ReplaceRecoveryCodes(ctx context.Context, accountID string, codeHashes []string) error {
	return db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		// The locked account makes parallel requests wait. Without it, a request does not see the codes that another one is adding, and leaves them valid.
		account := tx.NewSelect().Model(&Account{}).Where("id = ?", accountID).Where("totp_secret IS NOT NULL")
		if err := db.lockRow(account).Scan(ctx); err != nil {
			return found(err)
		}
		return replaceRecoveryCodes(ctx, tx, accountID, codeHashes)
	})
}

func replaceRecoveryCodes(ctx context.Context, tx bun.IDB, accountID string, codeHashes []string) error {
	if _, err := tx.NewDelete().Model((*RecoveryCode)(nil)).Where("account_id = ?", accountID).Exec(ctx); err != nil {
		return err
	}
	if len(codeHashes) == 0 {
		return nil
	}
	codes := make([]RecoveryCode, len(codeHashes))
	for i, hash := range codeHashes {
		codes[i] = RecoveryCode{AccountID: accountID, CodeHash: hash}
	}
	_, err := tx.NewInsert().Model(&codes).Exec(ctx)
	return err
}

// UseTOTPStep records the period of a TOTP code. It returns ErrNotFound when this code, or a later one, was already used.
func (db *DB) UseTOTPStep(ctx context.Context, accountID string, step int64) error {
	return changed(db.bun.NewUpdate().Model((*Account)(nil)).Set("totp_last_step = ?", step).
		Where("id = ?", accountID).Where("totp_last_step < ?", step).Exec(ctx))
}

// UseRecoveryCode deletes a recovery code. It returns ErrNotFound when it does not exist.
func (db *DB) UseRecoveryCode(ctx context.Context, accountID, codeHash string) error {
	return changed(db.bun.NewDelete().Model((*RecoveryCode)(nil)).Where("account_id = ?", accountID).Where("code_hash = ?", codeHash).Exec(ctx))
}

// SaveAPIKey creates or replaces the API key of an account.
func (db *DB) SaveAPIKey(ctx context.Context, key *APIKey) error {
	_, err := db.bun.NewInsert().Model(key).
		On("CONFLICT (account_id) DO UPDATE").Set("key_id = EXCLUDED.key_id").Set("created_at = EXCLUDED.created_at").Exec(ctx)
	return err
}

// APIKeyAccount returns the account of an API key that was not revoked.
func (db *DB) APIKeyAccount(ctx context.Context, accountID, keyID string) (*Account, error) {
	account := &Account{}
	err := db.bun.NewSelect().Model(account).Where("id = ?", accountID).
		Where("EXISTS (?)", db.bun.NewSelect().Model((*APIKey)(nil)).ColumnExpr("1").Where("account_id = ?", accountID).Where("key_id = ?", keyID)).
		Scan(ctx)
	if err != nil {
		return nil, found(err)
	}
	return account, nil
}

// APIKey returns the API key of an account.
func (db *DB) APIKey(ctx context.Context, accountID string) (*APIKey, error) {
	key := &APIKey{}
	if err := db.bun.NewSelect().Model(key).Where("account_id = ?", accountID).Scan(ctx); err != nil {
		return nil, found(err)
	}
	return key, nil
}

// DeleteAPIKey revokes the API key of an account.
func (db *DB) DeleteAPIKey(ctx context.Context, accountID string) error {
	_, err := db.bun.NewDelete().Model((*APIKey)(nil)).Where("account_id = ?", accountID).Exec(ctx)
	return err
}

// CreateInvites adds invites.
func (db *DB) CreateInvites(ctx context.Context, invites []Invite) error {
	_, err := db.bun.NewInsert().Model(&invites).Exec(ctx)
	return err
}

// Invites returns a page of unused invites, the newest first, and their number.
func (db *DB) Invites(ctx context.Context, page Page, now int64) ([]Invite, int64, error) {
	invites := []Invite{}
	total, err := page.apply(db.bun.NewSelect().Model(&invites).Where("expires_at > ?", now).Order("created_at DESC", "id")).ScanAndCount(ctx)
	return invites, total, err
}

// DeleteInvite cancels an invite.
func (db *DB) DeleteInvite(ctx context.Context, id string) error {
	return changed(db.bun.NewDelete().Model((*Invite)(nil)).Where("id = ?", id).Exec(ctx))
}
