//go:build integration

package server_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/internal/album"
	"github.com/retouching/dxd.moe/internal/database"
)

const (
	albumPassword = "album password"
	pngStart      = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"
)

// picture uploads a public image. Extra values can make it private or permanent.
func (p *person) picture(t testing.TB, name string, extra object) stored {
	t.Helper()
	return p.upload(t, name, []byte(pngStart+name), extra)
}

// album creates an album with these files. Without a password, it is public.
func (p *person) album(t testing.TB, name, password string, files ...stored) string {
	t.Helper()
	body := object{"name": name, "visibility": "public"}
	if password != "" {
		body = object{"name": name, "visibility": "private", "password": password}
	}
	id := p.call(t, "POST", "/v1/albums", body).must(t, http.StatusCreated).text(t, "data.id")
	if len(files) > 0 {
		p.addToAlbum(t, id, files...).must(t, http.StatusOK)
	}
	return id
}

func (p *person) addToAlbum(t testing.TB, id string, files ...stored) *reply {
	t.Helper()
	ids := []string{}
	for _, file := range files {
		ids = append(ids, file.id)
	}
	return p.call(t, "POST", "/v1/albums/"+id+"/files", object{"files": ids})
}

// openAlbum reads an album as a visitor, with an album token or without one.
func (p *person) openAlbum(t testing.TB, id, token string) *reply {
	t.Helper()
	return p.callWith(t, token, "GET", "/v1/albums/"+id, nil)
}

func (p *person) unlockAlbum(t testing.TB, id, password string) *reply {
	t.Helper()
	return p.callWith(t, "", "POST", "/v1/albums/"+id+"/token", object{"password": password})
}

// names returns the names of the objects in a list, in their order.
func (r *reply) names(t testing.TB, path string) []string {
	t.Helper()
	list, ok := r.get(t, path).([]any)
	if !ok {
		t.Fatalf("answer %s has no list %s", r.body, path)
	}
	names := []string{}
	for _, item := range list {
		values, _ := item.(map[string]any)
		name, _ := values["name"].(string)
		names = append(names, name)
	}
	return names
}

func (r *reply) wantNames(t testing.TB, path string, want ...string) {
	t.Helper()
	if got := r.names(t, path); !slices.Equal(got, want) {
		t.Errorf("%s has the names %q; want %q", path, got, want)
	}
}

func TestPublicAlbum(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p, other, reader := f.member(t, database.RoleUser), f.member(t, database.RoleUser), f.visitor(t)
		first, second := p.picture(t, "1.png", nil), p.picture(t, "2.png", nil)
		private := p.picture(t, "private.png", object{"visibility": "private", "password": "file password"})
		id := p.album(t, "Été / plage", "", second, private, first)

		opened := reader.openAlbum(t, id, "").must(t, http.StatusOK)
		opened.wantNames(t, "data.files", "2.png", "private.png", "1.png")
		if opened.text(t, "data.name") != "Été / plage" || opened.text(t, "data.visibility") != "public" || opened.number(t, "data.file_count") != 3 ||
			opened.text(t, "data.url") != siteURL+"/album#"+id || opened.number(t, "meta.total") != 3 {
			t.Errorf("album = %s; want its name, its link and 3 files", opened.body)
		}
		for _, secret := range []string{p.id, p.name, "account"} {
			if strings.Contains(string(opened.body), secret) {
				t.Errorf("album = %s; want nothing about its owner", opened.body)
			}
		}

		// The album does not open the private file, which keeps its own password.
		reader.download(t, first.url).must(t, http.StatusOK)
		reader.download(t, private.url).must(t, http.StatusUnauthorized)
		reader.unlock(t, private.url+"/token", "file password").must(t, http.StatusOK)

		page := reader.call(t, "GET", "/v1/albums/"+id+"?page=2&per_page=2", nil).must(t, http.StatusOK)
		page.wantNames(t, "data.files", "1.png")
		if page.number(t, "meta.total") != 3 || page.number(t, "meta.page") != 2 {
			t.Errorf("meta = %v; want page 2 of 3 files", page.get(t, "meta"))
		}
		reader.call(t, "GET", "/v1/albums/"+id+"?page=0", nil).want(t, 422, "validation_failed")
		reader.unlockAlbum(t, id, albumPassword).want(t, http.StatusNotFound, "not_found")
		for _, unknown := range []string{"aaaaaaaaaa", "a", "%00aaaaaaaaa"} {
			reader.openAlbum(t, unknown, "").want(t, http.StatusNotFound, "not_found")
			reader.unlockAlbum(t, unknown, albumPassword).want(t, http.StatusNotFound, "not_found")
		}

		// Only its owner changes it.
		theirs := other.picture(t, "theirs.png", nil)
		other.call(t, "GET", "/v1/me/albums/"+id, nil).want(t, http.StatusNotFound, "not_found")
		other.call(t, "PATCH", "/v1/albums/"+id, object{"name": "Mine"}).want(t, http.StatusNotFound, "not_found")
		other.call(t, "DELETE", "/v1/albums/"+id, nil).want(t, http.StatusNotFound, "not_found")
		other.call(t, "DELETE", "/v1/albums/"+id+"/files/"+first.id, nil).want(t, http.StatusNotFound, "not_found")
		other.addToAlbum(t, id, theirs).want(t, http.StatusNotFound, "not_found")
		p.addToAlbum(t, id, theirs).want(t, http.StatusNotFound, "not_found")
		reader.openAlbum(t, id, "").wantNames(t, "data.files", "2.png", "private.png", "1.png")
	})
}

