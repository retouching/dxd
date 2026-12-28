//go:build integration

package server_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/internal/config"
	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/fileformat"
	"github.com/retouching/dxd.moe/internal/server"
	"github.com/retouching/dxd.moe/test/authtest"
	"github.com/retouching/dxd.moe/test/cachetest"
	"github.com/retouching/dxd.moe/test/databasetest"
	"github.com/retouching/dxd.moe/test/waittest"
)

func TestNewSite(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		settings := f.admin(t).call(t, "GET", "/v1/admin/settings", nil).must(t, http.StatusOK)
		want := `{"data":{"registration_mode":"disabled","anonymous_uploads":true,"user_permanent_files":true,` +
			`"anonymous_max_duration":604800,"user_max_duration":31536000,"admin_max_duration":31536000,` +
			`"anonymous_max_size":250000000,"user_max_size":5000000000,"admin_max_size":null,"total_storage":null,"user_storage":null,` +
			`"anonymous_storage":null,"anonymous_upload_limit":30,"blocked_types":["bat","cmd","com","cpl","dll","exe","jar","js","jse","lnk","msi","pif","ps1","scr","vbe","vbs","wsf",` +
			`"application/vnd.microsoft.portable-executable","application/x-ms-installer","application/x-ms-shortcut","application/x-elf",` +
			`"application/x-executable","application/x-mach-binary","application/x-java-applet"]}}`
		if got := strings.TrimSpace(string(settings.body)); got != want {
			t.Errorf("settings = %s\nwant %s", got, want)
		}
	})
}

func TestUnknownRoutes(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p := f.visitor(t)
		for _, path := range []string{"/", "/v1", "/v1/unknown", "/v1/config/", "/v1//config", "/v1/../v1/config"} {
			p.call(t, "GET", path, nil).want(t, http.StatusNotFound, "not_found")
		}
		wrong := p.call(t, "DELETE", "/v1/admin/settings", nil)
		wrong.want(t, http.StatusMethodNotAllowed, "method_not_allowed")
		if allowed := wrong.header.Get("Allow"); allowed != "GET, HEAD, PATCH" {
			t.Errorf("Allow = %q; want GET, HEAD, PATCH", allowed)
		}
		answer := p.call(t, "GET", "/v1/me", nil)
		answer.want(t, http.StatusUnauthorized, "unauthenticated")
		if answer.header.Get("WWW-Authenticate") != "Bearer" || answer.header.Get("X-Request-ID") == "" || answer.header.Get("Cache-Control") != "no-store" {
			t.Errorf("headers = %v; want WWW-Authenticate, X-Request-ID and no cache", answer.header)
		}
		request := newRequest(t, "GET", "https://unknown.example.com/v1/config", http.NoBody)
		p.send(t, request).must(t, http.StatusNotFound)

		p.token = p.openAnonymous(t)
		login := func(kind, body string) *reply {
			request := newRequest(t, "POST", apiURL+"/v1/auth/login", strings.NewReader(body))
			request.Header.Set("Authorization", "Bearer "+p.token)
			if kind != "" {
				request.Header.Set("Content-Type", kind)
			}
			return p.send(t, request)
		}
		login("", `{"username": "a", "password": "b"}`).want(t, 422, "validation_failed")
		for _, body := range []string{"", "{", "[]", `{"username": 1}`, `{"username": "a"} {}`} {
			login("application/json", body).want(t, 422, "validation_failed")
		}
		login("application/json", `{"username": "`+strings.Repeat("a", 70_000)+`"}`).want(t, http.StatusRequestEntityTooLarge, "file_too_large")
	})
}

