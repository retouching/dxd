package storage_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/retouching/dxd.moe/internal/config"
	"github.com/retouching/dxd.moe/internal/storage"
	"github.com/retouching/dxd.moe/test/storagetest"
)

const id = "k2m9x4qd7a"

// unchanged is an edit that keeps the object as it is.
func unchanged(storage.ContentEditor) error { return nil }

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
	if err := backend.Finish(ctx, id, unchanged); !errors.Is(err, storage.ErrNotFound) {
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
	}{{"World", 6}, {"hello ", 0}} {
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
	failure := errors.New("the edit failed")
	if err := backend.Finish(ctx, id, func(storage.ContentEditor) error { return failure }); !errors.Is(err, failure) {
		t.Errorf("Finish() error = %v; want %v", err, failure)
	}
	if _, err := backend.Read(ctx, id); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("Read() after a failed Finish() error = %v; want ErrNotFound", err)
	}
	edits := 0
	for range 2 {
		err := backend.Finish(ctx, id, func(object storage.ContentEditor) error {
			edits++
			text := make([]byte, 5)
			_, err := object.ReadAt(text, 6)
			if string(text) != "World" {
				t.Errorf("content during Finish() = %q; want World", text)
			}
			_, writeErr := object.WriteAt([]byte("w"), 6)
			return errors.Join(err, writeErr)
		})
		if err != nil {
			t.Fatalf("Finish() error = %v", err)
		}
	}
	if edits != 1 {
		t.Errorf("Finish() called its edit %d times; want once", edits)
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
	for _, step := range []struct {
		previous, object []byte
		err              error
		want             string
	}{
		{nil, []byte("first meta"), nil, "first meta"},
		{nil, []byte("created twice"), storage.ErrChanged, "first meta"},
		{[]byte("first meta"), []byte("second"), nil, "second"},
		{[]byte("first meta"), []byte("late"), storage.ErrChanged, "second"},
	} {
		if err := backend.WriteMeta(ctx, id, step.previous, step.object); !errors.Is(err, step.err) {
			t.Fatalf("WriteMeta(%q, %q) error = %v; want %v", step.previous, step.object, err, step.err)
		}
		if got, err := backend.ReadMeta(ctx, id); err != nil || string(got) != step.want {
			t.Errorf("ReadMeta() = %q, %v after WriteMeta(%q, %q); want %q", got, err, step.previous, step.object, step.want)
		}
	}
	if _, err := backend.ReadThumbnail(ctx, id); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("ReadThumbnail() before WriteThumbnail() error = %v; want ErrNotFound", err)
	}
	for _, thumbnail := range []string{"a first thumbnail", "second"} {
		if err := backend.WriteThumbnail(ctx, id, []byte(thumbnail)); err != nil {
			t.Fatalf("WriteThumbnail(%q) error = %v", thumbnail, err)
		}
		if got, err := backend.ReadThumbnail(ctx, id); err != nil || string(got) != thumbnail {
			t.Errorf("ReadThumbnail() = %q, %v; want %q", got, err, thumbnail)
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
	if err := backend.WriteMeta(ctx, id, []byte("second"), []byte("late")); !errors.Is(err, storage.ErrChanged) {
		t.Errorf("WriteMeta() after Delete() error = %v; want ErrChanged", err)
	}
	if _, err := backend.ReadMeta(ctx, id); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("ReadMeta() after Delete() error = %v; want ErrNotFound", err)
	}
	if _, err := backend.ReadThumbnail(ctx, id); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("ReadThumbnail() after Delete() error = %v; want ErrNotFound", err)
	}
	if err := backend.WriteThumbnail(ctx, id, []byte("late")); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("WriteThumbnail() after Delete() error = %v; want ErrNotFound", err)
	}
	if empty, err := backend.Empty(ctx); err != nil || !empty {
		t.Errorf("Empty() = %v, %v after Delete(); want true", empty, err)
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

// openTwice opens a folder like two processes that share it.
func openTwice(t *testing.T, folder string) [2]*storage.Local {
	t.Helper()
	var both [2]*storage.Local
	for i := range both {
		local, err := storage.NewLocal(folder)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = local.Close() })
		both[i] = local
	}
	return both
}

