//go:build integration

package server_test

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"math"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/site"
	"github.com/retouching/dxd.moe/test/cachetest"
	"github.com/retouching/dxd.moe/test/databasetest"
	"github.com/retouching/dxd.moe/test/waittest"
)

const (
	partSize = 8 * megabyte
	oneDay   = 24 * 60 * 60
)

// sending is an upload that has started.
type sending struct {
	*person

	id    string
	token string
	parts int64
	data  []byte
}

// begin starts an upload of one day. Extra values replace the usual ones.
func (p *person) begin(t testing.TB, name string, data []byte, extra object) *reply {
	t.Helper()
	body := object{"name": name, "size": len(data), "visibility": "public", "duration": oneDay}
	maps.Copy(body, extra)
	return p.call(t, "POST", "/v1/uploads", body)
}

func (p *person) started(t testing.TB, name string, data []byte, extra object) *sending {
	t.Helper()
	answer := p.begin(t, name, data, extra).must(t, http.StatusCreated)
	return &sending{
		person: p, id: answer.text(t, "data.id"), token: answer.text(t, "data.upload_token"), parts: answer.number(t, "data.part_count"), data: data,
	}
}

func (s *sending) part(t testing.TB, number int64) *reply {
	t.Helper()
	data := s.data[(number-1)*partSize : min(number*partSize, int64(len(s.data)))]
	return s.raw(t, number, data)
}

func (s *sending) raw(t testing.TB, number int64, data []byte) *reply {
	t.Helper()
	request := newRequest(t, "PUT", fmt.Sprintf("%s/v1/uploads/%s/parts/%d", apiURL, s.id, number), bytes.NewReader(data))
	request.Header.Set("Authorization", "Bearer "+s.token)
	return s.send(t, request)
}

func (s *sending) with(t testing.TB, method, action string) *reply {
	t.Helper()
	return s.callWith(t, s.token, method, "/v1/uploads/"+s.id+action, nil)
}

func (s *sending) complete(t testing.TB) *reply {
	t.Helper()
	for number := range s.parts {
		s.part(t, number+1).must(t, http.StatusOK)
	}
	return s.with(t, "POST", "/complete")
}

// stored is a file that was uploaded.
type stored struct {
	id, url, deletion string
}

func (p *person) upload(t testing.TB, name string, data []byte, extra object) stored {
	t.Helper()
	answer := p.started(t, name, data, extra).complete(t).must(t, http.StatusCreated)
	file := stored{id: answer.text(t, "data.id"), url: answer.text(t, "data.url")}
	file.deletion, _ = answer.get(t, "data.deletion_url").(string)
	return file
}

func (p *person) download(t testing.TB, url string) *reply {
	t.Helper()
	return p.send(t, newRequest(t, "GET", url, http.NoBody))
}

func randomBytes(size int) []byte {
	data := make([]byte, size)
	_, _ = rand.Read(data)
	return data
}

// objects counts the files of the storages.
func (f *fixture) objects(t testing.TB) int {
	t.Helper()
	count := 0
	for _, folder := range f.folders {
		err := filepath.WalkDir(folder, func(_ string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() {
				count++
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return count
}

func (f *fixture) admin(t *testing.T) *person {
	t.Helper()
	return f.member(t, database.RoleAdmin).login(t).sudo(t)
}

func (p *person) settings(t testing.TB, change object) {
	t.Helper()
	p.call(t, "PATCH", "/v1/admin/settings", change).must(t, http.StatusOK)
}

func TestUploadInParts(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p := f.member(t, database.RoleUser)
		data := randomBytes(2*partSize + 1000)
		upload := p.started(t, "Holiday films.tar.zst", data, object{"duration": nil})
		if upload.parts != 3 {
			t.Fatalf("part_count = %d; want 3", upload.parts)
		}
		// The parts arrive in any order.
		upload.part(t, 3).must(t, http.StatusOK)
		upload.part(t, 1).must(t, http.StatusOK)
		incomplete := upload.with(t, "POST", "/complete")
		incomplete.want(t, http.StatusConflict, "upload_incomplete")
		if missing := fmt.Sprint(incomplete.get(t, "error.data.missing")); missing != "[2]" {
			t.Errorf("missing = %s; want [2]", missing)
		}
		status := upload.with(t, "GET", "").must(t, http.StatusOK)
		if parts := fmt.Sprint(status.get(t, "data.parts")); parts != "[1 3]" {
			t.Errorf("parts = %s; want [1 3]", parts)
		}
		upload.part(t, 1).must(t, http.StatusOK) // sent again
		upload.part(t, 2).must(t, http.StatusOK)
		answer := upload.with(t, "POST", "/complete").must(t, http.StatusCreated)
		url := answer.text(t, "data.url")
		if url != filesURL+"/"+upload.id+".zst" {
			t.Errorf("url = %q; want the ID and the extension", url)
		}
		if answer.get(t, "data.expires_at") != nil || answer.get(t, "data.deletion_url") != nil {
			t.Errorf("file = %s; want no expiry date and no deletion link", answer.body)
		}
		got := f.visitor(t).download(t, url).must(t, http.StatusOK)
		if !bytes.Equal(got.body, data) {
			t.Error("the downloaded file is not the uploaded one")
		}
		// The token stops working once the file is complete.
		upload.with(t, "GET", "").want(t, http.StatusUnauthorized, "upload_refused")
		upload.with(t, "POST", "/complete").want(t, http.StatusUnauthorized, "upload_refused")
		upload.part(t, 1).want(t, http.StatusUnauthorized, "upload_refused")
		if used := p.call(t, "GET", "/v1/me", nil).number(t, "data.storage.used"); used != int64(len(data)) {
			t.Errorf("storage used = %d; want %d", used, len(data))
		}
		if count := f.objects(t); count != 2 {
			t.Errorf("%d objects stored; want a content and a meta object", count)
		}
	})
}

func TestUploadIsNeverWrittenInClear(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p := f.member(t, database.RoleUser)
		marker := []byte("a sentence that must not be on the disk")
		data := bytes.Repeat(marker, 2000)
		p.started(t, "unfinished.txt", data, nil).part(t, 1).must(t, http.StatusOK)
		p.upload(t, "secret-name.txt", data, nil)
		p.shareX(t, p.apiKey(t), "", "shared.txt", data).must(t, http.StatusCreated)
		for _, folder := range f.folders {
			files := os.DirFS(folder)
			err := fs.WalkDir(files, ".", func(path string, entry fs.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return err
				}
				content, err := fs.ReadFile(files, path)
				if bytes.Contains(content, marker) || bytes.Contains(content, []byte("secret-name")) {
					t.Errorf("%s holds plain content", path)
				}
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
		}
	})
}

func TestUploadPartErrors(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p := f.member(t, database.RoleUser)
		upload := p.started(t, "a.bin", randomBytes(100), nil)
		upload.raw(t, 1, randomBytes(99)).want(t, http.StatusUnprocessableEntity, "validation_failed")
		upload.raw(t, 1, randomBytes(101)).want(t, http.StatusUnprocessableEntity, "validation_failed")
		upload.raw(t, 0, upload.data).want(t, http.StatusUnprocessableEntity, "validation_failed")
		upload.raw(t, 2, upload.data).want(t, http.StatusUnprocessableEntity, "validation_failed")
		// The token of an upload works for this upload only.
		other := p.started(t, "b.bin", randomBytes(100), nil)
		other.token = upload.token
		other.part(t, 1).want(t, http.StatusUnauthorized, "upload_refused")
		other.token = p.token
		other.part(t, 1).want(t, http.StatusUnauthorized, "upload_refused")

		upload.with(t, "DELETE", "").must(t, http.StatusOK)
		upload.part(t, 1).want(t, http.StatusUnauthorized, "upload_refused")
	})
}

