//go:build integration

package server_test

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"net/http"
	"os"
	"testing"

	"github.com/retouching/dxd.moe/internal/database"
)

// photo returns a JPEG with EXIF data: the name of the camera, which starts with SECRET, and an orientation.
func photo(t *testing.T) []byte {
	t.Helper()
	const camera = "SECRET camera\x00"
	table := binary.BigEndian.AppendUint16([]byte("MM\x00*\x00\x00\x00\x08"), 2)
	table = append(table, "\x01\x0f\x00\x02"...)
	table = binary.BigEndian.AppendUint32(table, uint32(len(camera)))
	table = append(table, "\x00\x00\x00\x26\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00"+camera...)
	exif := append([]byte("Exif\x00\x00"), table...)

	var plain bytes.Buffer
	if err := jpeg.Encode(&plain, image.NewGray(image.Rect(0, 0, 300, 200)), nil); err != nil {
		t.Fatal(err)
	}
	data := append([]byte("\xff\xd8\xff\xe1"), byte((len(exif)+2)>>8), byte(len(exif)+2))
	data = append(data, exif...)
	return append(data, plain.Bytes()[2:]...)
}

const orientation = "\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06"

func wantCleanPhoto(t *testing.T, name string, sent, got []byte) {
	t.Helper()
	if len(got) != len(sent) || bytes.Contains(got, []byte("SECRET")) || !bytes.Contains(got, []byte(orientation)) {
		t.Errorf("%s = %d bytes, %q...; want %d bytes with the orientation and without the camera", name, len(got), got[:min(len(got), 60)], len(sent))
	}
	if _, err := jpeg.Decode(bytes.NewReader(got)); err != nil {
		t.Errorf("%s cannot be read: %v", name, err)
	}
}

func TestMetadata(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p, data := f.member(t, database.RoleUser), photo(t)
		key := p.apiKey(t)
		form := func(query string) *reply { return p.shareX(t, key, query, "photo.jpg", data) }

		for way, url := range map[string]string{
			"in parts":                    p.upload(t, "photo.jpg", data, nil).url,
			"in a form":                   form("").must(t, http.StatusCreated).text(t, "data.url"),
			"in a form with the choice":   form("?remove_metadata=false").must(t, http.StatusCreated).text(t, "data.url"),
			"in parts, as a private file": p.open(t, p.hidden(t, data).id),
		} {
			if got := p.download(t, url).must(t, http.StatusOK).body; !bytes.Equal(got, data) {
				t.Errorf("a file sent %s = %q...; want the one that was sent", way, got[:min(len(got), 60)])
			}
		}

		private := object{"visibility": "private", "password": "file password", "remove_metadata": true}
		for way, url := range map[string]string{
			"in parts":                    p.upload(t, "photo.jpg", data, object{"remove_metadata": true}).url,
			"in a form":                   form("?duration=86400&remove_metadata=true").must(t, http.StatusCreated).text(t, "data.url"),
			"in parts, as a private file": p.open(t, p.upload(t, "photo.jpg", data, private).id),
		} {
			wantCleanPhoto(t, "a file sent "+way, data, p.download(t, url).must(t, http.StatusOK).body)
		}
		form("?remove_metadata=yes").want(t, http.StatusUnprocessableEntity, "validation_failed")
	})
}

// TestDamagedPart has a part whose content changed on the disk before the end of the upload.
func TestDamagedPart(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p := f.member(t, database.RoleUser)
		upload := p.started(t, "photo.jpg", photo(t), object{"remove_metadata": true})
		upload.part(t, 1).must(t, http.StatusOK)
		content := f.find(t, upload.id, func(int64) bool { return true })
		if err := os.WriteFile(content, make([]byte, len(upload.data)+28), 0o600); err != nil {
			t.Fatal(err)
		}
		upload.with(t, "POST", "/complete").want(t, http.StatusUnauthorized, "upload_refused")
		upload.with(t, "GET", "").want(t, http.StatusUnauthorized, "upload_refused")
		if count := f.objects(t); count != 0 {
			t.Errorf("the storages have %d objects; want none", count)
		}
	})
}
