package storage_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/retouching/dxd.moe/internal/config"
	"github.com/retouching/dxd.moe/internal/storage"
	"github.com/retouching/dxd.moe/test/storagetest"
)

const id = "k2m9x4qd7a"

// testBackend checks the operations that each type of storage must offer.
func testBackend(t *testing.T, backend storage.Backend) {
	t.Helper()
	ctx := t.Context()
	if _, err := backend.Read(ctx, id); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("Read() of a missing object error = %v; want ErrNotFound", err)
	}
	if _, err := backend.ReadMeta(ctx, id); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("ReadMeta() of a missing object error = %v; want ErrNotFound", err)
	}
	if err := backend.Finish(ctx, id); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("Finish() of a missing object error = %v; want ErrNotFound", err)
	}
	if _, err := backend.Write(ctx, id); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("Write() before Create() error = %v; want ErrNotFound", err)
	}
	if err := backend.Create(ctx, id); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if err := backend.Create(ctx, id); err == nil {
		t.Error("second Create() error = nil; want an error")
	}
	late, err := backend.Write(ctx, id)
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	for _, part := range []struct {
		text   string
		offset int64
	}{{"world", 6}, {"hello ", 0}} {
		writer, err := backend.Write(ctx, id)
		if err != nil {
			t.Fatalf("Write() error = %v", err)
		}
		_, err = writer.WriteAt([]byte(part.text), part.offset)
		if err := errors.Join(err, writer.Close()); err != nil {
			t.Fatalf("WriteAt() error = %v", err)
		}
	}
	if _, err := backend.Read(ctx, id); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("Read() before Finish() error = %v; want ErrNotFound", err)
	}
	for range 2 {
		if err := backend.Finish(ctx, id); err != nil {
			t.Fatalf("Finish() error = %v", err)
		}
	}
	if _, err := late.WriteAt([]byte("changed"), 0); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("WriteAt() after Finish() error = %v; want ErrNotFound", err)
	}
	if err := late.Close(); err != nil {
		t.Error(err)
	}
	if _, err := backend.Write(ctx, id); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("Write() after Finish() error = %v; want ErrNotFound", err)
	}
	content, err := backend.Read(ctx, id)
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	text, err := io.ReadAll(io.NewSectionReader(content, 0, 100))
	if err := errors.Join(err, content.Close()); err != nil || string(text) != "hello world" {
		t.Errorf("content = %q, %v; want %q", text, err, "hello world")
	}
	for _, want := range []string{"first meta", "second"} {
		if err := backend.WriteMeta(ctx, id, []byte(want)); err != nil {
			t.Fatalf("WriteMeta() error = %v", err)
		}
		if got, err := backend.ReadMeta(ctx, id); err != nil || string(got) != want {
			t.Errorf("ReadMeta() = %q, %v; want %q", got, err, want)
		}
	}
	if space, err := backend.Space(ctx); err != nil || space.Free <= 0 || space.Total < space.Free {
		t.Errorf("Space() = %+v, %v; want the space of the disk", space, err)
	}
	for range 2 {
		if err := backend.Delete(ctx, id); err != nil {
			t.Fatalf("Delete() error = %v", err)
		}
	}
	if _, err := backend.ReadMeta(ctx, id); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("ReadMeta() after Delete() error = %v; want ErrNotFound", err)
	}
}

// TestMemory keeps the storage of the other tests in line with the real ones.
func TestMemory(t *testing.T) {
	t.Parallel()
	testBackend(t, storagetest.NewMemory())
}

func TestLocal(t *testing.T) {
	t.Parallel()
	folder := filepath.Join(t.TempDir(), "new", "files")
	local, err := storage.NewLocal(folder)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = local.Close() }()
	testBackend(t, local)
	if left, err := os.ReadDir(folder); err != nil || len(left) != 0 {
		t.Errorf("files left after Delete(): %v, %v; want none", left, err)
	}
	if _, err := local.Write(t.Context(), "../escape"); err == nil {
		t.Error("Write() outside the folder error = nil; want an error")
	}
}

func TestLocalWritesMetaInParallel(t *testing.T) {
	t.Parallel()
	local, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = local.Close() }()
	var group sync.WaitGroup
	for range 20 {
		group.Go(func() {
			if err := local.WriteMeta(t.Context(), id, []byte("meta")); err != nil {
				t.Errorf("WriteMeta() error = %v", err)
			}
		})
	}
	group.Wait()
}

func TestSet(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	set, err := storage.Open([]config.Storage{
		{Name: "main", Path: filepath.Join(folder, "a")}, {Name: "external", Path: filepath.Join(folder, "b"), URLPath: "/b"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = set.Close() }()
	if got, err := set.Get("external"); err != nil || got.URLPath != "/b" {
		t.Errorf("Get(external) = %+v, %v", got, err)
	}
	if _, err := set.Get("other"); err == nil {
		t.Error("Get(other) error = nil; want an error")
	}
	if err := os.WriteFile(filepath.Join(folder, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.Open([]config.Storage{{Name: "main", Path: filepath.Join(folder, "file")}}); err == nil {
		t.Error("Open() on a file error = nil; want an error")
	}
}

func TestLocalEmpty(t *testing.T) {
	t.Parallel()
	local, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = local.Close() })
	if empty, err := local.Empty(t.Context()); err != nil || !empty {
		t.Errorf("Empty() = %v, %v for a new folder; want true", empty, err)
	}
	if err := local.WriteMeta(t.Context(), "k2m9x4qd7a", []byte("meta")); err != nil {
		t.Fatal(err)
	}
	if empty, err := local.Empty(t.Context()); err != nil || empty {
		t.Errorf("Empty() = %v, %v with an object; want false", empty, err)
	}
}

func TestLocalFinishesDuringWrites(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	// Two processes that share a folder.
	first, err := storage.NewLocal(folder)
	if err != nil {
		t.Fatal(err)
	}
	second, err := storage.NewLocal(folder)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = errors.Join(first.Close(), second.Close()) })
	if err := first.Create(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	var group, started sync.WaitGroup
	for range 4 {
		started.Add(1)
		group.Go(func() {
			writer, err := first.Write(t.Context(), id)
			if err != nil {
				t.Errorf("Write() error = %v; want nil", err)
				started.Done()
				return
			}
			defer func() { _ = writer.Close() }()
			var once sync.Once
			for counter := byte(0); ; counter++ {
				if _, err := writer.WriteAt([]byte{counter, counter}, 0); errors.Is(err, storage.ErrNotFound) {
					return
				} else if err != nil {
					t.Errorf("WriteAt() error = %v; want ErrNotFound once finished", err)
					return
				}
				once.Do(started.Done)
			}
		})
	}
	started.Wait()
	if err := second.Finish(t.Context(), id); err != nil {
		t.Fatalf("Finish() error = %v; want nil", err)
	}
	before, err := os.ReadFile(filepath.Join(folder, id))
	if err != nil {
		t.Fatal(err)
	}
	group.Wait()
	if after, err := os.ReadFile(filepath.Join(folder, id)); err != nil || string(after) != string(before) {
		t.Errorf("content = %v, %v after Finish(); want %v", after, err, before)
	}
}
