//go:build integration

package server_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/internal/database"
)

// hidden sends a private file.
func (p *person) hidden(t *testing.T, data []byte) stored {
	t.Helper()
	return p.upload(t, "private.txt", data, object{"visibility": "private", "password": "file password", "duration": 7 * oneDay})
}

// unlock asks for a download token.
func (p *person) unlock(t testing.TB, id, password string) *reply {
	t.Helper()
	return p.callWith(t, "", "POST", "/v1/files/"+id+"/token", object{"password": password})
}

// open returns the address of the content of a private file, with a new token.
func (p *person) open(t testing.TB, id string) string {
	t.Helper()
	return p.unlock(t, id, "file password").must(t, http.StatusOK).text(t, "data.url")
}

// wantLocked checks that the address of the content of a private file leads to its page.
func (p *person) wantLocked(t testing.TB, id, extension string) {
	t.Helper()
	url := filesURL + "/" + id + "." + extension
	answer := p.download(t, url)
	if place := answer.header.Get("Location"); answer.status != http.StatusFound || place != privateURL+"/"+id || answer.header.Get("Cache-Control") != "no-store" {
		t.Errorf("GET %s = %d to %q, Cache-Control %q; want the page of the file, without a cache", url, answer.status, place, answer.header.Get("Cache-Control"))
	}
	if len(answer.body) > 0 || answer.header.Get("Content-Type") != "" {
		t.Errorf("GET %s = %s %q; want a redirect without a content", url, answer.header.Get("Content-Type"), answer.body)
	}
}

func TestPrivateFile(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		data := randomBytes(200_000)
		file := f.anonymous(t).hidden(t, data)
		reader := f.visitor(t)
		if file.url != privateURL+"/"+file.id {
			t.Errorf("url = %q; want the page of the file", file.url)
		}
		if page := reader.download(t, file.url).must(t, http.StatusOK); page.header.Get("Content-Type") != "text/html; charset=utf-8" {
			t.Errorf("Content-Type of the page = %q; want HTML", page.header.Get("Content-Type"))
		}
		reader.wantLocked(t, file.id, "txt")

		reader.unlock(t, file.id, "wrong password").want(t, http.StatusForbidden, "file_password_wrong")
		answer := reader.unlock(t, file.id, "file password").must(t, http.StatusOK)
		token, address := answer.text(t, "data.token"), answer.text(t, "data.url")
		if address != filesURL+"/"+file.id+".txt?token="+token || answer.number(t, "data.expires_at") != f.seconds.Load()+5*60 {
			t.Errorf("answer = %s; want the address with the token, and an end in 5 minutes", answer.body)
		}
		got := reader.download(t, address).must(t, http.StatusOK)
		if !bytes.Equal(got.body, data) {
			t.Error("the downloaded file is not the uploaded one")
		}
		if got.header.Get("Cache-Control") != "private, no-store" {
			t.Errorf("Cache-Control = %q; want private, no-store", got.header.Get("Cache-Control"))
		}

		// The token works for this address and this file only.
		refused := f.visitor(t).download(t, address).want(t, http.StatusUnauthorized, "file_token_invalid")
		if refused.header.Get("WWW-Authenticate") != `Bearer error="invalid_token"` || refused.header.Get("Cache-Control") != "no-store" {
			t.Errorf("headers = %v with a refused token; want invalid_token and no cache", refused.header)
		}
		if page := refused.text(t, "error.data.page"); page != file.url {
			t.Errorf("page = %q with a refused token; want %q", page, file.url)
		}
		other := f.anonymous(t).hidden(t, data)
		reader.download(t, filesURL+"/"+other.id+".txt?token="+token).want(t, http.StatusUnauthorized, "file_token_invalid")

		// It lives as long as it is used, up to 6 hours. The memory cache follows the real clock, so only its end is checked here.
		f.advance(6*time.Hour + time.Second)
		reader.download(t, address).want(t, http.StatusUnauthorized, "file_token_invalid")

		public := f.anonymous(t).upload(t, "a.txt", []byte("hello"), nil)
		reader.unlock(t, public.id, "file password").want(t, http.StatusNotFound, "not_found")
		reader.unlock(t, "aaaaaaaaaa", "file password").want(t, http.StatusNotFound, "not_found")
	})
}

