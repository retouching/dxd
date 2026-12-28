package database

import (
	"context"

	"github.com/uptrace/bun"
)

// withPending adds to each selected file whether its thumbnail is still to make.
func (db *DB) withPending(query *bun.SelectQuery) *bun.SelectQuery {
	pending := db.bun.NewSelect().Model((*PendingThumbnail)(nil)).ColumnExpr("1").Where("pending_thumbnail.file_id = file.id")
	return query.ColumnExpr("file.*").ColumnExpr("EXISTS (?) AS thumbnail_pending", pending)
}

// File returns a stored file.
func (db *DB) File(ctx context.Context, id string) (*File, error) {
	file := &File{}
	if err := db.withPending(db.bun.NewSelect().Model(file)).Where("id = ?", id).Scan(ctx); err != nil {
		return nil, found(err)
	}
	return file, nil
}

// FileByDeletionHash returns the file of a secret deletion link.
func (db *DB) FileByDeletionHash(ctx context.Context, hash string) (*File, error) {
	file := &File{}
	if err := db.bun.NewSelect().Model(file).Where("deletion_hash = ?", hash).Scan(ctx); err != nil {
		return nil, found(err)
	}
	return file, nil
}

// Files returns a page of the files that match its search and have not expired at this Unix time, the newest first, and their number.
// An empty account ID lists the files of everyone.
func (db *DB) Files(ctx context.Context, accountID string, page Page, now int64) ([]File, int64, error) {
	files := []File{}
	query := db.withPending(db.bun.NewSelect().Model(&files)).Where("(expires_at IS NULL OR expires_at > ?)", now).Order("uploaded_at DESC", "id")
	if accountID != "" {
		query = query.Where("account_id = ?", accountID)
	}
	total, err := page.apply(page.search(query, "name_key")).ScanAndCount(ctx)
	return files, total, err
}

// Usernames returns the username of each account ID, except the accounts being deleted.
func (db *DB) Usernames(ctx context.Context, ids []string) (map[string]string, error) {
	names := map[string]string{}
	if len(ids) == 0 {
		return names, nil
	}
	accounts := []Account{}
	if err := db.bun.NewSelect().Model(&accounts).Column("id", "username").Where("id IN (?)", bun.List(ids)).Where("NOT deleting").Scan(ctx); err != nil {
		return nil, err
	}
	for i := range accounts {
		names[accounts[i].ID] = accounts[i].Username
	}
	return names, nil
}

// AccountFiles returns some files of an account, in the order of their IDs, after this one.
func (db *DB) AccountFiles(ctx context.Context, accountID, after string, limit int64) ([]File, error) {
	return db.filesAfter(ctx, after, limit, func(query *bun.SelectQuery) *bun.SelectQuery { return query.Where("account_id = ?", accountID) })
}

// ExpiredFiles returns some files to delete, in the order of their IDs, after this one.
func (db *DB) ExpiredFiles(ctx context.Context, now int64, after string, limit int64) ([]File, error) {
	return db.filesAfter(ctx, after, limit, func(query *bun.SelectQuery) *bun.SelectQuery { return query.Where("expires_at <= ?", now) })
}

// OutdatedFiles returns some files whose meta object is older than the database, in the order of their IDs, after this one.
func (db *DB) OutdatedFiles(ctx context.Context, after string, limit int64) ([]File, error) {
	return db.filesAfter(ctx, after, limit, func(query *bun.SelectQuery) *bun.SelectQuery { return query.Where("meta_outdated") })
}

// FilesAfter returns some files in the order of their IDs, after this one.
func (db *DB) FilesAfter(ctx context.Context, after string, limit int64) ([]File, error) {
	return db.filesAfter(ctx, after, limit, func(query *bun.SelectQuery) *bun.SelectQuery { return query })
}

func (db *DB) filesAfter(ctx context.Context, after string, limit int64, filter func(*bun.SelectQuery) *bun.SelectQuery) ([]File, error) {
	files := []File{}
	err := filter(db.bun.NewSelect().Model(&files)).Where("id > ?", after).Order("id").Limit(limit).Scan(ctx)
	return files, err
}

// RenameFile changes the name of a file. Its meta object is outdated until MetaUpdated.
func (db *DB) RenameFile(ctx context.Context, id, name string) error {
	return changed(db.bun.NewUpdate().Model((*File)(nil)).Set("name = ?", name).Set("name_key = ?", nameKey(name)).
		Set("meta_outdated = ?", true).Where("id = ?", id).Exec(ctx))
}

// MetaOutdated records that the meta object of a file is about to change, until MetaUpdated.
func (db *DB) MetaOutdated(ctx context.Context, id string) error {
	return changed(db.bun.NewUpdate().Model((*File)(nil)).Set("meta_outdated = ?", true).Where("id = ?", id).Exec(ctx))
}

// MetaUpdated records that the meta object of a file has this name, expiry date and visibility.
// It returns ErrNotFound when the file is gone, or when its name or expiry date changed since then.
func (db *DB) MetaUpdated(ctx context.Context, file *File) error {
	query := db.bun.NewUpdate().Model((*File)(nil)).Set("meta_outdated = ?", false).Set("private = ?", file.Private).
		Where("id = ?", file.ID).Where("name = ?", file.Name)
	if file.ExpiresAt == nil {
		query = query.Where("expires_at IS NULL")
	} else {
		query = query.Where("expires_at = ?", *file.ExpiresAt)
	}
	return changed(query.Exec(ctx))
}

// ExpireFiles makes every file of an account expire. The background work then deletes them.
func (db *DB) ExpireFiles(ctx context.Context, accountID string) error {
	return db.expireFiles(ctx, db.bun, accountID)
}

func (db *DB) expireFiles(ctx context.Context, tx bun.IDB, accountID string) error {
	files := db.inOrder(tx.NewSelect().Model((*File)(nil)).Where("account_id = ?", accountID))
	// 0 would make the files permanent.
	_, err := tx.NewUpdate().Model((*File)(nil)).Set("expires_at = 1").Set("meta_outdated = ?", true).Where("id IN (?)", files).Exec(ctx)
	return err
}

// DeleteFile removes a file and frees its space. It returns ErrNotFound when it is already deleted.
func (db *DB) DeleteFile(ctx context.Context, id string) error {
	return db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		file := &File{}
		if err := tx.NewSelect().Model(file).Where("id = ?", id).Scan(ctx); err != nil {
			return found(err)
		}
		// The account is locked before its file. When the file is already gone, the transaction undoes this.
		if err := addUsage(ctx, tx, file.Storage, file.AccountID, -file.Size); err != nil {
			return err
		}
		return changed(tx.NewDelete().Model((*File)(nil)).Where("id = ?", id).Exec(ctx))
	})
}