func TestSiteCallsTheAPI(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p := f.visitor(t)
		ask := func(origin string) *reply {
			request := newRequest(t, "OPTIONS", apiURL+"/v1/me/files", http.NoBody)
			request.Header.Set("Origin", origin)
			request.Header.Set("Access-Control-Request-Method", "DELETE")
			return p.send(t, request)
		}
		allowed := ask(siteURL).must(t, http.StatusNoContent)
		if allowed.header.Get("Access-Control-Allow-Origin") != siteURL || !strings.Contains(allowed.header.Get("Access-Control-Allow-Methods"), "DELETE") {
			t.Errorf("headers = %v; want the site allowed", allowed.header)
		}
		if refused := ask("https://evil.example.com"); refused.header.Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("headers = %v; want another origin refused", refused.header)
		}
		// Errors must be readable by the site too.
		request := newRequest(t, "GET", apiURL+"/v1/me", http.NoBody)
		request.Header.Set("Origin", siteURL)
		if answer := p.send(t, request).must(t, http.StatusUnauthorized); answer.header.Get("Access-Control-Allow-Origin") != siteURL {
			t.Errorf("headers = %v; want the site allowed", answer.header)
		}
	})
}

// TestCrossOriginRequests sends requests as the pages of the site, those of private files, and the ones of other sites.
func TestCrossOriginRequests(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		user := f.member(t, database.RoleUser)
		public, private := user.upload(t, "a.txt", []byte("hello"), nil), user.hidden(t, []byte("hello"))
		send := func(method, url, origin, body string, headers ...string) *reply {
			request := newRequest(t, method, url, strings.NewReader(body))
			request.Header.Set("Origin", origin)
			for i := 0; i < len(headers); i += 2 {
				request.Header.Set(headers[i], headers[i+1])
			}
			return user.send(t, request)
		}
		tokens := apiURL + "/v1/files/" + private.id + "/token"
		for origin, trusted := range map[string]bool{siteURL: true, privateURL: true, "https://evil.example.com": false, filesURL: false, "null": false} {
			allowed := ""
			if trusted {
				allowed = origin
			}
			check := func(what string, answer *reply) {
				t.Helper()
				if got := answer.header.Get("Access-Control-Allow-Origin"); got != allowed {
					t.Errorf("%s from %s: Access-Control-Allow-Origin = %q; want %q", what, origin, got, allowed)
				}
				if !slices.Contains(answer.header.Values("Vary"), "Origin") {
					t.Errorf("%s from %s: Vary = %q; want Origin", what, origin, answer.header.Values("Vary"))
				}
			}
			check("GET", send("GET", public.url, origin, "").must(t, http.StatusOK))
			check("GET of a private file", send("GET", user.open(t, private.id), origin, "").must(t, http.StatusOK))
			check("GET with a wrong token", send("GET", filesURL+"/"+private.id+".txt?token=x", origin, "").must(t, http.StatusUnauthorized))
			check("POST", send("POST", tokens, origin, `{"password": "file password"}`, "Content-Type", "application/json").must(t, http.StatusOK))
			for url, method := range map[string]string{public.url: "GET", tokens: "POST"} {
				asked := send("OPTIONS", url, origin, "", "Access-Control-Request-Method", method)
				check("OPTIONS", asked)
				if !trusted {
					asked.must(t, http.StatusMethodNotAllowed)
				} else if methods := asked.must(t, http.StatusNoContent).header.Get("Access-Control-Allow-Methods"); !strings.Contains(methods, method) {
					t.Errorf("allowed methods %q; want %s", methods, method)
				}
			}
		}
	})
}

func TestRequestLimit(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p, neighbour := f.visitor(t), f.visitor(t)
		p.ip, neighbour.ip = "2001:db8:1:2::1", "2001:db8:1:2:ffff::1" // same /64
		for range 299 {
			p.call(t, "GET", "/v1/config", nil).must(t, http.StatusOK)
		}
		neighbour.call(t, "GET", "/v1/me", nil).want(t, http.StatusUnauthorized, "unauthenticated")
		limited := p.call(t, "GET", "/v1/config", nil)
		limited.want(t, http.StatusTooManyRequests, "rate_limited")
		if limited.header.Get("Retry-After") == "" {
			t.Error("no Retry-After header on a 429")
		}
		p.call(t, "GET", "/health", nil).must(t, http.StatusOK)
		p.ip = "2001:db8:1:3::1"
		p.call(t, "GET", "/v1/config", nil).must(t, http.StatusOK)

		// Accounts have their own counter, wherever they are.
		user := f.member(t, database.RoleUser)
		user.ip = neighbour.ip
		user.call(t, "GET", "/v1/me", nil).must(t, http.StatusOK)

		f.advance(time.Minute - time.Second)
		neighbour.call(t, "GET", "/v1/config", nil).want(t, http.StatusTooManyRequests, "rate_limited")
		f.advance(time.Second)
		neighbour.call(t, "GET", "/v1/config", nil).must(t, http.StatusOK)
	})
}

