// Package storage keeps the encrypted objects of files.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/retouching/dxd.moe/internal/config"
)

var (
	// ErrNotFound is returned when an object does not exist.
	ErrNotFound = errors.New("object not found")
	// ErrChanged is returned when a meta object is no longer the one that was read.
	ErrChanged = errors.New("meta object changed")
)

// Content is an open content object.
type Content interface {
	io.ReaderAt
	io.Closer
}

// ContentWriter writes the parts of an unfinished content object.
type ContentWriter interface {
	io.WriterAt
	io.Closer
	// Sync returns once the written parts would survive a power failure.
	Sync() error
}

// ContentEditor changes a content object that is being finished.
type ContentEditor interface {
	io.ReaderAt
	io.WriterAt
}

// Space is the disk space of a storage in bytes.
type Space struct {
	Free  int64
	Total int64
	Disk  string // the same for every storage of one disk, empty when unknown
}

// Backend holds the operations that each type of storage offers.
type Backend interface {
	// Create makes an empty unfinished content object.
	Create(ctx context.Context, id string) error
	// Write opens an unfinished content object. Once the object is finished or deleted, its writes return ErrNotFound.
	Write(ctx context.Context, id string) (ContentWriter, error)
	// Finish makes a content object final. It first calls edit, which can change the object one last time while every other write
	// waits. After an error of edit, the object stays unfinished.
	// It can be repeated. Once the object is final, it does not call edit.
	Finish(ctx context.Context, id string, edit func(object ContentEditor) error) error
	// Read opens a final content object.
	Read(ctx context.Context, id string) (Content, error)
	// ReadMeta returns a meta object.
	ReadMeta(ctx context.Context, id string) ([]byte, error)
	// WriteMeta replaces the previous version of a meta object in one operation, or creates it when previous is nil.
	// It returns ErrChanged when the stored version is another one, so no writer erases a change it did not read.
	WriteMeta(ctx context.Context, id string, previous, object []byte) error
	// ReadThumbnail returns a thumbnail object.
	ReadThumbnail(ctx context.Context, id string) ([]byte, error)
	// WriteThumbnail creates or replaces a thumbnail object in one operation. It returns ErrNotFound when the content object is gone,
	// so a file deleted in the meantime leaves no thumbnail.
	WriteThumbnail(ctx context.Context, id string, object []byte) error
	// Delete removes the meta object first, then the content, finished or not, then the thumbnail. It can be repeated.
	Delete(ctx context.Context, id string) error
	// Space reports the disk space.
	Space(ctx context.Context) (Space, error)
	// Empty tells whether the storage has no object at all.
	Empty(ctx context.Context) (bool, error)
	// Place names what several servers must have in common to use the storage together: the machine and the folder of a local storage.
	// It is empty when servers on any machine can use the storage together.
	Place(ctx context.Context) (string, error)
	// Close releases the storage.
	Close() error
}

// Storage is one configured storage.
type Storage struct {
	Backend

	Name    string
	URLPath string
}

// Set holds the storages in config order.
type Set struct {
	list []*Storage
}

// NewSet returns a set of open storages, in config order.
func NewSet(storages ...*Storage) *Set { return &Set{list: storages} }

// Open opens every configured storage.
func Open(configs []config.Storage) (*Set, error) {
	set := NewSet()
	for _, c := range configs {
		backend, err := NewLocal(c.Path)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("storage %q: %w", c.Name, err), set.Close())
		}
		set.list = append(set.list, &Storage{Backend: backend, Name: c.Name, URLPath: c.URLPath})
	}
	return set, nil
}

// All returns the storages in config order.
func (s *Set) All() []*Storage { return s.list }

// Get returns the storage with this name.
func (s *Set) Get(name string) (*Storage, error) {
	for _, storage := range s.list {
		if storage.Name == name {
			return storage, nil
		}
	}
	return nil, fmt.Errorf("storage %q is not in the config", name)
}

// Place names what several servers must have in common to use every storage together.
func (s *Set) Place(ctx context.Context) (string, error) {
	var places strings.Builder
	for _, storage := range s.list {
		place, err := storage.Place(ctx)
		if err != nil {
			return "", fmt.Errorf("storage %q: %w", storage.Name, err)
		}
		fmt.Fprintf(&places, "%s=%s\n", storage.Name, place)
	}
	return places.String(), nil
}

// Close releases every storage.
func (s *Set) Close() error {
	var errs []error
	for _, storage := range s.list {
		errs = append(errs, storage.Close())
	}
	return errors.Join(errs...)
}
