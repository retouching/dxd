//go:build integration

package server_test

import (
	"bytes"
	"image"
	"image/jpeg"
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

func TestPrivateThumbnail(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p, visitor := f.member(t, database.RoleUser), f.visitor(t)
		file := p.upload(t, "photo.jpg", photo(t), object{"visibility": "private", "password": "file password"})
		if url := visitor.unlock(t, file.id, "file password").must(t, http.StatusOK).thumbnail(t); url != "" {
			t.Errorf("thumbnail_url = %q before the work; want null", url)
		}
		f.services.Thumbnails.MakeAll(t.Context())
		direct := filesURL + "/" + file.id + ".jpg?thumbnail=1"
		if url := visitor.describe(t, file.id).thumbnail(t); url != "" {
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