func TestAnonymousSessionLimit(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p := f.visitor(t)
		open := func(p *person) *reply { return p.call(t, "POST", "/v1/auth/anonymous", nil) }
		for range 60 {
			open(p).must(t, http.StatusCreated)
		}
		open(p).want(t, http.StatusTooManyRequests, "rate_limited")
		open(f.visitor(t)).must(t, http.StatusCreated)
		f.advance(time.Hour - time.Second)
		open(p).want(t, http.StatusTooManyRequests, "rate_limited")
		f.advance(time.Second)
		open(p).must(t, http.StatusCreated)
	})
}

func TestUploadsAtTheSameTime(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin, user := f.admin(t), f.member(t, database.RoleUser)
		admin.settings(t, object{"user_storage": 5000})
		var group sync.WaitGroup
		statuses := make([]int, 20)
		for i := range statuses {
			group.Go(func() { statuses[i] = user.begin(t, "a.bin", make([]byte, 1000), nil).status })
		}
		group.Wait()
		count := map[int]int{}
		for _, status := range statuses {
			count[status]++
		}
		if count[http.StatusCreated] != 5 || count[http.StatusForbidden] != 15 {
			t.Errorf("statuses = %v; want 5 uploads within the limit and 15 refused", count)
		}

		admin.settings(t, object{"user_storage": nil})
		upload := user.started(t, "b.bin", randomBytes(3*partSize+5), nil)
		for number := range upload.parts {
			group.Go(func() { upload.part(t, number+1).must(t, http.StatusOK) })
		}
		group.Wait()
		completed := make([]int, 5)
		for i := range completed {
			group.Go(func() { completed[i] = upload.with(t, "POST", "/complete").status })
		}
		group.Wait()
		count = map[int]int{}
		for _, status := range completed {
			count[status]++
		}
		if count[http.StatusCreated] != 1 || count[http.StatusUnauthorized] != 4 {
			t.Errorf("statuses = %v; want one completion", count)
		}
		f.visitor(t).download(t, filesURL+"/"+upload.id+".bin").must(t, http.StatusOK)
	})
}

func TestDatabaseStops(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		user := f.member(t, database.RoleUser)
		if err := f.db().Close(); err != nil {
			t.Fatal(err)
		}
		if answer := user.call(t, "GET", "/v1/me", nil); answer.status < 500 || strings.Contains(string(answer.body), "sql") {
			t.Errorf("answer = %d %s; want an error without details", answer.status, answer.body)
		}
	})
}

func TestSecondServer(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		if _, err := server.Open(t.Context(), f.config, f.options()); !errors.Is(err, database.ErrLocked) {
			t.Errorf("Open() of a second server error = %v; want ErrLocked", err)
		}
		if _, err := server.Rotate(t.Context(), f.config, newKey(t), slog.New(slog.DiscardHandler)); !errors.Is(err, server.ErrServerActive) {
			t.Errorf("Rotate() while a server runs error = %v; want ErrServerActive", err)
		}
		// Commands work next to a server.
		commands, err := server.OpenAccounts(t.Context(), f.config, f.options())
		if err != nil {
			t.Fatalf("server.OpenAccounts() error = %v; want nil", err)
		}
		if err := commands.Close(); err != nil {
			t.Error(err)
		}
		f.stop(t)
		f.start(t)
	})
}

