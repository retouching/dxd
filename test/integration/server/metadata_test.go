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

func TestMetadataIsRemoved(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p, data := f.member(t, database.RoleUser), photo(t)
		file := p.upload(t, "photo.jpg", data, nil)
		wantCleanPhoto(t, "a file sent in parts", data, p.download(t, file.url).must(t, http.StatusOK).body)

		url := p.shareX(t, p.apiKey(t), "", "photo.jpg", data).must(t, http.StatusCreated).text(t, "data.url")
		wantCleanPhoto(t, "a file sent in a form", data, p.download(t, url).must(t, http.StatusOK).body)

		private := p.hidden(t, data)
		wantCleanPhoto(t, "a private file", data, p.download(t, p.open(t, private.id)).must(t, http.StatusOK).body)
	})
}

func TestMetadataIsKept(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p, data := f.member(t, database.RoleUser), photo(t)
		file := p.upload(t, "photo.jpg", data, object{"keep_metadata": true})
		keep := func(value string) *reply {
			return p.sendForm(t, p.token, "", field{name: "keep_metadata", value: []byte(value)}, field{"file", "photo.jpg", data})
		}
		for way, url := range map[string]string{"parts": file.url, "a form": keep("true").must(t, http.StatusCreated).text(t, "data.url")} {
			if got := p.download(t, url).must(t, http.StatusOK).body; !bytes.Equal(got, data) {
				t.Errorf("a file sent in %s = %q...; want the one that was sent", way, got[:min(len(got), 60)])
			}
		}
		url := keep("false").must(t, http.StatusCreated).text(t, "data.url")
		wantCleanPhoto(t, "a file whose metadata is not kept", data, p.download(t, url).must(t, http.StatusOK).body)
		keep("yes").want(t, http.StatusUnprocessableEntity, "validation_failed")
	})
}

// TestDamagedPart has a part whose content changed on the disk before the end of the upload.
func TestDamagedPart(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, f *fixture) {
		p := f.member(t, database.RoleUser)
		upload := p.started(t, "photo.jpg", photo(t), nil)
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