func TestPrivateAlbum(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p, reader := f.member(t, database.RoleUser), f.visitor(t)
		file := p.picture(t, "1.png", nil)
		id, public := p.album(t, "Private", albumPassword, file), p.album(t, "Public", "", file)

		refused := reader.openAlbum(t, id, "")
		refused.want(t, http.StatusUnauthorized, "album_password_required")
		if refused.header.Get("WWW-Authenticate") == "" || strings.Contains(string(refused.body), "Private") {
			t.Errorf("answer = %v %s; want WWW-Authenticate and nothing about the album", refused.header, refused.body)
		}
		reader.unlockAlbum(t, id, "wrong password").want(t, http.StatusForbidden, "album_password_wrong")
		granted := reader.unlockAlbum(t, id, albumPassword).must(t, http.StatusOK)
		token := granted.text(t, "data.token")
		if got, want := granted.number(t, "data.expires_at"), f.now().Add(album.TokenLifetime).Unix(); got != want {
			t.Errorf("expires_at = %d; want %d", got, want)
		}
		opened := reader.openAlbum(t, id, token).must(t, http.StatusOK)
		opened.wantNames(t, "data.files", "1.png")
		if opened.text(t, "data.visibility") != "private" {
			t.Errorf("album = %s; want a private one", opened.body)
		}
		reader.download(t, file.url).must(t, http.StatusOK) // the password protects the list only

		// The token opens this album only, and nothing else.
		second := p.album(t, "Second", albumPassword)
		reader.openAlbum(t, second, token).want(t, http.StatusUnauthorized, "album_password_required")
		reader.callWith(t, token, "GET", "/v1/me", nil).want(t, http.StatusUnauthorized, "unauthenticated")
		p.openAlbum(t, id, p.token).want(t, http.StatusUnauthorized, "album_password_required")
		p.call(t, "GET", "/v1/me/albums/"+id, nil).must(t, http.StatusOK).wantNames(t, "data.files", "1.png")

		// A rename keeps the token. Another password stops it, even the same one again.
		change := func(id string, body object) *reply {
			return p.call(t, "PATCH", "/v1/albums/"+id, body).must(t, http.StatusOK)
		}
		if renamed := change(id, object{"name": "Renamed"}); renamed.text(t, "data.name") != "Renamed" || renamed.text(t, "data.visibility") != "private" {
			t.Errorf("album = %s; want the new name and the same visibility", renamed.body)
		}
		reader.openAlbum(t, id, token).must(t, http.StatusOK)
		change(id, object{"password": albumPassword})
		reader.openAlbum(t, id, token).want(t, http.StatusUnauthorized, "album_password_required")
		change(id, object{"password": "another password"})
		reader.unlockAlbum(t, id, albumPassword).want(t, http.StatusForbidden, "album_password_wrong")
		token = reader.unlockAlbum(t, id, "another password").must(t, http.StatusOK).text(t, "data.token")
		f.advance(album.TokenLifetime - time.Second)
		reader.openAlbum(t, id, token).must(t, http.StatusOK)
		f.advance(time.Second)
		reader.openAlbum(t, id, token).want(t, http.StatusUnauthorized, "album_password_required")
		p.login(t)

		if opened := change(id, object{"password": nil}); opened.text(t, "data.visibility") != "public" || opened.text(t, "data.name") != "Renamed" {
			t.Errorf("album = %s; want a public one with the same name", opened.body)
		}
		reader.openAlbum(t, id, "").must(t, http.StatusOK)
		if locked := change(public, object{"password": albumPassword}); locked.text(t, "data.visibility") != "private" {
			t.Errorf("album = %s; want a private one", locked.body)
		}
		reader.openAlbum(t, public, "").want(t, http.StatusUnauthorized, "album_password_required")
	})
}

