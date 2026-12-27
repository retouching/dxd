package download_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/netip"
	"testing"
	"testing/synctest"
	"time"

	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/internal/download"
	"github.com/retouching/dxd.moe/internal/fileformat"
	"github.com/retouching/dxd.moe/internal/password"
	"github.com/retouching/dxd.moe/internal/storage"
	"github.com/retouching/dxd.moe/internal/token"
	"github.com/retouching/dxd.moe/test/storagetest"
)

const filePassword = "correct horse"

type fixture struct {
	*download.Service

	storages *storage.Set
	key      *fileformat.MasterKey
	hasher   *password.Hasher
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	storages := storage.NewSet(
		&storage.Storage{Backend: storagetest.NewMemory(), Name: "main", URLPath: "/"},
		&storage.Storage{Backend: storagetest.NewMemory(), Name: "external", URLPath: "/b"},
	)
	key, err := fileformat.NewMasterKey(bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{storages: storages, key: key, hasher: password.NewHasher(password.Params{Passes: 1, Memory: 64, Threads: 1})}
	f.restart(t)
	return f
}

// restart gives a new service with an empty cache.
func (f *fixture) restart(t *testing.T) {
	t.Helper()
	memory, err := cache.Open(t.Context(), "memory://", slog.New(slog.DiscardHandler), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := token.NewSigner(bytes.Repeat([]byte{2}, 32), "https://example.com/api", time.Now)
	if err != nil {
		t.Fatal(err)
	}
	f.Service = download.New(download.Options{Storages: f.storages, Key: f.key, Signer: signer, Cache: memory, Hasher: f.hasher, Now: time.Now})
}

func (f *fixture) add(t *testing.T, place, extension string, content []byte, private bool, expiresAt int64) string {
	t.Helper()
	ctx := t.Context()
	backend, err := f.storages.Get(place)
	if err != nil {
		t.Fatal(err)
	}
	id, key := fileformat.NewID(), fileformat.NewFileKey()
	if err := backend.Create(ctx, id); err != nil {
		t.Fatal(err)
	}
	object, err := backend.Write(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	writer, err := fileformat.NewWriter(object, key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.WriteAll(bytes.NewReader(content)); err != nil {
		t.Fatal(err)
	}
	meta := &fileformat.Meta{Metadata: fileformat.Metadata{Name: "a." + extension, Extension: extension, Type: "text/plain", Size: int64(len(content))}, ExpiresAt: expiresAt}
	if private {
		meta.Visibility = fileformat.Private
		copy(meta.PasswordSalt[:], password.NewSalt())
		passwordKey, err := f.hasher.Key(ctx, filePassword, meta.PasswordSalt[:])
		if err != nil {
			t.Fatal(err)
		}
		if meta.Key, err = fileformat.SealPrivate(key, passwordKey); err != nil {
			t.Fatal(err)
		}
	} else {
		meta.Key = fileformat.SealPublic(key)
	}
	data, err := f.key.EncodeMeta(id, meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(object.Close(), backend.Finish(ctx, id, func(storage.ContentEditor) error { return nil }), backend.WriteMeta(ctx, id, nil, data)); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *fixture) mustFind(t *testing.T, path string) *download.File {
	t.Helper()
	file, err := f.Find(t.Context(), path)
	if err != nil {
		t.Fatalf("Find(%q) error = %v; want nil", path, err)
	}
	return file
}

func TestFind(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	main, external := f.add(t, "main", "png", []byte("main"), false, 0), f.add(t, "external", "", []byte("external"), false, 0)
	expired := f.add(t, "main", "png", nil, false, time.Now().Unix()-1)
	for path, want := range map[string]string{"/" + main + ".png": "main", "/b/" + external: "external"} {
		file := f.mustFind(t, path)
		content, err := f.Open(t.Context(), file, netip.Addr{}, "")
		if err != nil {
			t.Fatalf("Open(%q) error = %v; want nil", path, err)
		}
		if got, err := io.ReadAll(content); err != nil || string(got) != want {
			t.Errorf("ReadAll(%q) = %q, %v; want %q", path, got, err, want)
		}
		if err := content.Close(); err != nil {
			t.Error(err)
		}
	}
	for _, path := range []string{
		"", "/", "/" + main, "/" + main + ".", "/" + main + ".jpg", "/" + main + ".PNG", "/b/" + main + ".png", "/" + external, "/b/" + external + ".",
		"/" + expired + ".png", "/" + fileformat.NewID(), "/" + main + ".png/token", "//" + main + ".png", "/../" + main + ".png", "/b", "/b/", "/c/" + main + ".png",
	} {
		if file, err := f.Find(t.Context(), path); !errors.Is(err, download.ErrNotFound) {
			t.Errorf("Find(%q) = %v, %v; want ErrNotFound", path, file, err)
		}
	}
}

// brokenStorage is a storage that does not answer.
type brokenStorage struct{ storage.Backend }

func (brokenStorage) ReadMeta(context.Context, string) ([]byte, error) { return nil, errNoAnswer }

var errNoAnswer = errors.New("no answer")

func TestFindByID(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	expiry := time.Now().Unix() + 60
	main, external := f.add(t, "main", "png", nil, false, 0), f.add(t, "external", "", nil, true, expiry)
	expired := f.add(t, "main", "png", nil, false, time.Now().Unix()-1)
	for id, want := range map[string]download.File{
		main: {Storage: "main"}, external: {Storage: "external", Private: true, ExpiresAt: expiry},
	} {
		file, err := f.FindByID(t.Context(), id)
		if err != nil || file.ID != id || file.Storage != want.Storage || file.Private != want.Private || file.ExpiresAt != want.ExpiresAt {
			t.Errorf("FindByID(%q) = %+v, %v; want %+v", id, file, err, want)
		}
	}
	for _, id := range []string{"", expired, fileformat.NewID(), main + ".png", "../" + main} {
		if file, err := f.FindByID(t.Context(), id); !errors.Is(err, download.ErrNotFound) {
			t.Errorf("FindByID(%q) = %v, %v; want ErrNotFound", id, file, err)
		}
	}

	// A storage that does not answer hides its own files only.
	place, err := f.storages.Get("main")
	if err != nil {
		t.Fatal(err)
	}
	place.Backend = brokenStorage{place.Backend}
	if file, err := f.FindByID(t.Context(), external); err != nil || file.ID != external {
		t.Errorf("FindByID() = %v, %v next to a broken storage; want the file", file, err)
	}
	if file, err := f.FindByID(t.Context(), main); !errors.Is(err, errNoAnswer) || errors.Is(err, download.ErrNotFound) {
		t.Errorf("FindByID() = %v, %v in a broken storage; want its error", file, err)
	}
}

func TestTokenLife(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	synctest.Test(t, func(t *testing.T) {
		f.restart(t)
		id := f.add(t, "main", "txt", bytes.Repeat([]byte("a"), 3*fileformat.ChunkSize), true, 0)
		other := f.add(t, "main", "txt", nil, true, 0)
		file := f.mustFind(t, "/"+id+".txt")
		home, away := netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("192.0.2.2")
		created, err := f.NewToken(t.Context(), file, home, filePassword)
		if err != nil {
			t.Fatalf("NewToken() error = %v; want nil", err)
		}
		use := func(file *download.File, address netip.Addr) error {
			content, err := f.Open(t.Context(), file, address, created.Token)
			if err == nil {
				err = content.Close()
			}
			return err
		}
		refused := func(name string, err error) {
			t.Helper()
			if !errors.Is(err, download.ErrTokenRequired) {
				t.Errorf("%s: Open() error = %v; want ErrTokenRequired", name, err)
			}
		}
		refused("other address", use(file, away))
		refused("other file", use(f.mustFind(t, "/"+other+".txt"), home))
		if _, err := f.Open(t.Context(), file, home, ""); !errors.Is(err, download.ErrTokenRequired) {
			t.Errorf("Open() error = %v without a token; want ErrTokenRequired", err)
		}
		if err := use(file, netip.MustParseAddr("::ffff:192.0.2.1")); err != nil {
			t.Errorf("Open() error = %v; want nil", err)
		}

		// Each use gives 5 more minutes, and so does a transfer that is still running.
		time.Sleep(4 * time.Minute)
		content, err := f.Open(t.Context(), file, home, created.Token)
		if err != nil {
			t.Fatalf("Open() error = %v after 4 minutes; want nil", err)
		}
		buffer := make([]byte, fileformat.ChunkSize)
		for range 3 {
			time.Sleep(4 * time.Minute)
			if _, err := io.ReadFull(content, buffer); err != nil {
				t.Fatal(err)
			}
		}
		if err := content.Close(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(4 * time.Minute)
		if err := use(file, home); err != nil {
			t.Errorf("Open() error = %v 4 minutes after a transfer; want nil", err)
		}
		time.Sleep(download.IdleLifetime)
		refused("5 minutes without a use", use(file, home))

		created, err = f.NewToken(t.Context(), file, home, filePassword)
		if err != nil {
			t.Fatal(err)
		}
		for start := time.Now(); time.Since(start) < download.MaxLifetime; time.Sleep(4 * time.Minute) {
			if err := use(file, home); err != nil {
				t.Fatalf("Open() error = %v after %v; want nil", err, time.Since(start))
			}
		}
		refused("6 hours", use(file, home))

		created, err = f.NewToken(t.Context(), file, home, filePassword)
		if err != nil {
			t.Fatal(err)
		}
		f.restart(t)
		if err := use(file, home); err != nil {
			t.Errorf("Open() error = %v after a restart with a new token; want nil", err)
		}
		time.Sleep(4 * time.Minute)
		if err := use(file, home); err != nil {
			t.Fatal(err)
		}
		time.Sleep(4 * time.Minute)
		f.restart(t)
		refused("restart with an old token", use(file, home))
	})
}

func TestTokenLimit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	synctest.Test(t, func(t *testing.T) {
		f.restart(t)
		file := f.mustFind(t, "/"+f.add(t, "main", "txt", nil, true, 0)+".txt")
		address := netip.MustParseAddr("192.0.2.1")
		for range 60 {
			if _, err := f.NewToken(t.Context(), file, address, filePassword); err != nil {
				t.Fatalf("NewToken() error = %v; want nil", err)
			}
		}
		time.Sleep(time.Minute - time.Nanosecond)
		var limit *cache.LimitError
		if _, err := f.NewToken(t.Context(), file, address, filePassword); !errors.As(err, &limit) || limit.RetryAfter != time.Nanosecond {
			t.Errorf("NewToken() error = %v after 60 tokens in a minute; want a LimitError", err)
		}
		if _, err := f.NewToken(t.Context(), file, netip.MustParseAddr("192.0.2.2"), filePassword); err != nil {
			t.Errorf("NewToken() error = %v from another address; want nil", err)
		}
		time.Sleep(time.Nanosecond)
		if _, err := f.NewToken(t.Context(), file, address, filePassword); err != nil {
			t.Errorf("NewToken() error = %v a minute later; want nil", err)
		}
	})
}

func TestPasswordLimit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	synctest.Test(t, func(t *testing.T) {
		f.restart(t)
		file := f.mustFind(t, "/"+f.add(t, "main", "txt", nil, true, 0)+".txt")
		public := f.mustFind(t, "/"+f.add(t, "main", "txt", nil, false, 0)+".txt")
		address := netip.MustParseAddr("192.0.2.1")
		if _, err := f.NewToken(t.Context(), public, address, filePassword); !errors.Is(err, download.ErrNotFound) {
			t.Errorf("NewToken() error = %v for a public file; want ErrNotFound", err)
		}
		for range 20 {
			if _, err := f.NewToken(t.Context(), file, address, filePassword); err != nil {
				t.Fatalf("NewToken() error = %v; want nil, a right password never counts", err)
			}
		}
		for range 10 {
			if _, err := f.NewToken(t.Context(), file, address, "wrong password"); !errors.Is(err, download.ErrWrongPassword) {
				t.Fatalf("NewToken() error = %v; want ErrWrongPassword", err)
			}
		}
		time.Sleep(14 * time.Minute)
		var limit *cache.LimitError
		if _, err := f.NewToken(t.Context(), file, address, filePassword); !errors.As(err, &limit) {
			t.Errorf("NewToken() error = %v after 10 wrong passwords; want a LimitError", err)
		}
		if _, err := f.NewToken(t.Context(), file, netip.MustParseAddr("192.0.2.2"), filePassword); err != nil {
			t.Errorf("NewToken() error = %v from another address; want nil", err)
		}
		time.Sleep(15 * time.Minute)
		if _, err := f.NewToken(t.Context(), file, address, filePassword); err != nil {
			t.Errorf("NewToken() error = %v once the block ended; want nil", err)
		}
	})
}
