package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/uptrace/bun"
)

// ErrStorageMoved is returned when the URL path of a storage with files changed in the config.
var ErrStorageMoved = errors.New("url_path cannot change while the storage has files")

// Settings returns the settings of the site.
func (db *DB) Settings(ctx context.Context) (*Settings, error) {
	settings := &Settings{}
	if err := db.bun.NewSelect().Model(settings).Scan(ctx); err != nil {
		return nil, found(err)
	}
	return settings, nil
}

// UpdateSettings changes the settings in one transaction and returns the new ones.
// When permanent files are turned off for users, their permanent files expire after the maximum duration, counted from now.
func (db *DB) UpdateSettings(ctx context.Context, now int64, change func(*Settings) error) (*Settings, error) {
	settings := &Settings{}
	err := db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		if err := db.lockRow(tx.NewSelect().Model(settings)).Scan(ctx); err != nil {
			return found(err)
		}
		permanentBefore := settings.UserPermanentFiles
		if err := change(settings); err != nil {
			return err
		}
		if _, err := tx.NewUpdate().Model(settings).WherePK().Exec(ctx); err != nil {
			return err
		}
		if !permanentBefore || settings.UserPermanentFiles {
			return nil
		}
		files := db.inOrder(tx.NewSelect().Model((*File)(nil)).Where("expires_at IS NULL").
			Where("account_id IN (?)", tx.NewSelect().Model((*Account)(nil)).Column("id").Where("role = ?", RoleUser)))
		_, err := tx.NewUpdate().Model((*File)(nil)).Set("expires_at = ?", now+settings.UserMaxDuration).Set("meta_outdated = ?", true).
			Where("id IN (?)", files).Exec(ctx)
		return err
	})
	return settings, err
}

// KeyChange encrypts the secrets of the database with the new master key.
type KeyChange struct {
	Account   func(*Account) error
	Passkey   func(*Passkey) error
	Thumbnail func(*PendingThumbnail) error
}

// FinishKeyChange saves the secrets encrypted with the new master key and makes it the current one. The SQLite file changes its key too.
func (db *DB) FinishKeyChange(ctx context.Context, masterKey []byte, keyID string, change KeyChange) error {
	if db.sqlite != "" {
		return db.changeKey(ctx, masterKey, func(copied *DB) error { return copied.finishKeyChange(ctx, keyID, change) })
	}
	return db.finishKeyChange(ctx, keyID, change)
}

func (db *DB) finishKeyChange(ctx context.Context, keyID string, change KeyChange) error {
	return db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		accounts := []Account{}
		err := tx.NewSelect().Model(&accounts).Where("totp_secret IS NOT NULL OR totp_pending IS NOT NULL").Scan(ctx)
		if err != nil {
			return err
		}
		for i := range accounts {
			if err := change.Account(&accounts[i]); err != nil {
				return err
			}
			if _, err := tx.NewUpdate().Model(&accounts[i]).Column("totp_secret", "totp_pending").WherePK().Exec(ctx); err != nil {
				return err
			}
		}
		passkeys := []Passkey{}
		if err := tx.NewSelect().Model(&passkeys).Scan(ctx); err != nil {
			return err
		}
		for i := range passkeys {
			if err := change.Passkey(&passkeys[i]); err != nil {
				return err
			}
			if _, err := tx.NewUpdate().Model(&passkeys[i]).Column("credential", "name").WherePK().Exec(ctx); err != nil {
				return err
			}
		}
		thumbnails := []PendingThumbnail{}
		if err := tx.NewSelect().Model(&thumbnails).Scan(ctx); err != nil {
			return err
		}
		for i := range thumbnails {
			if err := change.Thumbnail(&thumbnails[i]); err != nil {
				return err
			}
			if _, err := tx.NewUpdate().Model(&thumbnails[i]).Column("file_key").WherePK().Exec(ctx); err != nil {
				return err
			}
		}
		return changed(tx.NewUpdate().Model((*Settings)(nil)).Set("master_key_id = ?", keyID).Set("next_master_key_id = ''").Where("id = 1").Exec(ctx))
	})
}

// SetMasterKeyID records the key of a new site.
func (db *DB) SetMasterKeyID(ctx context.Context, keyID string) error {
	return changed(db.bun.NewUpdate().Model((*Settings)(nil)).Set("master_key_id = ?", keyID).Where("id = 1").Where("master_key_id = ''").Exec(ctx))
}

