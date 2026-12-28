package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/uptrace/bun"
)

// ErrStorageFull is returned when no storage has room, or when a limit of the site is reached.
var ErrStorageFull = errors.New("no room for this upload")

// QuotaError is returned when an account has no storage left.
type QuotaError struct {
	Limit int64
	Used  int64
}

// Error describes the limit.
func (e *QuotaError) Error() string {
	return fmt.Sprintf("account uses %d of %d bytes", e.Used, e.Limit)
}

// BlockedError is returned when an account or an IP address cannot upload.
type BlockedError struct {
	Until int64 // Unix seconds, 0 for a permanent block
}

// Error says that uploads are blocked.
func (*BlockedError) Error() string { return "uploads are blocked" }

// Candidate is a storage that can receive an upload.
type Candidate struct {
	Name string
	Free int64
	Disk string // the same for every storage of one disk, empty when unknown
}

// StartUpload checks the storage limits, chooses the first storage with enough space and reserves it.
// The encrypted size counts for the disk, the plain size for the limits. It returns ErrDuplicate when the ID exists.
func (db *DB) StartUpload(ctx context.Context, upload *Upload, encryptedSize int64, candidates []Candidate) error {
	return db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		// This lock orders all reservations, so two uploads cannot take the same space.
		settings := &Settings{}
		if err := db.lockRow(tx.NewSelect().Model(settings)).Scan(ctx); err != nil {
			return err
		}
		taken, err := tx.NewSelect().Model((*File)(nil)).Where("id = ?", upload.ID).Exists(ctx)
		if err != nil {
			return err
		}
		if taken {
			return ErrDuplicate
		}
		if err := db.checkAccount(ctx, tx, upload, settings); err != nil {
			return err
		}
		storages := []Storage{}
		if err := tx.NewSelect().Model(&storages).Scan(ctx); err != nil {
			return err
		}
		if err := checkSiteLimits(upload, settings, storages); err != nil {
			return err
		}
		if upload.Storage, err = chooseStorage(ctx, tx, encryptedSize, candidates, storages); err != nil {
			return err
		}
		err = changed(tx.NewInsert().Model(upload).On("CONFLICT (id) DO NOTHING").Exec(ctx))
		if errors.Is(err, ErrNotFound) {
			return ErrDuplicate
		}
		if err != nil {
			return err
		}
		return addUsage(ctx, tx, upload.Storage, upload.AccountID, upload.Size)
	})
}

func (db *DB) checkAccount(ctx context.Context, tx bun.IDB, upload *Upload, settings *Settings) error {
	if upload.AccountID == nil {
		return nil
	}
	account := &Account{}
	if err := db.lockRow(tx.NewSelect().Model(account).Where("id = ?", *upload.AccountID)).Scan(ctx); err != nil {
		return found(err)
	}
	// The row is locked, so a ban or a block that starts now also sees and cancels this upload.
	if account.Banned(upload.CreatedAt) {
		return &BlockedError{Until: *account.BannedUntil}
	}
	if account.Blocked(upload.CreatedAt) {
		return &BlockedError{Until: *account.BlockedUntil}
	}
	if limit := AccountLimit(account, settings); limit != nil && account.StorageUsed+upload.Size > *limit {
		return &QuotaError{Limit: *limit, Used: account.StorageUsed}
	}
	return nil
}

// AccountLimit returns the storage limit of an account, or nil without a limit. The default limit only applies to users.
func AccountLimit(account *Account, settings *Settings) *int64 {
	if account.StorageLimit != nil || account.Role != RoleUser {
		return account.StorageLimit
	}
	return settings.UserStorage
}

func checkSiteLimits(upload *Upload, settings *Settings, storages []Storage) error {
	var used, anonymous int64
	for i := range storages {
		used += storages[i].Used
		anonymous += storages[i].AnonymousUsed
	}
	if settings.TotalStorage != nil && used+upload.Size > *settings.TotalStorage {
		return ErrStorageFull
	}
	if upload.AccountID == nil && settings.AnonymousStorage != nil && anonymous+upload.Size > *settings.AnonymousStorage {
		return ErrStorageFull
	}
	return nil
}

