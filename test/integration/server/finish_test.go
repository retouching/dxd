//go:build integration

package server_test

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/storage"
	"github.com/retouching/dxd.moe/test/databasetest"
)

// Steps of a hookedStorage.
const (
	beforeWrite = "before write" // a content object is about to be opened
	afterOpen   = "after open"   // the content object is open
	beforeSync  = "before sync"  // the written parts are about to reach the disk
	beforeMeta  = "before meta"  // a meta object is about to be written
	afterMeta   = "after meta"   // the meta object is written
)

// hookedStorage runs a function at some steps, which can return an error.
type hookedStorage struct {
	storage.Backend

	run atomic.Pointer[func(step, id string) error]
}

func (h *hookedStorage) at(step, id string) error {
	if run := h.run.Load(); run != nil {
		return (*run)(step, id)
	}
	return nil
}

func (h *hookedStorage) Write(ctx context.Context, id string) (storage.ContentWriter, error) {
	if err := h.at(beforeWrite, id); err != nil {
		return nil, err
	}
	object, err := h.Backend.Write(ctx, id)
	if err != nil {
		return nil, err
	}
	return &hookedObject{ContentWriter: object, storage: h, id: id}, h.at(afterOpen, id)
}

type hookedObject struct {
	storage.ContentWriter

	storage *hookedStorage
	id      string
}

func (o *hookedObject) Sync() error {
	if err := o.storage.at(beforeSync, o.id); err != nil {
		return err
	}
	return o.ContentWriter.Sync()
}

func (h *hookedStorage) WriteMeta(ctx context.Context, id string, previous, object []byte) error {
	if err := h.at(beforeMeta, id); err != nil {
		return err
	}
	if err := h.Backend.WriteMeta(ctx, id, previous, object); err != nil {
		return err
	}
	return h.at(afterMeta, id)
}

// hook runs a function at one step of the first storage, instead of the previous one.
func (f *fixture) hook(wanted string, run func(id string) error) {
	place := f.services.Storages.All()[0]
	hooked, ok := place.Backend.(*hookedStorage)
	if !ok {
		hooked = &hookedStorage{Backend: place.Backend}
		place.Backend = hooked
	}
	at := func(step, id string) error {
		if step == wanted {
			return run(id)
		}
		return nil
	}
	hooked.run.Store(&at)
}

// decryptDatabase leaves the SQLite file as a version of dxd that did not encrypt it.
func (f *fixture) decryptDatabase(t *testing.T) {
	t.Helper()
	path := strings.TrimPrefix(f.url, "sqlite://")
	system := "unix" // name of the usual VFS of SQLite
	if runtime.GOOS == "windows" {
		system = "win32"
	}
	f.execute(t, "VACUUM INTO 'file:///"+strings.TrimPrefix(filepath.ToSlash(path), "/")+".plain?vfs="+system+"'")
	if err := os.Rename(path+".plain", path); err != nil {
		t.Fatal(err)
	}
}

// execute runs SQL next to the server.
func (f *fixture) execute(t *testing.T, statements ...string) {
	t.Helper()
	key, err := base64.StdEncoding.DecodeString(f.keys[0])
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := databasetest.Raw(t, f.url, key)
	defer func() { _ = raw.Close() }()
	for _, statement := range statements {
		if _, err := raw.ExecContext(t.Context(), statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
}

// refuseFiles makes the database refuse every new file, until allowFiles.
func (f *fixture) refuseFiles(t *testing.T) {
	t.Helper()
	if strings.HasPrefix(f.url, "sqlite://") {
		f.execute(t, "CREATE TRIGGER refuse BEFORE INSERT ON files BEGIN SELECT RAISE(ABORT, 'refused by the test'); END")
		return
	}
	f.execute(t, "CREATE FUNCTION refuse() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'refused by the test'; END $$",
		"CREATE TRIGGER refuse BEFORE INSERT ON files FOR EACH ROW EXECUTE FUNCTION refuse()")
}

func (f *fixture) allowFiles(t *testing.T) {
	t.Helper()
	if strings.HasPrefix(f.url, "sqlite://") {
		f.execute(t, "DROP TRIGGER refuse")
		return
	}
	f.execute(t, "DROP TRIGGER refuse ON files")
}

// TestFileWithoutItsRow stops an upload between its meta object and its row in the database.
func TestFileWithoutItsRow(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		user, reader := f.member(t, database.RoleUser), f.visitor(t)
		upload := user.started(t, "a.txt", []byte("hello"), nil)
		url := filesURL + "/" + upload.id + ".txt"
		f.refuseFiles(t)
		upload.complete(t).want(t, http.StatusInternalServerError, "internal_error")
		if got := reader.download(t, url); got.status != http.StatusNotFound {
			t.Errorf("GET = %d while the file is not in the database; want 404", got.status)
		}
		f.allowFiles(t)
		upload.with(t, "POST", "/complete").must(t, http.StatusCreated)
		if got := reader.download(t, url).must(t, http.StatusOK); string(got.body) != "hello" {
			t.Errorf("body = %q; want hello", got.body)
		}
	})
}