func newKey(t *testing.T) config.Key {
	t.Helper()
	key, err := config.ParseKey(randomKey())
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestTwoServers(t *testing.T) {
	t.Parallel()
	first, second := twoServers(t, 2)

	admin := first.admin(t)
	there := *admin
	there.fixture = second
	there.call(t, "GET", "/v1/config", nil).must(t, http.StatusOK) // in the cache
	admin.settings(t, object{"registration_mode": "open"})
	if mode := there.call(t, "GET", "/v1/config", nil).text(t, "data.registration_mode"); mode != "open" {
		t.Errorf("registration_mode of the other server = %q; want the change at once", mode)
	}

	// An upload can go through both, and so can a download token.
	sender := first.anonymous(t)
	upload := sender.started(t, "a.bin", randomBytes(partSize+5), object{"visibility": "private", "password": "file password"})
	upload.part(t, 1).must(t, http.StatusOK)
	other := *sender
	other.fixture = second
	upload.person = &other
	upload.part(t, 2).must(t, http.StatusOK)
	upload.with(t, "POST", "/complete").must(t, http.StatusCreated)
	other.download(t, sender.open(t, upload.id)).must(t, http.StatusOK)
	for range 10 {
		other.unlock(t, upload.id, "wrong password").want(t, http.StatusForbidden, "file_password_wrong")
	}
	sender.unlock(t, upload.id, "file password").want(t, http.StatusTooManyRequests, "rate_limited")

	// A server with the cache in memory or with another folder cannot join them. A folder of another machine is another folder.
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, refused := range map[string]struct {
		cache   string
		folders [2]string
	}{
		"cache in memory": {"memory://", first.folders},
		"another folder":  {first.cache, [2]string{first.folders[0], folder}},
	} {
		f := newFixture(t, first.url, refused.cache)
		f.folders, f.keys = refused.folders, first.keys
		if _, err := server.Open(t.Context(), f.load(t), f.options()); !errors.Is(err, database.ErrLocked) || !strings.Contains(err.Error(), "same machine and folder") {
			t.Errorf("Open() with %s error = %v; want ErrLocked, with what several servers need", name, err)
		}
	}
}

func TestRedisStopsWhileTheServerRuns(t *testing.T) {
	t.Parallel()
	url := databasetest.Engines()[1].NewURL(t)
	databasetest.Migrate(t, url)
	cachetest.Empty(t, 3)
	proxy := cachetest.NewProxy(t)
	f := newFixture(t, url, proxy.URL(3))
	f.start(t)
	f.allowAnonymous(t)
	sender := f.anonymous(t)
	file := sender.upload(t, "a.txt", []byte("hello"), object{"visibility": "private", "password": "file password"})
	proxy.Stop()
	// The settings come from the database: another server could change them without this one knowing.
	config := func() string {
		return sender.call(t, "GET", "/v1/config", nil).must(t, http.StatusOK).text(t, "data.registration_mode")
	}
	for _, mode := range []string{database.RegistrationOpen, database.RegistrationInvite} {
		if _, err := f.db().UpdateSettings(t.Context(), f.now().Unix(), func(settings *database.Settings) error {
			settings.RegistrationMode = mode
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if got := config(); got != mode {
			t.Errorf("registration_mode = %q without Redis; want %q at once", got, mode)
		}
	}
	f.member(t, database.RoleUser).upload(t, "b.txt", []byte("hello"), nil)
	reader := f.visitor(t)
	opened := reader.open(t, file.id)
	reader.download(t, opened).must(t, http.StatusOK)
	proxy.Start(t)
	reader.download(t, opened).must(t, http.StatusOK)
}

func TestRun(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		expired := f.anonymous(t).upload(t, "a.txt", []byte("hello"), nil)
		f.advance(25 * time.Hour)
		listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- f.Run(ctx, listener) }()
		get := func(url string) (*http.Response, error) {
			request := newRequest(t, "GET", "http://"+listener.Addr().String()+url, http.NoBody)
			request.Host = "api.example.com"
			return http.DefaultClient.Do(request)
		}
		response, err := get("/health")
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		// The first cleanup starts with the server.
		waittest.Until(t, "the expired file is deleted", func() bool {
			_, err := f.db().File(ctx, expired.id)
			return errors.Is(err, database.ErrNotFound)
		})
		// The next one starts with the request that needs it, long before the end of the interval.
		user := f.member(t, database.RoleUser)
		user.upload(t, "a.txt", []byte("hello"), nil)
		user.sudo(t).call(t, "DELETE", "/v1/me/files", nil).must(t, http.StatusOK)
		waittest.Until(t, "the files of the account are deleted", func() bool { return f.objects(t) == 0 })
		user.upload(t, "b.txt", []byte("hello"), nil)
		user.call(t, "DELETE", "/v1/me", nil).must(t, http.StatusOK)
		waittest.Until(t, "the account is deleted", func() bool {
			_, err := f.db().Account(ctx, user.id)
			return errors.Is(err, database.ErrNotFound)
		})
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Run() error = %v; want nil", err)
		}
		if response, err := get("/health"); err == nil {
			_ = response.Body.Close()
			t.Error("the server still answers after Run()")
		}
		if count := f.objects(t); count != 0 {
			t.Errorf("%d objects left; want none", count)
		}
	})
}