// TestPartNotOnTheDisk loses a part before it reaches the disk, as a power failure does.
func TestPartNotOnTheDisk(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p := f.member(t, database.RoleUser)
		upload := p.started(t, "a.bin", randomBytes(100), nil)
		f.hook(beforeSync, func(string) error { return errors.New("disk full") })
		upload.part(t, 1).want(t, http.StatusInternalServerError, "internal_error")
		if got := upload.with(t, "GET", "").must(t, http.StatusOK); !bytes.Contains(got.body, []byte(`"parts":[]`)) {
			t.Errorf("upload = %s; want no received part", got.body)
		}
		f.hook(beforeSync, func(string) error { return nil })
		url := upload.complete(t).must(t, http.StatusCreated).text(t, "data.url")
		if got := p.download(t, url).must(t, http.StatusOK); !bytes.Equal(got.body, upload.data) {
			t.Errorf("content = %d bytes that are not the sent ones", len(got.body))
		}
	})
}

func TestPartSentAfterTheEnd(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin := f.admin(t)
		admin.settings(t, object{"blocked_types": []string{"text/html"}})
		p := f.member(t, database.RoleUser)
		upload := p.started(t, "a.txt", bytes.Repeat([]byte("harmless "), 100_000), nil)

		upload.part(t, 1).must(t, http.StatusOK)

		// Another request sends the same part slowly, with other content.
		body, sender := io.Pipe()
		slow := newRequest(t, "PUT", fmt.Sprintf("%s/v1/uploads/%s/parts/1", apiURL, upload.id), body)
		slow.Header.Set("Authorization", "Bearer "+upload.token)
		slow.ContentLength = int64(len(upload.data))
		page := []byte("<!DOCTYPE html>" + strings.Repeat("<p>blocked</p>", 100_000))[:len(upload.data)]
		late := make(chan *reply, 1)
		go func() { late <- p.send(t, slow) }()
		if _, err := sender.Write(page[:10]); err != nil {
			t.Fatal(err)
		}
		// The server forgets the part once this request starts. Later, it would forget the one that complete sends.
		waittest.Until(t, "the start of the slow request", func() bool {
			return bytes.Contains(upload.with(t, "GET", "").must(t, http.StatusOK).body, []byte(`"parts":[]`))
		})

		url := upload.complete(t).must(t, http.StatusCreated).text(t, "data.url")
		_, _ = sender.Write(page[10:]) // the server can refuse before the end
		_ = sender.Close()
		(<-late).want(t, http.StatusUnauthorized, "upload_refused")
		if got := p.download(t, url).must(t, http.StatusOK); !bytes.Equal(got.body, upload.data) {
			t.Errorf("content = %q...; want the content that was checked", got.body[:min(30, len(got.body))])
		}
	})
}

func TestEmptyFile(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		file := f.member(t, database.RoleUser).upload(t, "empty", nil, nil)
		if file.url != filesURL+"/"+file.id {
			t.Errorf("url = %q; want no extension", file.url)
		}
		if got := f.visitor(t).download(t, file.url).must(t, http.StatusOK); len(got.body) != 0 {
			t.Errorf("body = %q; want nothing", got.body)
		}
	})
}

func TestUnfinishedUploadExpires(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		upload := f.member(t, database.RoleUser).started(t, "a.bin", randomBytes(100), nil)
		upload.part(t, 1).must(t, http.StatusOK)
		f.advance(23 * time.Hour)
		upload.with(t, "GET", "").must(t, http.StatusOK)
		f.advance(time.Hour)
		upload.with(t, "GET", "").want(t, http.StatusUnauthorized, "upload_refused")
		f.clean(t)
		if count := f.objects(t); count != 0 {
			t.Errorf("%d objects left; want none", count)
		}
		if used := f.used(t); used != 0 {
			t.Errorf("storage used = %d; want 0", used)
		}
	})
}

