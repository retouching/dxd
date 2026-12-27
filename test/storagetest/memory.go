// Package storagetest provides a storage in memory, for tests that must not touch the disk.
package storagetest

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/retouching/dxd.moe/internal/storage"
)

// Memory keeps objects in memory.
type Memory struct {
	mu         sync.Mutex
	partial    map[string]*partial
	contents   map[string][]byte
	metas      map[string][]byte
	thumbnails map[string][]byte
}

// NewMemory returns an empty storage.
func NewMemory() *Memory {
	return &Memory{partial: map[string]*partial{}, contents: map[string][]byte{}, metas: map[string][]byte{}, thumbnails: map[string][]byte{}}
}

// Create makes an empty unfinished content object.
func (m *Memory) Create(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.partial[id] != nil {
		return fmt.Errorf("object %s already exists", id)
	}
	m.partial[id] = &partial{memory: m, id: id}
	return nil
}

// Write opens an unfinished content object.
func (m *Memory) Write(_ context.Context, id string) (storage.ContentWriter, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.partial[id] == nil {
		return nil, storage.ErrNotFound
	}
	return m.partial[id], nil
}

// partial is an unfinished content object.
type partial struct {
	memory *Memory
	id     string
	data   []byte
}

// WriteAt returns ErrNotFound once the object is finished or deleted.
func (p *partial) WriteAt(data []byte, offset int64) (int, error) {
	p.memory.mu.Lock()
	defer p.memory.mu.Unlock()
	if p.memory.partial[p.id] != p {
		return 0, storage.ErrNotFound
	}
	if end := int(offset) + len(data); end > len(p.data) {
		p.data = append(p.data, make([]byte, end-len(p.data))...)
	}
	return copy(p.data[offset:], data), nil
}

// Sync does nothing.
func (*partial) Sync() error { return nil }

// Close does nothing.
func (*partial) Close() error { return nil }

// editor changes an unfinished object while its storage is locked.
type editor struct{ *partial }

// ReadAt reads the object.
func (e editor) ReadAt(data []byte, offset int64) (int, error) {
	return bytes.NewReader(e.data).ReadAt(data, offset)
}

// WriteAt changes the object, which keeps its size.
func (e editor) WriteAt(data []byte, offset int64) (int, error) {
	return copy(e.data[offset:], data), nil
}

// Finish calls edit, then makes a content object final.
func (m *Memory) Finish(_ context.Context, id string, edit func(object storage.ContentEditor) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if object := m.partial[id]; object != nil {
		if err := edit(editor{object}); err != nil {
			return err
		}
		m.contents[id] = object.data
		delete(m.partial, id)
		return nil
	}
	if _, found := m.contents[id]; !found {
		return storage.ErrNotFound
	}
	return nil
}

type content struct {
	*bytes.Reader
}

// Close does nothing.
func (content) Close() error { return nil }

// Read opens a final content object.
func (m *Memory) Read(_ context.Context, id string) (storage.Content, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, found := m.contents[id]
	if !found {
		return nil, storage.ErrNotFound
	}
	return content{bytes.NewReader(data)}, nil
}

// ReadMeta returns a meta object.
func (m *Memory) ReadMeta(_ context.Context, id string) ([]byte, error) {
	return m.readAll(m.metas, id)
}

// ReadThumbnail returns a thumbnail object.
func (m *Memory) ReadThumbnail(_ context.Context, id string) ([]byte, error) {
	return m.readAll(m.thumbnails, id)
}

func (m *Memory) readAll(objects map[string][]byte, id string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	object, found := objects[id]
	if !found {
		return nil, storage.ErrNotFound
	}
	return slices.Clone(object), nil
}

// WriteMeta replaces the previous version of a meta object, or creates it when previous is nil.
func (m *Memory) WriteMeta(_ context.Context, id string, previous, object []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if stored, found := m.metas[id]; found != (previous != nil) || !bytes.Equal(stored, previous) {
		return storage.ErrChanged
	}
	m.metas[id] = slices.Clone(object)
	return nil
}

// WriteThumbnail creates or replaces a thumbnail object, unless the content object is gone.
func (m *Memory) WriteThumbnail(_ context.Context, id string, object []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, found := m.contents[id]; !found {
		return storage.ErrNotFound
	}
	m.thumbnails[id] = slices.Clone(object)
	return nil
}

// Delete removes the objects of a file.
func (m *Memory) Delete(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.metas, id)
	delete(m.partial, id)
	delete(m.contents, id)
	delete(m.thumbnails, id)
	return nil
}

// Space reports 1 TB, half of it free.
func (*Memory) Space(context.Context) (storage.Space, error) {
	return storage.Space{Free: 500_000_000_000, Total: 1_000_000_000_000}, nil
}

// Empty tells whether the storage has no object at all.
func (m *Memory) Empty(context.Context) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.partial)+len(m.contents)+len(m.metas)+len(m.thumbnails) == 0, nil
}

// Place is only the same for the storage itself: its objects are in the memory of one process.
func (m *Memory) Place(context.Context) (string, error) { return fmt.Sprintf("%p", m), nil }

// Close does nothing.
func (*Memory) Close() error { return nil }
