package httpapi

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/internal/download"
	"github.com/retouching/dxd.moe/internal/fileformat"
	"github.com/retouching/dxd.moe/internal/storage"
	"github.com/retouching/dxd.moe/test/storagetest"
)

func TestServedType(t *testing.T) {
	t.Parallel()
	for kind, want := range map[string]string{
		"text/html; charset=utf-8": "text/plain; charset=utf-8", "TEXT/HTML": "text/plain; charset=utf-8", "application/xhtml+xml": "text/plain; charset=utf-8",
		"image/png": "image/png", "text/css; charset=utf-8": "text/css; charset=utf-8", "": "application/octet-stream",
	} {
		if got := servedType(kind); got != want {
			t.Errorf("servedType(%q) = %q; want %q", kind, got, want)
		}
	}
}

func TestDisposition(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"photo.png": "inline; filename=photo.png", "a b.png": `inline; filename="a b.png"`, `a"b.png`: `inline; filename="a\"b.png"`, "é.png": "inline; filename*=utf-8''%C3%A9.png",
	} {
		if got := disposition(name, false); got != want {
			t.Errorf("disposition(%q) = %q; want %q", name, got, want)
		}
	}
	if got := disposition("a.png", true); got != "attachment; filename=a.png" {
		t.Errorf("disposition() = %q; want an attachment", got)
	}
}

// newFileHandler returns a handler with one public file in this storage, and its path.
func newFileHandler(t testing.TB, backend storage.Backend, content []byte, log slog.Handler) (h *Handler, path string) {
	t.Helper()
	ctx := t.Context()
	place := &storage.Storage{Backend: backend, Name: "main", URLPath: "/"}
	master, err := fileformat.NewMasterKey(make([]byte, fileformat.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	id, key := fileformat.NewID(), fileformat.NewFileKey()
	if err := place.Create(ctx, id); err != nil {
		t.Fatal(err)
	}
	object, err := place.Write(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	writer, err := fileformat.NewWriter(object, key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.WriteAll(bytes.NewReader(content)); err != nil {
		t.Fatal(err)
	}
	meta, err := master.EncodeMeta(id, &fileformat.Meta{
		Metadata: fileformat.Metadata{Name: "a.bin", Extension: "bin", Type: "application/octet-stream", Size: int64(len(content))}, Key: fileformat.SealPublic(key),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(object.Close(), place.Finish(ctx, id, func(storage.ContentEditor) error { return nil }), place.WriteMeta(ctx, id, nil, meta)); err != nil {
		t.Fatal(err)
	}
	h = newHandler(t, "https://example.com", "https://api.example.com", "https://files.example.com", "https://example.com/p", log)
	h.Downloads = download.New(download.Options{Storages: storage.NewSet(place), Key: master, Now: time.Now})
	return h, "/" + id + ".bin"
}

func TestRangeOutsideOfTheFile(t *testing.T) {
	t.Parallel()
	h, path := newFileHandler(t, storagetest.NewMemory(), []byte("content"), slog.DiscardHandler)
	got := askWith(t, h, "https://files.example.com"+path+"?download=1", "Range", "bytes=7-")
	wantError(t, got, http.StatusRequestedRangeNotSatisfiable, "range_not_satisfiable")
	if header := got.Header(); header.Get("Content-Range") != "bytes */7" || header.Get("Content-Disposition") != "" || header.Get("ETag") != "" {
		t.Errorf("headers = %v; want the size of the file, and nothing that names its content", header)
	}
}

func FuzzRange(f *testing.F) {
	content := make([]byte, 3*fileformat.ChunkSize+77)
	for i := range content {
		content[i] = byte(i) ^ byte(i>>8)
	}
	h, path := newFileHandler(f, storagetest.NewMemory(), content, slog.DiscardHandler)
	for _, header := range []string{
		"", "bytes=0-0", "bytes=65535-65536", "bytes=-1", "bytes=196000-", "bytes=0-10,65530-65540", "bytes=500000-", "bytes=5-2", "bytes=a-b", "items=0-1", "bytes=-0",
	} {
		f.Add(header)
	}
	f.Fuzz(func(t *testing.T, header string) {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "https://files.example.com"+path, http.NoBody)
		request.Header.Set("Range", header)
		got, want := httptest.NewRecorder(), httptest.NewRecorder()
		h.ServeHTTP(got, request)
		// The standard library on the plain content is the reference.
		want.Header().Set("Content-Type", "application/octet-stream")
		http.ServeContent(want, request, "", time.Unix(0, 0), bytes.NewReader(content))
		if got.Code != want.Code || got.Header().Get("Content-Range") != want.Header().Get("Content-Range") {
			t.Fatalf("Range %q = %d, %q; want %d, %q", header, got.Code, got.Header().Get("Content-Range"), want.Code, want.Header().Get("Content-Range"))
		}
		if strings.HasPrefix(want.Header().Get("Content-Type"), "multipart/") {
			return // the boundary is random
		}
		if want.Code == http.StatusRequestedRangeNotSatisfiable {
			wantError(t, got, want.Code, "range_not_satisfiable")
			return
		}
		if !bytes.Equal(got.Body.Bytes(), want.Body.Bytes()) {
			t.Fatalf("Range %q gives other bytes than the plain content", header)
		}
	})
}