func TestStopWaitsForTransfers(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		file := f.member(t, database.RoleUser).upload(t, "a.bin", randomBytes(partSize), nil)
		listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- f.Run(ctx, listener) }()
		request := newRequest(t, "GET", strings.Replace(file.url, filesURL, "http://"+listener.Addr().String(), 1), http.NoBody)
		request.Host = "files.example.com"
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		cancel()
		size, err := io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
		if err != nil || size != partSize {
			t.Errorf("received %d bytes, error %v; want the whole file", size, err)
		}
		if err := <-done; err != nil {
			t.Errorf("Run() error = %v; want nil", err)
		}
	})
}

func TestWrongMasterKey(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		f.stop(t)
		right := f.keys[0]
		f.keys[0] = randomKey()
		if _, err := server.Open(t.Context(), f.load(t), f.options()); !errors.Is(err, server.ErrWrongMasterKey) {
			t.Errorf("Open() with another master key error = %v; want ErrWrongMasterKey", err)
		}
		f.keys[0] = right
		f.start(t)
	})
}

// TestUpgradeToAnEncryptedDatabase has the SQLite file of a version of dxd that did not encrypt it.
func TestUpgradeToAnEncryptedDatabase(t *testing.T) {
	t.Parallel()
	url := databasetest.Engines()[0].NewURL(t)
	databasetest.Migrate(t, url)
	f := newFixture(t, url, "memory://")
	f.start(t)
	f.allowAnonymous(t)
	file := f.anonymous(t).upload(t, "a.txt", []byte("hello"), nil)
	f.stop(t)
	f.decryptDatabase(t)

	if _, err := server.Open(t.Context(), f.config, f.options()); !errors.Is(err, database.ErrNotEncrypted) {
		t.Errorf("Open() error = %v; want ErrNotEncrypted", err)
	}
	right := f.keys[0]
	f.keys[0] = randomKey()
	if done, err := server.EncryptDatabase(t.Context(), f.load(t)); done || !errors.Is(err, server.ErrWrongMasterKey) {
		t.Errorf("EncryptDatabase() with another master key = %t, %v; want ErrWrongMasterKey", done, err)
	}
	f.keys[0] = right
	for _, want := range []bool{true, false} {
		if done, err := server.EncryptDatabase(t.Context(), f.load(t)); done != want || err != nil {
			t.Fatalf("EncryptDatabase() = %t, %v; want %t", done, err, want)
		}
	}
	f.start(t)
	f.visitor(t).download(t, file.url).must(t, http.StatusOK)
}

func TestEmptyStorageFolder(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		f.member(t, database.RoleUser).upload(t, "a.txt", []byte("hello"), nil)
		f.stop(t)
		mounted := f.folders[0]
		f.folders[0] = t.TempDir()
		if _, err := server.Open(t.Context(), f.load(t), f.options()); !errors.Is(err, server.ErrStorageEmpty) {
			t.Errorf("Open() without the disk error = %v; want ErrStorageEmpty", err)
		}
		f.folders[0] = mounted
		f.start(t)
	})
}

