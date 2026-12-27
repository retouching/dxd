package database

import (
	"context"
	"errors"

	"github.com/uptrace/bun"
)

// Errors of the changes of albums.
var (
	// ErrTooManyAlbums is returned when an account reached the maximum number of albums.
	ErrTooManyAlbums = errors.New("too many albums")
	// ErrAlbumFull is returned when an album reached the maximum number of files.
	ErrAlbumFull = errors.New("album full")
	// ErrFileMissing is returned when the account does not have one of the files.
	ErrFileMissing = errors.New("file not found in the account")
	// ErrNotMedia is returned when a file is not an image, a video or a sound.
	ErrNotMedia = errors.New("file is not multimedia")
)

// CreateAlbum adds an album to an account that has fewer than limit. It returns ErrDuplicate when the ID exists.
func (db *DB) CreateAlbum(ctx context.Context, album *Album, limit int64) error {
	return db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		// The locked account makes parallel requests wait, so they cannot go over the limit.
		if err := db.lockRow(tx.NewSelect().Model(&Account{}).Where("id = ?", album.AccountID)).Scan(ctx); err != nil {
			return found(err)
		}
		count, err := tx.NewSelect().Model((*Album)(nil)).Where("account_id = ?", album.AccountID).Count(ctx)
		if err != nil {
			return err
		}
		if count >= limit {
			return ErrTooManyAlbums
		}
		album.NameKey = nameKey(album.Name)
		err = changed(tx.NewInsert().Model(album).On("CONFLICT (id) DO NOTHING").Exec(ctx))
		if errors.Is(err, ErrNotFound) {
			return ErrDuplicate
		}
		return err
	})
}

// shownFiles selects the files of albums that have not expired at this Unix time.
func (db *DB) shownFiles(model any, now int64) *bun.SelectQuery {
	return db.bun.NewSelect().Model(model).Join("JOIN album_files AS album_file ON album_file.file_id = file.id").
		Where("(file.expires_at IS NULL OR file.expires_at > ?)", now)
}

func (db *DB) albums(model any, now int64) *bun.SelectQuery {
	count := db.shownFiles((*File)(nil), now).ColumnExpr("COUNT(*)").Where("album_file.album_id = album.id")
	return db.bun.NewSelect().Model(model).ColumnExpr("album.*").ColumnExpr("(?) AS file_count", count)
}

// Album returns an album, with the number of its files that have not expired at this Unix time.
func (db *DB) Album(ctx context.Context, id string, now int64) (*Album, error) {
	album := &Album{}
	if err := db.albums(album, now).Where("album.id = ?", id).Scan(ctx); err != nil {
		return nil, found(err)
	}
	return album, nil
}

// Albums returns a page of the albums that match its search, the newest first, and their number. An empty account ID lists the albums of everyone.
func (db *DB) Albums(ctx context.Context, accountID string, page Page, now int64) ([]Album, int64, error) {
	albums := []Album{}
	query := db.albums(&albums, now).OrderExpr("album.created_at DESC, album.id")
	if accountID != "" {
		query = query.Where("album.account_id = ?", accountID)
	}
	total, err := page.apply(page.search(query, "album.name_key")).ScanAndCount(ctx)
	return albums, total, err
}

// AlbumFiles returns a page of the files of an album that have not expired at this Unix time, in the order they were added,
// and their number.
func (db *DB) AlbumFiles(ctx context.Context, albumID string, page Page, now int64) ([]File, int64, error) {
	files := []File{}
	query := db.withPending(db.shownFiles(&files, now)).Where("album_file.album_id = ?", albumID).OrderExpr("album_file.position")
	total, err := page.apply(query).ScanAndCount(ctx)
	return files, total, err
}

// AlbumChange holds the new values of an album. A nil name keeps the current one.
type AlbumChange struct {
	Name         *string
	SetPassword  bool    // false keeps the current password
	PasswordHash *string // nil for a public album
}

// UpdateAlbum changes an album of an account.
func (db *DB) UpdateAlbum(ctx context.Context, accountID, id string, change AlbumChange) error {
	query := db.bun.NewUpdate().Model((*Album)(nil)).Where("id = ?", id).Where("account_id = ?", accountID).
		Set("name = COALESCE(?, name)", change.Name)
	if change.Name != nil {
		query = query.Set("name_key = ?", nameKey(*change.Name))
	}
	if change.SetPassword {
		query = query.Set("password_hash = ?", change.PasswordHash)
	}
	return changed(query.Exec(ctx))
}

// DeleteAlbum removes an album and keeps its files. An empty account ID removes the album of anyone.
func (db *DB) DeleteAlbum(ctx context.Context, accountID, id string) error {
	query := db.bun.NewDelete().Model((*Album)(nil)).Where("id = ?", id)
	if accountID != "" {
		query = query.Where("account_id = ?", accountID)
	}
	return changed(query.Exec(ctx))
}

// AddAlbumFiles adds files of an account at the end of one of its albums, all or none. Those already there keep their place.
// The IDs must be different.
func (db *DB) AddAlbumFiles(ctx context.Context, accountID, albumID string, ids []string, limit int) error {
	return db.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		// The locked album makes parallel requests wait, so they cannot go over the limit or take the same positions.
		if err := db.lockRow(tx.NewSelect().Model(&Album{}).Where("id = ?", albumID).Where("account_id = ?", accountID)).Scan(ctx); err != nil {
			return found(err)
		}
		files := []File{}
		if err := db.keepRows(tx.NewSelect().Model(&files).Where("id IN (?)", bun.List(ids)).Where("account_id = ?", accountID)).Scan(ctx); err != nil {
			return err
		}
		if len(files) != len(ids) {
			return ErrFileMissing
		}
		for i := range files {
			if !files[i].IsMedia() {
				return ErrNotMedia
			}
		}
		present := []AlbumFile{}
		if err := tx.NewSelect().Model(&present).Where("album_id = ?", albumID).Scan(ctx); err != nil {
			return err
		}
		added := newAlbumFiles(albumID, ids, present)
		if len(present)+len(added) > limit {
			return ErrAlbumFull
		}
		if len(added) == 0 {
			return nil
		}
		_, err := tx.NewInsert().Model(&added).Exec(ctx)
		return err
	})
}

// newAlbumFiles gives the files that are not in the album yet the next positions.
func newAlbumFiles(albumID string, ids []string, present []AlbumFile) []AlbumFile {
	known, last := map[string]bool{}, int64(0)
	for i := range present {
		known[present[i].FileID] = true
		last = max(last, present[i].Position)
	}
	added := []AlbumFile{}
	for _, id := range ids {
		if !known[id] {
			last++
			added = append(added, AlbumFile{AlbumID: albumID, FileID: id, Position: last})
		}
	}
	return added
}

// RemoveAlbumFile takes a file out of an album of an account. The file itself stays.
func (db *DB) RemoveAlbumFile(ctx context.Context, accountID, albumID, fileID string) error {
	return changed(db.bun.NewDelete().Model((*AlbumFile)(nil)).Where("file_id = ?", fileID).
		Where("album_id IN (?)", db.bun.NewSelect().Model((*Album)(nil)).Column("id").Where("id = ?", albumID).Where("account_id = ?", accountID)).
		Exec(ctx))
}
