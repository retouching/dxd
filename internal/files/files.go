// Package files renames and deletes stored files, and keeps their meta objects up to date.
package files

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/fileformat"
	"github.com/retouching/dxd.moe/internal/keylock"
	"github.com/retouching/dxd.moe/internal/storage"
	"github.com/retouching/dxd.moe/internal/token"
	"github.com/retouching/dxd.moe/internal/upload"
)

// Errors of the actions on files.
var (
	ErrNotFound    = errors.New("file not found")
	ErrInvalidLink = errors.New("invalid deletion link")
)

const batch = 100

type settings interface {
	// Settings returns the settings of the site.
	Settings(ctx context.Context) (*database.Settings, error)
}

// Service renames and deletes files.
type Service struct {
	db       *database.DB
	settings settings
	storages *storage.Set
	key      *fileformat.MasterKey
	log      *slog.Logger
	locks    keylock.Locks
}

// Options are the parts that a Service needs.
type Options struct {
	Database *database.DB
	Settings settings
	Storages *storage.Set
	Key      *fileformat.MasterKey
	Log      *slog.Logger
}

// New returns a service.
func New(options Options) *Service {
	return &Service{db: options.Database, settings: options.Settings, storages: options.Storages, key: options.Key, log: options.Log}
}

// List returns a page of the files of an account, or of everyone with an empty ID, and their number.
func (s *Service) List(ctx context.Context, accountID string, page database.Page) ([]database.File, int64, error) {
	return s.db.Files(ctx, accountID, page)
}

// Owners returns the usernames of the accounts that sent these files, by account ID.
func (s *Service) Owners(ctx context.Context, files []database.File) (map[string]string, error) {
	ids := []string{}
	for i := range files {
		if owner := files[i].AccountID; owner != nil && !slices.Contains(ids, *owner) {
			ids = append(ids, *owner)
		}
	}
	return s.db.Usernames(ctx, ids)
}

// Rename changes the name of a file of this account. The link, extension and type stay the same.
// Browsers save a file under its new name, so this name cannot have a blocked extension.
func (s *Service) Rename(ctx context.Context, accountID, id, name string) (*database.File, error) {
	if _, err := s.owned(ctx, accountID, id); err != nil {
		return nil, err
	}
	current, err := s.settings.Settings(ctx)
	if err != nil {
		return nil, err
	}
	if upload.BlockedName(name, current.BlockedTypes) {
		return nil, upload.ErrTypeBlocked
	}
	if err := s.db.RenameFile(ctx, id, name); err != nil {
		return nil, missing(err)
	}
	return s.UpdateMeta(ctx, id)
}

func (s *Service) owned(ctx context.Context, accountID, id string) (*database.File, error) {
	file, err := s.db.File(ctx, id)
	if err != nil {
		return nil, missing(err)
	}
	if file.AccountID == nil || *file.AccountID != accountID {
		return nil, ErrNotFound
	}
	return file, nil
}

func missing(err error) error {
	if errors.Is(err, database.ErrNotFound) {
		return ErrNotFound
	}
	return err
}

// UpdateMeta writes the name and the dates of the database into the meta object.
// If the database or the object changes in the meantime, it starts again, so the last write always matches the database.
func (s *Service) UpdateMeta(ctx context.Context, id string) (*database.File, error) {
	defer s.locks.Lock(id)()
	var place *storage.Storage // set once the object was read
	for {
		file, err := s.db.File(ctx, id)
		if errors.Is(err, database.ErrNotFound) && place != nil {
			// Another process deleted the file before the last write, which made its meta object again.
			return nil, errors.Join(ErrNotFound, place.Delete(context.WithoutCancel(ctx), id))
		}
		if err != nil {
			return nil, missing(err)
		}
		previous, meta, err := s.readMeta(ctx, file)
		if errors.Is(err, storage.ErrNotFound) && place != nil {
			return nil, ErrNotFound // another process is deleting the file
		}
		if err != nil {
			return nil, err
		}
		if place, err = s.storages.Get(file.Storage); err != nil {
			return nil, err
		}
		meta.Name, meta.UploadedAt, meta.ExpiresAt = file.Name, file.UploadedAt, 0
		if file.ExpiresAt != nil {
			meta.ExpiresAt = *file.ExpiresAt
		}
		object, err := s.key.EncodeMeta(id, meta)
		if err != nil {
			return nil, err
		}
		err = place.WriteMeta(ctx, id, previous, object)
		if errors.Is(err, storage.ErrChanged) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := s.db.MetaUpdated(ctx, file); !errors.Is(err, database.ErrNotFound) {
			return file, err
		}
	}
}

