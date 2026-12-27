//go:build integration

package server_test

import (
	"bytes"
	"image"
	"image/jpeg"
	"maps"
	"net/http"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/internal/database"
)

// thumbnail returns the address of the thumbnail in an answer of the API, or nothing.
func (r *reply) thumbnail(t testing.TB) string {
	t.Helper()
	url, _ := r.get(t, "data.thumbnail_url").(string)
	return url
}

// describe asks for a file like a visitor.
func (p *person) describe(t testing.TB, id string) *reply {
	t.Helper()
	return p.callWith(t, "", "GET", "/v1/files/"+id, nil).must(t, http.StatusOK)
}

// wantThumbnail checks the thumbnail of a test photo: upright, smaller and without the name of the camera.
func (p *person) wantThumbnail(t testing.TB, url string) *reply {
	t.Helper()
	answer := p.download(t, url).must(t, http.StatusOK)
	picture, err := jpeg.Decode(bytes.NewReader(answer.body))
	if err != nil {
		t.Fatalf("thumbnail %s cannot be read: %v", url, err)
	}
	if picture.Bounds() != image.Rect(0, 0, 200, 300) || bytes.Contains(answer.body, []byte("SECRET")) {
		t.Errorf("thumbnail = %v with metadata %v; want 200x300 without metadata", picture.Bounds(), bytes.Contains(answer.body, []byte("SECRET")))
	}
	return answer
}

func TestThumbnail(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p, visitor := f.member(t, database.RoleUser), f.visitor(t)
		file := p.upload(t, "photo.jpg", photo(t), object{"duration": 7 * oneDay})
		text := p.upload(t, "a.txt", []byte("hello"), nil)
		used := f.used(t)
		address := file.url + "?thumbnail=1"
		if url := visitor.describe(t, file.id).thumbnail(t); url != "" {
			t.Errorf("thumbnail_url = %q before the work; want null", url)
		}
		visitor.download(t, address).must(t, http.StatusNotFound)

		f.services.Thumbnails.MakeAll(t.Context())
		visitor.download(t, text.url+"?thumbnail=1").must(t, http.StatusNotFound)
		if url := visitor.describe(t, text.id).thumbnail(t); url != "" {
			t.Errorf("thumbnail_url of a text = %q; want null", url)
		}
		if url := visitor.describe(t, file.id).thumbnail(t); url != address {
			t.Errorf("thumbnail_url = %q; want %q", url, address)
		}
		list := p.call(t, "GET", "/v1/me/files", nil).must(t, http.StatusOK)
		found := map[any]any{}
		for _, entry := range list.get(t, "data").([]any) {
			view := entry.(map[string]any)
			found[view["id"]] = view["thumbnail_url"]
		}
		if len(found) != 2 || found[file.id] != address || found[text.id] != nil {
			t.Errorf("thumbnail_url in the list = %v; want one for the photo only", found)
		}

		answer := visitor.wantThumbnail(t, address)
		for name, want := range map[string]string{
			"Content-Type": "image/jpeg", "Content-Security-Policy": "sandbox", "X-Content-Type-Options": "nosniff", "Cache-Control": "no-cache",
			"Content-Disposition": "inline", "ETag": `"` + file.id + `-thumbnail"`,
		} {
			if got := answer.header.Get(name); got != want {
				t.Errorf("%s = %q; want %q", name, got, want)
			}
		}
		again := newRequest(t, "GET", address, http.NoBody)
		again.Header.Set("If-None-Match", answer.header.Get("ETag"))
		visitor.send(t, again).must(t, http.StatusNotModified)
		if got := visitor.download(t, file.url).must(t, http.StatusOK).body; !bytes.Equal(got, photo(t)) {
			t.Error("the thumbnail changed the file")
		}
		if after := f.used(t); after != used {
			t.Errorf("used storage = %d after the thumbnail; want %d", after, used)
		}

		p.call(t, "PATCH", "/v1/files/"+file.id, object{"name": "new name.jpg"}).must(t, http.StatusOK)
		visitor.wantThumbnail(t, address)
		f.advance(7 * oneDay * time.Second)
		visitor.download(t, address).must(t, http.StatusNotFound)
		f.clean(t)
		if count := f.objects(t); count != 0 {
			t.Errorf("the storages have %d objects; want none", count)
		}
	})
}

// wantStates checks the state of thumbnails, by file ID, in a list of files.
func (r *reply) wantStates(t testing.TB, path string, want map[any]any) {
	t.Helper()
	got := map[any]any{}
	for _, entry := range r.get(t, path).([]any) {
		view := entry.(map[string]any)
		got[view["id"]] = view["thumbnail_state"]
	}
	if !maps.Equal(got, want) {
		t.Errorf("states = %v; want %v", got, want)
	}
}

