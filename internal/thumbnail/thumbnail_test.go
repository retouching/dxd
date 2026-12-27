package thumbnail

import (
	"bytes"
	"context"
	"errors"
	"image/jpeg"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/fileformat"
	"github.com/retouching/dxd.moe/internal/storage"
	"github.com/retouching/dxd.moe/test/storagetest"
)

const (
	id  = "k2m9x4qd7a"
	now = 1_000_000
)

// queue is a database with at most one thumbnail to make.
type queue struct {
	file    *database.File
	pending *database.PendingThumbnail
	made    bool
	failure error
	taken   int
}

func (q *queue) File(context.Context, string) (*database.File, error) {
	if q.file == nil {
		return nil, database.ErrNotFound
	}
	return q.file, nil
}

func (q *queue) TakeThumbnail(_ context.Context, now, until int64) (*database.PendingThumbnail, error) {
	if q.failure != nil {
		return nil, q.failure
	}
	if q.pending == nil || q.pending.NextTry > now {
		return nil, database.ErrNotFound
	}
	q.taken++
	q.pending.Tries++
	q.pending.NextTry = until
	taken := *q.pending
	return &taken, nil
}

func (q *queue) ScheduleThumbnail(_ context.Context, pending *database.PendingThumbnail) error {
	q.pending = pending
	return nil
}

func (q *queue) FinishThumbnail(_ context.Context, _ string, made bool) error {
	q.pending, q.made = nil, made
	return nil
}

// failing is a storage that does not answer.
type failing struct {
	*storagetest.Memory

	failure error
	read    func()
	content error              // of each read of an open object
	at      func(offset int64) // runs before each read of an open object
}

type failingContent struct {
	storage.Content

	storage *failing
}

func (c *failingContent) ReadAt(p []byte, offset int64) (int, error) {
	if c.storage.at != nil {
		c.storage.at(offset)
	}
	if c.storage.content != nil {
		return 0, c.storage.content
	}
	return c.Content.ReadAt(p, offset)
}

func (f *failing) Read(ctx context.Context, id string) (storage.Content, error) {
	if f.read != nil {
		f.read()
	}
	if f.failure != nil {
		return nil, f.failure
	}
	content, err := f.Memory.Read(ctx, id)
	return &failingContent{Content: content, storage: f}, err
}

type fixture struct {
	*Service

	queue   *queue
	storage *failing
	key     fileformat.FileKey
	seconds int64
	log     bytes.Buffer
}

