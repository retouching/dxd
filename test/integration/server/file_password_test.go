//go:build integration

package server_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/test/cachetest"
	"github.com/retouching/dxd.moe/test/databasetest"
)

func (p *person) addPassword(t testing.TB, id, password string) *reply {
	t.Helper()
	return p.call(t, "POST", "/v1/files/"+id+"/password", object{"password": password})
}

func (p *person) removePassword(t testing.TB, id, password string) *reply {
	t.Helper()
	return p.call(t, "POST", "/v1/files/"+id+"/password/remove", object{"password": password})
}

// visibility returns the visibility of a file in the list of its owner, which comes from the database.
func (p *person) visibility(t testing.TB, id string) string {
	t.Helper()
	file, err := p.db().File(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if file.MetaOutdated {
		t.Errorf("file %s is still marked as outdated", id)
	}
	if file.Private {
		return "private"
	}
	return "public"
}

func TestFilePassword(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p, other, reader := f.member(t, database.RoleUser), f.member(t, database.RoleUser), f.visitor(t)
		file := p.upload(t, "a.txt", []byte("hello"), nil)
		content := f.contentOf(t, file.id)

		p.addPassword(t, file.id, "short").want(t, 422, "validation_failed")
		other.addPassword(t, file.id, "file password").want(t, http.StatusNotFound, "not_found")
		p.addPassword(t, "aaaaaaaaaa", "file password").want(t, http.StatusNotFound, "not_found")
		p.removePassword(t, file.id, "file password").want(t, http.StatusConflict, "file_password_not_set")
		reader.download(t, file.url).must(t, http.StatusOK)

		locked := p.addPassword(t, file.id, "file password").must(t, http.StatusOK)
		if locked.text(t, "data.visibility") != "private" || locked.text(t, "data.url") != file.url || p.visibility(t, file.id) != "private" {
			t.Errorf("file = %s; want a private file with the same link", locked.body)
		}
		reader.download(t, file.url).must(t, http.StatusUnauthorized)
		p.addPassword(t, file.id, "other password").want(t, http.StatusConflict, "file_password_already_set")
		reader.unlock(t, file.url+"/token", "other password").want(t, http.StatusForbidden, "file_password_wrong")
		token := reader.unlock(t, file.url+"/token", "file password").must(t, http.StatusOK).text(t, "data.token")
		if got := reader.download(t, file.url+"?token="+token).must(t, http.StatusOK); string(got.body) != "hello" {
			t.Errorf("body = %q; want hello", got.body)
		}
		p.call(t, "PATCH", "/v1/files/"+file.id, object{"name": "b.txt"}).must(t, http.StatusOK)
		reader.download(t, file.url).must(t, http.StatusUnauthorized)

		p.removePassword(t, file.id, "").want(t, 422, "validation_failed")
		p.removePassword(t, file.id, "wrong password").want(t, http.StatusForbidden, "file_password_wrong")
		other.removePassword(t, file.id, "file password").want(t, http.StatusNotFound, "not_found")
		reader.download(t, file.url).must(t, http.StatusUnauthorized)
		public := p.removePassword(t, file.id, "file password").must(t, http.StatusOK)
		if public.text(t, "data.visibility") != "public" || public.text(t, "data.name") != "b.txt" || p.visibility(t, file.id) != "public" {
			t.Errorf("file = %s; want a public file with its new name", public.body)
		}
		if got := reader.download(t, file.url).must(t, http.StatusOK); string(got.body) != "hello" {
			t.Errorf("body = %q; want hello", got.body)
		}
		if string(f.contentOf(t, file.id)) != string(content) {
			t.Error("a password changed the content object")
		}

		// A token stops working with the password that gave it, even when the next password is the same.
		p.addPassword(t, file.id, "file password").must(t, http.StatusOK)
		reader.download(t, file.url+"?token="+token).must(t, http.StatusUnauthorized)

		// The password chosen during an upload can be removed too.
		private, _ := p.hidden(t, []byte("private"))
		p.removePassword(t, private.id, "file password").must(t, http.StatusOK)
		if got := reader.download(t, private.url).must(t, http.StatusOK); string(got.body) != "private" {
			t.Errorf("body = %q; want private", got.body)
		}
	})
}