func (r *reply) wantState(t testing.TB, want string) {
	t.Helper()
	if got := r.text(t, "data.thumbnail_state"); got != want {
		t.Errorf("thumbnail_state = %q; want %q", got, want)
	}
}

func TestThumbnailState(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p, admin, visitor := f.member(t, database.RoleUser), f.admin(t), f.visitor(t)
		ids := []string{}
		for _, file := range []struct {
			name  string
			data  []byte
			state string
		}{
			{"photo.jpg", photo(t), "pending"},
			{"cut.jpg", photo(t)[:200], "pending"}, // nothing can read it
			{"a.txt", []byte("hello"), "none"},
		} {
			answer := p.started(t, file.name, file.data, nil).complete(t).must(t, http.StatusCreated)
			answer.wantState(t, file.state)
			ids = append(ids, answer.text(t, "data.id"))
		}
		album := p.album(t, "Photos", "", stored{id: ids[0]}, stored{id: ids[1]})
		check := func(states ...string) {
			t.Helper()
			want := map[any]any{}
			for i, id := range ids {
				want[id] = states[i]
				visitor.describe(t, id).wantState(t, states[i])
				p.call(t, "PATCH", "/v1/files/"+id, object{"name": "renamed"}).must(t, http.StatusOK).wantState(t, states[i])
			}
			p.call(t, "GET", "/v1/me/files", nil).must(t, http.StatusOK).wantStates(t, "data", want)
			admin.call(t, "GET", "/v1/admin/files", nil).must(t, http.StatusOK).wantStates(t, "data", want)
			delete(want, ids[2])
			visitor.openAlbum(t, album, "").must(t, http.StatusOK).wantStates(t, "data.files", want)
		}
		check("pending", "pending", "none")
		f.services.Thumbnails.MakeAll(t.Context())
		check("ready", "none", "none")

		// A visitor still opens the files while the database is down.
		late := p.upload(t, "photo.jpg", photo(t), nil)
		visitor.describe(t, late.id).wantState(t, "pending")
		if err := f.db().Close(); err != nil {
			t.Fatal(err)
		}
		visitor.describe(t, late.id).wantState(t, "none")
		visitor.describe(t, ids[0]).wantState(t, "ready")
	})
}

func TestPrivateThumbnail(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p, visitor := f.member(t, database.RoleUser), f.visitor(t)
		file := p.upload(t, "photo.jpg", photo(t), object{"visibility": "private", "password": "file password"})
		if url := visitor.unlock(t, file.id, "file password").must(t, http.StatusOK).thumbnail(t); url != "" {
			t.Errorf("thumbnail_url = %q before the work; want null", url)
		}
		visitor.describe(t, file.id).wantState(t, "pending")
		early := visitor.open(t, file.id)
		f.services.Thumbnails.MakeAll(t.Context())
		visitor.wantThumbnail(t, early+"&thumbnail=1") // the token came before the thumbnail
		direct := filesURL + "/" + file.id + ".jpg?thumbnail=1"
		described := visitor.describe(t, file.id)
		described.wantState(t, "ready")
		if url := described.thumbnail(t); url != "" {
			t.Errorf("thumbnail_url = %q without the password; want null", url)
		}
		if answer := visitor.download(t, direct).must(t, http.StatusFound); answer.header.Get("Location") != file.url {
			t.Errorf("Location = %q; want the page of the file", answer.header.Get("Location"))
		}
		visitor.download(t, direct+"&token=x").must(t, http.StatusUnauthorized)

		address := visitor.unlock(t, file.id, "file password").must(t, http.StatusOK).thumbnail(t)
		if answer := visitor.wantThumbnail(t, address); answer.header.Get("Cache-Control") != "private, no-store" {
			t.Errorf("Cache-Control = %q; want private, no-store", answer.header.Get("Cache-Control"))
		}
		f.visitor(t).download(t, address).must(t, http.StatusUnauthorized) // another IP address

		// The thumbnail follows the visibility of its file.
		p.removePassword(t, file.id, "file password").must(t, http.StatusOK)
		if url := visitor.describe(t, file.id).thumbnail(t); url != direct {
			t.Errorf("thumbnail_url of the public file = %q; want %q", url, direct)
		}
		visitor.wantThumbnail(t, direct)
		p.addPassword(t, file.id, "another password").must(t, http.StatusOK)
		visitor.download(t, direct).must(t, http.StatusFound)
		visitor.download(t, address).must(t, http.StatusUnauthorized)

		p.call(t, "DELETE", "/v1/files/"+file.id, nil).must(t, http.StatusOK)
		if count := f.objects(t); count != 0 {
			t.Errorf("the storages have %d objects; want none", count)
		}
	})
}
