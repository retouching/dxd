// Package thumbnail makes a small image of the stored images, videos and sounds, in the background.
package thumbnail

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"strings"
	"time"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/fileformat"
	"github.com/retouching/dxd.moe/internal/storage"
)

const (
	// interval is the wait between two looks at the thumbnails to make. Wake announces the new ones, but not those that another process
	// left or that failed.
	interval = time.Minute
	// lease is how long the other processes leave a thumbnail to the one that took it. It is longer than limit.
	lease = 5 * time.Minute
	// limit is the longest work on one thumbnail.
	limit = time.Minute
	// maxTries counts the first one, and those that ended with the process.
	maxTries = 3
	// retry is the wait after the first failure. The next one is longer.
	retry = time.Minute
)

type store interface {
	// File returns a stored file.
	File(ctx context.Context, id string) (*database.File, error)
	// TakeThumbnail returns the oldest thumbnail to make, and counts a try.
	TakeThumbnail(ctx context.Context, now, until int64) (*database.PendingThumbnail, error)
	// ScheduleThumbnail saves the number of tries and the date of the next one.
	ScheduleThumbnail(ctx context.Context, pending *database.PendingThumbnail) error
	// FinishThumbnail forgets a thumbnail to make, and records whether the file has it.
	FinishThumbnail(ctx context.Context, fileID string, made bool) error
}

// Service makes thumbnails.
type Service struct {
	store    store
	storages *storage.Set
	key      *fileformat.MasterKey
	ffmpeg   ffmpeg // without a path, videos and sounds have no thumbnail
	log      *slog.Logger
	now      func() time.Time
	wake     chan struct{}
}

// Options are the parts that a Service needs.
type Options struct {
	Store    store
	Storages *storage.Set
	Key      *fileformat.MasterKey
	FFmpeg   string // path or name of the program, empty to do without it
	Log      *slog.Logger
	Now      func() time.Time
}

// New returns a service.
func New(options Options) *Service {
	return &Service{
		store: options.Store, storages: options.Storages, key: options.Key, ffmpeg: ffmpeg{options.FFmpeg}, log: options.Log, now: options.Now,
		wake: make(chan struct{}, 1),
	}
}

// Makes tells whether files of this type can have a thumbnail.
func (s *Service) Makes(kind string) bool {
	return decoderOf(base(kind)) != nil || s.ffmpeg.path != "" && demuxerOf(base(kind)) != ""
}

// Check makes sure that ffmpeg works, when it is used.
func (s *Service) Check(ctx context.Context) error {
	if s.ffmpeg.path == "" {
		return nil
	}
	return s.ffmpeg.check(ctx)
}

func base(kind string) string {
	kind, _, _ = strings.Cut(kind, ";")
	return strings.TrimSpace(kind)
}

// Wake makes Run look for new thumbnails now. It does not wait.
func (s *Service) Wake() {
	select {
	case s.wake <- struct{}{}:
	default: // the next look is already asked for
	}
}

// Run makes the thumbnails, one at a time, until the context ends.
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		s.MakeAll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-s.wake:
		}
	}
}

// MakeAll makes the thumbnails that can be made now.
func (s *Service) MakeAll(ctx context.Context) {
	for ctx.Err() == nil {
		now := s.now()
		pending, err := s.store.TakeThumbnail(ctx, now.Unix(), now.Add(lease).Unix())
		if errors.Is(err, database.ErrNotFound) {
			return
		}
		if err == nil {
			err = s.make(ctx, pending)
		}
		if err != nil {
			if ctx.Err() == nil {
				s.log.ErrorContext(ctx, "thumbnails stopped until the next look", slog.Any("error", err))
			}
			return
		}
	}
}

// make makes one thumbnail and records the result. Its error comes from the database.
func (s *Service) make(ctx context.Context, pending *database.PendingThumbnail) error {
	id, saved := pending.FileID, context.WithoutCancel(ctx)
	if pending.Tries > maxTries {
		s.log.ErrorContext(ctx, "thumbnail given up, the process ended during each try", slog.String("file", id))
		return s.store.FinishThumbnail(saved, id, false)
	}
	err := s.try(ctx, pending)
	switch {
	case err == nil:
		return s.store.FinishThumbnail(saved, id, true)
	case errors.Is(err, errNoPicture):
		s.log.DebugContext(ctx, "file without a thumbnail", slog.String("file", id), slog.Any("error", err))
		return s.store.FinishThumbnail(saved, id, false)
	case ctx.Err() != nil: // the server is stopping, which does not count
		pending.Tries--
		pending.NextTry = s.now().Unix()
		return s.store.ScheduleThumbnail(saved, pending)
	}
	s.log.ErrorContext(ctx, "thumbnail not made", slog.String("file", id), slog.Int64("try", pending.Tries), slog.Any("error", err))
	if pending.Tries == maxTries {
		return s.store.FinishThumbnail(saved, id, false)
	}
	pending.NextTry = s.now().Add(retry * time.Duration(pending.Tries)).Unix()
	return s.store.ScheduleThumbnail(saved, pending)
}

func (s *Service) try(ctx context.Context, pending *database.PendingThumbnail) (err error) {
	// The images come from strangers. A decoder that panics must not stop the server.
	defer func() {
		if reason := recover(); reason != nil {
			err = fmt.Errorf("decoder panicked: %v", reason)
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	file, err := s.store.File(ctx, pending.FileID)
	if errors.Is(err, database.ErrNotFound) {
		return errNoPicture
	}
	if err != nil {
		return err
	}
	if file.ExpiresAt != nil && *file.ExpiresAt <= s.now().Unix() {
		return errNoPicture
	}
	place, err := s.storages.Get(file.Storage)
	if err != nil {
		return err
	}
	key, err := s.key.UnwrapKey(file.ID, pending.FileKey)
	if err != nil {
		return err
	}
	picture, err := s.read(ctx, place, file, key)
	if err != nil {
		return missing(err)
	}
	data, err := encode(picture)
	if err != nil {
		return err
	}
	object, err := fileformat.EncodeThumbnail(file.ID, key, data)
	if err != nil {
		return err
	}
	return missing(place.WriteThumbnail(ctx, file.ID, object))
}

// missing says that a file deleted in the meantime has no thumbnail.
func missing(err error) error {
	if errors.Is(err, storage.ErrNotFound) {
		return fmt.Errorf("%w: %w", errNoPicture, err)
	}
	return err
}

func (s *Service) read(ctx context.Context, place *storage.Storage, file *database.File, key fileformat.FileKey) (picture *image.RGBA, err error) {
	object, err := place.Read(ctx, file.ID)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, object.Close()) }()
	open := func() (*source, error) {
		reader, err := fileformat.NewReader(object, key, file.Size)
		return &source{reader: reader, size: file.Size, stopped: ctx.Err}, err
	}
	kind := base(file.Type)
	if decoderOf(kind) == nil {
		if !s.Makes(kind) {
			return nil, fmt.Errorf("%w: type %s", errNoPicture, kind)
		}
		return s.ffmpeg.picture(ctx, kind, open)
	}
	content, err := open()
	if err != nil {
		return nil, err
	}
	return decodeImage(content, kind)
}