func TestRotate(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		admin, sender := f.admin(t), f.anonymous(t)
		device := authtest.NewAuthenticator(t, siteURL, "example.com")
		f.member(t, database.RoleUser).sudo(t).addPasskey(t, device)
		public := sender.upload(t, "public.txt", []byte("public"), nil)
		private := sender.upload(t, "private.txt", []byte("private"), object{"visibility": "private", "password": "file password"})
		lost := sender.upload(t, "lost.txt", []byte("lost"), nil)
		sender.started(t, "unfinished.txt", []byte("hello"), nil).part(t, 1).must(t, http.StatusOK)
		content := f.contentOf(t, public.id)
		made := sender.upload(t, "made.jpg", photo(t), nil)
		f.services.Thumbnails.MakeAll(t.Context())
		pending := sender.upload(t, "pending.jpg", photo(t), nil)
		damaged := map[string][]byte{} // by the path of the meta object
		var broken []stored
		for name, position := range map[string]int{"data.txt": fileformat.MetaSize - 1, "key.txt": 16} { // 16 is where the ID of the master key starts
			file := sender.upload(t, name, []byte("damaged"), nil)
			path := f.metaPath(t, file.id)
			object, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			object[position] ^= 1
			if err := os.WriteFile(path, object, 0o600); err != nil {
				t.Fatal(err)
			}
			damaged[path], broken = object, append(broken, file)
		}
		f.stop(t)
		f.removeMeta(t, lost.id)

		log := slog.New(slog.DiscardHandler)
		next := randomKey()
		newKey, err := config.ParseKey(next)
		if err != nil {
			t.Fatal(err)
		}
		// The first try stops halfway.
		interrupted, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := server.Rotate(interrupted, f.config, newKey, log); err == nil {
			t.Fatal("Rotate() with a cancelled context error = nil; want an error")
		}
		result, err := server.Rotate(t.Context(), f.config, newKey, log)
		if err != nil {
			t.Fatalf("Rotate() error = %v; want nil", err)
		}
		if want := (server.Rotated{Files: 4, Missing: 1, Damaged: 2}); *result != want {
			t.Errorf("Rotate() = %+v; want %+v", *result, want)
		}
		for path, object := range damaged {
			if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, object) {
				t.Errorf("Rotate() changed a damaged object, %v; want it as it was", err)
			}
		}
		if _, err := server.Open(t.Context(), f.config, f.options()); !errors.Is(err, server.ErrWrongMasterKey) {
			t.Errorf("Open() with the old key error = %v; want ErrWrongMasterKey", err)
		}
		if _, err := server.Rotate(t.Context(), f.config, newKey, log); !errors.Is(err, server.ErrSameKey) {
			t.Errorf("second Rotate() error = %v; want ErrSameKey", err)
		}
		f.keys[0] = next
		f.start(t)
		if string(f.contentOf(t, public.id)) != string(content) {
			t.Error("Rotate() changed a content object")
		}
		reader := f.visitor(t)
		if got := reader.download(t, public.url).must(t, http.StatusOK); string(got.body) != "public" {
			t.Errorf("body = %q; want public", got.body)
		}
		if got := reader.download(t, reader.open(t, private.id)).must(t, http.StatusOK); string(got.body) != "private" {
			t.Errorf("body = %q; want private", got.body)
		}
		f.services.Thumbnails.MakeAll(t.Context())
		for _, file := range []stored{made, pending} {
			reader.wantThumbnail(t, reader.describe(t, file.id).thumbnail(t))
		}
		admin.login(t) // TOTP secrets and passkeys are encrypted with the new key
		for _, file := range broken {
			admin.call(t, "DELETE", "/v1/admin/files/"+file.id, nil).must(t, http.StatusOK)
		}
		reader.token = reader.usePasskey(t, device).must(t, http.StatusOK).text(t, "data.access_token")
		if list := reader.call(t, "GET", "/v1/me/passkeys", nil).must(t, http.StatusOK); !bytes.Contains(list.body, []byte(`"name":"Phone"`)) {
			t.Errorf("passkeys = %s after Rotate; want their names", list.body)
		}
	})
}