func TestAlbumPasswordLimits(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p, reader := f.member(t, database.RoleUser), f.visitor(t)
		id := p.album(t, "Private", albumPassword)
		_, tokens := p.hidden(t, []byte("hello"))
		for range 5 {
			reader.unlockAlbum(t, id, "wrong password").want(t, http.StatusForbidden, "album_password_wrong")
			reader.unlock(t, tokens, "wrong password").want(t, http.StatusForbidden, "file_password_wrong")
		}
		reader.unlockAlbum(t, id, albumPassword).want(t, http.StatusTooManyRequests, "rate_limited")
		reader.unlock(t, tokens, "file password").want(t, http.StatusTooManyRequests, "rate_limited") // the same counter
		f.visitor(t).unlockAlbum(t, id, albumPassword).must(t, http.StatusOK)
		f.advance(15 * time.Minute)
		reader.unlockAlbum(t, id, albumPassword).must(t, http.StatusOK)
	})
}

func TestAlbumRules(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p := f.member(t, database.RoleUser)
		for _, body := range []object{
			{"visibility": "public"},
			{"name": "", "visibility": "public"},
			{"name": strings.Repeat("a", 101), "visibility": "public"},
			{"name": "a\nb", "visibility": "public"},
			{"name": "a"},
			{"name": "a", "visibility": "hidden"},
			{"name": "a", "visibility": "public", "password": albumPassword},
			{"name": "a", "visibility": "private"},
			{"name": "a", "visibility": "private", "password": "short"},
			{"name": "a", "visibility": "public", "files": []string{}},
		} {
			p.call(t, "POST", "/v1/albums", body).want(t, 422, "validation_failed")
		}
		id := p.album(t, "Album", "")
		for _, body := range []object{{"name": ""}, {"password": "short"}, {"visibility": "public"}} {
			p.call(t, "PATCH", "/v1/albums/"+id, body).want(t, 422, "validation_failed")
		}
		if same := p.call(t, "PATCH", "/v1/albums/"+id, object{}).must(t, http.StatusOK); same.text(t, "data.name") != "Album" {
			t.Errorf("album = %s after an empty change; want the same name", same.body)
		}

		picture, text := p.picture(t, "1.png", nil), p.upload(t, "a.txt", []byte("hello"), nil)
		add := func(ids ...string) *reply { return p.call(t, "POST", "/v1/albums/"+id+"/files", object{"files": ids}) }
		add().want(t, 422, "validation_failed")
		add(slices.Repeat([]string{picture.id}, 101)...).want(t, 422, "validation_failed")
		add(picture.id, text.id).want(t, 422, "file_not_media")
		add(picture.id, "aaaaaaaaaa").want(t, http.StatusNotFound, "not_found")
		add(picture.id, "\x00").want(t, http.StatusNotFound, "not_found")
		p.addToAlbum(t, "aaaaaaaaaa", picture).want(t, http.StatusNotFound, "not_found")
		if got := p.call(t, "GET", "/v1/me/albums/"+id, nil).number(t, "data.file_count"); got != 0 {
			t.Errorf("file_count = %d after refused files; want 0", got)
		}
		if got := add(picture.id, picture.id).must(t, http.StatusOK).number(t, "data.file_count"); got != 1 {
			t.Errorf("file_count = %d after the same file twice; want 1", got)
		}

		values := []string{}
		for i := range album.MaxFiles - 1 {
			values = append(values, fmt.Sprintf("('%010d', 'main', '%s', 'x.png', 'png', 'image/png', 'image', 1, 0, FALSE, FALSE)", i, p.id))
		}
		f.execute(t, "INSERT INTO files (id, storage, account_id, name, extension, type, category, size, uploaded_at, private, meta_outdated) VALUES "+strings.Join(values, ", "),
			"INSERT INTO album_files (album_id, file_id, position) SELECT '"+id+"', id, 5 FROM files WHERE uploaded_at = 0")
		add(picture.id).must(t, http.StatusOK)
		p.addToAlbum(t, id, p.picture(t, "2.png", nil)).want(t, http.StatusConflict, "album_full")

		values = values[:0]
		for i := range album.MaxAlbums - 1 {
			values = append(values, fmt.Sprintf("('%010d', '%s', 'Album', 0)", i, p.id))
		}
		f.execute(t, "INSERT INTO albums (id, account_id, name, created_at) VALUES "+strings.Join(values, ", "))
		p.call(t, "POST", "/v1/albums", object{"name": "a", "visibility": "public"}).want(t, http.StatusConflict, "too_many_albums")
		f.member(t, database.RoleUser).album(t, "Album", "")
	})
}