func TestFileInfo(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p, reader := f.member(t, database.RoleUser), f.visitor(t)
		private := p.hidden(t, []byte("private"))
		public := p.upload(t, "Été.txt", []byte("hello"), object{"duration": nil})
		// The owner reads the database, and everyone else the meta object. Both say the same.
		owned, _ := p.call(t, "GET", "/v1/me/files", nil).must(t, http.StatusOK).get(t, "data").([]any)
		for _, file := range []stored{public, private} {
			answer := reader.call(t, "GET", "/v1/files/"+file.id, nil).must(t, http.StatusOK)
			got := answer.get(t, "data")
			if !slices.ContainsFunc(owned, func(listed any) bool { return reflect.DeepEqual(got, listed) }) {
				t.Errorf("file = %v; want the one of the list, %v", got, owned)
			}
			if answer.text(t, "data.url") != file.url {
				t.Errorf("url = %q; want %q", answer.text(t, "data.url"), file.url)
			}
		}
		for _, id := range []string{"aaaaaaaaaa", "short", public.id + ".txt"} {
			reader.call(t, "GET", "/v1/files/"+id, nil).want(t, http.StatusNotFound, "not_found")
		}
		f.advance(7*oneDay*time.Second + time.Second)
		reader.call(t, "GET", "/v1/files/"+private.id, nil).want(t, http.StatusNotFound, "not_found")
		reader.call(t, "GET", "/v1/files/"+public.id, nil).must(t, http.StatusOK)
	})
}

func TestWrongFilePasswords(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		file := f.anonymous(t).hidden(t, []byte("hello"))
		reader := f.visitor(t)
		for range 10 {
			reader.unlock(t, file.id, "wrong password").want(t, http.StatusForbidden, "file_password_wrong")
		}
		blocked := reader.unlock(t, file.id, "file password")
		blocked.want(t, http.StatusTooManyRequests, "rate_limited")
		if blocked.header.Get("Retry-After") == "" {
			t.Error("no Retry-After header on a 429")
		}
		f.visitor(t).unlock(t, file.id, "file password").must(t, http.StatusOK)
	})
}