func TestRotateAfterAnInterruption(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		sender := f.anonymous(t)
		var files []stored
		for i := range 3 {
			files = append(files, sender.upload(t, fmt.Sprintf("%d.txt", i), []byte("hello"), nil))
		}
		f.stop(t)
		log := slog.New(slog.DiscardHandler)
		next, other := randomKey(), newKey(t)
		newKey, err := config.ParseKey(next)
		if err != nil {
			t.Fatal(err)
		}
		// A folder in the place of one object cannot be read, so the command stops there.
		path := f.metaPath(t, files[1].id)
		if err := errors.Join(os.Rename(path, path+".away"), os.Mkdir(path, 0o700)); err != nil {
			t.Fatal(err)
		}
		if _, err := server.Rotate(t.Context(), f.config, newKey, log); err == nil {
			t.Fatal("Rotate() with an object that cannot be read error = nil; want an error")
		}
		if _, err := server.Open(t.Context(), f.config, f.options()); !errors.Is(err, server.ErrKeyChange) {
			t.Errorf("Open() during a change error = %v; want ErrKeyChange", err)
		}
		if _, err := server.Rotate(t.Context(), f.config, other, log); !errors.Is(err, server.ErrOtherNewKey) {
			t.Errorf("Rotate() with another new key error = %v; want ErrOtherNewKey", err)
		}
		if err := errors.Join(os.Remove(path), os.Rename(path+".away", path)); err != nil {
			t.Fatal(err)
		}
		if _, err := server.Rotate(t.Context(), f.config, newKey, log); err != nil {
			t.Fatalf("Rotate() again error = %v; want nil", err)
		}
		f.keys[0] = next
		f.start(t)
		for _, file := range files {
			f.visitor(t).download(t, file.url).must(t, http.StatusOK)
		}
	})
}

// TestRotateWithAnUnknownKey has a site that did not record its key, and a config with another one.
func TestRotateWithAnUnknownKey(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		file := f.anonymous(t).upload(t, "a.txt", []byte("hello"), nil)
		f.stop(t)
		f.execute(t, "UPDATE settings SET master_key_id = ''")
		right := f.keys[0]
		f.keys[0] = randomKey()
		wrong := f.load(t)
		want := fileformat.ErrMasterKey
		if strings.HasPrefix(f.url, "sqlite://") { // the key of the database is wrong too
			want = server.ErrWrongMasterKey
		}
		if _, err := server.Rotate(t.Context(), wrong, newKey(t), slog.New(slog.DiscardHandler)); !errors.Is(err, want) {
			t.Errorf("Rotate() from the wrong key error = %v for the file %s; want %v", err, file.id, want)
		}
		f.keys[0] = right
	})
}

// object paths come from the storage itself, so tests do not repeat its layout.
func (f *fixture) find(t testing.TB, id string, wanted func(size int64) bool) string {
	t.Helper()
	for _, folder := range f.folders {
		var found string
		err := filepath.WalkDir(folder, func(path string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasPrefix(entry.Name(), id) {
				return err
			}
			info, err := entry.Info()
			if err == nil && wanted(info.Size()) {
				found = path
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if found != "" {
			return found
		}
	}
	t.Fatalf("no object of %s", id)
	return ""
}

func (f *fixture) metaPath(t testing.TB, id string) string {
	t.Helper()
	return f.find(t, id, func(size int64) bool { return size == fileformat.MetaSize })
}

func (f *fixture) removeMeta(t testing.TB, id string) {
	t.Helper()
	if err := os.Remove(f.metaPath(t, id)); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) contentOf(t testing.TB, id string) []byte {
	t.Helper()
	content, err := os.ReadFile(f.find(t, id, func(size int64) bool { return size != fileformat.MetaSize }))
	if err != nil {
		t.Fatal(err)
	}
	return content
}
