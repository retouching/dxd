package thumbnail

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/internal/fileformat"
)

// TestMain also plays ffmpeg: the service runs the test program itself, with the arguments of ffmpeg.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && (os.Args[1] == "-nostdin" || os.Args[1] == "-version") {
		os.Exit(fakeFFmpeg())
	}
	os.Exit(m.Run())
}

// Contents that tell the fake ffmpeg what to do.
const (
	giveFrame  = "frame"  // answers with a picture
	giveLate   = "short"  // has no frame after the first second
	giveNoise  = "noise"  // answers with something else than a picture
	giveLarge  = "large"  // answers with a picture larger than asked
	giveFlood  = "flood"  // never stops to answer
	giveDamage = "damage" // fails
	giveHang   = "hang"   // never answers
)

// fakeFFmpeg returns 0 when its answer is right, 1 for a damaged file, and 2 when dxd did not start it as it should.
func fakeFFmpeg() int {
	if os.Args[1] == "-version" {
		_, _ = os.Stdout.WriteString(versionOf("fake", 62, 12))
		return 0
	}
	argument := func(name string) string {
		if at := slices.Index(os.Args, name); at >= 0 && at+1 < len(os.Args) {
			return os.Args[at+1]
		}
		return ""
	}
	proxy, err := url.Parse(os.Getenv("http_proxy"))
	if err != nil || proxy.User == nil {
		return 2
	}
	password, _ := proxy.User.Password()
	extra := slices.ContainsFunc(os.Environ(), func(variable string) bool {
		return !strings.HasPrefix(variable, "http_proxy=") && !strings.HasPrefix(strings.ToUpper(variable), "SYSTEMROOT=")
	})
	if password == "" || strings.Contains(strings.Join(os.Args, " "), password) || extra {
		return 2
	}
	if argument("-protocol_whitelist") != "http,tcp" || argument("-f") != "mov" {
		return 2
	}
	client := http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxy)}}
	answer, err := client.Get(argument("-i")) //nolint:noctx // the service stops the program
	if err != nil {
		return 1
	}
	defer func() { _ = answer.Body.Close() }()
	content, err := io.ReadAll(answer.Body)
	if err != nil || answer.StatusCode != http.StatusOK || limited() != nil {
		return 1
	}
	action, _, _ := strings.Cut(string(content), " ")
	switch {
	case action == giveFrame, action == giveLate && argument("-ss") == "":
		_ = png.Encode(os.Stdout, corners(side, side/2))
	case action == giveNoise:
		_, _ = os.Stdout.WriteString("noise")
	case action == giveLarge:
		_ = png.Encode(os.Stdout, corners(side+1, 1))
	case action == giveFlood:
		for err == nil {
			_, err = os.Stdout.Write(make([]byte, 1<<16))
		}
	case action == giveDamage:
		return 1
	case action == giveHang:
		time.Sleep(time.Hour)
	}
	return 0
}

// versionOf is what ffmpeg says about itself.
func versionOf(name string, major, minor int) string {
	return fmt.Sprintf("ffmpeg version %s Copyright (c) 2000-2026 the FFmpeg developers\nlibavutil      60. 26.100 / 60. 26.100\n"+
		"libavformat    %d. %2d.100 / %d. %2d.100\n", name, major, minor, major, minor)
}

// video stores a file that the fake ffmpeg reads.
func video(t *testing.T, action string) *fixture {
	t.Helper()
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	f := newFixture(t, "video/mp4", []byte(action+" "+strings.Repeat("x", 3*fileformat.ChunkSize)))
	f.ffmpeg.path = program
	return f
}

func TestVideo(t *testing.T) {
	t.Parallel()
	for _, action := range []string{giveFrame, giveLate} {
		f := video(t, action)
		f.MakeAll(t.Context())
		if !f.queue.made || f.queue.pending != nil || f.log.Len() > 0 {
			t.Fatalf("%s: made = %v, pending = %+v, log = %s; want a thumbnail", action, f.queue.made, f.queue.pending, f.log.String())
		}
		picture, err := jpeg.Decode(bytes.NewReader(f.thumbnail(t)))
		if err != nil {
			t.Fatal(err)
		}
		if size := picture.Bounds().Size(); size.X != side || size.Y != side/2 {
			t.Errorf("%s: size = %v; want the one of the answer", action, size)
		}
		checkCorners(t, action, picture, red, green, blue, yellow)
	}
}

func TestVideoWithoutPicture(t *testing.T) {
	t.Parallel()
	for _, action := range []string{giveNoise, giveLarge, giveFlood, giveDamage, "nothing"} {
		f := video(t, action)
		f.MakeAll(t.Context())
		if f.queue.made || f.queue.pending != nil || f.queue.taken != 1 || f.log.Len() > 0 {
			t.Errorf("%s: made = %v, pending = %+v after %d tries, log = %s; want no thumbnail after one", action, f.queue.made, f.queue.pending, f.queue.taken, f.log.String())
		}
	}
}