func TestLocalWritesMetaInParallel(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	both := openTwice(t, folder)
	// Each version repeats one byte, so a mix of two versions shows. Each write adds one to it, so a lost write shows too.
	version := func(number byte) []byte { return bytes.Repeat([]byte{number}, 2204) }
	if err := both[0].WriteMeta(t.Context(), id, nil, version(0)); err != nil {
		t.Fatal(err)
	}
	add := func(local *storage.Local) error {
		for {
			previous, err := local.ReadMeta(t.Context(), id)
			if err != nil {
				return err
			}
			if err := local.WriteMeta(t.Context(), id, previous, version(previous[0]+1)); !errors.Is(err, storage.ErrChanged) {
				return err
			}
		}
	}
	var writers, reader sync.WaitGroup
	for i := range 8 {
		writers.Go(func() {
			for range 25 {
				if err := add(both[i%2]); err != nil {
					t.Errorf("WriteMeta() error = %v; want nil", err)
				}
			}
		})
	}
	ended := make(chan struct{})
	reader.Go(func() {
		for {
			select {
			case <-ended:
				return
			default:
			}
			if got, err := both[0].ReadMeta(t.Context(), id); err != nil || len(got) != 2204 || !bytes.Equal(got, bytes.Repeat(got[:1], 2204)) {
				t.Errorf("ReadMeta() = %d bytes, %v during the writes; want one whole version", len(got), err)
				return
			}
		}
	})
	writers.Wait()
	close(ended)
	reader.Wait()
	if got, err := both[1].ReadMeta(t.Context(), id); err != nil || !bytes.Equal(got, version(8*25)) {
		t.Errorf("ReadMeta() = %v, %v after 200 writes; want version 200", got[:min(1, len(got))], err)
	}
	if left, err := os.ReadDir(folder); err != nil || len(left) != 1 {
		t.Errorf("files = %v, %v; want the meta object only", left, err)
	}
}