// readMeta returns the meta object of a file, as it is stored and decrypted.
func (s *Service) readMeta(ctx context.Context, file *database.File) ([]byte, *fileformat.Meta, error) {
	place, err := s.storages.Get(file.Storage)
	if err != nil {
		return nil, nil, err
	}
	object, err := place.ReadMeta(ctx, file.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("read the meta object of %s: %w", file.ID, err)
	}
	meta, err := s.key.DecodeMeta(file.ID, object)
	if err != nil {
		return nil, nil, fmt.Errorf("decode the meta object of %s: %w", file.ID, err)
	}
	return object, meta, nil
}

// Delete deletes a file of this account.
func (s *Service) Delete(ctx context.Context, accountID, id string) error {
	file, err := s.owned(ctx, accountID, id)
	if err != nil {
		return err
	}
	return s.remove(ctx, file)
}

// DeleteAny deletes a file of anyone.
func (s *Service) DeleteAny(ctx context.Context, id string) error {
	file, err := s.db.File(ctx, id)
	if err != nil {
		return missing(err)
	}
	return s.remove(ctx, file)
}

// DeleteByLink deletes the file of a secret deletion link.
func (s *Service) DeleteByLink(ctx context.Context, code string) error {
	file, err := s.db.FileByDeletionHash(ctx, token.HashCode(code))
	if errors.Is(err, database.ErrNotFound) {
		return ErrInvalidLink
	}
	if err != nil {
		return err
	}
	if err := s.remove(ctx, file); !errors.Is(err, ErrNotFound) {
		return err
	}
	return ErrInvalidLink
}

// remove deletes the objects first. If it stops halfway, the file is still in the database and can be deleted again.
func (s *Service) remove(ctx context.Context, file *database.File) error {
	ctx = context.WithoutCancel(ctx)
	defer s.locks.Lock(file.ID)()
	place, err := s.storages.Get(file.Storage)
	if err != nil {
		return err
	}
	if err := place.Delete(ctx, file.ID); err != nil {
		return fmt.Errorf("delete %s: %w", file.ID, err)
	}
	return missing(s.db.DeleteFile(ctx, file.ID))
}

// DeleteAccountFiles deletes every file of an account.
func (s *Service) DeleteAccountFiles(ctx context.Context, accountID string) error {
	return s.each(ctx, func(after string) ([]database.File, error) {
		return s.db.AccountFiles(ctx, accountID, after, batch)
	}, s.remove)
}

// DeleteExpired deletes the files that have expired at this Unix time.
func (s *Service) DeleteExpired(ctx context.Context, now int64) error {
	return s.each(ctx, func(after string) ([]database.File, error) {
		return s.db.ExpiredFiles(ctx, now, after, batch)
	}, s.remove)
}

// UpdateOutdated rewrites the meta objects that do not match the database.
func (s *Service) UpdateOutdated(ctx context.Context) error {
	return s.each(ctx, func(after string) ([]database.File, error) {
		return s.db.OutdatedFiles(ctx, after, batch)
	}, func(ctx context.Context, file *database.File) error {
		_, err := s.UpdateMeta(ctx, file.ID)
		return err
	})
}

// each runs an action on every file of a list. One file that fails does not stop the others.
func (*Service) each(ctx context.Context, list func(after string) ([]database.File, error), action func(context.Context, *database.File) error) error {
	var after string
	var failed int
	var first error
	for {
		files, err := list(after)
		if err != nil {
			return err
		}
		for i := range files {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := action(ctx, &files[i]); err != nil && !errors.Is(err, ErrNotFound) {
				failed++
				if first == nil {
					first = err
				}
			}
		}
		if len(files) < batch {
			break
		}
		after = files[len(files)-1].ID
	}
	if first != nil {
		return fmt.Errorf("%d files failed, the first with: %w", failed, first)
	}
	return nil
}