// TestVideoTriedAgain covers the failures that do not come from the video.
func TestVideoTriedAgain(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(f *fixture){
		"no program": func(f *fixture) { f.ffmpeg.path = filepath.Join(t.TempDir(), "ffmpeg") },
		"storage":    func(f *fixture) { f.storage.content = errors.New("disk failure") },
	} {
		f := video(t, giveFrame)
		change(f)
		f.MakeAll(t.Context())
		if f.queue.made || f.queue.pending == nil || f.queue.pending.NextTry <= now || !strings.Contains(f.log.String(), "thumbnail not made") {
			t.Errorf("%s: made = %v, pending = %+v, log = %s; want another try", name, f.queue.made, f.queue.pending, f.log.String())
		}
	}
}

// TestVideoStops stops the service while ffmpeg works.
func TestVideoStops(t *testing.T) {
	t.Parallel()
	f := video(t, giveHang)
	ctx, stop := context.WithCancel(t.Context())
	f.storage.at = func(offset int64) {
		if offset > fileformat.ChunkSize {
			stop()
		}
	}
	start := time.Now()
	f.MakeAll(ctx)
	if f.queue.pending == nil || f.queue.pending.Tries != 0 || f.queue.made {
		t.Errorf("made = %v, pending = %+v; want the thumbnail for the next start", f.queue.made, f.queue.pending)
	}
	if took := time.Since(start); took > limit/2 {
		t.Errorf("MakeAll() took %v after a stop; want ffmpeg to be stopped at once", took)
	}
}

func TestProxyPassword(t *testing.T) {
	t.Parallel()
	content := &proxy{password: "right", open: func() (*source, error) { return sourceOf(t, []byte("hello")), nil }}
	for password, want := range map[string]int{"": http.StatusProxyAuthRequired, "wrong": http.StatusProxyAuthRequired, "right": http.StatusOK} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, contentURL, nil)
		if password != "" {
			request.SetBasicAuth(proxyUser, password)
			request.Header["Proxy-Authorization"] = request.Header["Authorization"]
		}
		answer := httptest.NewRecorder()
		content.ServeHTTP(answer, request)
		if answer.Code != want || (answer.Body.String() == "hello") != (want == http.StatusOK) {
			t.Errorf("password %q: answer = %d %q; want %d", password, answer.Code, answer.Body, want)
		}
	}
}

func TestCheck(t *testing.T) {
	t.Parallel()
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for path, valid := range map[string]bool{"": true, program: true, filepath.Join(t.TempDir(), "ffmpeg"): false} {
		if err := New(Options{FFmpeg: path}).Check(t.Context()); (err == nil) != valid {
			t.Errorf("Check() with %q error = %v; want valid = %v", path, err, valid)
		}
	}
	if other, err := exec.LookPath("go"); err != nil {
		t.Error(err)
	} else if err := New(Options{FFmpeg: other}).Check(t.Context()); err == nil {
		t.Error("Check() with another program error = nil; want an error")
	}
}

func TestVersion(t *testing.T) {
	t.Parallel()
	for answer, want := range map[string]error{
		versionOf("6.1.1-3ubuntu5", 60, 16): errOldFFmpeg, versionOf("8.0", 62, 3): errOldFFmpeg, versionOf("8.1", 62, 12): nil,
		versionOf("N-120000-gabcdef", 63, 1): nil, "ffmpeg version 8.1\n": errNotFFmpeg, "libavformat 62. 12.100": errNotFFmpeg, "": errNotFFmpeg,
	} {
		if err := checkVersion([]byte(answer)); !errors.Is(err, want) {
			t.Errorf("checkVersion(%q) error = %v; want %v", answer, err, want)
		}
	}
}

func TestStreamOf(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		data   []byte
		stream string
		want   error
	}{
		"second photo, in tiles": {sample(t, "tiles.heic"), "g:1", nil},
		"one piece":              {sample(t, "transparent.avif"), "i:1", nil},
		"no main picture":        {[]byte("\x00\x00\x00\x14ftypavif\x00\x00\x00\x00avif"), "", errNoPicture},
	} {
		stream, err := streamOf(func() (*source, error) { return sourceOf(t, test.data), nil })
		if stream != test.stream || !errors.Is(err, test.want) {
			t.Errorf("%s: streamOf() = %q, %v; want %q, %v", name, stream, err, test.stream, test.want)
		}
	}
	failure := errors.New("disk failure")
	if _, err := streamOf(func() (*source, error) { return nil, failure }); !errors.Is(err, failure) {
		t.Errorf("streamOf() without the storage error = %v; want the one of the storage", err)
	}
}

func TestMakesWithFFmpeg(t *testing.T) {
	t.Parallel()
	without, with := New(Options{}), New(Options{FFmpeg: "ffmpeg"})
	for kind, want := range map[string][2]bool{
		"image/jpeg": {true, true}, "video/mp4": {false, true}, "video/ogg; codecs=theora": {false, true}, "audio/mpeg": {false, true},
		"image/heic": {false, true}, "image/avif": {false, true}, "image/tiff": {false, false}, "audio/mpegurl": {false, false}, "text/plain": {false, false},
	} {
		if got := [2]bool{without.Makes(kind), with.Makes(kind)}; got != want {
			t.Errorf("Makes(%s) without and with ffmpeg = %v; want %v", kind, got, want)
		}
	}
}
