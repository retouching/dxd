//go:build integration

package server_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/internal/database"
)

// hidden sends a private file and returns the address of its tokens too.
func (p *person) hidden(t *testing.T, data []byte) (file stored, tokens string) {
	t.Helper()
	file = p.upload(t, "private.txt", data, object{"visibility": "private", "password": "file password", "duration": 7 * oneDay})
	return file, file.url + "/token"
}

func (p *person) unlock(t testing.TB, url, password string) *reply {
	t.Helper()
	request := newRequest(t, "POST", url, strings.NewReader(`{"password": "`+password+`"}`))
	request.Header.Set("Content-Type", "application/json")
	return p.send(t, request)
}

func TestPrivateFile(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		data := randomBytes(200_000)
		file, tokens := f.anonymous(t).hidden(t, data)
		reader := f.visitor(t)

		locked := reader.download(t, file.url).must(t, http.StatusUnauthorized)
		if text := strings.TrimSpace(string(locked.body)); text != "This file needs a password" {
			t.Errorf("answer = %q; want only the reason", text)
		}
		if locked.header.Get("WWW-Authenticate") != "Bearer" || locked.header.Get("Cache-Control") != "no-store" {
			t.Errorf("headers = %v; want WWW-Authenticate and no cache", locked.header)
		}

		reader.unlock(t, tokens, "wrong password").want(t, http.StatusForbidden, "file_password_wrong")
		token := reader.unlock(t, tokens, "file password").must(t, http.StatusOK).text(t, "data.token")
		address := file.url + "?token=" + token
		got := reader.download(t, address).must(t, http.StatusOK)
		if !bytes.Equal(got.body, data) {
			t.Error("the downloaded file is not the uploaded one")
		}
		if got.header.Get("Cache-Control") != "private, no-store" {
			t.Errorf("Cache-Control = %q; want private, no-store", got.header.Get("Cache-Control"))
		}

		// The token works for this address and this file only.
		refused := f.visitor(t).download(t, address).must(t, http.StatusUnauthorized)
		if challenge := refused.header.Get("WWW-Authenticate"); challenge != `Bearer error="invalid_token"` {
			t.Errorf("WWW-Authenticate = %q with a refused token; want invalid_token", challenge)
		}
		other, _ := f.anonymous(t).hidden(t, data)
		reader.download(t, other.url+"?token="+token).must(t, http.StatusUnauthorized)

		// It lives as long as it is used, up to 6 hours. The memory cache follows the real clock, so only its end is checked here.
		f.advance(6*time.Hour + time.Second)
		reader.download(t, address).must(t, http.StatusUnauthorized)

		public := f.anonymous(t).upload(t, "a.txt", []byte("hello"), nil)
		reader.unlock(t, public.url+"/token", "file password").want(t, http.StatusNotFound, "not_found")
		reader.unlock(t, filesURL+"/aaaaaaaaaa.txt/token", "file password").want(t, http.StatusNotFound, "not_found")
	})
}

func TestWrongFilePasswords(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		_, tokens := f.anonymous(t).hidden(t, []byte("hello"))
		reader := f.visitor(t)
		for range 10 {
			reader.unlock(t, tokens, "wrong password").want(t, http.StatusForbidden, "file_password_wrong")
		}
		blocked := reader.unlock(t, tokens, "file password")
		blocked.want(t, http.StatusTooManyRequests, "rate_limited")
		if blocked.header.Get("Retry-After") == "" {
			t.Error("no Retry-After header on a 429")
		}
		f.visitor(t).unlock(t, tokens, "file password").must(t, http.StatusOK)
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
		for _, path := range []string{
			"/", "/" + file.id, "/" + file.id + ".png", "/" + file.id + ".", "/" + file.id + ".txt/", "/x/" + file.id + ".txt", "/../" + file.id + ".txt",
			"/" + strings.ToUpper(file.id) + ".txt", "/" + file.id + ".meta", "/aaaaaaaaaa.txt",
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
		private, tokens := f.anonymous(t).hidden(t, []byte("private"))
		if err := f.db().Close(); err != nil {
			t.Fatal(err)
		}
		reader := f.visitor(t)
		if got := reader.download(t, public.url).must(t, http.StatusOK); string(got.body) != "public" {
			t.Errorf("body = %q; want public", got.body)
		}
		token := reader.unlock(t, tokens, "file password").must(t, http.StatusOK).text(t, "data.token")
		if got := reader.download(t, private.url+"?token="+token).must(t, http.StatusOK); string(got.body) != "private" {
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
