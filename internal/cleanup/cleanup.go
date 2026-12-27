// Package cleanup deletes what has expired, in the background.
package cleanup

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/retouching/dxd.moe/internal/database"
)

const (
	interval = 5 * time.Minute
	// retry is the wait before another try when another process is deleting. It may have started before a call to Wake.
	retry = 5 * time.Second
)

type store interface {
	// LockCleanup makes sure that one process at a time runs the deletion.
	LockCleanup(ctx context.Context) (release func(), err error)
	// DeleteExpired removes expired sessions, invites, reset links, IP blocks and TOTP setups.
	DeleteExpired(ctx context.Context, now int64) error
	// EraseDeleted removes the deleted rows from the disk.
	EraseDeleted(ctx context.Context) error
}

type files interface {
	// DeleteExpired deletes expired files.
	DeleteExpired(ctx context.Context, now int64) error
	// UpdateOutdated rewrites the meta objects that do not match the database.
	UpdateOutdated(ctx context.Context) error
}

type uploads interface {
	// CancelExpired cancels the uploads that can no longer resume.
	CancelExpired(ctx context.Context, now int64) error
}

type accounts interface {
	// FinishDeletions deletes the accounts whose deletion started.
	FinishDeletions(ctx context.Context) error
}

// Service runs the deletion.
type Service struct {
	store    store
	files    files
	uploads  uploads
	accounts accounts
	log      *slog.Logger
	now      func() time.Time
	wake     chan struct{}
}

// New returns a service.
func New(store store, files files, uploads uploads, accounts accounts, log *slog.Logger, now func() time.Time) *Service {
	return &Service{store: store, files: files, uploads: uploads, accounts: accounts, log: log, now: now, wake: make(chan struct{}, 1)}
}

// Wake makes Run start now instead of at the end of its interval. It does not wait.
func (s *Service) Wake() {
	select {
	case s.wake <- struct{}{}:
	default: // the next run is already asked for
	}
}

// Run deletes what has expired at once, then every 5 minutes and after each call to Wake, until the context ends.
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		var again <-chan time.Time
		if !s.once(ctx) {
			again = time.After(retry)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-s.wake:
		case <-again:
		}
	}
}

// once returns false when another process is deleting.
func (s *Service) once(ctx context.Context) bool {
	release, err := s.store.LockCleanup(ctx)
	if errors.Is(err, database.ErrLocked) {
		return false
	}
	if err != nil {
		s.report(ctx, "lock", err)
		return true
	}
	defer release()
	now := s.now().Unix()
	s.report(ctx, "files", s.files.DeleteExpired(ctx, now))
	s.report(ctx, "uploads", s.uploads.CancelExpired(ctx, now))
	s.report(ctx, "accounts", s.accounts.FinishDeletions(ctx))
	s.report(ctx, "records", s.store.DeleteExpired(ctx, now))
	s.report(ctx, "metadata", s.files.UpdateOutdated(ctx))
	s.report(ctx, "erase", s.store.EraseDeleted(ctx))
	return true
}

func (s *Service) report(ctx context.Context, step string, err error) {
	if err != nil && ctx.Err() == nil {
		s.log.ErrorContext(ctx, "cleanup failed", slog.String("step", step), slog.Any("error", err))
	}
}
