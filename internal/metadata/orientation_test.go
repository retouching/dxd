package metadata_test

import (
	"encoding/binary"
	"errors"
	"testing"

	"github.com/retouching/dxd.moe/internal/metadata"
)

func orientation(t *testing.T, data []byte) uint16 {
	t.Helper()
	value, err := metadata.Orientation(&memory{data: data}, int64(len(data)))
	if err != nil {
		t.Fatalf("Orientation() error = %v; want nil", err)
	}
	return value
}

func jpegSegment(marker byte, content string) string {
	return "\xff" + string([]byte{marker}) + string(binary.BigEndian.AppendUint16(nil, uint16(len(content)+2))) + content
}

func TestOrientation(t *testing.T) {
	t.Parallel()
	const (
		start = "\xff\xd8"
		scan  = "\xff\xda\x00\x02"
		png   = "\x89PNG\r\n\x1a\n"
	)
	jfif, big, little := jpegSegment(0xe0, "JFIF\x00\x01\x02\x00\x00\x01\x00\x01\x00\x00"), string(tiff(binary.BigEndian, 6)), string(tiff(binary.LittleEndian, 8))
	chunk := func(kind, content string) string {
		return string(binary.BigEndian.AppendUint32(nil, uint32(len(content)))) + kind + content + "\x00\x00\x00\x00"
	}
	part := func(kind, content string) string {
		return kind + string(binary.LittleEndian.AppendUint32(nil, uint32(len(content)))) + content + string(make([]byte, len(content)%2))
	}
	webp := func(parts string) string {
		return "RIFF" + string(binary.LittleEndian.AppendUint32(nil, uint32(len(parts)+4))) + "WEBP" + parts
	}
	for name, test := range map[string]struct {
		data string
		want uint16
	}{
		"JPEG":                       {start + jfif + jpegSegment(0xe1, "Exif\x00\x00"+big) + scan, 6},
		"JPEG, little-endian":        {start + jpegSegment(0xe1, "Exif\x00\x00"+little) + scan, 8},
		"JPEG with XMP first":        {start + jpegSegment(0xe1, "http://ns.adobe.com/xap/1.0/\x00") + jpegSegment(0xe1, "Exif\x00\x00"+big) + scan, 6},
		"JPEG without EXIF":          {start + jfif + scan, 1},
		"JPEG with EXIF in the scan": {start + jfif + scan + jpegSegment(0xe1, "Exif\x00\x00"+big), 1},
		"cut JPEG":                   {start + jfif, 1},
		"PNG":                        {png + chunk("IHDR", "0123456789abc") + chunk("eXIf", big) + chunk("IEND", ""), 6},
		"PNG, after the pixels":      {png + chunk("IHDR", "0123456789abc") + chunk("IDAT", "pixels") + chunk("eXIf", little) + chunk("IEND", ""), 8},
		"PNG without EXIF":           {png + chunk("IHDR", "0123456789abc") + chunk("IEND", "") + chunk("eXIf", big), 1},
		"WebP":                       {webp(part("VP8X", "0123456789") + part("EXIF", big)), 6},
		"WebP with a JPEG header":    {webp(part("VP8X", "0123456789") + part("EXIF", "Exif\x00\x00"+little)), 8},
		"WebP without EXIF":          {webp(part("VP8L", "pixels")), 1},
		"GIF":                        {"GIF89a and other bytes", 1},
		"small file":                 {"\xff\xd8\xff", 1},
	} {
		if got := orientation(t, []byte(test.data)); got != test.want {
			t.Errorf("%s: Orientation() = %d; want %d", name, got, test.want)
		}
	}

	data := []byte(start + jfif + scan)
	failure := errors.New("no answer")
	if _, err := metadata.Orientation(&memory{data: data, failure: failure}, int64(len(data))); !errors.Is(err, failure) {
		t.Errorf("Orientation() error = %v; want the one of the file", err)
	}
	// Cleaning keeps the orientation that this function reads.
	for _, order := range []binary.AppendByteOrder{binary.BigEndian, binary.LittleEndian} {
		photo := []byte(start + jfif + jpegSegment(0xe1, "Exif\x00\x00"+string(tiff(order, 7))) + scan + "\xff\xd9")
		if got := orientation(t, clean(t, photo)); got != 7 {
			t.Errorf("Orientation() = %d without the metadata; want 7", got)
		}
	}
}