func TestDownloadHeaders(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p, reader := f.member(t, database.RoleUser), f.visitor(t)
		file := p.upload(t, "notes.txt", []byte("0123456789"), nil)
		got := reader.download(t, file.url).must(t, http.StatusOK)
		for name, want := range map[string]string{
			"Content-Type": "text/plain; charset=utf-8", "Content-Disposition": "inline; filename=notes.txt", "Content-Security-Policy": "sandbox",
			"X-Content-Type-Options": "nosniff", "Cache-Control": "no-cache", "Accept-Ranges": "bytes", "Content-Length": "10",
		} {
			if value := got.header.Get(name); value != want {
				t.Errorf("%s = %q; want %q", name, value, want)
			}
		}
		if got.header.Get("Set-Cookie") != "" {
			t.Error("a download sets a cookie")
		}
		if saved := reader.download(t, file.url+"?download=1").header.Get("Content-Disposition"); saved != "attachment; filename=notes.txt" {
			t.Errorf("Content-Disposition = %q; want an attachment", saved)
		}

		request := newRequest(t, "GET", file.url, http.NoBody)
		request.Header.Set("Range", "bytes=2-4")
		partial := reader.send(t, request).must(t, http.StatusPartialContent)
		if string(partial.body) != "234" || partial.header.Get("Content-Range") != "bytes 2-4/10" {
			t.Errorf("range = %q, %q; want 234", partial.body, partial.header.Get("Content-Range"))
		}
		request = newRequest(t, "GET", file.url, http.NoBody)
		request.Header.Set("If-None-Match", got.header.Get("ETag"))
		reader.send(t, request).must(t, http.StatusNotModified)
		if head := reader.send(t, newRequest(t, "HEAD", file.url, http.NoBody)).must(t, http.StatusOK); head.header.Get("Content-Length") != "10" {
			t.Errorf("Content-Length of HEAD = %q; want 10", head.header.Get("Content-Length"))
		}
		if answer := reader.send(t, newRequest(t, "DELETE", file.url, http.NoBody)); answer.status != http.StatusMethodNotAllowed || answer.header.Get("Allow") != "GET, HEAD" {
			t.Errorf("DELETE = %d, Allow %q; want 405 with GET, HEAD", answer.status, answer.header.Get("Allow"))
		}

		// A page never runs on the address of the files.
		page := p.upload(t, "page.html", []byte("<!DOCTYPE html><script>alert(1)</script>"), nil)
		if kind := reader.download(t, page.url).header.Get("Content-Type"); kind != "text/plain; charset=utf-8" {
			t.Errorf("Content-Type of an HTML page = %q; want text/plain", kind)
		}

		// Browsers show texts and images, and download the rest.
		for name, want := range map[string]struct {
			kind, disposition string
			inline            bool
		}{
			"table.csv": {"text/plain; charset=utf-8", "inline", true}, "data.json": {"text/plain; charset=utf-8", "inline", true}, "photo.avif": {"image/avif", "inline", true},
			"clip.mp4": {"video/mp4", "attachment", false}, "song.mp3": {"audio/mpeg", "attachment", false}, "data.bin": {"application/octet-stream", "attachment", false},
		} {
			content := []byte("\x01\x02\x03\x04\xff\xfe\x00\x00\x9c") // the extension gives the type
			switch name {
			case "table.csv":
				content = []byte("a,b\n1,2\n3,4\n")
			case "data.json":
				content = []byte(`{"a": 1}`)
			}
			file := p.upload(t, name, content, nil)
			header := reader.download(t, file.url).must(t, http.StatusOK).header
			if header.Get("Content-Type") != want.kind || header.Get("Content-Disposition") != want.disposition+"; filename="+name {
				t.Errorf("headers of %s = %q, %q; want %q, %s", name, header.Get("Content-Type"), header.Get("Content-Disposition"), want.kind, want.disposition)
			}
			if inline := reader.call(t, "GET", "/v1/files/"+file.id, nil).must(t, http.StatusOK).get(t, "data.inline"); inline != want.inline {
				t.Errorf("inline of %s = %v; want %t", name, inline, want.inline)
			}
		}
		for _, path := range []string{
			"/", "/" + file.id, "/" + file.id + ".png", "/" + file.id + ".", "/" + file.id + ".txt/", "/x/" + file.id + ".txt", "/../" + file.id + ".txt",
			"/" + strings.ToUpper(file.id) + ".txt", "/" + file.id + ".meta", "/aaaaaaaaaa.txt", "/" + file.id + ".txt/token",
		} {
			if answer := reader.download(t, filesURL+path); answer.status != http.StatusNotFound {
				t.Errorf("GET %s = %d; want 404", path, answer.status)
			}
		}
	})
}

func TestDownloadsWorkWithoutTheDatabase(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		public := f.anonymous(t).upload(t, "a.txt", []byte("public"), nil)
		private := f.anonymous(t).hidden(t, []byte("private"))
		if err := f.db().Close(); err != nil {
			t.Fatal(err)
		}
		reader := f.visitor(t)
		if got := reader.download(t, public.url).must(t, http.StatusOK); string(got.body) != "public" {
			t.Errorf("body = %q; want public", got.body)
		}
		for _, id := range []string{public.id, private.id} {
			reader.call(t, "GET", "/v1/files/"+id, nil).must(t, http.StatusOK)
		}
		reader.wantLocked(t, private.id, "txt")
		if got := reader.download(t, reader.open(t, private.id)).must(t, http.StatusOK); string(got.body) != "private" {
			t.Errorf("body = %q; want private", got.body)
		}
		reader.call(t, "GET", "/health", nil).must(t, http.StatusOK)
	})
}

func TestCutDownload(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		file := f.member(t, database.RoleUser).upload(t, "a.bin", randomBytes(partSize), nil)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		request := newRequest(t, "GET", file.url, http.NoBody).WithContext(ctx)
		request.URL.Scheme = "http"
		response, err := f.client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.CopyN(io.Discard, response.Body, 1000); err != nil {
			t.Fatal(err)
		}
		cancel()
		_ = response.Body.Close()
		// The server is still fine, and stop checks that no file stays open.
		f.visitor(t).download(t, file.url).must(t, http.StatusOK)
	})
}
