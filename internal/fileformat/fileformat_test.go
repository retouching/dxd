package fileformat_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/retouching/dxd.moe/internal/fileformat"
)

const (
	id      = "k2m9x4qd7a"
	otherID = "zzzzzzzzzz"
)

// memory is a content object in memory.
type memory struct{ data []byte }

func (m *memory) WriteAt(p []byte, off int64) (int, error) {
	if end := int(off) + len(p); end > len(m.data) {
		m.data = append(m.data, make([]byte, end-len(m.data))...)
	}
	return copy(m.data[off:], p), nil
}

func (m *memory) ReadAt(p []byte, off int64) (int, error) {
	return bytes.NewReader(m.data).ReadAt(p, off)
}

func masterKey(t testing.TB, b byte) *fileformat.MasterKey {
	t.Helper()
	key, err := fileformat.NewMasterKey(bytes.Repeat([]byte{b}, fileformat.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func content(size int) []byte {
	data := make([]byte, 0, size+sha256.Size)
	for block := byte(0); len(data) < size; block++ {
		sum := sha256.Sum256(append(data[max(0, len(data)-sha256.Size):], block))
		data = append(data, sum[:]...)
	}
	return data[:size]
}

func encrypt(t testing.TB, key fileformat.FileKey, plain []byte) []byte {
	t.Helper()
	var object memory
	writer, err := fileformat.NewWriter(&object, key)
	if err != nil {
		t.Fatal(err)
	}
	size, err := writer.WriteAll(bytes.NewReader(plain))
	if err != nil || size != int64(len(plain)) {
		t.Fatalf("WriteAll() = %d, %v; want %d, nil", size, err, len(plain))
	}
	return object.data
}

func decrypt(key fileformat.FileKey, object []byte, size int) ([]byte, error) {
	reader, err := fileformat.NewReader(bytes.NewReader(object), key, int64(size))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(reader)
}

func TestIDs(t *testing.T) {
	t.Parallel()
	for range 100 {
		if got := fileformat.NewID(); !fileformat.ValidID(got) {
			t.Fatalf("NewID() = %q; want a valid ID", got)
		}
	}
	for _, text := range []string{"", "k2m9x4qd7", "k2m9x4qd7aa", "K2M9X4QD7A", "../../etc/", "k2m9x4qd7é"} {
		if fileformat.ValidID(text) {
			t.Errorf("ValidID(%q) = true; want false", text)
		}
	}
}

func TestMasterKey(t *testing.T) {
	t.Parallel()
	if _, err := fileformat.NewMasterKey([]byte("short")); err == nil {
		t.Error("NewMasterKey() error = nil for a short key")
	}
	a, b := masterKey(t, 1), masterKey(t, 2)
	if a.ID() == b.ID() || a.ID() != masterKey(t, 1).ID() {
		t.Error("ID() must only depend on the key")
	}
	fileKey := fileformat.NewFileKey()
	wrapped := a.WrapKey(id, fileKey)
	if got, err := a.UnwrapKey(id, wrapped); err != nil || got != fileKey {
		t.Errorf("UnwrapKey() error = %v", err)
	}
	if _, err := a.UnwrapKey(otherID, wrapped); !errors.Is(err, fileformat.ErrCorrupt) {
		t.Errorf("UnwrapKey() with another ID error = %v; want ErrCorrupt", err)
	}
	if text := fmt.Sprintf("%v %#v %s", fileKey, fileKey, fileKey); strings.Count(text, "[redacted]") != 3 {
		t.Errorf("Sprintf(file key) = %q; want no key", text)
	}
}

func TestContentSizes(t *testing.T) {
	t.Parallel()
	const chunk = fileformat.ChunkSize
	key := fileformat.NewFileKey()
	for _, size := range []int{0, 1, chunk - 1, chunk, chunk + 1, 100_000, 3 * chunk, 3*chunk + 7} {
		plain := content(size)
		object := encrypt(t, key, plain)
		if int64(len(object)) != fileformat.ContentSize(int64(size)) {
			t.Errorf("size %d: object has %d bytes; want %d", size, len(object), fileformat.ContentSize(int64(size)))
		}
		if got, err := decrypt(key, object, size); err != nil || !bytes.Equal(got, plain) {
			t.Errorf("size %d: decrypt() error = %v, same content = %v", size, err, bytes.Equal(got, plain))
		}
	}
	if got := fileformat.ContentSize(100_000); got != 100_056 {
		t.Errorf("ContentSize(100000) = %d; want 100056", got)
	}
}

func TestPartsInAnyOrder(t *testing.T) {
	t.Parallel()
	const part = 2 * fileformat.ChunkSize
	key, plain := fileformat.NewFileKey(), content(5*fileformat.ChunkSize+123)
	var object memory
	writer, err := fileformat.NewWriter(&object, key)
	if err != nil {
		t.Fatal(err)
	}
	size := int64(len(plain))
	for _, offset := range []int64{2 * part, 0, part, 0} {
		length := min(part, size-offset)
		if err := writer.WritePart(bytes.NewReader(plain[offset:]), offset, length, size); err != nil {
			t.Fatalf("WritePart(%d) error = %v", offset, err)
		}
	}
	if got, err := decrypt(key, object.data, len(plain)); err != nil || !bytes.Equal(got, plain) {
		t.Errorf("decrypt() error = %v; want the original content", err)
	}
	if err := writer.WritePart(bytes.NewReader(plain[:10]), 0, part, size); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("WritePart() with a short source error = %v; want io.ErrUnexpectedEOF", err)
	}
	if err := writer.WritePart(bytes.NewReader(plain), 5, 10, size); err == nil {
		t.Error("WritePart() error = nil for an offset inside a chunk")
	}
}

func TestWriteAllRefusesACutSource(t *testing.T) {
	t.Parallel()
	for _, size := range []int{10, fileformat.ChunkSize, fileformat.ChunkSize + 10} {
		cut := io.MultiReader(bytes.NewReader(content(size)), iotest.ErrReader(io.ErrUnexpectedEOF))
		writer, err := fileformat.NewWriter(&memory{}, fileformat.NewFileKey())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := writer.WriteAll(cut); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("WriteAll() with a source cut after %d bytes error = %v; want io.ErrUnexpectedEOF", size, err)
		}
	}
}

func TestEveryByteOfAChunkIsAuthenticated(t *testing.T) {
	t.Parallel()
	key, plain := fileformat.NewFileKey(), content(200)
	object := encrypt(t, key, plain)
	for i := range object {
		edited := bytes.Clone(object)
		edited[i] ^= 1
		if _, err := decrypt(key, edited, len(plain)); !errors.Is(err, fileformat.ErrCorrupt) {
			t.Fatalf("decrypt() with byte %d changed error = %v; want ErrCorrupt", i, err)
		}
	}
}

func TestChunksCannotMove(t *testing.T) {
	t.Parallel()
	const encrypted = fileformat.ChunkSize + 28
	key, plain := fileformat.NewFileKey(), content(3*fileformat.ChunkSize)
	object := encrypt(t, key, plain)
	swapped := bytes.Clone(object)
	copy(swapped, object[encrypted:2*encrypted])
	copy(swapped[encrypted:], object[:encrypted])
	tests := map[string]struct {
		object []byte
		size   int
	}{
		"swapped":        {swapped, len(plain)},
		"missing chunk":  {object[:2*encrypted], len(plain)},
		"truncated size": {object[:2*encrypted], 2 * fileformat.ChunkSize},
	}
	for name, tt := range tests {
		if _, err := decrypt(key, tt.object, tt.size); !errors.Is(err, fileformat.ErrCorrupt) {
			t.Errorf("%s: decrypt() error = %v; want ErrCorrupt", name, err)
		}
	}
	if _, err := decrypt(fileformat.NewFileKey(), object, len(plain)); !errors.Is(err, fileformat.ErrCorrupt) {
		t.Errorf("decrypt() with another key error = %v; want ErrCorrupt", err)
	}
}

func TestReaderSeeks(t *testing.T) {
	t.Parallel()
	key, plain := fileformat.NewFileKey(), content(2*fileformat.ChunkSize+500)
	reader, err := fileformat.NewReader(bytes.NewReader(encrypt(t, key, plain)), key, int64(len(plain)))
	if err != nil {
		t.Fatal(err)
	}
	if err := iotest.TestReader(reader, plain); err != nil {
		t.Error(err)
	}
}

func TestEditor(t *testing.T) {
	t.Parallel()
	const size = 2*fileformat.ChunkSize + 100
	key, plain := fileformat.NewFileKey(), content(size)
	object := &memory{data: encrypt(t, key, plain)}
	before := slices.Clone(object.data)
	editor, err := fileformat.NewEditor(object, key, size)
	if err != nil {
		t.Fatal(err)
	}
	for _, edit := range []struct {
		text   string
		offset int64
	}{{"start", 0}, {"end", size - 3}, {"between two chunks", fileformat.ChunkSize - 5}, {"again", 2}} {
		if _, err := editor.WriteAt([]byte(edit.text), edit.offset); err != nil {
			t.Fatalf("WriteAt(%q, %d) error = %v", edit.text, edit.offset, err)
		}
		copy(plain[edit.offset:], edit.text)
	}
	got := make([]byte, size)
	if _, err := editor.ReadAt(got, 0); err != nil || !bytes.Equal(got, plain) {
		t.Errorf("ReadAt() error = %v; want the changed content", err)
	}
	if err := editor.Flush(); err != nil {
		t.Fatal(err)
	}
	if got, err := decrypt(key, object.data, size); err != nil || !bytes.Equal(got, plain) || len(object.data) != len(before) {
		t.Errorf("content error = %v; want the changed content with the same size", err)
	}
	for i := range 3 { // a nonce never encrypts two contents
		if nonce := i * (fileformat.ChunkSize + 28); bytes.Equal(object.data[nonce:nonce+12], before[nonce:nonce+12]) {
			t.Errorf("chunk %d has the same nonce after its change", i)
		}
	}
	for _, offset := range []int64{-1, size - 2, size + 10} {
		if _, err := editor.WriteAt([]byte("out"), offset); err == nil {
			t.Errorf("WriteAt(%d) error = nil; want an error outside the file", offset)
		}
		if _, err := editor.ReadAt(make([]byte, 3), offset); err == nil {
			t.Errorf("ReadAt(%d) error = nil; want an error outside the file", offset)
		}
	}
	object.data[len(object.data)-1] ^= 1
	if editor, err = fileformat.NewEditor(object, key, size); err != nil {
		t.Fatal(err)
	}
	if _, err := editor.WriteAt([]byte("a"), size-1); !errors.Is(err, fileformat.ErrCorrupt) {
		t.Errorf("WriteAt() in a damaged chunk error = %v; want ErrCorrupt", err)
	}
}

func privateMeta(t *testing.T, key fileformat.FileKey, passwordKey []byte) *fileformat.Meta {
	t.Helper()
	sealed, err := fileformat.SealPrivate(key, passwordKey)
	if err != nil {
		t.Fatal(err)
	}
	return &fileformat.Meta{
		Metadata:     fileformat.Metadata{Name: "holiday <photo>.png", Extension: "png", Type: "image/png", Size: 100_000, UploadedAt: 1_798_329_600},
		Visibility:   fileformat.Private,
		ExpiresAt:    1_798_934_400,
		PasswordSalt: [16]byte{1, 2, 3},
		Key:          sealed,
	}
}

func TestMeta(t *testing.T) {
	t.Parallel()
	master, key, passwordKey := masterKey(t, 1), fileformat.NewFileKey(), content(fileformat.KeySize)
	want := privateMeta(t, key, passwordKey)
	object, err := master.EncodeMeta(id, want)
	if err != nil || len(object) != 2204 {
		t.Fatalf("EncodeMeta() = %d bytes, %v; want 2204, nil", len(object), err)
	}
	wantStart := "44584401" + "01000000" + "000000006b398f80"
	if got := hex.EncodeToString(object[:16]); got != wantStart {
		t.Errorf("header starts with %s; want %s", got, wantStart)
	}
	got, err := master.DecodeMeta(id, object)
	if err != nil || *got != *want {
		t.Fatalf("DecodeMeta() = %+v, %v; want %+v", got, err, want)
	}
	if opened, err := got.PrivateKey(passwordKey); err != nil || opened != key {
		t.Errorf("PrivateKey() error = %v", err)
	}
	if _, err := got.PrivateKey(make([]byte, fileformat.KeySize)); !errors.Is(err, fileformat.ErrPassword) {
		t.Errorf("PrivateKey() with a wrong password error = %v; want ErrPassword", err)
	}
	if _, err := got.PublicKey(); !errors.Is(err, fileformat.ErrPassword) {
		t.Errorf("PublicKey() of a private file error = %v; want ErrPassword", err)
	}
	if got.Expired(want.ExpiresAt-1) || !got.Expired(want.ExpiresAt) || (&fileformat.Meta{}).Expired(1<<40) {
		t.Error("Expired() must change at expires_at, and never for a permanent file")
	}
}

func TestPasswordChanges(t *testing.T) {
	t.Parallel()
	key, passwordKey, wrong := fileformat.NewFileKey(), bytes.Repeat([]byte{7}, 32), bytes.Repeat([]byte{8}, 32)
	salt := bytes.Repeat([]byte{9}, 16)
	meta := &fileformat.Meta{Metadata: fileformat.Metadata{Name: "a.png", Size: 3}, ExpiresAt: 5, Key: fileformat.SealPublic(key)}
	if err := meta.RemovePassword(passwordKey); !errors.Is(err, fileformat.ErrPassword) {
		t.Errorf("RemovePassword() of a public file error = %v; want ErrPassword", err)
	}
	if err := meta.AddPassword(passwordKey, salt[:15]); err == nil || meta.Visibility != fileformat.Public {
		t.Errorf("AddPassword() with a short salt error = %v, visibility %d; want an error and no change", err, meta.Visibility)
	}
	if err := meta.AddPassword(passwordKey, salt); err != nil {
		t.Fatalf("AddPassword() error = %v; want nil", err)
	}
	if meta.Visibility != fileformat.Private || !bytes.Equal(meta.PasswordSalt[:], salt) || bytes.Contains(meta.Key[:], key[:]) {
		t.Errorf("AddPassword() gives visibility %d and salt %x; want a private file that hides its key", meta.Visibility, meta.PasswordSalt)
	}
	if err := meta.AddPassword(wrong, salt); !errors.Is(err, fileformat.ErrPassword) {
		t.Errorf("AddPassword() of a private file error = %v; want ErrPassword", err)
	}
	if got, err := meta.PrivateKey(passwordKey); err != nil || got != key {
		t.Errorf("PrivateKey() error = %v; want the key of the file", err)
	}
	if err := meta.RemovePassword(wrong); !errors.Is(err, fileformat.ErrPassword) || meta.Visibility != fileformat.Private {
		t.Errorf("RemovePassword() with a wrong key error = %v, visibility %d; want ErrPassword and no change", err, meta.Visibility)
	}
	if err := meta.RemovePassword(passwordKey); err != nil {
		t.Fatalf("RemovePassword() error = %v; want nil", err)
	}
	// The object is the one of a file that never had a password.
	if want := (&fileformat.Meta{Metadata: meta.Metadata, ExpiresAt: 5, Key: fileformat.SealPublic(key)}); *meta != *want {
		t.Error("RemovePassword() leaves something of the password")
	}
}

func TestMetaRefusesChanges(t *testing.T) {
	t.Parallel()
	master := masterKey(t, 1)
	object, err := master.EncodeMeta(id, privateMeta(t, fileformat.NewFileKey(), content(32)))
	if err != nil {
		t.Fatal(err)
	}
	for i := range object {
		edited := bytes.Clone(object)
		edited[i] ^= 1
		if _, err := master.DecodeMeta(id, edited); err == nil {
			t.Fatalf("DecodeMeta() with byte %d changed error = nil", i)
		}
	}
	if _, err := master.DecodeMeta(otherID, object); !errors.Is(err, fileformat.ErrCorrupt) {
		t.Errorf("DecodeMeta() with another ID error = %v; want ErrCorrupt", err)
	}
	if _, err := masterKey(t, 2).DecodeMeta(id, object); !errors.Is(err, fileformat.ErrMasterKey) {
		t.Errorf("DecodeMeta() with another master key error = %v; want ErrMasterKey", err)
	}
	long := &fileformat.Meta{Metadata: fileformat.Metadata{Name: strings.Repeat("a", 256)}}
	if _, err := master.EncodeMeta(id, long); err == nil {
		t.Error("EncodeMeta() error = nil for a name of 256 bytes")
	}
	widest := &fileformat.Meta{Metadata: fileformat.Metadata{Name: strings.Repeat("\x01", 255), Extension: strings.Repeat("a", 16), Type: strings.Repeat("a", 100), Size: 1 << 62, UploadedAt: 1 << 40}}
	if _, err := master.EncodeMeta(id, widest); err != nil {
		t.Errorf("EncodeMeta() of the widest name error = %v", err)
	}
}

// TestSampleFiles opens files written by earlier versions. Never regenerate a sample: add one for each new format version.
func TestSampleFiles(t *testing.T) {
	t.Parallel()
	master := masterKey(t, 7)
	for _, sample := range []struct{ id, name string }{{"publicfile", "public"}, {"privatefil", "private"}} {
		folder := filepath.Join("testdata", "v1")
		metaObject, err := os.ReadFile(filepath.Join(folder, sample.id+".meta"))
		if err != nil {
			t.Fatal(err)
		}
		object, err := os.ReadFile(filepath.Join(folder, sample.id))
		if err != nil {
			t.Fatal(err)
		}
		meta, err := master.DecodeMeta(sample.id, metaObject)
		if err != nil {
			t.Fatalf("%s: DecodeMeta() error = %v", sample.name, err)
		}
		key, err := meta.PublicKey()
		if meta.Visibility == fileformat.Private {
			key, err = meta.PrivateKey(bytes.Repeat([]byte{9}, 32))
		}
		if err != nil {
			t.Fatalf("%s: key error = %v", sample.name, err)
		}
		got, err := decrypt(key, object, int(meta.Size))
		if err != nil || string(got) != strings.Repeat("dxd ", 20_000) || meta.Name != sample.name+".txt" {
			t.Errorf("%s: decrypt() = %d bytes, %v, name %q", sample.name, len(got), err, meta.Name)
		}
	}
}

func FuzzDecodeMeta(f *testing.F) {
	// Each fuzzing worker is a process: a sample file gives them all the same object.
	master := masterKey(f, 7)
	object, err := os.ReadFile(filepath.Join("testdata", "v1", "privatefil.meta"))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(object)
	f.Add(object[:128])
	f.Add([]byte("DXD\x01"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if meta, err := master.DecodeMeta("privatefil", data); err == nil && !bytes.Equal(data, object) {
			t.Errorf("DecodeMeta() accepted an object it did not write: %+v", meta)
		}
	})
}

// nowhere forgets what it receives, so a benchmark measures the encryption alone.
type nowhere struct{}

func (nowhere) WriteAt(p []byte, _ int64) (int, error) { return len(p), nil }

func BenchmarkEncrypt(b *testing.B) {
	plain := content(16 << 20)
	writer, err := fileformat.NewWriter(nowhere{}, fileformat.NewFileKey())
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(plain)))
	for b.Loop() {
		if err := writer.WritePart(bytes.NewReader(plain), 0, int64(len(plain)), int64(len(plain))); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDecrypt(b *testing.B) {
	key, plain := fileformat.NewFileKey(), content(16<<20)
	object := encrypt(b, key, plain)
	b.SetBytes(int64(len(plain)))
	for b.Loop() {
		reader, err := fileformat.NewReader(bytes.NewReader(object), key, int64(len(plain)))
		if err != nil {
			b.Fatal(err)
		}
		if _, err := io.Copy(io.Discard, reader); err != nil {
			b.Fatal(err)
		}
	}
}
