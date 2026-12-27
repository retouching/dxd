package fileformat_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/retouching/dxd.moe/internal/fileformat"
)

func TestThumbnail(t *testing.T) {
	t.Parallel()
	key, image := fileformat.NewFileKey(), content(100)
	object, err := fileformat.EncodeThumbnail(id, key, image)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := fileformat.DecodeThumbnail(id, key, object); err != nil || !bytes.Equal(got, image) {
		t.Errorf("DecodeThumbnail() = %d bytes, %v; want the image", len(got), err)
	}
	if bytes.Contains(object, image[:16]) {
		t.Error("the object shows the image")
	}
	for i := range object {
		edited := bytes.Clone(object)
		edited[i] ^= 1
		if _, err := fileformat.DecodeThumbnail(id, key, edited); !errors.Is(err, fileformat.ErrCorrupt) {
			t.Fatalf("DecodeThumbnail() with byte %d changed error = %v; want ErrCorrupt", i, err)
		}
	}
	for length := range object {
		if _, err := fileformat.DecodeThumbnail(id, key, object[:length]); !errors.Is(err, fileformat.ErrCorrupt) {
			t.Fatalf("DecodeThumbnail() of %d bytes error = %v; want ErrCorrupt", length, err)
		}
	}
	if _, err := fileformat.DecodeThumbnail(otherID, key, object); !errors.Is(err, fileformat.ErrCorrupt) {
		t.Errorf("DecodeThumbnail() with another ID error = %v; want ErrCorrupt", err)
	}
	if _, err := fileformat.DecodeThumbnail(id, fileformat.NewFileKey(), object); !errors.Is(err, fileformat.ErrCorrupt) {
		t.Errorf("DecodeThumbnail() with another key error = %v; want ErrCorrupt", err)
	}
	if again, err := fileformat.EncodeThumbnail(id, key, image); err != nil || bytes.Equal(again, object) {
		t.Errorf("second EncodeThumbnail() error = %v; want another nonce", err)
	}
	if _, err := fileformat.EncodeThumbnail(id, key, make([]byte, fileformat.MaxThumbnail)); err != nil {
		t.Errorf("EncodeThumbnail() of the largest image error = %v; want nil", err)
	}
	if _, err := fileformat.EncodeThumbnail(id, key, make([]byte, fileformat.MaxThumbnail+1)); err == nil {
		t.Error("EncodeThumbnail() of a larger image error = nil; want an error")
	}
}

// TestSampleThumbnail opens a thumbnail written by an earlier version, like TestSampleFiles.
func TestSampleThumbnail(t *testing.T) {
	t.Parallel()
	object, err := os.ReadFile(filepath.Join("testdata", "v1", "publicfile.thumb"))
	if err != nil {
		t.Fatal(err)
	}
	key := fileformat.FileKey(bytes.Repeat([]byte{5}, fileformat.KeySize))
	if got, err := fileformat.DecodeThumbnail("publicfile", key, object); err != nil || string(got) != "a small image" {
		t.Errorf("DecodeThumbnail() = %q, %v; want %q", got, err, "a small image")
	}
}
