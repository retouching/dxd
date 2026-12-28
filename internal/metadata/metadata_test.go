package metadata_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/retouching/dxd.moe/internal/metadata"
)

// memory is a file in memory.
type memory struct {
	data    []byte
	failure error
}

func (m *memory) ReadAt(p []byte, offset int64) (int, error) {
	return copy(p, m.data[offset:]), m.failure
}

func (m *memory) WriteAt(p []byte, offset int64) (int, error) {
	return copy(m.data[offset:], p), m.failure
}

// clean returns the file without its metadata. A second pass must change nothing.
func clean(t *testing.T, data []byte) []byte {
	t.Helper()
	content := &memory{data: slices.Clone(data)}
	if err := metadata.Clean(content, int64(len(data))); err != nil {
		t.Fatalf("Clean() error = %v", err)
	}
	once := slices.Clone(content.data)
	if err := metadata.Clean(content, int64(len(data))); err != nil || !bytes.Equal(content.data, once) {
		t.Errorf("second Clean() error = %v; want no change", err)
	}
	return once
}

// tiff returns the EXIF data of a camera, with an orientation and secrets.
func tiff(order binary.AppendByteOrder, orientation uint16) []byte {
	data := []byte("MM")
	if order.String() == "LittleEndian" {
		data = []byte("II")
	}
	data = order.AppendUint16(data, 42)
	data = order.AppendUint32(data, 8)
	data = order.AppendUint16(data, 2)
	text := "SECRET camera\x00"
	data = order.AppendUint16(data, 0x010f) // maker
	data = order.AppendUint16(data, 2)
	data = order.AppendUint32(data, uint32(len(text)))
	data = order.AppendUint32(data, 8+2+2*12+4)
	data = order.AppendUint16(data, 0x0112)
	data = order.AppendUint16(data, 3)
	data = order.AppendUint32(data, 1)
	data = order.AppendUint16(data, orientation)
	data = append(data, 0, 0, 0, 0, 0, 0)
	return append(data, text...)
}

// turned is the EXIF data that keeps an orientation alone.
func turned(orientation byte) string {
	return "MM\x00*\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00" + string(rune(orientation)) + "\x00\x00\x00\x00\x00\x00"
}

func picture() *image.Paletted {
	picture := image.NewPaletted(image.Rect(0, 0, 40, 30), color.Palette{color.Black, color.White, color.RGBA{R: 255, A: 255}})
	for i := range picture.Pix {
		picture.Pix[i] = byte(i / 7 % 3)
	}
	return picture
}

