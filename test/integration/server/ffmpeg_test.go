//go:build integration

package server_test

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/color"
	_ "image/jpeg" // for image.Decode
	_ "image/png"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/server"
	"github.com/retouching/dxd.moe/test/databasetest"
)

// media makes test files with ffmpeg.
type media struct{ program, folder string }

func newMedia(t *testing.T) *media {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the Windows machines of the CI have no ffmpeg")
	}
	program, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatalf("these tests need ffmpeg: %v", err)
	}
	return &media{program: program, folder: t.TempDir()}
}

// make runs ffmpeg and returns the file it wrote. A name between angle brackets is an earlier file.
func (m *media) make(t *testing.T, name string, arguments ...string) []byte {
	t.Helper()
	list := []string{"-nostdin", "-loglevel", "error", "-y"}
	for _, argument := range arguments {
		if earlier, found := strings.CutPrefix(argument, "<"); found {
			argument = filepath.Join(m.folder, earlier)
		}
		list = append(list, argument)
	}
	file := filepath.Join(m.folder, name)
	if output, err := exec.CommandContext(t.Context(), m.program, append(list, file)...).CombinedOutput(); err != nil {
		t.Fatalf("make %s: %v\n%s", name, err, output)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// pictureBlock is a PNG cover in the comments of an Ogg file, as FLAC defines it.
func pictureBlock(cover []byte) string {
	number := func(data []byte, value int) []byte { return binary.BigEndian.AppendUint32(data, uint32(value)) }
	const frontCover, kind = 3, "image/png"
	block := append(number(number(nil, frontCover), len(kind)), kind...)
	block = append(block, make([]byte, 5*4)...) // no description, and no size
	return base64.StdEncoding.EncodeToString(append(number(block, len(cover)), cover...))
}

// nearest names the test color that looks the most like a pixel.
func nearest(pixel color.Color) string {
	r, g, b, _ := pixel.RGBA()
	name, best := "", int64(-1)
	for candidate, want := range map[string][3]int64{"red": {255, 0, 0}, "green": {0, 255, 0}, "blue": {0, 0, 255}, "yellow": {255, 255, 0}, "nothing": {}} {
		var distance int64
		for i, value := range []uint32{r, g, b} {
			gap := int64(value>>8) - want[i]
			distance += gap * gap
		}
		if best < 0 || distance < best {
			name, best = candidate, distance
		}
	}
	return name
}

func sample(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "internal", "thumbnail", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestFFmpegThumbnails(t *testing.T) {
	t.Parallel()
	m := newMedia(t)
	url := databasetest.Engines()[0].NewURL(t)
	databasetest.Migrate(t, url)
	f := newFixture(t, url, "memory://")
	f.ffmpeg = m.program
	f.start(t)
	p := f.member(t, database.RoleUser)

	// One color per quarter, after a black start.
	const quarters = `color=black:s=640x360:r=10:d=0.5[start];
		color=red:s=320x180:r=10:d=2.5[a];color=lime:s=320x180:r=10:d=2.5[b];color=blue:s=320x180:r=10:d=2.5[c];color=yellow:s=320x180:r=10:d=2.5[d];
		[a][b]hstack[top];[c][d]hstack[bottom];[top][bottom]vstack[all];[start][all]concat[video];sine=d=3[sound]`
	base := m.make(t, "base.mp4", "-filter_complex", quarters, "-map", "[video]", "-map", "[sound]", "-pix_fmt", "yuv420p", "-c:v", "libx264", "-c:a", "aac")
	cover := m.make(t, "cover.png", "-ss", "2", "-i", "<base.mp4", "-frames:v", "1")
	withCover := []string{"-i", "<base.mp4", "-i", "<cover.png", "-map", "0:a", "-map", "1", "-disposition:v", "attached_pic"}
	upright := []string{"red", "green", "blue", "yellow"}
	for _, test := range []struct {
		name          string
		data          []byte
		width, height int // 0 for a file without a thumbnail
		quarters      []string
	}{
		{"base.mp4", base, 512, 288, upright},
		{"turned.mov", m.make(t, "turned.mov", "-display_rotation", "90", "-i", "<base.mp4", "-c", "copy"), 288, 512, []string{"green", "yellow", "red", "blue"}},
		{"wide.mp4", m.make(t, "wide.mp4", "-i", "<base.mp4", "-vf", "setsar=2", "-c:v", "libx264"), 512, 144, upright},
		{"short.mp4", m.make(t, "short.mp4", "-ss", "2", "-i", "<base.mp4", "-t", "0.3", "-c:v", "libx264"), 512, 288, upright},
		{"small.webm", m.make(t, "small.webm", "-i", "<base.mp4", "-vf", "scale=160:90", "-c:v", "libvpx-vp9", "-an"), 160, 90, upright},
		{"base.mkv", m.make(t, "base.mkv", "-i", "<base.mp4", "-c", "copy"), 512, 288, upright},
		{"base.avi", m.make(t, "base.avi", "-i", "<base.mp4", "-c:v", "mpeg4", "-c:a", "libmp3lame"), 512, 288, upright},
		{"base.ts", m.make(t, "base.ts", "-i", "<base.mp4", "-c", "copy"), 512, 288, upright},
		{"base.3gp", m.make(t, "base.3gp", "-i", "<base.mp4", "-c", "copy"), 512, 288, upright},
		{"base.flv", m.make(t, "base.flv", "-i", "<base.mp4", "-c", "copy"), 512, 288, upright},
		{"base.wmv", m.make(t, "base.wmv", "-i", "<base.mp4", "-c:v", "wmv2", "-c:a", "wmav2"), 512, 288, upright},
		{"base.mpg", m.make(t, "base.mpg", "-i", "<base.mp4", "-r", "25", "-c:v", "mpeg2video", "-c:a", "mp2"), 512, 288, upright},
		{"cover.ogg", m.make(t, "cover.ogg", "-i", "<base.mp4", "-vn", "-c:a", "libopus", "-metadata", "METADATA_BLOCK_PICTURE="+pictureBlock(cover)), 512, 288, upright},
		{"cover.mp3", m.make(t, "cover.mp3", append(withCover, "-c:a", "libmp3lame")...), 512, 288, upright},
		{"cover.flac", m.make(t, "cover.flac", append(withCover, "-c:a", "flac")...), 512, 288, upright},
		{"cover.m4a", m.make(t, "cover.m4a", append(withCover, "-c:a", "copy", "-c:v", "copy")...), 512, 288, upright},
		{"theora.ogv", sample(t, "theora.ogv"), 320, 180, upright},
		{"photo.heic", sample(t, "tiles.heic"), 341, 512, []string{"blue", "red", "yellow", "green"}}, // the second photo of the file, turned
		{"large.heic", sample(t, "large.heic"), 512, 512, []string{"blue", "red", "blue", "red"}},     // 67 megapixels in 256 tiles
		{"transparent.avif", sample(t, "transparent.avif"), 400, 300, []string{"red", "nothing", "nothing", "nothing"}},
		{"sound.mp3", m.make(t, "sound.mp3", "-i", "<base.mp4", "-vn", "-c:a", "libmp3lame"), 0, 0, nil},
		{"cut.mp4", base[:len(base)/2], 0, 0, nil}, // its index is at the end
	} {
		id := p.upload(t, test.name, test.data, nil).id
		f.services.Thumbnails.MakeAll(t.Context())
		address := p.describe(t, id).thumbnail(t)
		if (address != "") != (test.width > 0) {
			t.Errorf("%s: thumbnail_url = %q; want a thumbnail = %v", test.name, address, test.width > 0)
			continue
		}
		if address == "" {
			continue
		}
		picture, _, err := image.Decode(bytes.NewReader(p.download(t, address).must(t, http.StatusOK).body))
		if err != nil {
			t.Fatalf("%s: %v", test.name, err)
		}
		if size := picture.Bounds().Size(); size.X != test.width || size.Y != test.height {
			t.Errorf("%s: size = %v; want %dx%d", test.name, size, test.width, test.height)
		}
		for i, want := range test.quarters {
			x, y := test.width*(1+2*(i%2))/4, test.height*(1+2*(i/2))/4
			if got := nearest(picture.At(x, y)); got != want {
				t.Errorf("%s: quarter %d is %s; want %s", test.name, i, got, want)
			}
		}
	}
}

func TestServerWithoutItsFFmpeg(t *testing.T) {
	t.Parallel()
	url := databasetest.Engines()[0].NewURL(t)
	databasetest.Migrate(t, url)
	f := newFixture(t, url, "memory://")
	f.ffmpeg = filepath.Join(t.TempDir(), "ffmpeg")
	if _, err := server.Open(t.Context(), f.load(t), f.options()); err == nil || !strings.Contains(err.Error(), "thumbnails.ffmpeg") {
		t.Errorf("Open() error = %v; want the name of the setting", err)
	}
	// The commands do not need it.
	commands, err := server.OpenAccounts(t.Context(), f.load(t), f.options())
	if err != nil {
		t.Fatalf("OpenAccounts() error = %v; want nil", err)
	}
	if err := commands.Close(); err != nil {
		t.Error(err)
	}
}