// clean deletes what has expired, without waiting for the next run.
func (f *fixture) clean(t testing.TB) {
	t.Helper()
	now := f.now().Unix()
	if err := f.services.Files.DeleteExpired(t.Context(), now); err != nil {
		t.Fatal(err)
	}
	if err := f.services.Uploads.CancelExpired(t.Context(), now); err != nil {
		t.Fatal(err)
	}
	if err := f.services.Accounts.FinishDeletions(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := f.db().DeleteExpired(t.Context(), now); err != nil {
		t.Fatal(err)
	}
}

// used returns the storage used by everyone.
func (f *fixture) used(t testing.TB) int64 {
	t.Helper()
	storages, err := f.db().Storages(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var used int64
	for i := range storages {
		used += storages[i].Used
	}
	return used
}

func TestUploadRules(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin, user := f.admin(t), f.member(t, database.RoleUser)
		admin.settings(t, object{
			"anonymous_max_size": 1000, "user_max_size": 2000, "admin_max_size": nil,
			"anonymous_max_duration": 3 * oneDay, "user_max_duration": 10 * oneDay, "admin_max_duration": 20 * oneDay,
			"blocked_types": []string{".EXE", "text/html"},
		})
		people := map[string]*person{"anonymous": f.anonymous(t), "user": user, "admin": admin}
		cases := []struct {
			who    string
			name   string
			size   int
			extra  object
			status int
			code   string
		}{
			{"anonymous", "a.png", 1000, nil, 201, ""},
			{"anonymous", "a.png", 1001, nil, 413, "file_too_large"},
			{"anonymous", "a.png", 10, object{"duration": nil}, 403, "permanent_files_disabled"},
			{"anonymous", "a.png", 10, object{"duration": 3 * oneDay}, 201, ""},
			{"anonymous", "a.png", 10, object{"duration": 3*oneDay + 1}, 422, "validation_failed"},
			{"anonymous", "a.png", 10, object{"visibility": "private", "password": secret}, 201, ""},
			{"user", "a.png", 2000, object{"duration": nil}, 201, ""},
			{"user", "a.png", 2001, nil, 413, "file_too_large"},
			{"user", "a.png", 10, object{"duration": oneDay - 1}, 422, "validation_failed"},
			{"user", "a.png", 10, object{"duration": 10*oneDay + 1}, 422, "validation_failed"},
			{"user", "setup.exe", 10, nil, 422, "file_type_blocked"},
			{"user", "setup.ExE", 10, nil, 422, "file_type_blocked"},
			{"user", "setup.exe.", 10, nil, 422, "validation_failed"},
			{"user", "setup.exe ", 10, nil, 422, "validation_failed"},
			{"user", "../a.png", 10, nil, 422, "validation_failed"},
			{"user", "", 10, nil, 422, "validation_failed"},
			{"user", strings.Repeat("a", 256), 10, nil, 422, "validation_failed"},
			{"user", "a.png", 10, object{"visibility": "hidden"}, 422, "validation_failed"},
			{"user", "a.png", 10, object{"visibility": "private"}, 422, "validation_failed"},
			{"user", "a.png", 10, object{"visibility": "private", "password": "short"}, 422, "validation_failed"},
			{"user", "a.png", 10, object{"password": secret}, 422, "validation_failed"},
			{"user", "a.png", 10, object{"size": -1}, 422, "validation_failed"},
			{"user", "a.png", 10, object{"size": nil}, 422, "validation_failed"},
			{"user", "a.png", 10, object{"unknown": 1}, 422, "validation_failed"},
			{"admin", "a.png", 5000, object{"duration": nil}, 201, ""},
			{"admin", "a.png", 10, object{"duration": 20*oneDay + 1}, 422, "validation_failed"},
		}
		for _, c := range cases {
			p := people[c.who]
			answer := p.begin(t, c.name, make([]byte, c.size), c.extra)
			if answer.status != c.status || answer.code(t) != c.code {
				t.Errorf("%s sends %q, %d bytes, %v = %d %s; want %d %s", c.who, c.name, c.size, c.extra, answer.status, answer.body, c.status, c.code)
			}
		}
		// The duration is required, so a forgotten value never makes a permanent file.
		user.call(t, "POST", "/v1/uploads", object{"name": "a.png", "size": 1, "visibility": "public"}).want(t, 422, "validation_failed")
		tooShort := user.begin(t, "a.png", nil, object{"duration": 5})
		if place := `"loc":["body","duration"]`; !strings.Contains(string(tooShort.body), place) {
			t.Errorf("an upload with a short duration = %s; want %s", tooShort.body, place)
		}
		tooLarge := user.begin(t, "a.png", make([]byte, 2001), nil)
		if limit := tooLarge.number(t, "error.data.limit"); limit != 2000 {
			t.Errorf("limit = %d; want 2000", limit)
		}
		// The content is checked too, whatever the extension.
		page := user.started(t, "a.png", []byte("<!DOCTYPE html><html><body>hi</body></html>"), nil)
		page.complete(t).want(t, http.StatusUnprocessableEntity, "file_type_blocked")
		page.with(t, "GET", "").want(t, http.StatusUnauthorized, "upload_refused")
	})
}

func TestPermanentFilesTurnedOff(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin, user := f.admin(t), f.member(t, database.RoleUser)
		permanent := user.upload(t, "a.txt", []byte("one"), object{"duration": nil})
		temporary := user.upload(t, "b.txt", []byte("two"), object{"duration": 2 * oneDay})
		ofAdmin := admin.upload(t, "c.txt", []byte("three"), object{"duration": nil})
		sending := user.started(t, "d.txt", []byte("four"), object{"duration": nil})
		changed := f.now().Unix()
		admin.settings(t, object{"user_permanent_files": false, "user_max_duration": 5 * oneDay})
		late := sending.complete(t).must(t, http.StatusCreated)
		user.begin(t, "e.txt", nil, object{"duration": nil}).want(t, http.StatusForbidden, "permanent_files_disabled")

		expiry := map[string]any{}
		files, _ := user.call(t, "GET", "/v1/me/files", nil).must(t, http.StatusOK).get(t, "data").([]any)
		for _, value := range files {
			file, _ := value.(map[string]any)
			expiry[fmt.Sprint(file["id"])] = file["expires_at"]
		}
		want := float64(changed + 5*oneDay)
		if expiry[permanent.id] != want {
			t.Errorf("permanent file expires at %v; want %v", expiry[permanent.id], want)
		}
		if expiry[late.text(t, "data.id")] != want {
			t.Errorf("file completed after the change expires at %v; want %v", expiry[late.text(t, "data.id")], want)
		}
		if expiry[temporary.id] != float64(changed+2*oneDay) {
			t.Errorf("temporary file expires at %v; want no change", expiry[temporary.id])
		}
		if err := f.services.Files.UpdateOutdated(t.Context()); err != nil {
			t.Fatal(err)
		}
		f.advance(5 * 24 * time.Hour)
		reader := f.visitor(t)
		for _, gone := range []stored{permanent, temporary} {
			if answer := reader.download(t, gone.url); answer.status != http.StatusNotFound {
				t.Errorf("GET %s = %d after its expiry date; want 404", gone.url, answer.status)
			}
		}
		reader.download(t, ofAdmin.url).must(t, http.StatusOK)
	})
}