func encoded(t *testing.T, encode func(w io.Writer) error) []byte {
	t.Helper()
	var data bytes.Buffer
	if err := encode(&data); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func segment(marker byte, payload string) string {
	return "\xff" + string([]byte{marker}) + string(binary.BigEndian.AppendUint16(nil, uint16(len(payload)+2))) + payload
}

func chunk(kind, payload string) string {
	data := binary.BigEndian.AppendUint32(nil, uint32(len(payload)))
	data = append(data, kind+payload...)
	return string(binary.BigEndian.AppendUint32(data, crc32.ChecksumIEEE([]byte(kind+payload))))
}

func box(kind string, parts ...string) string {
	payload := strings.Join(parts, "")
	return string(binary.BigEndian.AppendUint32(nil, uint32(len(payload)+8))) + kind + payload
}

func number(values ...uint32) string {
	var data []byte
	for _, value := range values {
		data = binary.BigEndian.AppendUint32(data, value)
	}
	return string(data)
}

func short(values ...uint16) string {
	var data []byte
	for _, value := range values {
		data = binary.BigEndian.AppendUint16(data, value)
	}
	return string(data)
}

func wantNoSecret(t *testing.T, name string, before, after []byte) {
	t.Helper()
	if !bytes.Contains(before, []byte("SECRET")) {
		t.Fatalf("%s has no secret to remove", name)
	}
	if len(after) != len(before) {
		t.Errorf("%s has %d bytes; want %d", name, len(after), len(before))
	}
	if i := bytes.Index(after, []byte("SECRET")); i >= 0 {
		t.Errorf("%s still has %q", name, after[i:min(len(after), i+20)])
	}
}

// wantSamePixels decodes both images.
func wantSamePixels(t *testing.T, name string, before, after []byte) {
	t.Helper()
	first, _, err := image.Decode(bytes.NewReader(before))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	second, _, err := image.Decode(bytes.NewReader(after))
	if err != nil {
		t.Errorf("%s cannot be read any more: %v", name, err)
		return
	}
	for y := range first.Bounds().Dy() {
		for x := range first.Bounds().Dx() {
			if first.At(x, y) != second.At(x, y) {
				t.Errorf("%s has another pixel at %d, %d", name, x, y)
				return
			}
		}
	}
}

func TestJPEG(t *testing.T) {
	t.Parallel()
	plain := encoded(t, func(w io.Writer) error { return jpeg.Encode(w, picture(), nil) })
	profile := segment(0xe2, "ICC_PROFILE\x00\x01\x01profile")
	jfif := segment(0xe0, "JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00")
	adobe := segment(0xee, "Adobe\x00\x64\x00\x00\x00\x00\x00")
	for name, tt := range map[string]struct {
		header, trailer string
		kept            []string
	}{
		"EXIF":             {segment(0xe1, "Exif\x00\x00"+string(tiff(binary.BigEndian, 1))), "", nil},
		"EXIF, turned":     {segment(0xe1, "Exif\x00\x00"+string(tiff(binary.LittleEndian, 6))), "", []string{"Exif\x00\x00" + turned(6)}},
		"XMP":              {segment(0xe1, "http://ns.adobe.com/xap/1.0/\x00<SECRET/>"), "", nil},
		"IPTC":             {segment(0xed, "Photoshop 3.0\x008BIMSECRET"), "", nil},
		"comment":          {segment(0xfe, "SECRET"), "", nil},
		"preview":          {segment(0xe0, "JFXX\x00SECRET"), "", nil},
		"profile":          {jfif + profile + adobe + segment(0xe5, "SECRET"), "", []string{jfif, profile, adobe}},
		"after the image":  {segment(0xe2, "MPF\x00SECRET"), "\xff\xd8SECRET\xff\xd9", nil},
		"bytes before one": {"\xff\xff\xff" + segment(0xfe, "SECRET"), "", nil},
	} {
		before := []byte(string(plain[:2]) + tt.header + string(plain[2:]) + tt.trailer)
		after := clean(t, before)
		wantNoSecret(t, name, before, after)
		wantSamePixels(t, name, before, after)
		for _, kept := range tt.kept {
			if !bytes.Contains(after, []byte(kept)) {
				t.Errorf("%s: %q is gone; want it kept", name, kept)
			}
		}
	}
	if after := clean(t, plain); !bytes.Equal(after, plain) {
		t.Error("an image without metadata changed")
	}
}

func TestPNG(t *testing.T) {
	t.Parallel()
	plain := encoded(t, func(w io.Writer) error { return png.Encode(w, picture()) })
	const start = 8 + 25 // the signature and the header
	for name, tt := range map[string]struct{ chunks, trailer, kept string }{
		"text":            {chunk("tEXt", "Author\x00SECRET") + chunk("iTXt", "XML:com.adobe.xmp\x00\x00\x00\x00\x00SECRET"), "", ""},
		"EXIF":            {chunk("eXIf", string(tiff(binary.BigEndian, 1))), "", ""},
		"EXIF, turned":    {chunk("eXIf", string(tiff(binary.BigEndian, 8))), "", "eXIf" + turned(8)},
		"program":         {chunk("caBX", "SECRET"), "", ""},
		"after the image": {chunk("gAMA", "\x00\x00\xb1\x8f"), "SECRET", chunk("gAMA", "\x00\x00\xb1\x8f")},
	} {
		before := []byte(string(plain[:start]) + tt.chunks + string(plain[start:]) + tt.trailer)
		after := clean(t, before)
		wantNoSecret(t, name, before, after)
		wantSamePixels(t, name, before, after) // it also checks the sums of the chunks
		if !bytes.Contains(after, []byte(tt.kept)) {
			t.Errorf("%s: %q is gone; want it kept", name, tt.kept)
		}
	}
	if after := clean(t, plain); !bytes.Equal(after, plain) {
		t.Error("an image without metadata changed")
	}
}

func TestGIF(t *testing.T) {
	t.Parallel()
	plain := encoded(t, func(w io.Writer) error {
		return gif.EncodeAll(w, &gif.GIF{Image: []*image.Paletted{picture(), picture()}, Delay: []int{10, 10}})
	})
	const start = 13 // the header, without colors for every image
	loop := "\x21\xff\x0bNETSCAPE2.0\x03\x01\x00\x00\x00"
	if !bytes.Contains(plain, []byte(loop)) {
		t.Fatal("the animation has no loop")
	}
	blocks := func(size int) string {
		text := strings.Repeat("SECRET", size/6+1)[:size]
		var data string
		for len(text) > 0 {
			n := min(len(text), 255)
			data += string([]byte{byte(n)}) + text[:n]
			text = text[n:]
		}
		return data + "\x00"
	}
	for _, size := range []int{6, 254, 255, 256, 257, 509, 510, 511, 512, 5000} {
		for name, extension := range map[string]string{"comment": "\x21\xfe", "XMP": "\x21\xff\x0bXMP DataXMP"} {
			before := []byte(string(plain[:start]) + extension + blocks(size) + string(plain[start:]) + "SECRET")
			after := clean(t, before)
			wantNoSecret(t, name, before, after)
			movie, err := gif.DecodeAll(bytes.NewReader(after))
			if err != nil || len(movie.Image) != 2 || !bytes.Equal(movie.Image[1].Pix, picture().Pix) || !bytes.Contains(after, []byte(loop)) {
				t.Errorf("%s of %d bytes: the animation changed, %v", name, size, err)
			}
		}
	}
}

func TestWebP(t *testing.T) {
	t.Parallel()
	sample, err := os.ReadFile("testdata/photo.webp") // it has an XMP
	if err != nil {
		t.Fatal(err)
	}
	pixels := func(data []byte) string {
		i := bytes.Index(data, []byte("VP8 "))
		return string(data[i : i+8+int(binary.LittleEndian.Uint32(data[i+4:]))])
	}
	for _, tt := range []struct {
		prefix      string
		orientation uint16
		flags       byte
	}{{"", 1, 0}, {"", 6, 8}, {"Exif\x00\x00", 1, 0}, {"Exif\x00\x00", 6, 8}} {
		exif := tt.prefix + string(tiff(binary.LittleEndian, tt.orientation))
		before := append(slices.Clone(sample), "EXIF"...)
		before = binary.LittleEndian.AppendUint32(before, uint32(len(exif)))
		before = append(before, exif...)
		before = append(before, make([]byte, len(exif)%2)...)
		binary.LittleEndian.PutUint32(before[4:], uint32(len(before)-8))
		before[20] |= 8 // the image has an EXIF
		before = append(before, "SECRET"...)
		after := clean(t, before)
		wantNoSecret(t, "photo.webp", before, after)
		if pixels(after) != pixels(before) {
			t.Error("the pixels changed")
		}
		if after[20] != tt.flags || bytes.Contains(after, []byte(turned(6))) != (tt.flags != 0) || bytes.Contains(after, []byte("XMP ")) {
			t.Errorf("flags = %#x with the orientation %d; want %#x and nothing else", after[20], tt.orientation, tt.flags)
		}
	}
}

// content returns the pictures and the sound of a sample file, with what does not change around them.
func content(t *testing.T, name string, data []byte) string {
	t.Helper()
	between := func(from, to string) string {
		start, end := bytes.LastIndex(data, []byte(from)), len(data)
		if to != "" {
			end = bytes.LastIndex(data, []byte(to))
		}
		if start < 0 || end < start {
			t.Fatalf("%s has no %q before %q", name, from, to)
		}
		return string(data[start:end])
	}
	const cluster, index = "\x1f\x43\xb6\x75", "\x1c\x53\xbb\x6b"
	switch name {
	case "video.webm", "video.mkv": // the first index also has these names
		return between(cluster, index)
	case "video.avi":
		return between("movi", "")
	case "fragmented.mp4":
		return between("moof", "")
	case "video.mp4", "video.mov", "sound.m4a":
		return between("mdat", "moov")
	case "sound.mp3":
		size := int(data[8])<<7 | int(data[9])
		return string(data[10+size : len(data)-128])
	case "sound.flac":
		for i := 4; ; {
			next := i + 4 + int(binary.BigEndian.Uint32(data[i:])&0xffffff)
			if data[i]&0x80 != 0 {
				return string(data[next:])
			}
			i = next
		}
	case "sound.wav":
		return between("data", "")
	}
	pages := oggPages(t, data) // an Ogg file has its comments in the second page
	return pages[0] + strings.Join(pages[2:], "")
}

// TestSamples uses files made by FFmpeg. Their fields have a text that starts with KEPT or with SECRET.
func TestSamples(t *testing.T) {
	t.Parallel()
	names, err := filepath.Glob("testdata/*.*")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range names {
		name := filepath.Base(path)
		if name == "photo.webp" {
			continue
		}
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		after := clean(t, before)
		wantNoSecret(t, name, before, after)
		if bytes.Contains(after, []byte("+48.8577")) {
			t.Errorf("%s still has its position", name)
		}
		kept, want := bytes.Count(after, []byte("KEPT")), bytes.Count(before, []byte("KEPT"))
		if name == "video.mov" {
			want = 0 // its fields have the names that cameras use
		}
		if kept != want {
			t.Errorf("%s has %d fields; want %d", name, kept, want)
		}
		if content(t, name, before) != content(t, name, after) {
			t.Errorf("%s has other pictures or another sound", name)
		}
	}
}

func TestMP4Dates(t *testing.T) {
	t.Parallel()
	header := func(kind string, dates string) string { return box(kind, "\x00\x00\x00\x00", dates, number(1, 1000)) }
	long := func(kind string, dates string) string {
		return box(kind, "\x01\x00\x00\x00", dates, number(1, 1000))
	}
	file := func(dates, longDates string) []byte {
		return []byte(box("ftyp", "isom", number(0)) + box("moov", header("mvhd", dates),
			box("trak", long("tkhd", longDates), box("mdia", header("mdhd", dates), box("hdlr", number(0, 0), "vide")))))
	}
	if after, want := clean(t, file("DATEDATE", "LONGDATELONGDATE")), file(number(0, 0), number(0, 0, 0, 0)); !bytes.Equal(after, want) {
		t.Errorf("file = %q; want %q", after, want)
	}
}

// TestQuickTimeStart has old QuickTime files, which start with free space or with their preview.
func TestQuickTimeStart(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"free", "skip", "pnot"} {
		before := []byte(box(kind, "\x00\x00\x00\x00SECRET") + box("mdat", "PICTURE") + box("moov", box("udta", box("\xa9xyz", "SECRET"))))
		after := clean(t, before)
		wantNoSecret(t, kind, before, after)
		if !bytes.Contains(after, []byte(box("mdat", "PICTURE"))) {
			t.Errorf("%s: file = %q; want its pictures", kind, after)
		}
	}
}

