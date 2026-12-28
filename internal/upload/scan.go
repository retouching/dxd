package upload

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/fileformat"
	"github.com/retouching/dxd.moe/internal/storage"
)

const (
	// scanWait is how long the end of an upload in parts waits for the antivirus before it answers. Reverse proxies give up on a request
	// that stays silent for too long: 60 seconds for nginx, by default.
	scanWait = 20 * time.Second
	// verdictLifetime is how long a verdict waits for the next request of its upload.
	verdictLifetime = 10 * time.Minute
)

type scanner interface {
	// Covers tells whether a file of this size must be scanned.
	Covers(size int64) bool
	// Scan returns the name of the threat found in a file, or nothing for a clean file.
	Scan(ctx context.Context, content io.Reader) (threat string, err error)
}

// scans holds the scans of the uploads that end. A scan goes on between the requests that ask for its verdict.
type scans struct {
	mu     sync.Mutex
	known  map[string]*scan
	closed bool
	group  sync.WaitGroup
}

type scan struct {
	done chan struct{} // closed once the verdict is there
	stop context.CancelFunc

	threat string
	err    error
}

// start returns the scan of an upload, and starts it when there is none.
func (s *scans) start(ctx context.Context, id string, run func(context.Context) (string, error)) *scan {
	s.mu.Lock()
	defer s.mu.Unlock()
	if current := s.known[id]; current != nil {
		return current
	}
	ctx, stop := context.WithCancel(context.WithoutCancel(ctx))
	current := &scan{done: make(chan struct{}), stop: stop}
	if s.closed {
		stop()
		current.err = context.Canceled
		close(current.done)
		return current
	}
	if s.known == nil {
		s.known = map[string]*scan{}
	}
	s.known[id] = current
	s.group.Go(func() {
		defer stop()
		current.threat, current.err = run(ctx)
		close(current.done)
		if current.err != nil {
			s.forget(id, current) // the next request tries again
			return
		}
		time.AfterFunc(verdictLifetime, func() { s.forget(id, current) })
	})
	return current
}

// wait returns the verdict of a scan. It returns ErrScanning when the verdict takes longer than the limit, if there is one.
func (c *scan) wait(ctx context.Context, limit time.Duration) (threat string, err error) {
	var late <-chan time.Time
	if limit > 0 {
		timer := time.NewTimer(limit)
		defer timer.Stop()
		late = timer.C
	}
	select {
	case <-c.done:
		return c.threat, c.err
	case <-late:
		return "", ErrScanning
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// forget stops a scan and drops its verdict.
func (s *scans) forget(id string, current *scan) {
	current.stop()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.known[id] == current {
		delete(s.known, id)
	}
}

// drop forgets the scan of an upload that no longer needs it.
func (s *scans) drop(id string) {
	s.mu.Lock()
	current := s.known[id]
	s.mu.Unlock()
	if current != nil {
		s.forget(id, current)
	}
}

// close stops every scan and waits for them.
func (s *scans) close() {
	s.mu.Lock()
	s.closed = true
	for _, current := range s.known {
		current.stop()
	}
	s.mu.Unlock()
	s.group.Wait()
}

// checkThreat refuses a file in which the antivirus finds a threat. Without a verdict, the upload stays and can end later.
// A limit of 0 waits for the end of the scan.
func (s *Service) checkThreat(ctx context.Context, place *storage.Storage, upload *database.Upload, key fileformat.FileKey, size int64, limit time.Duration) error {
	if !s.scanner.Covers(size) {
		return nil
	}
	current := s.scans.start(ctx, upload.ID, func(ctx context.Context) (threat string, err error) {
		err = readContent(ctx, place, upload.ID, key, size, func(content io.Reader) (err error) {
			threat, err = s.scanner.Scan(ctx, content)
			return err
		})
		return threat, err
	})
	threat, err := current.wait(ctx, limit)
	if errors.Is(err, fileformat.ErrCorrupt) {
		return errors.Join(ErrRefused, s.cancel(context.WithoutCancel(ctx), upload.ID))
	}
	if err != nil || threat == "" {
		return err
	}
	sender := "anonymous"
	if upload.AccountID != nil {
		sender = *upload.AccountID
	}
	s.log.WarnContext(ctx, "file refused by the antivirus", slog.String("file", upload.ID), slog.String("account", sender), slog.String("threat", threat))
	return errors.Join(ErrInfected, s.cancel(context.WithoutCancel(ctx), upload.ID))
}

// Close stops the scans that still run.
func (s *Service) Close() error {
	s.scans.close()
	return nil
}