// TestPermanentFilesTurnedOffAtTheEnd changes the setting while the upload of a permanent file ends.
func TestPermanentFilesTurnedOffAtTheEnd(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin, user := f.admin(t), f.member(t, database.RoleUser)
		ofUser := user.started(t, "a.txt", []byte("one"), object{"duration": nil})
		ofAdmin := admin.started(t, "b.txt", []byte("two"), object{"duration": nil})
		var once sync.Once
		f.hook(beforeMeta, func(string) error {
			once.Do(func() { admin.settings(t, object{"user_permanent_files": false, "user_max_duration": 5 * oneDay}) })
			return nil
		})
		if got, want := ofUser.complete(t).must(t, http.StatusCreated).get(t, "data.expires_at"), float64(f.now().Unix()+5*oneDay); got != want {
			t.Errorf("file of a user expires at %v; want %v", got, want)
		}
		if got := ofAdmin.complete(t).must(t, http.StatusCreated).get(t, "data.expires_at"); got != nil {
			t.Errorf("file of an admin expires at %v; want never", got)
		}
	})
}

func TestAnonymousUploads(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin := f.admin(t)
		p := f.anonymous(t)
		file := p.upload(t, "photo.txt", []byte("hello"), nil)
		code, found := strings.CutPrefix(file.deletion, siteURL+"/delete#")
		if !found {
			t.Fatalf("deletion_url = %q; want a page of the site with the code in the fragment", file.deletion)
		}
		list := admin.call(t, "GET", "/v1/admin/files", nil).must(t, http.StatusOK)
		if !bytes.Contains(list.body, []byte(`"ip":"`+p.ip+`"`)) {
			t.Errorf("files = %s; want the IP address %s", list.body, p.ip)
		}
		reader := f.visitor(t)
		reader.call(t, "POST", "/v1/deletions", object{"code": code + "x"}).want(t, http.StatusNotFound, "link_invalid")
		reader.download(t, file.url).must(t, http.StatusOK)
		reader.call(t, "POST", "/v1/deletions", object{"code": code}).must(t, http.StatusOK)
		reader.call(t, "POST", "/v1/deletions", object{"code": code}).want(t, http.StatusNotFound, "link_invalid")
		if answer := reader.download(t, file.url); answer.status != http.StatusNotFound {
			t.Errorf("GET = %d after the deletion; want 404", answer.status)
		}

		// The session expires after 5 minutes. A running upload goes on.
		running := p.started(t, "a.txt", []byte("hello"), nil)
		f.advance(5*time.Minute + time.Second)
		p.begin(t, "b.txt", nil, nil).want(t, http.StatusUnauthorized, "unauthenticated")
		running.complete(t).must(t, http.StatusCreated)

		admin.login(t).settings(t, object{"anonymous_uploads": false})
		f.anonymous(t).begin(t, "c.txt", nil, nil).want(t, http.StatusForbidden, "anonymous_upload_disabled")
		admin.settings(t, object{"anonymous_uploads": true, "anonymous_upload_limit": 2})
		limited := f.anonymous(t)
		// Refused requests do not count.
		for range 3 {
			limited.begin(t, "setup.exe", nil, nil).want(t, 422, "file_type_blocked")
			limited.begin(t, "d.txt", nil, object{"duration": 1}).want(t, 422, "validation_failed")
		}
		limited.started(t, "d.txt", nil, nil)
		limited.started(t, "e.txt", nil, nil)
		answer := limited.begin(t, "f.txt", nil, nil)
		answer.want(t, http.StatusTooManyRequests, "rate_limited")
		if answer.header.Get("Retry-After") == "" {
			t.Error("no Retry-After header on a 429")
		}
		again := func() *reply {
			limited.token = limited.openAnonymous(t)
			return limited.begin(t, "f.txt", nil, nil)
		}
		f.advance(time.Hour - time.Second)
		again().want(t, http.StatusTooManyRequests, "rate_limited")
		f.advance(time.Second)
		again().must(t, http.StatusCreated)
	})
}

func TestAddressBlock(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin, p := f.admin(t), f.anonymous(t)
		running := p.started(t, "a.txt", []byte("hello"), nil)
		kept := p.upload(t, "b.txt", []byte("kept"), nil)
		until := f.now().Add(time.Hour).Unix()
		block := admin.call(t, "POST", "/v1/admin/ip-blocks", object{"range": p.ip, "until": until}).must(t, http.StatusCreated)
		if got := block.text(t, "data.range"); got != p.ip+"/32" {
			t.Errorf("range = %q; want %s/32", got, p.ip)
		}
		running.part(t, 1).want(t, http.StatusUnauthorized, "upload_refused")
		refused := p.begin(t, "c.txt", nil, nil)
		refused.want(t, http.StatusForbidden, "upload_blocked")
		if refused.number(t, "error.data.until") != until {
			t.Errorf("until = %v; want %d", refused.get(t, "error.data.until"), until)
		}
		p.download(t, kept.url).must(t, http.StatusOK)
		// Accounts are not concerned.
		user := f.member(t, database.RoleUser)
		user.ip = p.ip
		user.upload(t, "d.txt", []byte("hello"), nil)

		admin.call(t, "DELETE", "/v1/admin/ip-blocks/"+block.text(t, "data.id"), nil).must(t, http.StatusOK)
		p.started(t, "e.txt", nil, nil)
		admin.call(t, "POST", "/v1/admin/ip-blocks", object{"range": "198.51.0.0/16", "until": nil}).must(t, http.StatusCreated)
		if got := p.begin(t, "f.txt", nil, nil); got.code(t) != "upload_blocked" || got.get(t, "error.data.until") != nil {
			t.Errorf("answer = %s; want a permanent block", got.body)
		}
		list := admin.call(t, "GET", "/v1/admin/ip-blocks", nil).must(t, http.StatusOK)
		if list.number(t, "meta.total") != 1 {
			t.Errorf("ip-blocks = %s; want one", list.body)
		}
		for _, wrong := range []string{"", "example.com", "198.51.0.0/33", "0.0.0.0/0x"} {
			admin.call(t, "POST", "/v1/admin/ip-blocks", object{"range": wrong, "until": nil}).want(t, 422, "validation_failed")
		}
	})
}

func TestHugeFile(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin := f.admin(t)
		if limit := admin.call(t, "GET", "/v1/me", nil).must(t, http.StatusOK).get(t, "data.limits.max_size"); limit != nil {
			t.Fatalf("max_size = %v; want an admin without a limit", limit)
		}
		for _, size := range []int64{1<<60 + 1, math.MaxInt64} {
			refused := admin.begin(t, "a.bin", nil, object{"size": size})
			refused.want(t, http.StatusRequestEntityTooLarge, "file_too_large")
			if refused.number(t, "error.data.limit") != 1<<60 {
				t.Errorf("answer = %s; want the limit of 2^60 bytes", refused.body)
			}
		}
		admin.begin(t, "a.bin", nil, object{"size": 1 << 60}).want(t, http.StatusInsufficientStorage, "storage_full")
	})
}