// TestMP4Measures has a track with the position of the camera, whose data is between the pictures.
func TestMP4Measures(t *testing.T) {
	t.Parallel()
	for _, wide := range []bool{false, true} {
		for _, same := range []bool{false, true} {
			start := box("ftyp", "isom", number(0))
			data := box("mdat", "PICTURE1", "SECRET", "SECRET", "PICTURE2", "SECRET", "PICTURE3")
			first := uint32(len(start) + 8)
			places := box("stco", number(0, 2, first+8, first+28))
			if wide {
				places = box("co64", number(0, 2, 0, first+8, 0, first+28))
			}
			sizes := box("stsz", number(0, 0, 3, 6, 6, 6))
			if same {
				sizes = box("stsz", number(0, 6, 3))
			}
			track := box("trak", box("mdia", box("hdlr", number(0, 0), "meta", "SECRET"), box("minf", box("stbl", sizes, box("stsc", number(0, 2, 1, 2, 1, 2, 1, 1)), places))))
			video := box("trak", box("mdia", box("hdlr", number(0, 0), "vide")))
			before := []byte(start + data + box("moov", video, track) + box("uuid", "0123456789abcdef", "SECRET"))
			after := clean(t, before)
			wantNoSecret(t, "file", before, after)
			if !bytes.Contains(after, []byte(video)) || !bytes.Contains(after, []byte("PICTURE1"+strings.Repeat("\x00", 12)+"PICTURE2"+strings.Repeat("\x00", 6)+"PICTURE3")) {
				t.Errorf("file = %q; want the pictures and their track", after)
			}
		}
	}
}

