//go:build integration

package server_test

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/test/databasetest"
	"github.com/retouching/dxd.moe/test/proxytest"
	"github.com/retouching/dxd.moe/test/servicetest"
	"github.com/retouching/dxd.moe/test/waittest"
)

const (
	clamd = "127.0.0.1:55310" // in test/compose.yaml
	// threat is what the only signature of test/clamav/test.ndb finds.
	threat = "a threat for the tests of dxd"
)

// withClamAV prepares a server that scans the files from 1 to 2 MiB.
func withClamAV(t *testing.T, address string) *fixture {
	t.Helper()
	url := databasetest.Engines()[0].NewURL(t)
	databasetest.Migrate(t, url)
	f := newFixture(t, url, "memory://")
	f.clamav = fmt.Sprintf("[clamav]\nurl = \"tcp://%s\"\nmin_size = 1\nmax_size = 2\n", address)
	return f
}

// endingWith returns a file of this size with a text at its end.
func endingWith(text string, size int) []byte {
	return append(randomBytes(size-len(text)), text...)
}

func zipped(t *testing.T, contents ...[]byte) []byte {
	t.Helper()
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	for i, content := range contents {
		entry, err := writer.Create(fmt.Sprintf("%d.bin", i))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return archive.Bytes()
}

func TestAntivirus(t *testing.T) {
	t.Parallel()
	servicetest.Need(t)
	f := withClamAV(t, clamd)
	f.start(t)
	f.allowAnonymous(t)
	user, visitor := f.member(t, database.RoleUser), f.anonymous(t)
	for name, data := range map[string][]byte{
		"smallest.bin": endingWith(threat, megabyte),
		"largest.bin":  endingWith(threat, 2*megabyte),
		"archive.zip":  zipped(t, randomBytes(megabyte), bytes.Repeat([]byte(threat), 1000)),
	} {
		for _, extra := range []object{nil, {"visibility": "private", "password": "file password"}} {
			upload := user.started(t, name, data, extra)
			upload.complete(t).want(t, http.StatusUnprocessableEntity, "file_infected")
			upload.with(t, "POST", "/complete").want(t, http.StatusUnauthorized, "upload_refused")
		}
		visitor.shareX(t, visitor.token, "?duration=86400", name, data).want(t, http.StatusUnprocessableEntity, "file_infected")
	}
	if count, used := f.objects(t), f.used(t); count != 0 || used != 0 {
		t.Errorf("%d objects and %d bytes left by the refused files; want none", count, used)
	}

	for name, data := range map[string][]byte{
		"clean.bin":     randomBytes(megabyte + 1000),
		"too small.bin": endingWith(threat, megabyte-1),
		"too large.bin": endingWith(threat, 2*megabyte+1),
	} {
		file := user.upload(t, name, data, nil)
		if got := visitor.download(t, file.url).must(t, http.StatusOK); !bytes.Equal(got.body, data) {
			t.Errorf("%s: the downloaded file is not the uploaded one", name)
		}
	}
}

// TestAntivirusStopped starts dxd before clamd.
func TestAntivirusStopped(t *testing.T) {
	t.Parallel()
	servicetest.Need(t)
	proxy := proxytest.New(t, clamd)
	proxy.Stop()
	f := withClamAV(t, proxy.Address())
	f.start(t)
	user := f.member(t, database.RoleUser)
	key := user.apiKey(t)
	user.upload(t, "small.bin", []byte("hello"), nil)
	clean, infected := user.started(t, "a.bin", randomBytes(megabyte), nil), user.started(t, "b.bin", endingWith(threat, megabyte), nil)
	for _, upload := range []*sending{clean, infected} {
		upload.complete(t).want(t, http.StatusServiceUnavailable, "service_unavailable")
		upload.with(t, "POST", "/complete").want(t, http.StatusServiceUnavailable, "service_unavailable")
	}
	user.shareX(t, key, "", "c.bin", clean.data).want(t, http.StatusServiceUnavailable, "service_unavailable")

	proxy.Start(t)
	clean.with(t, "POST", "/complete").must(t, http.StatusCreated)
	infected.with(t, "POST", "/complete").want(t, http.StatusUnprocessableEntity, "file_infected")
	user.shareX(t, key, "", "c.bin", clean.data).must(t, http.StatusCreated)
}

// slowClamd answers that files are clean, once it can. It counts the connections, and the ones that closed before the answer.
type slowClamd struct {
	address       string
	ready         chan struct{}
	started, left atomic.Int64
}

func newSlowClamd(t *testing.T) *slowClamd {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	slow := &slowClamd{address: listener.Addr().String(), ready: make(chan struct{})}
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go slow.serve(connection)
		}
	}()
	return slow
}

func (s *slowClamd) serve(connection net.Conn) {
	defer func() { _ = connection.Close() }()
	closed := make(chan struct{})
	first := make([]byte, 6)
	_, _ = io.ReadFull(connection, first)
	if string(first) == "zPING\x00" {
		_, _ = connection.Write([]byte("PONG\x00"))
		return
	}
	s.started.Add(1)
	go func() {
		_, _ = io.Copy(io.Discard, connection)
		close(closed)
	}()
	select {
	case <-s.ready:
		_, _ = connection.Write([]byte("stream: OK\x00"))
	case <-closed:
		s.left.Add(1)
	}
}

// TestLongScan ends uploads while the antivirus needs more time than one request can wait.
func TestLongScan(t *testing.T) {
	t.Parallel()
	slow := newSlowClamd(t)
	f := withClamAV(t, slow.address)
	f.scanWait = 20 * time.Millisecond
	f.start(t)
	user := f.member(t, database.RoleUser)
	key := user.apiKey(t)

	cancelled := user.started(t, "cancelled.bin", randomBytes(megabyte), nil)
	cancelled.complete(t).must(t, http.StatusAccepted)
	cancelled.with(t, "DELETE", "").must(t, http.StatusOK)
	waittest.Until(t, "the scan of the cancelled upload stops", func() bool { return slow.left.Load() == 1 })

	upload := user.started(t, "slow.bin", randomBytes(megabyte), nil)
	upload.complete(t).must(t, http.StatusAccepted)
	for range 3 {
		if answer := upload.with(t, "POST", "/complete").must(t, http.StatusAccepted); answer.get(t, "data.scanning") != true {
			t.Errorf("answer = %s during the scan; want scanning", answer.body)
		}
	}
	if count := slow.started.Load(); count != 2 {
		t.Errorf("%d scans for 2 uploads; want 2", count)
	}
	form := make(chan *reply, 1)
	go func() { form <- user.shareX(t, key, "", "form.bin", upload.data) }()
	waittest.Until(t, "the scan of the form starts", func() bool { return slow.started.Load() == 3 })
	for range 5 { // the form waits for longer than an upload in parts would
		upload.with(t, "POST", "/complete").must(t, http.StatusAccepted)
	}
	close(slow.ready)
	(<-form).must(t, http.StatusCreated)
	waittest.Until(t, "the upload ends", func() bool { return upload.with(t, "POST", "/complete").status == http.StatusCreated })
}
