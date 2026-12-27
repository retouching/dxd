//go:build e2e

package e2e

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"slices"
	"testing"
)

const albumPassword = "album password"

// albumFiles returns the IDs of the files of an album.
func (r *reply) albumFiles(t *testing.T) []string {
	t.Helper()
	files, ok := r.data(t)["files"].([]any)
	if !ok {
		t.Fatalf("answer %s has no files", r.body)
	}
	ids := []string{}
	for _, file := range files {
		values, _ := file.(map[string]any)
		id, _ := values["id"].(string)
		ids = append(ids, id)
	}
	return ids
}

func TestAlbum(t *testing.T) {
	t.Parallel()
	each(t, redisAlbum, func(t *testing.T, a *app) {
		a.open(t)
		owner, visitor := a.member(t, "alex"), a.visitor(t, "")
		a.secret(t, albumPassword)
		var picture bytes.Buffer
		if err := png.Encode(&picture, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
			t.Fatal(err)
		}
		first, second := owner.upload(t, "1.png", picture.Bytes(), nil), owner.upload(t, "2.png", picture.Bytes(), nil)
		text := owner.upload(t, "a.txt", []byte("text"), nil)

		// A public album with a file that becomes private.
		album := owner.call(t, "POST", "/albums", object{"name": "Summer", "visibility": "public"}).must(t, http.StatusCreated).text(t, "id")
		owner.call(t, "POST", "/albums/"+album+"/files", object{"files": []string{text.id}}).refused(t, http.StatusUnprocessableEntity, "file_not_media")
		owner.call(t, "POST", "/albums/"+album+"/files", object{"files": []string{second.id, first.id}}).must(t, http.StatusOK)
		owner.call(t, "POST", "/files/"+first.id+"/password", object{"password": filePassword}).must(t, http.StatusOK)
		if got := visitor.call(t, "GET", "/albums/"+album, nil).must(t, http.StatusOK).albumFiles(t); !slices.Equal(got, []string{second.id, first.id}) {
			t.Errorf("album files = %v; want %v", got, []string{second.id, first.id})
		}
		visitor.wantFile(t, second.url, picture.Bytes())
		visitor.get(t, first.url).must(t, http.StatusUnauthorized)
		owner.call(t, "POST", "/files/"+first.id+"/password/remove", object{"password": "wrong password"}).refused(t, http.StatusForbidden, "file_password_wrong")
		owner.call(t, "POST", "/files/"+first.id+"/password/remove", object{"password": filePassword}).must(t, http.StatusOK)
		visitor.wantFile(t, first.url, picture.Bytes())

		// The album becomes private.
		owner.call(t, "PATCH", "/albums/"+album, object{"password": albumPassword}).must(t, http.StatusOK)
		visitor.call(t, "GET", "/albums/"+album, nil).refused(t, http.StatusUnauthorized, "album_password_required")
		visitor.call(t, "POST", "/albums/"+album+"/token", object{"password": "wrong password"}).refused(t, http.StatusForbidden, "album_password_wrong")
		visitor.token = visitor.secret(t, visitor.call(t, "POST", "/albums/"+album+"/token", object{"password": albumPassword}).must(t, http.StatusOK).text(t, "token"))
		if got := visitor.call(t, "GET", "/albums/"+album, nil).must(t, http.StatusOK).albumFiles(t); len(got) != 2 {
			t.Errorf("album files = %v; want 2 files", got)
		}

		owner.call(t, "DELETE", "/albums/"+album, nil).must(t, http.StatusNoContent)
		visitor.call(t, "GET", "/albums/"+album, nil).refused(t, http.StatusNotFound, "not_found")
		visitor.wantFile(t, second.url, picture.Bytes())
	})
}