// TestMP4Fragments has a track with the position of the camera in a movie made of parts, as a recording that stopped too early.
func TestMP4Fragments(t *testing.T) {
	t.Parallel()
	header := func(kind string, track uint32) string {
		return box("trak", box("tkhd", number(0, 0, 0, track, 0, 0)), box("mdia", box("hdlr", number(0, 0), kind)))
	}
	start := box("ftyp", "iso6", number(0)) + box("moov", header("vide", 1), header("meta", 2), box("mvex", box("trex", number(0, 1, 1, 0, 8, 0)), box("trex", number(0, 2, 1, 0, 6, 0))))
	const data = "PICTURE1SECRETSECRETPICTURE2"
	video := box("traf", box("tfhd", number(0x20000, 1)), box("trun", number(1, 1, 0)))
	for name, parts := range map[string]func(size uint32) string{
		"the size of the movie": func(size uint32) string { return box("tfhd", number(0x20000, 2)) + box("trun", number(1, 2, size+8)) },
		"the size of the part": func(size uint32) string {
			return box("tfhd", number(0x20010, 2, 6)) + box("trun", number(5, 2, size+8, 0))
		},
		"the size of each sample": func(size uint32) string {
			return box("tfhd", number(0x20038, 2, 1, 1000, 0)) + box("trun", number(0x301, 2, size+8, 10, 5, 10, 7))
		},
		"a position in the file": func(size uint32) string {
			return box("tfhd", number(1, 2, 0, uint32(len(start))+size)) + box("trun", number(1, 1, 8)) + box("trun", number(0, 1))
		},
	} {
		size := uint32(len(box("moof", video, box("traf", parts(0)))) + 8)
		before := start + box("moof", video, box("traf", parts(size))) + box("mdat", data)
		after := clean(t, []byte(before))
		wantNoSecret(t, name, []byte(before), after)
		if !bytes.HasSuffix(after, []byte("PICTURE1"+strings.Repeat("\x00", 12)+"PICTURE2")) || !bytes.Contains(after, []byte(video)) || bytes.Count(after, []byte("traf")) != 1 {
			t.Errorf("%s: file = %q; want the pictures and their track", name, after)
		}
	}
}