// TestStoragesOfOneDisk has the two storages of the fixture, which are on the same disk.
func TestStoragesOfOneDisk(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin := f.admin(t)
		var body struct {
			Data struct {
				Storage site.StorageStats `json:"storage"`
			} `json:"data"`
		}
		if err := json.Unmarshal(admin.call(t, "GET", "/v1/admin/stats", nil).must(t, http.StatusOK).body, &body); err != nil {
			t.Fatal(err)
		}
		stats := body.Data.Storage
		if len(stats.Storages) != 2 {
			t.Fatalf("storages = %+v; want two", stats.Storages)
		}
		if want := *stats.Storages[0].DiskTotal; stats.Capacity != want {
			t.Errorf("capacity = %d; want %d, the size of the disk", stats.Capacity, want)
		}
		most := object{"size": *stats.Storages[0].DiskFree / 5 * 3}
		admin.begin(t, "a.bin", nil, most).must(t, http.StatusCreated)
		admin.begin(t, "b.bin", nil, most).want(t, http.StatusInsufficientStorage, "storage_full")
	})
}

func TestStorageLimits(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin, user := f.admin(t), f.member(t, database.RoleUser)
		first := user.upload(t, "a.bin", randomBytes(5000), nil)
		used := user.call(t, "GET", "/v1/me", nil).number(t, "data.storage.used")
		admin.settings(t, object{"user_storage": used + 4999})
		full := user.begin(t, "b.bin", make([]byte, 5000), nil)
		full.want(t, http.StatusForbidden, "quota_exceeded")
		if full.number(t, "error.data.limit") != used+4999 || full.number(t, "error.data.used") != used {
			t.Errorf("answer = %s; want limit %d and used %d", full.body, used+4999, used)
		}
		// A limit of the account replaces the one of the site.
		admin.call(t, "PATCH", "/v1/admin/accounts/"+user.id, object{"storage_limit": 100_000}).must(t, http.StatusOK)
		second := user.started(t, "b.bin", make([]byte, 5000), nil)
		second.with(t, "DELETE", "").must(t, http.StatusOK)
		admin.settings(t, object{"total_storage": used + 100})
		user.begin(t, "c.bin", make([]byte, 5000), nil).want(t, http.StatusInsufficientStorage, "storage_full")
		admin.settings(t, object{"total_storage": nil, "anonymous_storage": 100})
		f.anonymous(t).begin(t, "d.bin", make([]byte, 5000), nil).want(t, http.StatusInsufficientStorage, "storage_full")
		user.call(t, "DELETE", "/v1/files/"+first.id, nil).must(t, http.StatusOK)
		if used := f.used(t); used != 0 {
			t.Errorf("storage used = %d after the deletion of every file; want 0", used)
		}
	})
}

func TestStorages(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin, user := f.admin(t), f.member(t, database.RoleUser)
		first := user.upload(t, "a.txt", []byte("first"), nil)
		answer := admin.call(t, "PATCH", "/v1/admin/storages/main", object{"enabled": false}).must(t, http.StatusOK)
		if answer.get(t, "data.enabled") != false {
			t.Errorf("answer = %s; want a disabled storage", answer.body)
		}
		second := user.upload(t, "b.txt", []byte("second"), nil)
		if !strings.HasPrefix(second.url, filesURL+"/b/") {
			t.Errorf("url = %q; want the path of the other storage", second.url)
		}
		reader := f.visitor(t)
		for file, want := range map[string]string{first.url: "first", second.url: "second"} {
			if got := reader.download(t, file).must(t, http.StatusOK); string(got.body) != want {
				t.Errorf("GET %s = %q; want %q", file, got.body, want)
			}
		}
		// An ID only exists at the path of its storage.
		if got := reader.download(t, filesURL+"/"+second.id+".txt"); got.status != http.StatusNotFound {
			t.Errorf("file of a storage found on another path: %d", got.status)
		}
		admin.call(t, "PATCH", "/v1/admin/storages/external", object{"enabled": false}).must(t, http.StatusOK)
		user.begin(t, "c.txt", nil, nil).want(t, http.StatusInsufficientStorage, "storage_full")
		admin.call(t, "PATCH", "/v1/admin/storages/unknown", object{"enabled": false}).want(t, http.StatusNotFound, "not_found")
		// The database also knows the storages that left the config.
		if err := f.db().SyncStorages(t.Context(), []database.Storage{{Name: "old", URLPath: "/old", Enabled: true}}); err != nil {
			t.Fatal(err)
		}
		admin.call(t, "PATCH", "/v1/admin/storages/old", object{"enabled": false}).want(t, http.StatusNotFound, "not_found")
		rows, err := f.db().Storages(t.Context())
		if err != nil || !slices.ContainsFunc(rows, func(row database.Storage) bool { return row.Name == "old" && row.Enabled }) {
			t.Errorf("storages = %+v, %v; want no change of the old one", rows, err)
		}
		list := admin.call(t, "GET", "/v1/admin/storages", nil).must(t, http.StatusOK)
		if states, _ := list.get(t, "data").([]any); len(states) != 2 {
			t.Errorf("storages = %s; want 2", list.body)
		}
	})
}

func (p *person) apiKey(t testing.TB) string {
	t.Helper()
	return p.sudo(t).call(t, "POST", "/v1/me/api-key", nil).must(t, http.StatusCreated).text(t, "data.api_key")
}

// shareX sends a file in one form, like ShareX.
func (p *person) shareX(t testing.TB, key, query, name string, data []byte) *reply {
	t.Helper()
	return p.sendForm(t, key, query, field{"file", name, data})
}

// field is a field of a form. Only files have a file name.
type field struct {
	name, file string
	value      []byte
}