// TestAlbumsFollowTheirFiles checks that files leave the albums when they end, and that albums leave with their account.
func TestAlbumsFollowTheirFiles(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p, admin, reader := f.member(t, database.RoleUser), f.admin(t), f.visitor(t)
		short, long := p.picture(t, "short.png", nil), p.picture(t, "long.png", object{"duration": 30 * 86400})
		deleted, removed := p.picture(t, "deleted.png", nil), p.picture(t, "removed.png", object{"duration": 30 * 86400})
		id := p.album(t, "First", "", short, long, deleted, removed)
		f.advance(time.Second)
		second := p.album(t, "Second", albumPassword, long)

		mine := p.call(t, "GET", "/v1/me/albums", nil).must(t, http.StatusOK)
		mine.wantNames(t, "data", "Second", "First")
		if mine.number(t, "meta.total") != 2 {
			t.Errorf("meta = %v; want 2 albums", mine.get(t, "meta"))
		}
		p.call(t, "DELETE", "/v1/files/"+deleted.id, nil).must(t, http.StatusNoContent)
		p.call(t, "DELETE", "/v1/albums/"+id+"/files/"+removed.id, nil).must(t, http.StatusNoContent)
		p.call(t, "DELETE", "/v1/albums/"+id+"/files/"+removed.id, nil).want(t, http.StatusNotFound, "not_found")
		reader.openAlbum(t, id, "").wantNames(t, "data.files", "short.png", "long.png")
		reader.download(t, removed.url).must(t, http.StatusOK)

		p.call(t, "PATCH", "/v1/files/"+long.id, object{"name": "renamed.png"}).must(t, http.StatusOK)
		p.addPassword(t, long.id, "file password").must(t, http.StatusOK)
		f.advance(24 * time.Hour) // the short file expires before the background work removes it
		left := reader.openAlbum(t, id, "").must(t, http.StatusOK)
		left.wantNames(t, "data.files", "renamed.png")
		files, _ := left.get(t, "data.files").([]any)
		if file, _ := files[0].(map[string]any); file["visibility"] != "private" || left.number(t, "data.file_count") != 1 {
			t.Errorf("album = %s; want one private file", left.body)
		}

		p.login(t)
		admin.login(t)
		all := admin.call(t, "GET", "/v1/admin/albums", nil).must(t, http.StatusOK)
		all.wantNames(t, "data", "Second", "First")
		albums, _ := all.get(t, "data").([]any)
		values, _ := albums[0].(map[string]any)
		if owner, _ := values["account"].(map[string]any); owner["id"] != p.id || owner["username"] != p.name || values["visibility"] != "private" {
			t.Errorf("album = %v; want a private one with its owner", albums[0])
		}
		admin.call(t, "DELETE", "/v1/admin/albums/"+second, nil).must(t, http.StatusNoContent)
		admin.call(t, "DELETE", "/v1/admin/albums/"+second, nil).want(t, http.StatusNotFound, "not_found")

		p.sudo(t).call(t, "DELETE", "/v1/me/files", nil).must(t, http.StatusNoContent)
		reader.openAlbum(t, id, "").must(t, http.StatusOK).wantNames(t, "data.files")
		third := p.album(t, "Third", "")
		p.call(t, "DELETE", "/v1/albums/"+third, nil).must(t, http.StatusNoContent)
		reader.openAlbum(t, third, "").want(t, http.StatusNotFound, "not_found")

		p.call(t, "DELETE", "/v1/me", nil).must(t, http.StatusNoContent)
		reader.openAlbum(t, id, "").want(t, http.StatusNotFound, "not_found")
	})
}