func chooseStorage(ctx context.Context, tx bun.IDB, size int64, candidates []Candidate, storages []Storage) (string, error) {
	enabled := map[string]bool{}
	for i := range storages {
		enabled[storages[i].Name] = storages[i].Enabled
	}
	for _, candidate := range candidates {
		if !enabled[candidate.Name] {
			continue
		}
		names := []string{candidate.Name}
		for _, other := range candidates {
			if other.Name != candidate.Name && other.Disk == candidate.Disk && other.Disk != "" {
				names = append(names, other.Name)
			}
		}
		// The space that unfinished uploads did not write yet is no longer free, on every storage of the disk.
		var pending int64
		err := tx.NewSelect().Model((*Upload)(nil)).
			ColumnExpr("CAST(COALESCE(SUM(size - COALESCE((?), 0)), 0) AS BIGINT)",
				tx.NewSelect().Model((*UploadPart)(nil)).ColumnExpr("SUM(upload_part.size)").Where("upload_part.upload_id = upload.id")).
			Where("storage IN (?)", bun.List(names)).Scan(ctx, &pending)
		if err != nil {
			return "", err
		}
		if candidate.Free-pending >= size {
			return candidate.Name, nil
		}
	}
	return "", ErrStorageFull
}

// addUsage changes the counters of an account and a storage. The size is negative when a file is deleted.
func addUsage(ctx context.Context, tx bun.IDB, storage string, accountID *string, size int64) error {
	if size == 0 {
		return nil
	}
	query := tx.NewUpdate().Model((*Storage)(nil)).Set("used = used + ?", size).Where("name = ?", storage)
	if accountID == nil {
		query = query.Set("anonymous_used = anonymous_used + ?", size)
	} else {
		_, err := tx.NewUpdate().Model((*Account)(nil)).Set("storage_used = storage_used + ?", size).Where("id = ?", *accountID).Exec(ctx)
		if err != nil {
			return err
		}
	}
	_, err := query.Exec(ctx)
	return err
}

// Upload returns an unfinished upload.
func (db *DB) Upload(ctx context.Context, id string) (*Upload, error) {
	upload := &Upload{}
	if err := db.bun.NewSelect().Model(upload).Where("id = ?", id).Scan(ctx); err != nil {
		return nil, found(err)
	}
	return upload, nil
}

// UploadParts returns the numbers of the received parts.
func (db *DB) UploadParts(ctx context.Context, id string) ([]int64, error) {
	numbers := []int64{}
	err := db.bun.NewSelect().Model((*UploadPart)(nil)).Column("number").Where("upload_id = ?", id).Order("number").Scan(ctx, &numbers)
	return numbers, err
}

// DeletePart forgets a part that is about to be sent again.
func (db *DB) DeletePart(ctx context.Context, id string, number int64) error {
	_, err := db.bun.NewDelete().Model((*UploadPart)(nil)).Where("upload_id = ?", id).Where("number = ?", number).Exec(ctx)
	return err
}

// SavePart records a received part. It returns ErrNotFound when the upload was cancelled.
func (db *DB) SavePart(ctx context.Context, part *UploadPart) error {
	return db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		if err := db.lockRow(tx.NewSelect().Model(&Upload{}).Column("id").Where("id = ?", part.UploadID)).Scan(ctx, new(string)); err != nil {
			return found(err)
		}
		_, err := tx.NewInsert().Model(part).On("CONFLICT (upload_id, number) DO UPDATE").Set("size = EXCLUDED.size").Exec(ctx)
		return err
	})
}