func (p *person) sendForm(t testing.TB, key, query string, fields ...field) *reply {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for _, field := range fields {
		create := func() (io.Writer, error) { return form.CreateFormField(field.name) }
		if field.file != "" {
			create = func() (io.Writer, error) { return form.CreateFormFile(field.name, field.file) }
		}
		part, err := create()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(field.value); err != nil {
			t.Fatal(err)
		}
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	request := newRequest(t, "POST", apiURL+"/v1/uploads"+query, &body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	request.Header.Set("Authorization", "Bearer "+key)
	return p.send(t, request)
}

func TestShareX(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin, user := f.admin(t), f.member(t, database.RoleUser)
		key := user.apiKey(t)
		data := randomBytes(300_000)
		answer := user.shareX(t, key, "?duration=86400", "screen.png", data).must(t, http.StatusCreated)
		if answer.number(t, "data.size") != int64(len(data)) || answer.number(t, "data.expires_at") != f.now().Unix()+oneDay {
			t.Errorf("file = %s; want %d bytes for one day", answer.body, len(data))
		}
		reader := f.visitor(t)
		if got := reader.download(t, answer.text(t, "data.url")).must(t, http.StatusOK); !bytes.Equal(got.body, data) {
			t.Error("the downloaded file is not the uploaded one")
		}
		if permanent := user.shareX(t, key, "", "b.png", data).must(t, http.StatusCreated); permanent.get(t, "data.expires_at") != nil {
			t.Errorf("file = %s; want a permanent file without a duration", permanent.body)
		}
		_, code, _ := strings.Cut(answer.text(t, "data.deletion_url"), "#")
		reader.call(t, "POST", "/v1/deletions", object{"code": code}).must(t, http.StatusOK)

		tooShort := user.shareX(t, key, "?duration=5", "c.png", data)
		tooShort.want(t, 422, "validation_failed")
		if place := `"loc":["query","duration"]`; !strings.Contains(string(tooShort.body), place) {
			t.Errorf("ShareX with a short duration = %s; want %s", tooShort.body, place)
		}
		user.shareX(t, key, "?duration=x", "c.png", data).want(t, 422, "validation_failed")
		user.shareX(t, key, "", "setup.exe", data).want(t, 422, "file_type_blocked")
		user.shareX(t, key, "", "setup.exe.", data).want(t, 422, "validation_failed")
		admin.settings(t, object{"user_max_size": 300_000, "blocked_types": []string{"exe"}})
		user.shareX(t, key, "", "c.png", data).must(t, http.StatusCreated)
		user.shareX(t, key, "", "c.png", randomBytes(300_001)).want(t, http.StatusRequestEntityTooLarge, "file_too_large")
		user.shareX(t, key, "", "c.png", randomBytes(500_000)).want(t, http.StatusRequestEntityTooLarge, "file_too_large")
		user.shareX(t, key, "", "c.exe", data).want(t, 422, "file_type_blocked")
		request := newRequest(t, "POST", apiURL+"/v1/uploads", strings.NewReader("{}"))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+key)
		user.send(t, request).want(t, 422, "validation_failed")
		if count, want := f.objects(t), 4; count != want {
			t.Errorf("%d objects stored; want %d, without the refused files", count, want)
		}

		// A new key replaces the old one, and an admin can revoke it.
		renewed := user.apiKey(t)
		user.shareX(t, key, "", "d.png", nil).want(t, http.StatusUnauthorized, "unauthenticated")
		user.shareX(t, renewed, "", "d.png", nil).must(t, http.StatusCreated)
		if again := user.call(t, "GET", "/v1/me/api-key", nil).must(t, http.StatusOK).text(t, "data.api_key"); again != renewed {
			t.Errorf("GET /v1/me/api-key = %q; want the last key, %q", again, renewed)
		}
		admin.call(t, "DELETE", "/v1/admin/accounts/"+user.id+"/api-key", nil).must(t, http.StatusOK)
		user.shareX(t, renewed, "", "d.png", nil).want(t, http.StatusUnauthorized, "unauthenticated")
		user.call(t, "GET", "/v1/me/api-key", nil).want(t, http.StatusNotFound, "not_found")
	})
}

// TestFormOrParts sends files in both ways with each kind of token. Only an account with a session can do without a deletion link.
func TestFormOrParts(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		user, visitor := f.member(t, database.RoleUser), f.anonymous(t)
		withKey := *user
		withKey.token = user.apiKey(t)
		data := []byte("hello")
		for who, test := range map[string]struct {
			sender    *person
			deletable bool
			owned     bool
		}{
			"session": {user, false, true}, "API key": {&withKey, true, true}, "anonymous session": {visitor, true, false},
		} {
			for way, answer := range map[string]*reply{
				"form":  test.sender.shareX(t, test.sender.token, "?duration=86400", "a.txt", data),
				"parts": test.sender.started(t, "a.txt", data, object{"duration": oneDay}).complete(t),
			} {
				answer.must(t, http.StatusCreated)
				link, deletable := answer.get(t, "data.deletion_url").(string)
				if deletable != test.deletable {
					t.Errorf("%s with a %s = %s; want a deletion link: %v", way, who, answer.body, test.deletable)
				}
				file, err := f.db().File(t.Context(), answer.text(t, "data.id"))
				if err != nil {
					t.Fatal(err)
				}
				if owned := file.AccountID != nil && *file.AccountID == user.id; owned != test.owned || (file.IP == nil) != test.owned {
					t.Errorf("%s with a %s: account %v, address %v; want the account or the address of the sender", way, who, file.AccountID, file.IP)
				}
				if got := visitor.download(t, answer.text(t, "data.url")).must(t, http.StatusOK); !bytes.Equal(got.body, data) {
					t.Errorf("%s with a %s gives %q; want %q", way, who, got.body, data)
				}
				if deletable {
					_, code, _ := strings.Cut(link, "#")
					visitor.call(t, "POST", "/v1/deletions", object{"code": code}).must(t, http.StatusOK)
				}
			}
		}
		visitor.shareX(t, visitor.token, "", "a.txt", data).want(t, http.StatusForbidden, "permanent_files_disabled")
		visitor.shareX(t, "", "?duration=86400", "a.txt", data).want(t, http.StatusUnauthorized, "unauthenticated")
	})
}

