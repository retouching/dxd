package database

import (
	"context"
	"errors"

	"github.com/uptrace/bun"
)

// CreateSession adds a session.
func (db *DB) CreateSession(ctx context.Context, session *Session) error {
	_, err := db.bun.NewInsert().Model(session).Exec(ctx)
	return err
}

// Session returns an open session and its account.
func (db *DB) Session(ctx context.Context, id string, now int64) (*Session, *Account, error) {
	session := &Session{}
	if err := db.bun.NewSelect().Model(session).Where("id = ?", id).Where("expires_at > ?", now).Scan(ctx); err != nil {
		return nil, nil, found(err)
	}
	account, err := db.Account(ctx, session.AccountID)
	return session, account, err
}

// RotateSession replaces the refresh token of a session. It returns ErrNotFound when the old one was already used.
func (db *DB) RotateSession(ctx context.Context, id, oldRefresh, newRefresh string) error {
	return changed(db.bun.NewUpdate().Model((*Session)(nil)).Set("refresh_id = ?", newRefresh).
		Where("id = ?", id).Where("refresh_id = ?", oldRefresh).Exec(ctx))
}

// SetSudo opens the sudo mode of a session.
func (db *DB) SetSudo(ctx context.Context, id string, until int64) error {
	return changed(db.bun.NewUpdate().Model((*Session)(nil)).Set("sudo_until = ?", until).Where("id = ?", id).Exec(ctx))
}

// DeleteSession closes a session.
func (db *DB) DeleteSession(ctx context.Context, id string) error {
	_, err := db.bun.NewDelete().Model((*Session)(nil)).Where("id = ?", id).Exec(ctx)
	return err
}

func (db *DB) deleteSessions(ctx context.Context, tx bun.IDB, filter func(*bun.SelectQuery) *bun.SelectQuery) error {
	_, err := tx.NewDelete().Model((*Session)(nil)).Where("id IN (?)", db.inOrder(filter(tx.NewSelect().Model((*Session)(nil))))).Exec(ctx)
	return err
}

// closeSessions closes the sessions of an account, except one.
func (db *DB) closeSessions(ctx context.Context, tx bun.IDB, accountID, except string) error {
	return db.deleteSessions(ctx, tx, func(query *bun.SelectQuery) *bun.SelectQuery {
		return query.Where("account_id = ?", accountID).Where("id <> ?", except)
	})
}

// Passkeys returns the passkeys of an account, the oldest first.
func (db *DB) Passkeys(ctx context.Context, accountID string) ([]Passkey, error) {
	passkeys := []Passkey{}
	err := db.bun.NewSelect().Model(&passkeys).Where("account_id = ?", accountID).Order("created_at", "id").Scan(ctx)
	return passkeys, err
}

// ErrTooManyPasskeys is returned when an account has the maximum number of passkeys.
var ErrTooManyPasskeys = errors.New("too many passkeys")

// CreatePasskey adds a passkey to an account that has fewer than limit. It returns ErrDuplicate when it is already registered.
func (db *DB) CreatePasskey(ctx context.Context, passkey *Passkey, limit int64) error {
	return db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		// The locked account makes parallel requests wait, so they cannot go over the limit.
		if err := db.lockRow(tx.NewSelect().Model(&Account{}).Where("id = ?", passkey.AccountID)).Scan(ctx); err != nil {
			return found(err)
		}
		count, err := tx.NewSelect().Model((*Passkey)(nil)).Where("account_id = ?", passkey.AccountID).Count(ctx)
		if err != nil {
			return err
		}
		if count >= limit {
			return ErrTooManyPasskeys
		}
		err = changed(tx.NewInsert().Model(passkey).On("CONFLICT (credential_id) DO NOTHING").Exec(ctx))
		if errors.Is(err, ErrNotFound) {
			return ErrDuplicate
		}
		return err
	})
}

// UsePasskey saves the new state of a passkey after a login.
func (db *DB) UsePasskey(ctx context.Context, id string, credential []byte, now int64) error {
	return changed(db.bun.NewUpdate().Model((*Passkey)(nil)).Set("credential = ?", credential).Set("last_used_at = ?", now).
		Where("id = ?", id).Exec(ctx))
}

// RenamePasskey changes the name of a passkey.
func (db *DB) RenamePasskey(ctx context.Context, accountID, id string, name []byte) error {
	return changed(db.bun.NewUpdate().Model((*Passkey)(nil)).Set("name = ?", name).Where("id = ?", id).Where("account_id = ?", accountID).Exec(ctx))
}

// DeletePasskey removes a passkey.
func (db *DB) DeletePasskey(ctx context.Context, accountID, id string) error {
	return changed(db.bun.NewDelete().Model((*Passkey)(nil)).Where("id = ?", id).Where("account_id = ?", accountID).Exec(ctx))
}

// DeletePasskeys removes every passkey of an account.
func (db *DB) DeletePasskeys(ctx context.Context, accountID string) error {
	_, err := db.bun.NewDelete().Model((*Passkey)(nil)).Where("account_id = ?", accountID).Exec(ctx)
	return err
}

// DeleteExpired removes expired sessions, invites, reset links, IP blocks and TOTP secrets that nobody confirmed.
func (db *DB) DeleteExpired(ctx context.Context, now int64) error {
	return db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		_, err := tx.NewUpdate().Model((*Account)(nil)).Set("totp_pending = NULL").Set("totp_pending_until = NULL").
			Where("totp_pending_until <= ?", now).Exec(ctx)
		if err != nil {
			return err
		}
		if err := db.deleteSessions(ctx, tx, func(query *bun.SelectQuery) *bun.SelectQuery { return query.Where("expires_at <= ?", now) }); err != nil {
			return err
		}
		for _, model := range []any{(*Invite)(nil), (*PasswordReset)(nil)} {
			if _, err := tx.NewDelete().Model(model).Where("expires_at <= ?", now).Exec(ctx); err != nil {
				return err
			}
		}
		_, err = tx.NewDelete().Model((*IPBlock)(nil)).Where("until <> 0").Where("until <= ?", now).Exec(ctx)
		return err
	})
}