// newFixture stores a file whose thumbnail must be made.
func newFixture(t *testing.T, kind string, data []byte) *fixture {
	t.Helper()
	master, err := fileformat.NewMasterKey(bytes.Repeat([]byte{1}, fileformat.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{storage: &failing{Memory: storagetest.NewMemory()}, key: fileformat.NewFileKey(), seconds: now}
	if err := f.storage.Create(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	stored, err := f.storage.Write(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	writer, err := fileformat.NewWriter(stored, f.key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.WriteAll(bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	if err := f.storage.Finish(t.Context(), id, func(storage.ContentEditor) error { return nil }); err != nil {
		t.Fatal(err)
	}
	f.queue = &queue{
		file:    &database.File{ID: id, Storage: "main", Type: kind, Size: int64(len(data))},
		pending: &database.PendingThumbnail{FileID: id, FileKey: master.WrapKey(id, f.key), NextTry: now},
	}
	f.Service = New(Options{
		Store: f.queue, Storages: storage.NewSet(&storage.Storage{Backend: f.storage, Name: "main"}), Key: master,
		Log: slog.New(slog.NewTextHandler(&f.log, nil)), Now: func() time.Time { return time.Unix(f.seconds, 0) },
	})
	return f
}

func (f *fixture) thumbnail(t *testing.T) []byte {
	t.Helper()
	sealed, err := f.storage.ReadThumbnail(t.Context(), id)
	if err != nil {
		t.Fatalf("ReadThumbnail() error = %v; want nil", err)
	}
	data, err := fileformat.DecodeThumbnail(id, f.key, sealed)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestMakeAll(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "image/jpeg", jpegOf(t, corners(1024, 768)))
	f.MakeAll(t.Context())
	if !f.queue.made || f.queue.pending != nil {
		t.Errorf("made = %v, pending = %+v; want a thumbnail and nothing left", f.queue.made, f.queue.pending)
	}
	picture, err := jpeg.Decode(bytes.NewReader(f.thumbnail(t)))
	if err != nil {
		t.Fatal(err)
	}
	if size := picture.Bounds().Size(); size.X != 512 || size.Y != 384 {
		t.Errorf("size = %v; want 512x384", size)
	}
	checkCorners(t, "thumbnail", picture, red, green, blue, yellow)
	if f.log.Len() > 0 {
		t.Errorf("log = %s; want nothing", f.log.String())
	}
}

// TestNoThumbnail covers the files that are not tried again.
func TestNoThumbnail(t *testing.T) {
	t.Parallel()
	photo := jpegOf(t, corners(64, 48))
	for name, change := range map[string]func(f *fixture){
		"not an image":       func(f *fixture) { f.queue.file.Type = "image/png" },
		"deleted file":       func(f *fixture) { f.queue.file = nil },
		"deleted content":    func(f *fixture) { _ = f.storage.Delete(context.Background(), id) },
		"expired file":       func(f *fixture) { expired := int64(now); f.queue.file.ExpiresAt = &expired },
		"ended during tries": func(f *fixture) { f.queue.pending.Tries = maxTries },
	} {
		f := newFixture(t, "image/jpeg", photo)
		change(f)
		f.MakeAll(t.Context())
		if f.queue.made || f.queue.pending != nil || f.queue.taken != 1 {
			t.Errorf("%s: made = %v, pending = %+v after %d tries; want no thumbnail after one", name, f.queue.made, f.queue.pending, f.queue.taken)
		}
		if _, err := f.storage.ReadThumbnail(t.Context(), id); !errors.Is(err, storage.ErrNotFound) {
			t.Errorf("%s: ReadThumbnail() error = %v; want ErrNotFound", name, err)
		}
	}
}

// TestDeletionDuringTheWork deletes the file after its content was opened.
func TestDeletionDuringTheWork(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "image/jpeg", jpegOf(t, corners(64, 48)))
	content, err := f.storage.Memory.Read(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	f.storages = storage.NewSet(&storage.Storage{Name: "main", Backend: &deleting{failing: f.storage, content: content}})
	f.MakeAll(t.Context())
	if f.queue.made || f.queue.pending != nil {
		t.Errorf("made = %v, pending = %+v; want no thumbnail", f.queue.made, f.queue.pending)
	}
	if empty, err := f.storage.Empty(t.Context()); err != nil || !empty {
		t.Errorf("Empty() = %v, %v; want nothing left of the file", empty, err)
	}
}

// deleting is a storage that loses the file once it is open.
type deleting struct {
	*failing

	content storage.Content
}

func (d *deleting) Read(ctx context.Context, id string) (storage.Content, error) {
	return d.content, d.Delete(ctx, id)
}

func TestTriesAgain(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "image/jpeg", jpegOf(t, corners(64, 48)))
	f.storage.failure = errors.New("disk error")
	for _, wait := range []int64{60, 120} {
		f.MakeAll(t.Context())
		if f.queue.pending == nil || f.queue.pending.NextTry != f.seconds+wait {
			t.Fatalf("pending = %+v; want another try %d seconds later", f.queue.pending, wait)
		}
		f.seconds += wait - 1
		f.MakeAll(t.Context()) // too early
		f.seconds++
	}
	if f.queue.taken != 2 {
		t.Errorf("tries = %d; want 2", f.queue.taken)
	}
	late := *f.queue.pending
	f.MakeAll(t.Context())
	if f.queue.pending != nil || f.queue.made || strings.Count(f.log.String(), "disk error") != maxTries {
		t.Errorf("pending = %+v, made = %v; want the end after %d tries, with their errors in the log:\n%s", f.queue.pending, f.queue.made, maxTries, f.log.String())
	}
	f.queue.pending, f.storage.failure = &late, nil
	f.MakeAll(t.Context())
	if !f.queue.made {
		t.Error("made = false once the storage answers; want true")
	}
}

func TestPanic(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "image/jpeg", jpegOf(t, corners(64, 48)))
	f.storage.read = func() { panic("a mistake in a decoder") }
	f.MakeAll(t.Context())
	if f.queue.pending == nil || !strings.Contains(f.log.String(), "a mistake in a decoder") {
		t.Errorf("pending = %+v; want another try, and the reason in the log:\n%s", f.queue.pending, f.log.String())
	}
}

func TestStopDuringTheWork(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "image/jpeg", jpegOf(t, corners(64, 48)))
	ctx, stop := context.WithCancel(t.Context())
	f.storage.read = stop
	f.MakeAll(ctx)
	if pending := f.queue.pending; pending == nil || pending.Tries != 0 || pending.NextTry != now || f.log.Len() > 0 {
		t.Errorf("pending = %+v; want the same work for the next start, and nothing in the log:\n%s", pending, f.log.String())
	}
}

// locked is a queue that the test changes while Run uses it.
type locked struct {
	*queue

	mu *sync.Mutex
}

func (l *locked) TakeThumbnail(ctx context.Context, now, until int64) (*database.PendingThumbnail, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.queue.TakeThumbnail(ctx, now, until)
}

func TestRun(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t, "image/jpeg", jpegOf(t, corners(64, 48)))
		var mu sync.Mutex
		f.store = &locked{queue: f.queue, mu: &mu}
		change := func(change func()) { mu.Lock(); defer mu.Unlock(); change() }
		pending := f.queue.pending
		f.queue.pending = nil
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		ended := make(chan struct{})
		go func() { f.Run(ctx); close(ended) }()
		synctest.Wait()

		change(func() { f.queue.pending = pending })
		f.Wake()
		synctest.Wait()
		if !f.queue.made {
			t.Error("made = false after Wake(); want true")
		}
		// A thumbnail that another process left is found without Wake.
		change(func() {
			pending.NextTry, pending.Tries = now, 0
			f.queue.pending, f.queue.made = pending, false
		})
		time.Sleep(interval)
		synctest.Wait()
		if !f.queue.made {
			t.Errorf("made = false after %v; want true", interval)
		}
		change(func() { f.queue.failure = errors.New("no database") })
		time.Sleep(interval)
		synctest.Wait()
		if !strings.Contains(f.log.String(), "no database") {
			t.Errorf("log = %s; want the error of the database", f.log.String())
		}
		stop()
		<-ended
	})
}

func TestMakes(t *testing.T) {
	t.Parallel()
	f := newFixture(t, "image/jpeg", nil)
	for kind, want := range map[string]bool{
		"image/jpeg": true, "image/png": true, "image/webp": true, "image/gif": true, "image/bmp": true,
		"image/svg+xml": false, "text/plain; charset=utf-8": false, "application/pdf": false, "": false,
	} {
		if got := f.Makes(kind); got != want {
			t.Errorf("Makes(%q) = %v; want %v", kind, got, want)
		}
	}
}