// TestMP4FragmentRuns has the position of the camera at several places in one part of a movie.
func TestMP4FragmentRuns(t *testing.T) {
	t.Parallel()
	header := func(kind string, track uint32) string {
		return box("trak", box("tkhd", number(0, 0, 0, track, 0, 0)), box("mdia", box("hdlr", number(0, 0), kind)))
	}
	start := box("ftyp", "iso6", number(0)) + box("moov", header("vide", 1), header("meta", 2), box("mvex", box("trex", number(0, 1, 1, 0, 8, 0)), box("trex", number(0, 2, 1, 0, 6, 0))))
	const fromPart = 0x20000
	keys := box("pssh", "\x01\x00\x00\x00", "0123456789abcdef", number(0, 0))
	empty := strings.Repeat("\x00", 6)
	for name, tt := range map[string]struct {
		parts      func(data uint32) string // the position of the data is counted from the start of the part
		data, want string
	}{
		"two runs": {
			func(data uint32) string {
				return box("traf", box("tfhd", number(fromPart, 1)), box("trun", number(1, 1, data))) +
					box("traf", box("tfhd", number(fromPart, 2)), box("trun", number(1, 1, data+8)), box("trun", number(1, 1, data+22)))
			},
			"PICTURE1SECRETPICTURE2SECRETPICTURE3", "PICTURE1" + empty + "PICTURE2" + empty + "PICTURE3",
		},
		"after the keys of an encrypted movie": {
			func(data uint32) string {
				return keys + box("traf", box("tfhd", number(fromPart, 2)), box("trun", number(1, 1, data+8)))
			},
			"PICTURE1SECRETPICTURE2", "PICTURE1" + empty + "PICTURE2",
		},
		"after the previous track": {
			func(data uint32) string {
				return box("traf", box("tfhd", number(0, 1)), box("trun", number(1, 2, data))) + box("traf", box("tfhd", number(0, 2)), box("trun", number(0, 2)))
			},
			"PICTURE1PICTURE2SECRETSECRETOTHER", "PICTURE1PICTURE2" + empty + empty + "OTHER",
		},
	} {
		before := start + box("moof", tt.parts(uint32(len(box("moof", tt.parts(0)))+8))) + box("mdat", tt.data)
		after := string(clean(t, []byte(before)))
		if len(after) != len(before) || !strings.HasSuffix(after, tt.want) {
			t.Errorf("%s: file = %q; want %q at its end", name, after, tt.want)
		}
	}
}