// TestLocalDeletesInParallel uses names while their files are being deleted. Windows refuses it for a moment.
func TestLocalDeletesInParallel(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	both := openTwice(t, folder)
	var group sync.WaitGroup
	for i := range 8 {
		local := both[i%2]
		group.Go(func() {
			for range 50 {
				if err := local.Create(t.Context(), id); err != nil && !errors.Is(err, fs.ErrExist) {
					t.Errorf("Create() error = %v; want nil or ErrExist", err)
				}
				if object, err := local.Write(t.Context(), id); err == nil {
					_ = object.Close()
				} else if !errors.Is(err, storage.ErrNotFound) {
					t.Errorf("Write() error = %v; want nil or ErrNotFound", err)
				}
				if err := local.WriteMeta(t.Context(), id, nil, []byte("meta")); err != nil && !errors.Is(err, storage.ErrChanged) {
					t.Errorf("WriteMeta() error = %v; want nil or ErrChanged", err)
				}
				if _, err := local.ReadMeta(t.Context(), id); err != nil && !errors.Is(err, storage.ErrNotFound) {
					t.Errorf("ReadMeta() error = %v; want nil or ErrNotFound", err)
				}
				if err := local.Finish(t.Context(), id, unchanged); err != nil && !errors.Is(err, storage.ErrNotFound) {
					t.Errorf("Finish() error = %v; want nil or ErrNotFound", err)
				}
				if err := local.WriteThumbnail(t.Context(), id, []byte("thumbnail")); err != nil && !errors.Is(err, storage.ErrNotFound) {
					t.Errorf("WriteThumbnail() error = %v; want nil or ErrNotFound", err)
				}
				if err := local.Delete(t.Context(), id); err != nil {
					t.Errorf("Delete() error = %v; want nil", err)
				}
			}
		})
	}
	group.Wait()
	if err := both[0].Delete(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if left, err := os.ReadDir(folder); err != nil || len(left) != 0 {
		t.Errorf("files = %v, %v after the last Delete(); want none", left, err)
	}
}

// TestLocalFinishesOnce finishes an object from two processes, sometimes while a third request deletes it.
func TestLocalFinishesOnce(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	both := openTwice(t, folder)
	for round := range 200 {
		if err := both[0].Create(t.Context(), id); err != nil {
			t.Fatal(err)
		}
		deleted := round%2 == 1
		var edits atomic.Int32
		var group sync.WaitGroup
		for i := range 4 {
			group.Go(func() {
				err := both[i%2].Finish(t.Context(), id, func(storage.ContentEditor) error {
					edits.Add(1)
					return nil
				})
				if err != nil && (!deleted || !errors.Is(err, storage.ErrNotFound)) {
					t.Errorf("Finish() error = %v with deletion %v; want nil, or ErrNotFound after a deletion", err, deleted)
				}
			})
		}
		if deleted {
			group.Go(func() {
				if err := both[0].Delete(t.Context(), id); err != nil {
					t.Errorf("Delete() error = %v; want nil", err)
				}
			})
		}
		group.Wait()
		if got := edits.Load(); got > 1 || (got == 0 && !deleted) {
			t.Fatalf("4 calls to Finish() changed the object %d times with deletion %v; want once", got, deleted)
		}
		if err := both[0].Delete(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
}

// TestLocalThumbnailDuringDeletion writes a thumbnail while its file is deleted once. No thumbnail stays without its file.
func TestLocalThumbnailDuringDeletion(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	both := openTwice(t, folder)
	for range 200 {
		if err := errors.Join(both[0].Create(t.Context(), id), both[0].Finish(t.Context(), id, unchanged)); err != nil {
			t.Fatal(err)
		}
		var group sync.WaitGroup
		group.Go(func() {
			if err := both[0].WriteThumbnail(t.Context(), id, []byte("thumbnail")); err != nil && !errors.Is(err, storage.ErrNotFound) {
				t.Errorf("WriteThumbnail() error = %v; want nil or ErrNotFound", err)
			}
		})
		group.Go(func() {
			if err := both[1].Delete(t.Context(), id); err != nil {
				t.Errorf("Delete() error = %v; want nil", err)
			}
		})
		group.Wait()
		if left, err := os.ReadDir(folder); err != nil || len(left) != 0 {
			t.Fatalf("files = %v, %v after Delete(); want none", left, err)
		}
	}
}

func TestLocalAfterACrash(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	local := openTwice(t, folder)[0]
	leave := func() {
		for _, name := range []string{id + ".meta.tmp", id + ".thumb.tmp"} {
			if err := os.WriteFile(filepath.Join(folder, name), []byte("half of a longer object"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	leave()
	if err := local.WriteMeta(t.Context(), id, nil, []byte("whole")); err != nil {
		t.Fatalf("WriteMeta() error = %v; want nil", err)
	}
	if got, err := local.ReadMeta(t.Context(), id); err != nil || string(got) != "whole" {
		t.Errorf("ReadMeta() = %q, %v; want %q", got, err, "whole")
	}
	leave()
	if err := local.Delete(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if left, err := os.ReadDir(folder); err != nil || len(left) != 0 {
		t.Errorf("files left after Delete(): %v, %v; want none", left, err)
	}
}

// TestLocalPlace opens a folder through two paths, as two containers do.
func TestLocalPlace(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	place := func(name string) string {
		t.Helper()
		local, err := storage.NewLocal(name)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = local.Close() }()
		place, err := local.Place(t.Context())
		if err != nil || place == "" {
			t.Fatalf("Place() = %q, %v; want a name", place, err)
		}
		return place
	}
	first := place(filepath.Join(folder, "a"))
	if place(filepath.Join(folder, "b")) == first {
		t.Error("Place() of two folders is the same; want different ones")
	}
	switch runtime.GOOS {
	case "linux":
		if err := os.Symlink(filepath.Join(folder, "a"), filepath.Join(folder, "link")); err != nil {
			t.Fatal(err)
		}
		if got := place(filepath.Join(folder, "link")); got != first {
			t.Errorf("Place() through another path = %q; want %q", got, first)
		}
		boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
		if err != nil || !strings.HasPrefix(first, strings.TrimSpace(string(boot))+"/") {
			t.Errorf("Place() = %q; want it to start with the boot ID %q (%v)", first, boot, err)
		}
	case "windows":
		if got := place(filepath.Join(folder, ".", "A")); got != first {
			t.Errorf("Place() through another path = %q; want %q", got, first)
		}
	default:
		if place(filepath.Join(folder, "a")) == first {
			t.Error("Place() is the same twice on an unknown machine; want no server to join another one")
		}
	}
}

type anywhere struct{ storage.Backend }

func (anywhere) Place(context.Context) (string, error) { return "", nil }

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
	other, err := set.Get("main")
	if err != nil {
		t.Fatal(err)
	}
	first, firstErr := other.Space(t.Context())
	second, secondErr := set.All()[1].Space(t.Context())
	if err := errors.Join(firstErr, secondErr); err != nil || first.Disk == "" || first.Disk != second.Disk {
		t.Errorf("Space() = the disks %q and %q, %v; want the same one for two folders of a disk", first.Disk, second.Disk, err)
	}
	// Servers must have every folder in common.
	list, place := set.All(), func(list ...*storage.Storage) string {
		place, err := storage.NewSet(list...).Place(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return place
	}
	all := place(list...)
	if place(list...) != all || place(list[0]) == all || place(list[0], &storage.Storage{Backend: anywhere{}, Name: "external"}) == all {
		t.Error("Place() must depend on every storage, and on nothing else")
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
	if err := local.WriteMeta(t.Context(), "k2m9x4qd7a", nil, []byte("meta")); err != nil {
		t.Fatal(err)
	}
	if empty, err := local.Empty(t.Context()); err != nil || empty {
		t.Errorf("Empty() = %v, %v with an object; want false", empty, err)
	}
}

func TestLocalFinishesDuringWrites(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	both := openTwice(t, folder)
	first, second := both[0], both[1]
	if err := first.Create(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	var group, started sync.WaitGroup
	for range 4 {
		started.Add(1)
		group.Go(func() {
			var once sync.Once
			defer once.Do(started.Done) // after an error, the test must not wait for this writer
			writer, err := first.Write(t.Context(), id)
			if err != nil {
				t.Errorf("Write() error = %v; want nil", err)
				return
			}
			defer func() { _ = writer.Close() }()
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
	if err := second.Finish(t.Context(), id, unchanged); err != nil {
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