// CompleteUpload turns an upload into a file, with or without a thumbnail to make. The key of the upload is only kept for the thumbnail.
// A permanent file gets an expiry date when permanent files were turned off since the start of the upload.
// It returns ErrNotFound when the upload was cancelled or is already complete.
func (db *DB) CompleteUpload(ctx context.Context, file *File, day int64, thumbnail bool) error {
	return db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		if err := db.checkPermanent(ctx, tx, file); err != nil {
			return err
		}
		upload, err := takeUpload(ctx, tx, file.ID)
		if err != nil {
			return err
		}
		file.NameKey = nameKey(file.Name)
		if _, err := tx.NewInsert().Model(file).Exec(ctx); err != nil {
			return err
		}
		if thumbnail {
			pending := &PendingThumbnail{FileID: file.ID, FileKey: upload.FileKey, NextTry: file.UploadedAt}
			if _, err := tx.NewInsert().Model(pending).Exec(ctx); err != nil {
				return err
			}
		}
		if err := addUsage(ctx, tx, file.Storage, file.AccountID, file.Size-upload.Size); err != nil {
			return err
		}
		_, err = tx.NewInsert().Model(&DailyUploads{Day: day, Count: 1, Size: file.Size}).
			On("CONFLICT (day) DO UPDATE").Set("count = daily_uploads.count + 1").Set("size = daily_uploads.size + EXCLUDED.size").Exec(ctx)
		return err
	})
}

// checkPermanent locks the settings, so UpdateSettings either comes first or finds the file.
func (db *DB) checkPermanent(ctx context.Context, tx bun.IDB, file *File) error {
	if file.ExpiresAt != nil || file.AccountID == nil {
		return nil
	}
	settings := &Settings{}
	if err := db.lockRow(tx.NewSelect().Model(settings)).Scan(ctx); err != nil {
		return err
	}
	if settings.UserPermanentFiles {
		return nil
	}
	limited, err := tx.NewSelect().Model((*Account)(nil)).Where("id = ?", *file.AccountID).Where("role = ?", RoleUser).Exists(ctx)
	if limited {
		expiresAt := file.UploadedAt + settings.UserMaxDuration
		file.ExpiresAt = &expiresAt
	}
	return err
}

// takeUpload deletes an upload and returns it. Only one transaction can succeed.
func takeUpload(ctx context.Context, tx bun.IDB, id string) (*Upload, error) {
	upload := &Upload{}
	if err := tx.NewSelect().Model(upload).Where("id = ?", id).Scan(ctx); err != nil {
		return nil, found(err)
	}
	if err := changed(tx.NewDelete().Model((*Upload)(nil)).Where("id = ?", id).Exec(ctx)); err != nil {
		return nil, err
	}
	return upload, nil
}

// CancelUpload deletes an upload and frees its space. It returns ErrNotFound when the upload is complete or already cancelled.
func (db *DB) CancelUpload(ctx context.Context, id string) (*Upload, error) {
	var upload *Upload
	err := db.transaction(ctx, func(ctx context.Context, tx bun.Tx) (err error) {
		if upload, err = takeUpload(ctx, tx, id); err != nil {
			return err
		}
		return addUsage(ctx, tx, upload.Storage, upload.AccountID, -upload.Size)
	})
	return upload, err
}

// AccountUploads returns the IDs of the unfinished uploads of an account.
func (db *DB) AccountUploads(ctx context.Context, accountID string) ([]string, error) {
	return db.uploadIDs(ctx, func(query *bun.SelectQuery) *bun.SelectQuery { return query.Where("account_id = ?", accountID) })
}

// AnonymousUploads returns the unfinished anonymous uploads, with their ID and IP address only.
func (db *DB) AnonymousUploads(ctx context.Context) ([]Upload, error) {
	uploads := []Upload{}
	err := db.bun.NewSelect().Model(&uploads).Column("id", "ip").Where("account_id IS NULL").Scan(ctx)
	return uploads, err
}

// ExpiredUploads returns the IDs of the uploads that can no longer resume.
func (db *DB) ExpiredUploads(ctx context.Context, now int64) ([]string, error) {
	return db.uploadIDs(ctx, func(query *bun.SelectQuery) *bun.SelectQuery { return query.Where("expires_at <= ?", now) })
}

// AllUploads returns the IDs of every unfinished upload.
func (db *DB) AllUploads(ctx context.Context) ([]string, error) {
	return db.uploadIDs(ctx, func(query *bun.SelectQuery) *bun.SelectQuery { return query })
}

func (db *DB) uploadIDs(ctx context.Context, filter func(*bun.SelectQuery) *bun.SelectQuery) ([]string, error) {
	ids := []string{}
	err := filter(db.bun.NewSelect().Model((*Upload)(nil)).Column("id")).Scan(ctx, &ids)
	return ids, err
}