func TestHEIF(t *testing.T) {
	t.Parallel()
	for _, version := range []byte{0, 1, 2} {
		id := func(n uint16) string {
			if version == 2 {
				return number(uint32(n))
			}
			return short(n)
		}
		infoVersion := "\x02\x00\x00\x00"
		if version == 2 {
			infoVersion = "\x03\x00\x00\x00"
		}
		info := func(n uint16, kind, rest string) string {
			return box("infe", infoVersion, id(n), short(0), kind, "\x00", rest)
		}
		method := func(n uint16) string {
			if version == 0 {
				return ""
			}
			return short(n)
		}
		exif := "\x00\x00\x00\x00" + string(tiff(binary.BigEndian, 6))
		xmp := `<x:xmpmeta xmlns:x="adobe:ns:meta/">SECRET</x:xmpmeta>`
		start := box("ftyp", "heic", number(0), "mif1heic")
		build := func(offset uint32) string {
			extent := func(at, size int) string { return number(uint32(at), uint32(size)) }
			stored := int(offset)
			second, xmpBox := extent(stored+8+len(exif), len(xmp)), ""
			secondMethod := method(0)
			if version != 0 {
				second, secondMethod, xmpBox = extent(0, len(xmp)), method(1), box("idat", xmp)
			}
			places := box("iloc", string([]byte{version, 0, 0, 0, 0x44, 0}), id(3),
				id(1), method(0), short(0), short(1), extent(stored, 8),
				id(2), method(0), short(0), short(1), extent(stored+8, len(exif)),
				id(3), secondMethod, short(0), short(1), second)
			infos := box("iinf", "\x00\x00\x00\x00", short(3), info(1, "hvc1", ""), info(2, "Exif", ""), info(3, "mime", "application/rdf+xml\x00"))
			return box("meta", number(0), infos, places, xmpBox)
		}
		meta := build(0)
		meta = build(uint32(len(start) + len(meta) + 8))
		content := "PICTURE1" + exif
		if version == 0 {
			content += xmp
		}
		before := []byte(start + meta + box("mdat", content))
		after := clean(t, before)
		wantNoSecret(t, "image", before, after)
		for _, kept := range []string{"PICTURE1\x00\x00\x00\x00MM\x00*\x00\x00\x00\x08\x00\x00", `<x:xmpmeta xmlns:x="adobe:ns:meta/"/> `} {
			if !bytes.Contains(after, []byte(kept)) {
				t.Errorf("version %d: image = %q; want %q in it", version, after, kept)
			}
		}
	}
	plain := []byte(box("ftyp", "avif", number(0)) + box("meta", number(0), box("iinf", number(0), short(1), box("infe", "\x02\x00\x00\x00", short(1, 0), "av01\x00")),
		box("iloc", "\x00\x00\x00\x00\x44\x00", short(1, 1, 0, 1), number(0, 8))) + box("mdat", "PICTURE1"))
	if after := clean(t, plain); !bytes.Equal(after, plain) {
		t.Error("an image without metadata changed")
	}
}

