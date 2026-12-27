package thumbnail

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"golang.org/x/image/bmp"

	"github.com/retouching/dxd.moe/internal/fileformat"
)

// object is a content object in memory.
type object struct{ data []byte }

func (o *object) WriteAt(p []byte, offset int64) (int, error) {
	if end := int(offset) + len(p); end > len(o.data) {
		o.data = append(o.data, make([]byte, end-len(o.data))...)
	}
	return copy(o.data[offset:], p), nil
}

func (o *object) ReadAt(p []byte, offset int64) (int, error) {
	return bytes.NewReader(o.data).ReadAt(p, offset)
}

// sourceOf encrypts a file and opens it like the service.
func sourceOf(t testing.TB, data []byte) *source {
	t.Helper()
	stored, key := &object{}, fileformat.NewFileKey()
	writer, err := fileformat.NewWriter(stored, key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.WriteAll(bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	reader, err := fileformat.NewReader(stored, key, int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	return &source{reader: reader, size: int64(len(data)), stopped: func() error { return nil }}
}

func sample(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// The colors of the test images.
type testColor int

const (
	red testColor = iota
	green
	blue
	yellow
)

func (c testColor) rgba() color.RGBA {
	return [...]color.RGBA{{R: 255, A: 255}, {G: 255, A: 255}, {B: 255, A: 255}, {R: 255, G: 255, A: 255}}[c]
}

// corners has one color per quarter: red, green, blue and yellow, from left to right, then from top to bottom.
func corners(width, height int) *image.RGBA {
	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	for i := range testColor(4) {
		left, top := int(i%2)*(width/2), int(i/2)*(height/2)
		draw.Draw(picture, image.Rect(left, top, width, height), image.NewUniform(i.rgba()), image.Point{}, draw.Src)
	}
	return picture
}

func encoded(t testing.TB, write func(w io.Writer) error) []byte {
	t.Helper()
	var data bytes.Buffer
	if err := write(&data); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func jpegOf(t testing.TB, picture image.Image) []byte {
	return encoded(t, func(w io.Writer) error { return jpeg.Encode(w, picture, nil) })
}

func pngOf(t testing.TB, picture image.Image) []byte {
	return encoded(t, func(w io.Writer) error { return png.Encode(w, picture) })
}

// checkCorners compares the middle of each quarter, since a lossy image changes the colors a little.
func checkCorners(t *testing.T, name string, picture image.Image, want ...testColor) {
	t.Helper()
	bounds := picture.Bounds()
	for i, quarter := range want {
		expected := quarter.rgba()
		x, y := bounds.Min.X+(1+2*(i%2))*bounds.Dx()/4, bounds.Min.Y+(1+2*(i/2))*bounds.Dy()/4
		got := color.RGBAModel.Convert(picture.At(x, y)).(color.RGBA)
		for _, channel := range [][2]uint8{{got.R, expected.R}, {got.G, expected.G}, {got.B, expected.B}, {got.A, expected.A}} {
			if difference := int(channel[0]) - int(channel[1]); difference < -40 || difference > 40 {
				t.Errorf("%s: color at %d,%d = %v; want about %v", name, x, y, got, expected)
				break
			}
		}
	}
}

func TestFormats(t *testing.T) {
	t.Parallel()
	picture := corners(64, 48)
	paletted := image.NewPaletted(picture.Rect, color.Palette{red.rgba(), green.rgba(), blue.rgba(), yellow.rgba()})
	for y := range 48 {
		for x := range 64 {
			paletted.Set(x, y, picture.At(x, y))
		}
	}
	other := image.NewPaletted(picture.Rect, paletted.Palette)
	for name, test := range map[string]struct {
		kind string
		data []byte
	}{
		"JPEG":                   {"image/jpeg", jpegOf(t, picture)},
		"progressive JPEG":       {"image/jpeg", sample(t, "progressive.jpg")},
		"CMYK JPEG":              {"image/jpeg", sample(t, "cmyk.jpg")},
		"JPEG with useless data": {"image/jpeg", bytes.Replace(jpegOf(t, picture), []byte("\xff\xdb"), []byte("\x00\x01\xff\xff\xff\xdb"), 1)},
		"PNG":                    {"image/png", pngOf(t, picture)},
		"GIF": {"image/gif", encoded(t, func(w io.Writer) error {
			return gif.EncodeAll(w, &gif.GIF{Image: []*image.Paletted{paletted, other}, Delay: []int{1, 1}})
		})},
		"BMP":                    {"image/bmp", encoded(t, func(w io.Writer) error { return bmp.Encode(w, picture) })},
		"WebP":                   {"image/webp", sample(t, "opaque-lossy.webp")},
		"animated WebP":          {"image/webp", sample(t, "animated-lossy.webp")},
		"animated lossless WebP": {"image/webp", sample(t, "animated-lossless.webp")},
	} {
		small, err := decodeImage(sourceOf(t, test.data), test.kind)
		if err != nil {
			t.Errorf("%s: decodeImage() error = %v; want nil", name, err)
			continue
		}
		if small.Rect != picture.Rect {
			t.Errorf("%s: size = %v; want %v", name, small.Rect, picture.Rect)
		}
		checkCorners(t, name, small, red, green, blue, yellow)
	}
}

// withOrientation adds an EXIF to a JPEG image.
func withOrientation(data []byte, orientation byte) []byte {
	exif := "Exif\x00\x00MM\x00*\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00" + string([]byte{orientation}) + "\x00\x00\x00\x00\x00\x00"
	segment := binary.BigEndian.AppendUint16([]byte{0xff, 0xe1}, uint16(len(exif)+2))
	return append(append(append([]byte{}, data[:2]...), append(segment, exif...)...), data[2:]...)
}

func TestOrientations(t *testing.T) {
	t.Parallel()
	data := jpegOf(t, corners(64, 48))
	for orientation, want := range map[byte][]testColor{
		1: {red, green, blue, yellow},
		2: {green, red, yellow, blue},
		3: {yellow, blue, green, red},
		4: {blue, yellow, red, green},
		5: {red, blue, green, yellow},
		6: {blue, red, yellow, green},
		7: {yellow, green, blue, red},
		8: {green, yellow, red, blue},
		9: {red, green, blue, yellow}, // not valid
	} {
		small, err := decodeImage(sourceOf(t, withOrientation(data, orientation)), "image/jpeg")
		if err != nil {
			t.Fatal(err)
		}
		size := image.Rect(0, 0, 64, 48)
		if orientation >= 5 && orientation <= 8 {
			size = image.Rect(0, 0, 48, 64)
		}
		if small.Rect != size {
			t.Errorf("orientation %d: size = %v; want %v", orientation, small.Rect, size)
		}
		checkCorners(t, "orientation "+string('0'+rune(orientation)), small, want...)
	}
}

func TestSizes(t *testing.T) {
	t.Parallel()
	for _, test := range [][4]int{
		{1, 1, 1, 1}, {512, 512, 512, 512}, {513, 512, 512, 511}, {512, 1024, 256, 512}, {2100, 1400, 512, 341}, {1400, 2100, 341, 512},
		{5000, 2, 512, 1}, {2, 5000, 1, 512},
	} {
		small := shrink(corners(test[0], test[1]))
		if small.Rect != image.Rect(0, 0, test[2], test[3]) {
			t.Errorf("shrink() of %dx%d = %v; want %dx%d", test[0], test[1], small.Rect, test[2], test[3])
		}
		if test[2] > 1 && test[3] > 1 {
			checkCorners(t, "shrink()", small, red, green, blue, yellow)
		}
	}
	// A part of an image keeps its own origin.
	part := corners(1200, 800).SubImage(image.Rect(600, 0, 1200, 800))
	checkCorners(t, "part", shrink(part), green, green, yellow, yellow)
}

func TestEncode(t *testing.T) {
	t.Parallel()
	opaque := corners(64, 48)
	data, err := encode(opaque)
	if err != nil || !bytes.HasPrefix(data, []byte{0xff, 0xd8}) {
		t.Errorf("encode() = %x, %v; want a JPEG image", data[:min(4, len(data))], err)
	}
	opaque.SetRGBA(0, 0, color.RGBA{})
	if data, err = encode(opaque); err != nil || !bytes.HasPrefix(data, []byte("\x89PNG")) {
		t.Fatalf("encode() of a transparent image = %x, %v; want a PNG image", data[:min(4, len(data))], err)
	}
	if picture, err := png.Decode(bytes.NewReader(data)); err != nil {
		t.Error(err)
	} else if _, _, _, alpha := picture.At(0, 0).RGBA(); alpha != 0 {
		t.Errorf("alpha = %d; want a transparent corner", alpha)
	}
	// The largest thumbnail fits in its object.
	noise := image.NewRGBA(image.Rect(0, 0, side, side))
	state := uint32(1)
	for i := range noise.Pix {
		state = state*1664525 + 1013904223
		noise.Pix[i] = byte(state >> 24)
	}
	if data, err = encode(noise); err != nil || len(data) > fileformat.MaxThumbnail {
		t.Errorf("encode() of noise = %d bytes, %v; want at most %d", len(data), err, fileformat.MaxThumbnail)
	}
}

// TestRefusedImages checks files without a thumbnail. None of them can be tried again.
func TestRefusedImages(t *testing.T) {
	t.Parallel()
	huge := func(data []byte, sizes ...int) []byte { // positions of the numbers of the width and the height
		for _, position := range sizes {
			data[position], data[position+1] = 0xff, 0xf0
		}
		return data
	}
	photo := jpegOf(t, corners(64, 48))
	frame := bytes.Index(photo, []byte{0xff, 0xc0})
	screenshot := pngOf(t, corners(64, 48))
	for name, test := range map[string]struct {
		kind string
		data []byte
	}{
		"huge JPEG":             {"image/jpeg", huge(bytes.Clone(photo), frame+5, frame+7)},
		"huge PNG":              {"image/png", huge(bytes.Clone(screenshot), 18, 22)},
		"cut JPEG":              {"image/jpeg", photo[:len(photo)/2]},
		"cut PNG":               {"image/png", screenshot[:len(screenshot)/2]},
		"text":                  {"image/jpeg", []byte("not an image")},
		"empty file":            {"image/webp", nil},
		"cut WebP":              {"image/webp", sample(t, "animated-lossy.webp")[:60]},
		"WebP without a frame":  {"image/webp", bytes.Replace(sample(t, "animated-lossy.webp"), []byte("ANMF"), []byte("JUNK"), 2)},
		"WebP with a cut frame": {"image/webp", bytes.Replace(sample(t, "animated-lossy.webp"), []byte("ANMF\xe2\x00"), []byte("ANMF\xe2\x7f"), 1)},
		"unknown type":          {"image/x-unknown", photo},
	} {
		if _, err := decodeImage(sourceOf(t, test.data), test.kind); !errors.Is(err, errNoPicture) {
			t.Errorf("%s: decodeImage() error = %v; want errNoPicture", name, err)
		}
	}
}

func TestSourceFailures(t *testing.T) {
	t.Parallel()
	data := pngOf(t, corners(64, 48))
	stop := errors.New("the server stops")
	content := sourceOf(t, data)
	content.stopped = func() error { return stop }
	if _, err := decodeImage(content, "image/png"); !errors.Is(err, stop) || errors.Is(err, errNoPicture) {
		t.Errorf("decodeImage() error = %v; want the reason of the stop, so it can be tried again", err)
	}
	stored := &object{}
	reader, err := fileformat.NewReader(stored, fileformat.NewFileKey(), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	damaged := &source{reader: reader, size: int64(len(data)), stopped: func() error { return nil }}
	if _, err := decodeImage(damaged, "image/png"); !errors.Is(err, fileformat.ErrCorrupt) {
		t.Errorf("decodeImage() of a damaged object error = %v; want ErrCorrupt", err)
	}
}

// TestDecoderMemory compares the memory of each decoder with the most that the limit expects.
func TestDecoderMemory(t *testing.T) { //nolint:paralleltest // the other tests would count too
	const width, height, slack = 800, 600, 1 << 20
	picture := corners(width, height)
	deep := image.NewNRGBA64(picture.Rect)
	for y := range height {
		for x := range width {
			deep.Set(x, y, color.NRGBA64{R: uint16(x * y), A: 0x7fff})
		}
	}
	for name, test := range map[string]struct {
		kind string
		data []byte
	}{
		"JPEG":       {"image/jpeg", jpegOf(t, picture)},
		"PNG":        {"image/png", pngOf(t, picture)},
		"16-bit PNG": {"image/png", pngOf(t, deep)},
		"GIF":        {"image/gif", encoded(t, func(w io.Writer) error { return gif.Encode(w, picture, nil) })},
		"BMP":        {"image/bmp", encoded(t, func(w io.Writer) error { return bmp.Encode(w, picture) })},
	} {
		decoder := decoderOf(test.kind)
		config, err := decoder.config(bytes.NewReader(test.data))
		if err != nil {
			t.Fatal(err)
		}
		expected := decoder.memory(config)
		if test.kind == "image/jpeg" {
			if expected, err = jpegMemory(bytes.NewReader(test.data)); err != nil {
				t.Fatal(err)
			}
		}
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		if _, err := decoder.decode(bytes.NewReader(test.data)); err != nil {
			t.Fatal(err)
		}
		runtime.ReadMemStats(&after)
		if used := int64(after.TotalAlloc - before.TotalAlloc); used > expected+slack {
			t.Errorf("%s: decoding used %d bytes; want at most %d", name, used, expected)
		}
	}
}

func TestJPEGMemory(t *testing.T) {
	t.Parallel()
	frame := func(marker byte, width, height uint16, ratios ...byte) []byte {
		data := binary.BigEndian.AppendUint16([]byte{0xff, 0xd8, 0xff, marker}, uint16(8+3*len(ratios)))
		data = binary.BigEndian.AppendUint16(append(data, 8), height)
		data = append(binary.BigEndian.AppendUint16(data, width), byte(len(ratios)))
		for i, ratio := range ratios {
			data = append(data, byte(i+1), ratio, 0)
		}
		return data
	}
	for name, test := range map[string]struct {
		data []byte
		want int64
	}{
		"gray":                    {frame(0xc0, 1600, 800, 0x22), 1600 * 800},
		"4:2:0":                   {frame(0xc0, 1600, 800, 0x22, 0x11, 0x11), 1600 * 800 * 3 / 2},
		"4:4:4":                   {frame(0xc1, 1600, 800, 0x11, 0x11, 0x11), 1600 * 800 * 3},
		"whole blocks":            {frame(0xc0, 1, 1, 0x22, 0x11, 0x11), 16 * 16 * 3 / 2},
		"progressive 4:2:0":       {frame(0xc2, 1600, 800, 0x22, 0x11, 0x11), 1600 * 800 * 3 / 2 * 5},
		"four colors":             {frame(0xc0, 1600, 800, 0x11, 0x11, 0x11, 0x11), 1600 * 800 * 8},
		"200-megapixel photo":     {frame(0xc0, 16320, 12240, 0x22, 0x11, 0x11), 16320 * 12240 * 3 / 2},
		"no share for the colors": {frame(0xc0, 1600, 800, 0, 0, 0), 0},
		"cut":                     {frame(0xc0, 1600, 800, 0x11)[:12], 0},
	} {
		got, err := jpegMemory(bytes.NewReader(test.data))
		if got != test.want || (err == nil) != (test.want > 0) {
			t.Errorf("%s: jpegMemory() = %d, %v; want %d", name, got, err, test.want)
		}
	}
	if needed, err := jpegMemory(bytes.NewReader(sample(t, "cmyk.jpg"))); err != nil || needed <= 64*48*4 {
		t.Errorf("jpegMemory() of a CMYK image = %d, %v; want more than one image", needed, err)
	}
}

// FuzzHeaders reads damaged headers. The decoders have their own fuzzing.
func FuzzHeaders(f *testing.F) {
	for _, name := range []string{"progressive.jpg", "cmyk.jpg", "animated-lossy.webp", "animated-lossless.webp", "opaque-lossy.webp", "tiles.heic"} {
		f.Add(sample(f, name))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if needed, err := jpegMemory(bytes.NewReader(data)); needed < 0 {
			t.Errorf("jpegMemory() = %d, %v; want a positive size", needed, err)
		}
		if stream, err := streamOf(func() (*source, error) { return sourceOf(t, data), nil }); (stream == "") != (err != nil) {
			t.Errorf("streamOf() = %q, %v; want a stream or an error", stream, err)
		}
		reader, err := firstFrame(sourceOf(t, data))
		if err != nil {
			return
		}
		frame, err := io.ReadAll(reader)
		if err != nil || len(frame) > len(data) {
			t.Errorf("firstFrame() gives %d bytes, %v; want at most the %d of the file", len(frame), err, len(data))
		}
	})
}
