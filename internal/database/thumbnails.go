package database

import (
	"context"

	"github.com/uptrace/bun"
)

// TakeThumbnail returns the oldest thumbnail to make at this Unix time, and counts a try. Until the given time, no other call returns it.
// It returns ErrNotFound when there is nothing to do.
func (db *DB) TakeThumbnail(ctx context.Context, now, until int64) (*PendingThumbnail, error) {
	pending := &PendingThumbnail{}
	err := db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		query := tx.NewSelect().Model(pending).Where("next_try <= ?", now).Order("next_try", "file_id").Limit(1)
		if db.sqlite == "" {
			query = query.For("UPDATE SKIP LOCKED") // another process is taking the locked ones
		}
		if err := query.Scan(ctx); err != nil {
			return found(err)
		}
		pending.Tries++
		pending.NextTry = until
		return scheduleThumbnail(ctx, tx, pending)
	})
	return pending, err
}

// ScheduleThumbnail saves the number of tries and the date of the next one. It does nothing when the file is gone.
func (db *DB) ScheduleThumbnail(ctx context.Context, pending *PendingThumbnail) error {
	return scheduleThumbnail(ctx, db.bun, pending)
}

func scheduleThumbnail(ctx context.Context, tx bun.IDB, pending *PendingThumbnail) error {
	_, err := tx.NewUpdate().Model(pending).Column("tries", "next_try").WherePK().Exec(ctx)
	return err
}

// FinishThumbnail forgets the key kept for the thumbnail of a file, and records whether the file has a thumbnail.
// It does nothing when the file is gone.
func (db *DB) FinishThumbnail(ctx context.Context, fileID string, made bool) error {
	return db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		// The deletion of a file locks both rows in this order.
		if made {
			if _, err := tx.NewUpdate().Model((*File)(nil)).Set("thumbnail = ?", true).Where("id = ?", fileID).Exec(ctx); err != nil {
				return err
			}
		}
		_, err := tx.NewDelete().Model((*PendingThumbnail)(nil)).Where("file_id = ?", fileID).Exec(ctx)
		return err
	})
}