func TestOtherFiles(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"empty": "", "text": "SECRET text of a document", "text about space": "The free SECRET", "short": "\xff\xd8\xff", "PDF": "%PDF-1.7 SECRET SECRET",
		"cut Ogg":       oggPage(1, 2, "OpusHead", "OpusTags"+comments("COMMENT=SECRET"))[:60],
		"cut JPEG":      "\xff\xd8\xff\xfe\xff\xffSECRET",
		"cut PNG":       "\x89PNG\r\n\x1a\n\x00\x00\xff\xfftEXtSECRET",
		"cut video":     box("ftyp", "isom", number(0)) + "\x00\x00\xff\xffmoovSECRET",
		"cut animation": "GIF89a\x01\x00\x01\x00\x00\x00\x00\x21\xfe\xffSECRET",
		"cut WebM":      "\x1a\x45\xdf\xa3\x80\x18\x53\x80\x67\x88\x12\x54\xc3\x67\x90SECRET",
	} {
		if after := clean(t, []byte(text)); string(after) != text {
			t.Errorf("%s = %q; want no change", name, after)
		}
	}
	failure := errors.New("the disk does not answer")
	content := &memory{data: []byte("\xff\xd8\xff\xfe\x00\x08SECRET"), failure: failure}
	if err := metadata.Clean(content, int64(len(content.data))); !errors.Is(err, failure) {
		t.Errorf("Clean() error = %v; want %v", err, failure)
	}
}

// TestWork has a file whose tables go from one end of the file to the other. The work must stay close to the size of the file.
func TestWork(t *testing.T) {
	t.Parallel()
	const block = 64 * 1024
	const chunks = 64 * block / 8
	places := make([]uint32, chunks)
	start := len(box("ftyp", "isom", number(0))) + 8
	data := strings.Repeat("SECRET..", chunks)
	for i := range places {
		places[i] = uint32(start + i*7919%chunks*8) // each place once, in another order
	}
	track := box("trak", box("mdia", box("hdlr", number(0, 0), "meta"), box("minf", box("stbl", box("stsz", number(0, 6, chunks)), box("stsc", number(0, 1, 1, 1, 1)), box("stco", number(0, chunks)+number(places...))))))
	before := []byte(box("ftyp", "isom", number(0)) + box("mdat", data) + box("moov", track))
	content := &counter{memory: memory{data: slices.Clone(before)}}
	if err := metadata.Clean(content, int64(len(before))); err != nil {
		t.Fatal(err)
	}
	wantNoSecret(t, "file", before[start:], content.data[start:])
	if limit := 4*len(before)/block + 100; content.moves > limit {
		t.Errorf("Clean() goes to another block %d times; want %d at most", content.moves, limit)
	}
}

// counter counts how many times the work goes from one block of 64 KiB to another.
type counter struct {
	memory

	block int64
	moves int
}

func (c *counter) count(offset int64) {
	if block := offset / (64 * 1024); block != c.block {
		c.block = block
		c.moves++
	}
}

func (c *counter) ReadAt(p []byte, offset int64) (int, error) {
	c.count(offset)
	return c.memory.ReadAt(p, offset)
}

func (c *counter) WriteAt(p []byte, offset int64) (int, error) {
	c.count(offset)
	return c.memory.WriteAt(p, offset)
}

func FuzzClean(f *testing.F) {
	names, err := filepath.Glob("testdata/*.*")
	if err != nil || len(names) == 0 {
		f.Fatalf("no sample files, %v", err)
	}
	for _, name := range names {
		data, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Add([]byte("\xff\xd8" + segment(0xe1, "Exif\x00\x00"+string(tiff(binary.LittleEndian, 6))) + "\xff\xd9end"))
	f.Add([]byte("\x89PNG\r\n\x1a\n" + chunk("eXIf", string(tiff(binary.BigEndian, 8))) + chunk("tEXt", "a\x00b") + chunk("IEND", "")))
	f.Add([]byte("ID3\x02\x00\x00\x00\x00\x00\x10TT2\x00\x00\x02\x00aCOM\x00\x00\x00\xff\xfb"))
	f.Add([]byte(oggPage(1, 2, "\x01vorbis") + oggPage(1, 0, "\x03vorbis"+comments("A=b", "TITLE=c")+"\x01", "sound")))
	f.Add([]byte("GIF89a\x01\x00\x01\x00\x00\x00\x00\x21\xfe\x03abc\x00\x21\xff\x0bXMP DataXMP\x02ab\x00\x3bend"))
	f.Fuzz(func(t *testing.T, data []byte) {
		clean(t, data)
	})
}