func TestFilePasswordLimits(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p := f.member(t, database.RoleUser)
		file, tokens := p.hidden(t, []byte("hello"))
		for range 10 {
			p.removePassword(t, file.id, "wrong password").want(t, http.StatusForbidden, "file_password_wrong")
		}
		p.removePassword(t, file.id, "file password").want(t, http.StatusTooManyRequests, "rate_limited")
		p.unlock(t, tokens, "file password").want(t, http.StatusTooManyRequests, "rate_limited") // the same counter
		if got := p.visibility(t, file.id); got != "private" {
			t.Errorf("visibility = %q after wrong passwords; want private", got)
		}
	})
}

// TestFilePasswordInterrupted stops the change of a password on each side of the write of the meta object.
func TestFilePasswordInterrupted(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p, reader := f.member(t, database.RoleUser), f.visitor(t)
		file := p.upload(t, "a.txt", []byte("hello"), nil)
		f.hook(beforeMeta, func(string) error { return errors.New("disk full") })
		p.addPassword(t, file.id, "file password").want(t, http.StatusInternalServerError, "internal_error")
		f.hook(beforeMeta, func(string) error { return nil })
		reader.download(t, file.url).must(t, http.StatusOK)
		if err := f.services.Files.UpdateOutdated(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := p.visibility(t, file.id); got != "public" {
			t.Errorf("visibility = %q after a refused write; want public", got)
		}

		p.addPassword(t, file.id, "file password").must(t, http.StatusOK)
		f.execute(t, "UPDATE files SET private = NOT private, meta_outdated = NOT meta_outdated") // as before the last query
		if err := f.services.Files.UpdateOutdated(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := p.visibility(t, file.id); got != "private" {
			t.Errorf("visibility = %q after the background work; want the one of the meta object, private", got)
		}
		reader.download(t, file.url).must(t, http.StatusUnauthorized)
	})
}

// TestFilePasswordWithTwoServers changes a file on a second server while the first one is writing its meta object.
func TestFilePasswordWithTwoServers(t *testing.T) {
	t.Parallel()
	url := databasetest.Engines()[1].NewURL(t)
	databasetest.Open(t, url)
	first := newFixture(t, url, cachetest.Empty(t, 5))
	first.start(t)
	second := newFixture(t, url, first.cache)
	second.folders, second.keys = first.folders, first.keys
	second.start(t)

	here, reader := first.member(t, database.RoleUser), first.visitor(t)
	there := *here
	there.fixture = second
	once := func(step string, run func()) {
		done := false
		first.hook(step, func(string) error {
			if !done {
				done = true
				run()
			}
			return nil
		})
	}

	// A rename that read the public file does not erase the password.
	file := here.upload(t, "a.txt", []byte("hello"), nil)
	once(beforeMeta, func() { there.addPassword(t, file.id, "file password").must(t, http.StatusOK) })
	renamed := here.call(t, "PATCH", "/v1/files/"+file.id, object{"name": "b.txt"}).must(t, http.StatusOK)
	if renamed.text(t, "data.name") != "b.txt" || renamed.text(t, "data.visibility") != "private" || here.visibility(t, file.id) != "private" {
		t.Errorf("file = %s; want the new name and the password of the other server", renamed.body)
	}
	reader.download(t, file.url).must(t, http.StatusUnauthorized)

	// Two passwords at the same time: one wins, and the other request says so.
	file = here.upload(t, "a.txt", []byte("hello"), nil)
	once(beforeMeta, func() { there.addPassword(t, file.id, "their password").must(t, http.StatusOK) })
	here.addPassword(t, file.id, "file password").want(t, http.StatusConflict, "file_password_already_set")
	reader.unlock(t, file.url+"/token", "their password").must(t, http.StatusOK)

	// The database follows the last meta object, whatever the order of its own changes.
	file = here.upload(t, "a.txt", []byte("hello"), nil)
	once(afterMeta, func() { there.removePassword(t, file.id, "file password").must(t, http.StatusOK) })
	here.addPassword(t, file.id, "file password").must(t, http.StatusOK)
	if got := here.visibility(t, file.id); got != "public" {
		t.Errorf("visibility = %q; want public, as on the disk", got)
	}
	reader.download(t, file.url).must(t, http.StatusOK)

	// A server that ends an upload late does not erase the password added since.
	upload := here.started(t, "a.txt", []byte("hello"), nil)
	other := *upload
	other.person = &there
	var address string
	once(beforeMeta, func() {
		address = other.with(t, "POST", "/complete").must(t, http.StatusCreated).text(t, "data.url")
		there.addPassword(t, upload.id, "file password").must(t, http.StatusOK)
	})
	upload.complete(t).want(t, http.StatusUnauthorized, "upload_refused")
	reader.download(t, address).must(t, http.StatusUnauthorized)
}
