package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/retouching/dxd.moe/internal/auth"
	"github.com/retouching/dxd.moe/internal/config"
	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/fileformat"
	"github.com/retouching/dxd.moe/internal/storage"
	"github.com/retouching/dxd.moe/internal/upload"
)

// Errors of a change of the master key.
var (
	ErrSameKey      = errors.New("the files already use the new master key")
	ErrOtherNewKey  = errors.New("another change is not finished, use the new master key of that change")
	ErrServerActive = errors.New("a server is running, stop it first")
)

const rotateBatch = 500

// Rotated counts the files.
type Rotated struct {
	Files   int // rewritten
	Missing int // without a meta object
	Damaged int // with a meta object that neither key opens, left as it is
}

type rotation struct {
	db       *database.DB
	storages *storage.Set
	current  *fileformat.MasterKey
	next     *fileformat.MasterKey
	recorded bool // the site already recorded the current key as its own
	log      *slog.Logger
}

// Rotate encrypts the meta objects and the secrets of the database with a new master key. It can be repeated until it succeeds.
// A damaged meta object does not stop it: its file is already lost, and the server cannot start before the end of the change.
func Rotate(ctx context.Context, settings *config.Config, newKey config.Key, log *slog.Logger) (result *Rotated, err error) {
	r := &rotation{log: log}
	if r.current, err = fileformat.NewMasterKey(settings.MasterKey); err != nil {
		return nil, err
	}
	if r.next, err = fileformat.NewMasterKey(newKey); err != nil {
		return nil, err
	}
	oldSecrets, err := auth.NewSecrets(settings.MasterKey)
	if err != nil {
		return nil, err
	}
	newSecrets, err := auth.NewSecrets(newKey)
	if err != nil {
		return nil, err
	}
	if r.db, err = database.Open(ctx, settings.Database.Reveal(), settings.MasterKey, log); err != nil {
		if errors.Is(err, database.ErrKey) {
			// The SQLite file changes last: when the new key opens it, the change is complete.
			if changed, failure := database.Open(ctx, settings.Database.Reveal(), newKey, log); failure == nil {
				return nil, errors.Join(ErrSameKey, changed.Close())
			}
		}
		return nil, wrongKey(err)
	}
	defer func() { err = errors.Join(err, r.db.Close()) }()
	if err := r.db.CheckVersion(ctx); err != nil {
		return nil, err
	}
	lock, err := r.db.LockServer(ctx, "")
	if errors.Is(err, database.ErrLocked) {
		return nil, ErrServerActive
	}
	if err != nil {
		return nil, err
	}
	defer lock.Release()
	if err := r.start(ctx); err != nil {
		return nil, err
	}
	if r.storages, err = storage.Open(settings.Storages); err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, r.storages.Close()) }()
	// The keys of unfinished uploads use the old master key.
	if err := upload.New(upload.Options{Database: r.db, Storages: r.storages, Log: log}).CancelEverything(ctx); err != nil {
		return nil, fmt.Errorf("cancel uploads: %w", err)
	}
	if result, err = r.rewriteFiles(ctx); err != nil {
		return nil, err
	}
	return result, r.db.FinishKeyChange(ctx, newKey, keyID(r.next), database.KeyChange{
		Account:   func(account *database.Account) error { return oldSecrets.Reencrypt(account, newSecrets) },
		Passkey:   func(passkey *database.Passkey) error { return oldSecrets.ReencryptPasskey(passkey, newSecrets) },
		Thumbnail: r.rewrap,
	})
}

// rewrap encrypts the key kept for a thumbnail with the new master key.
func (r *rotation) rewrap(pending *database.PendingThumbnail) error {
	key, err := r.current.UnwrapKey(pending.FileID, pending.FileKey)
	if err != nil {
		return fmt.Errorf("thumbnail of %s: %w", pending.FileID, err)
	}
	pending.FileKey = r.next.WrapKey(pending.FileID, key)
	return nil
}

func (r *rotation) start(ctx context.Context) error {
	settings, err := r.db.Settings(ctx)
	if err != nil {
		return err
	}
	current, next := keyID(r.current), keyID(r.next)
	if settings.MasterKeyID == next || current == next {
		return ErrSameKey
	}
	if settings.MasterKeyID != "" && settings.MasterKeyID != current {
		return ErrWrongMasterKey
	}
	if settings.NextMasterKeyID != "" && settings.NextMasterKeyID != next {
		return ErrOtherNewKey
	}
	r.recorded = settings.MasterKeyID == current
	return r.db.StartKeyChange(ctx, next)
}

func (r *rotation) rewriteFiles(ctx context.Context) (*Rotated, error) {
	result := &Rotated{}
	var after string
	for {
		files, err := r.db.FilesAfter(ctx, after, rotateBatch)
		if err != nil {
			return nil, err
		}
		for i := range files {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			switch err := r.rewrite(ctx, &files[i]); {
			case err == nil:
				result.Files++
			case errors.Is(err, storage.ErrNotFound):
				r.log.WarnContext(ctx, "file without a meta object", slog.String("file", files[i].ID))
				result.Missing++
			// When the site did not record its key, an object of another key can mean that the config has a wrong one.
			case errors.Is(err, fileformat.ErrCorrupt), errors.Is(err, fileformat.ErrMasterKey) && r.recorded:
				r.log.WarnContext(ctx, "file with a damaged meta object", slog.String("file", files[i].ID), slog.Any("error", err))
				result.Damaged++
			default:
				return nil, fmt.Errorf("file %s: %w", files[i].ID, err)
			}
		}
		if len(files) < rotateBatch {
			return result, nil
		}
		after = files[len(files)-1].ID
	}
}

func (r *rotation) rewrite(ctx context.Context, file *database.File) error {
	place, err := r.storages.Get(file.Storage)
	if err != nil {
		return err
	}
	object, err := place.ReadMeta(ctx, file.ID)
	if err != nil {
		return err
	}
	meta, err := r.current.DecodeMeta(file.ID, object)
	if errors.Is(err, fileformat.ErrMasterKey) {
		_, err = r.next.DecodeMeta(file.ID, object) // rewritten before an interruption
		return err
	}
	if err != nil {
		return err
	}
	rewritten, err := r.next.EncodeMeta(file.ID, meta)
	if err != nil {
		return err
	}
	return place.WriteMeta(ctx, file.ID, object, rewritten)
}