func TestPrivateForm(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin, user := f.admin(t), f.member(t, database.RoleUser)
		data := randomBytes(200_000)
		private, public := field{name: "visibility", value: []byte("private")}, field{name: "visibility", value: []byte("public")}
		secret, file := field{name: "password", value: []byte("file password")}, field{"file", "private.txt", data}

		// The form does not count in the size of the file, even with a long password.
		admin.settings(t, object{"user_max_size": len(data)})
		long := field{name: "password", value: bytes.Repeat([]byte("a"), 60_000)}
		user.sendForm(t, user.token, "", private, long, file).must(t, http.StatusCreated)
		user.sendForm(t, user.token, "", public, file).must(t, http.StatusCreated)

		answer := user.sendForm(t, user.token, "?duration=86400", secret, private, file).must(t, http.StatusCreated)
		id := answer.text(t, "data.id")
		if answer.text(t, "data.visibility") != "private" || answer.text(t, "data.url") != privateURL+"/"+id || answer.number(t, "data.size") != int64(len(data)) {
			t.Errorf("file = %s; want a private file of %d bytes", answer.body, len(data))
		}
		reader := f.visitor(t)
		reader.wantLocked(t, id, "txt")
		if got := reader.download(t, reader.open(t, id)).must(t, http.StatusOK); !bytes.Equal(got.body, data) {
			t.Error("the downloaded file is not the uploaded one")
		}

		before, used := f.objects(t), f.used(t)
		for name, fields := range map[string][]field{
			"password after the file":   {private, file, secret},
			"visibility after the file": {file, private},
			"two files":                 {file, {"file", "b.txt", []byte("b")}},
			"no file":                   {private, secret},
			"unknown field":             {{name: "visibilty", value: []byte("private")}, file},
			"repeated field":            {private, public, secret, file},
			"password of a public file": {secret, file},
			"private without password":  {private, file},
			"short password":            {private, {name: "password", value: []byte("short")}, file},
			"unknown visibility":        {{name: "visibility", value: []byte("secret")}, secret, file},
			"empty visibility":          {{name: "visibility"}, file},
			"huge password":             {private, {name: "password", value: bytes.Repeat([]byte("a"), 70_000)}, file},
		} {
			if got := user.sendForm(t, user.token, "", fields...); got.status != 422 || got.code(t) != "validation_failed" || bytes.Contains(got.body, secret.value) {
				t.Errorf("%s = %d %s; want validation_failed, without the values", name, got.status, got.body)
			}
		}
		if objects, now := f.objects(t), f.used(t); objects != before || now != used {
			t.Errorf("%d objects and %d bytes after the refused forms; want %d and %d", objects, now, before, used)
		}
	})
}

func TestOwnFiles(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p, other := f.member(t, database.RoleUser), f.member(t, database.RoleUser)
		var files []stored
		for i := range 3 {
			files = append(files, p.upload(t, fmt.Sprintf("file %d.txt", i), []byte("hello"), nil))
			f.advance(time.Second)
		}
		theirs := other.upload(t, "theirs.txt", []byte("hello"), nil)
		page := p.call(t, "GET", "/v1/me/files?page=2&per_page=2", nil).must(t, http.StatusOK)
		if page.number(t, "meta.total") != 3 || page.number(t, "meta.page") != 2 || page.number(t, "meta.per_page") != 2 {
			t.Errorf("meta = %v; want page 2 of 3 files", page.get(t, "meta"))
		}
		if list, _ := page.get(t, "data").([]any); len(list) != 1 {
			t.Errorf("page 2 has %d files; want 1", len(list))
		}
		for _, query := range []string{"?page=0", "?per_page=101", "?page=x"} {
			p.call(t, "GET", "/v1/me/files"+query, nil).want(t, 422, "validation_failed")
		}

		renamed := p.call(t, "PATCH", "/v1/files/"+files[0].id, object{"name": "été.png"}).must(t, http.StatusOK)
		if renamed.text(t, "data.url") != files[0].url || renamed.text(t, "data.extension") != "txt" || renamed.text(t, "data.name") != "été.png" {
			t.Errorf("file = %s; want a new name with the same link and extension", renamed.body)
		}
		served := f.visitor(t).download(t, files[0].url).must(t, http.StatusOK)
		if got, want := served.header.Get("Content-Disposition"), "inline; filename*=utf-8''%C3%A9t%C3%A9.png"; got != want {
			t.Errorf("Content-Disposition = %q; want %q", got, want)
		}
		for name, code := range map[string]string{
			"a/b": "validation_failed", "setup.exe.": "validation_failed", "setup.exe ": "validation_failed", "setup.exe": "file_type_blocked", "run.BAT": "file_type_blocked",
		} {
			p.call(t, "PATCH", "/v1/files/"+files[0].id, object{"name": name}).want(t, 422, code)
		}
		if again := f.visitor(t).download(t, files[0].url).header.Get("Content-Disposition"); again != served.header.Get("Content-Disposition") {
			t.Errorf("Content-Disposition = %q after refused names; want no change", again)
		}
		p.call(t, "PATCH", "/v1/files/"+theirs.id, object{"name": "mine.txt"}).want(t, http.StatusNotFound, "not_found")
		p.call(t, "DELETE", "/v1/files/"+theirs.id, nil).want(t, http.StatusNotFound, "not_found")

		p.call(t, "DELETE", "/v1/files/"+files[1].id, nil).must(t, http.StatusOK)
		p.call(t, "DELETE", "/v1/files/"+files[1].id, nil).want(t, http.StatusNotFound, "not_found")
		p.sudo(t).call(t, "DELETE", "/v1/me/files", nil).must(t, http.StatusOK)
		p.call(t, "GET", "/v1/me/files", nil).must(t, http.StatusOK).wantNames(t, "data")
		later := p.upload(t, "later.txt", []byte("hello"), nil)
		f.clean(t)
		reader := f.visitor(t)
		reader.download(t, later.url).must(t, http.StatusOK)
		p.call(t, "DELETE", "/v1/files/"+later.id, nil).must(t, http.StatusOK)
		for _, file := range files {
			if got := reader.download(t, file.url); got.status != http.StatusNotFound {
				t.Errorf("GET %s = %d after its deletion; want 404", file.url, got.status)
			}
		}
		reader.download(t, theirs.url).must(t, http.StatusOK)
		if count := f.objects(t); count != 2 {
			t.Errorf("%d objects left; want 2", count)
		}
	})
}