// TestFilePublishedLater breaks the storage once the file is in the database.
func TestFilePublishedLater(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		user, reader := f.member(t, database.RoleUser), f.visitor(t)
		upload := user.started(t, "a.txt", []byte("hello"), object{"duration": 2 * oneDay})
		f.hook(beforeMeta, func(id string) error {
			if _, err := f.db().File(t.Context(), id); errors.Is(err, database.ErrNotFound) {
				return nil
			}
			return errors.New("disk full")
		})
		file := upload.complete(t).must(t, http.StatusCreated)
		url := file.text(t, "data.url")
		if got := reader.download(t, url); got.status != http.StatusNotFound {
			t.Errorf("GET = %d before the meta object has its dates; want 404", got.status)
		}
		f.hook(beforeMeta, func(string) error { return nil })
		if err := f.services.Files.UpdateOutdated(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := reader.download(t, url).must(t, http.StatusOK); string(got.body) != "hello" {
			t.Errorf("body = %q; want hello", got.body)
		}
	})
}

// TestCancelledWhileItIsReceived cancels uploads between the checks of a request and its writes.
func TestCancelledWhileItIsReceived(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		user := f.member(t, database.RoleUser)
		key := user.apiKey(t)
		// The data of the last step is already written, so only the row of the upload disappears.
		remove := func(id string) error {
			_, err := f.db().CancelUpload(t.Context(), id)
			return err
		}
		cancel := func(id string) error { return f.services.Uploads.Cancel(t.Context(), id) }
		for step, run := range map[string]func(string) error{beforeWrite: cancel, afterOpen: cancel, beforeMeta: remove} {
			f.hook(step, run)
			user.shareX(t, key, "", "b.txt", []byte("hello")).want(t, http.StatusUnauthorized, "upload_refused")
			upload := user.started(t, "a.txt", []byte("hello"), nil)
			if step == beforeMeta {
				upload.part(t, 1).must(t, http.StatusOK)
				upload.with(t, "POST", "/complete").want(t, http.StatusUnauthorized, "upload_refused")
			} else {
				upload.part(t, 1).want(t, http.StatusUnauthorized, "upload_refused")
			}
		}
		if count := f.objects(t); count != 0 {
			t.Errorf("%d objects left; want none", count)
		}
		if used := f.used(t); used != 0 {
			t.Errorf("storage used = %d; want 0", used)
		}
	})
}

// TestTwoServersCompleteAnUpload lets a second server complete an upload just before the first one writes its meta object.
func TestTwoServersCompleteAnUpload(t *testing.T) {
	t.Parallel()
	first, second := twoServers(t, 4)
	second.advance(-time.Minute) // one minute behind, so the two meta objects differ

	user := first.member(t, database.RoleUser)
	upload := user.started(t, "a.txt", []byte("hello"), nil)
	there := *user
	there.fixture = second
	other := *upload
	other.person = &there
	var result *reply
	first.hook(beforeMeta, func(string) error {
		if result == nil {
			result = other.with(t, "POST", "/complete")
		}
		return nil
	})
	upload.complete(t).want(t, http.StatusUnauthorized, "upload_refused")
	result.must(t, http.StatusCreated)
	got := user.download(t, result.text(t, "data.url")).must(t, http.StatusOK)
	if string(got.body) != "hello" {
		t.Errorf("body = %q; want hello", got.body)
	}
	if want := second.now().UTC().Format(http.TimeFormat); got.header.Get("Last-Modified") != want {
		t.Errorf("Last-Modified = %q; want %q, the date of the server that completed the upload", got.header.Get("Last-Modified"), want)
	}
}