// StartKeyChange records that the master key is changing.
func (db *DB) StartKeyChange(ctx context.Context, keyID string) error {
	return changed(db.bun.NewUpdate().Model((*Settings)(nil)).Set("next_master_key_id = ?", keyID).Where("id = 1").Exec(ctx))
}

// SyncStorages adds the storages of the config and checks the URL paths of those with files.
func (db *DB) SyncStorages(ctx context.Context, configured []Storage) error {
	return db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		for i := range configured {
			storage := configured[i]
			if _, err := tx.NewInsert().Model(&storage).On("CONFLICT (name) DO NOTHING").Exec(ctx); err != nil {
				return err
			}
			known := &Storage{}
			if err := tx.NewSelect().Model(known).Where("name = ?", storage.Name).Scan(ctx); err != nil {
				return err
			}
			if known.URLPath == storage.URLPath {
				continue
			}
			for _, model := range []any{(*File)(nil), (*Upload)(nil)} {
				used, err := tx.NewSelect().Model(model).Where("storage = ?", storage.Name).Exists(ctx)
				if err != nil {
					return err
				}
				if used {
					return fmt.Errorf("storage %q: %w", storage.Name, ErrStorageMoved)
				}
			}
			if _, err := tx.NewUpdate().Model(&storage).Column("url_path").WherePK().Exec(ctx); err != nil {
				return err
			}
		}
		return nil
	})
}

// Storages returns the state of every storage, by name.
func (db *DB) Storages(ctx context.Context) ([]Storage, error) {
	storages := []Storage{}
	err := db.bun.NewSelect().Model(&storages).Order("name").Scan(ctx)
	return storages, err
}

// EnableStorage allows or refuses new uploads on a storage.
func (db *DB) EnableStorage(ctx context.Context, name string, enabled bool) error {
	return changed(db.bun.NewUpdate().Model((*Storage)(nil)).Set("enabled = ?", enabled).Where("name = ?", name).Exec(ctx))
}

// Pages returns every page.
func (db *DB) Pages(ctx context.Context) ([]TextPage, error) {
	pages := []TextPage{}
	err := db.bun.NewSelect().Model(&pages).Order("name").Scan(ctx)
	return pages, err
}

// SavePage changes a page.
func (db *DB) SavePage(ctx context.Context, page *TextPage) error {
	return changed(db.bun.NewUpdate().Model(page).WherePK().Exec(ctx))
}

// ActiveIPBlock returns the block of one of these ranges that ends last. It returns ErrNotFound when none is active.
func (db *DB) ActiveIPBlock(ctx context.Context, ranges []string, now int64) (*IPBlock, error) {
	block := &IPBlock{}
	err := activeBlocks(db.bun.NewSelect().Model(block), now).Where("? IN (?)", bun.Ident("range"), bun.List(ranges)).
		OrderExpr("CASE WHEN until = 0 THEN 0 ELSE 1 END, until DESC").Limit(1).Scan(ctx)
	if err != nil {
		return nil, found(err)
	}
	return block, nil
}

// IPBlocks returns a page of the blocks that have not ended, the newest first, and their number.
func (db *DB) IPBlocks(ctx context.Context, page Page, now int64) ([]IPBlock, int64, error) {
	blocks := []IPBlock{}
	total, err := page.apply(activeBlocks(db.bun.NewSelect().Model(&blocks), now).Order("created_at DESC", "id")).ScanAndCount(ctx)
	return blocks, total, err
}

func activeBlocks(query *bun.SelectQuery, now int64) *bun.SelectQuery {
	return query.Where("(until = 0 OR until > ?)", now)
}

// SaveIPBlock adds a block, or changes the end of an existing one, and returns it.
func (db *DB) SaveIPBlock(ctx context.Context, block *IPBlock) (*IPBlock, error) {
	saved := &IPBlock{}
	err := db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		_, err := tx.NewInsert().Model(block).On(`CONFLICT ("range") DO UPDATE`).Set("until = EXCLUDED.until").Exec(ctx)
		if err != nil {
			return err
		}
		return tx.NewSelect().Model(saved).Where("? = ?", bun.Ident("range"), block.Range).Scan(ctx)
	})
	return saved, err
}

// DeleteIPBlock ends a block.
func (db *DB) DeleteIPBlock(ctx context.Context, id string) error {
	return changed(db.bun.NewDelete().Model((*IPBlock)(nil)).Where("id = ?", id).Exec(ctx))
}