// Redis can write its data to the disk, so it never gets a username.
func TestStatsKeepUsernamesOutOfRedis(t *testing.T) {
	t.Parallel()
	const number = 6
	url := databasetest.Engines()[0].NewURL(t)
	databasetest.Migrate(t, url)
	f := newFixture(t, url, cachetest.Empty(t, number))
	f.start(t)
	admin, kept, gone := f.admin(t), f.member(t, database.RoleUser), f.member(t, database.RoleUser)
	kept.upload(t, "a.txt", []byte("the largest file"), nil)
	gone.upload(t, "b.txt", []byte("small"), nil)
	top := func(want ...string) {
		t.Helper()
		answer := admin.call(t, "GET", "/v1/admin/stats", nil).must(t, http.StatusOK)
		var names []string
		for _, account := range answer.get(t, "data.accounts.top").([]any) {
			names = append(names, account.(map[string]any)["username"].(string))
		}
		if !slices.Equal(names, want) {
			t.Errorf("top accounts = %q; want %q", names, want)
		}
	}
	top(kept.name, gone.name)

	content := cachetest.Content(t, number)
	if stats := content["dxd:value:stats"]; !strings.Contains(stats, kept.id) {
		t.Fatalf("cached statistics = %q; want the ID of the account", stats)
	}
	for key, value := range content {
		for _, name := range []string{admin.name, kept.name, gone.name} {
			if strings.Contains(key+value, name) {
				t.Errorf("redis holds the username %s in %s = %q", name, key, value)
			}
		}
	}

	// The names are current, even when the numbers come from the cache.
	admin.sudo(t)
	admin.call(t, "PATCH", "/v1/admin/accounts/"+kept.id, object{"username": "renamed"}).must(t, http.StatusOK)
	admin.call(t, "DELETE", "/v1/admin/accounts/"+gone.id, nil).must(t, http.StatusOK)
	top("renamed")
}

func TestStats(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin, user := f.admin(t), f.member(t, database.RoleUser)
		user.upload(t, "a.txt", []byte("hello"), object{"duration": nil})
		gone := user.upload(t, "b.zip", []byte("PK\x03\x04"), nil)
		user.upload(t, "c.txt", []byte("hello"), object{"visibility": "private", "password": secret})
		f.anonymous(t).upload(t, "d.txt", []byte("hello"), nil)
		user.call(t, "DELETE", "/v1/files/"+gone.id, nil).must(t, http.StatusOK)
		admin.settings(t, object{"total_storage": 1_000_000})
		answer := admin.call(t, "GET", "/v1/admin/stats", nil).must(t, http.StatusOK)
		var body struct {
			Data struct {
				Version string `json:"version"`
				Storage struct {
					Used          int64   `json:"used"`
					Capacity      int64   `json:"capacity"`
					Percentage    float64 `json:"percentage"`
					AnonymousUsed int64   `json:"anonymous_used"`
				} `json:"storage"`
				Files    map[string]json.RawMessage `json:"files"`
				Accounts struct {
					Total int64 `json:"total"`
					Top   []struct {
						Username string `json:"username"`
					} `json:"top"`
				} `json:"accounts"`
				Daily []struct {
					Count int64 `json:"count"`
				} `json:"daily"`
			} `json:"data"`
		}
		if err := json.Unmarshal(answer.body, &body); err != nil {
			t.Fatal(err)
		}
		stats := body.Data
		if stats.Version != "test" || stats.Storage.Used != f.used(t) || stats.Storage.Capacity != 1_000_000 || stats.Storage.AnonymousUsed == 0 {
			t.Errorf("stats = %s; want the version and the storage used", answer.body)
		}
		if want := float64(stats.Storage.Used) / 10_000; stats.Storage.Percentage != want {
			t.Errorf("percentage = %v; want %v", stats.Storage.Percentage, want)
		}
		for name, want := range map[string]string{
			"total": `{"count":3,"size":15}`, "private": `{"count":1,"size":5}`, "public": `{"count":2,"size":10}`,
			"permanent": `{"count":1,"size":5}`, "temporary": `{"count":2,"size":10}`,
		} {
			if got := string(stats.Files[name]); got != want {
				t.Errorf("%s = %s; want %s", name, got, want)
			}
		}
		if stats.Accounts.Total != 2 || len(stats.Accounts.Top) != 1 || stats.Accounts.Top[0].Username != user.name {
			t.Errorf("accounts = %+v; want 2, with one that uses storage", stats.Accounts)
		}
		if len(stats.Daily) != 30 || stats.Daily[29].Count != 4 {
			t.Errorf("daily = %+v; want 30 days, with 4 uploads today", stats.Daily)
		}
		if slices.ContainsFunc(stats.Daily[:29], func(day struct {
			Count int64 `json:"count"`
		}) bool {
			return day.Count != 0
		}) {
			t.Errorf("daily = %+v; want nothing on the other days", stats.Daily)
		}
	})
}

func TestSearch(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin, p, other := f.admin(t), f.member(t, database.RoleUser), f.member(t, database.RoleUser)
		p.picture(t, "Été.png", nil)
		p.picture(t, "Hiver.png", nil)
		p.album(t, "Été", "")
		p.album(t, "Hiver", "")
		other.picture(t, "été 2.png", nil)
		other.album(t, "été 2", "")

		p.call(t, "GET", "/v1/me/files?q=ete", nil).must(t, http.StatusOK).wantNames(t, "data", "Été.png")
		p.call(t, "GET", "/v1/me/albums?q=ete", nil).must(t, http.StatusOK).wantNames(t, "data", "Été")
		for path, want := range map[string]int{"files?q=ETE": 2, "files?q=ete+2": 1, "albums?q=ETE": 2, "albums?q=ete+2": 1, "accounts?q=" + strings.ToUpper(p.name): 1} {
			answer := admin.call(t, "GET", "/v1/admin/"+path, nil).must(t, http.StatusOK)
			if list, _ := answer.get(t, "data").([]any); len(list) != want || answer.number(t, "meta.total") != int64(want) {
				t.Errorf("%s = %s; want %d results", path, answer.body, want)
			}
		}
		for path, want := range map[string]string{
			"files?account=" + other.id: "été 2.png", "albums?account=" + other.id: "été 2",
			"files?q=ete&account=" + p.id: "Été.png", "albums?q=ete&account=" + p.id: "Été",
		} {
			admin.call(t, "GET", "/v1/admin/"+path, nil).must(t, http.StatusOK).wantNames(t, "data", want)
		}
		for _, path := range []string{"files?account=" + admin.id, "albums?account=" + admin.id, "files?account=unknown", "albums?account=unknown"} {
			if answer := admin.call(t, "GET", "/v1/admin/"+path, nil).must(t, http.StatusOK); answer.number(t, "meta.total") != 0 {
				t.Errorf("%s = %s; want nothing", path, answer.body)
			}
		}
		for _, list := range []string{"files", "albums"} {
			admin.call(t, "GET", "/v1/admin/"+list+"?account=%00", nil).want(t, http.StatusUnprocessableEntity, "validation_failed")
		}
		p.call(t, "GET", "/v1/me/files?q="+strings.Repeat("a", 101), nil).want(t, http.StatusUnprocessableEntity, "validation_failed")
	})
}
