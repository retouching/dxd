package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"sync"
)

const (
	folderMode = 0o700
	fileMode   = 0o600

	metaSuffix      = ".meta"
	temporarySuffix = ".meta.tmp"
	partialSuffix   = ".part"
)

// Local keeps objects in a folder.
type Local struct {
	root *os.Root
	// meta orders the writes of meta objects, which share one temporary name per file.
	meta sync.Mutex
}

// NewLocal opens a folder, and creates it if needed.
func NewLocal(folder string) (*Local, error) {
	if err := os.MkdirAll(folder, folderMode); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	return &Local{root: root}, nil
}

// Close releases the folder.
func (l *Local) Close() error { return l.root.Close() }

// Create makes an empty unfinished content object.
func (l *Local) Create(_ context.Context, id string) error {
	file, err := l.root.OpenFile(id+partialSuffix, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
	if err != nil {
		return err
	}
	return file.Close()
}

// Write opens an unfinished content object.
func (l *Local) Write(_ context.Context, id string) (ContentWriter, error) {
	file, err := l.root.OpenFile(id+partialSuffix, os.O_RDWR, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &partialFile{File: file, root: l.root, name: id + partialSuffix}, nil
}

// partialFile is an unfinished content object.
type partialFile struct {
	*os.File

	root *os.Root
	name string
}

// WriteAt returns ErrNotFound once the object is finished or deleted: a finished object keeps the same inode, so a slow
// request could otherwise change it after its checks.
func (f *partialFile) WriteAt(data []byte, offset int64) (n int, err error) {
	if err := lock(f.File, false); err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, unlock(f.File)) }()
	if _, err := f.root.Stat(f.name); errors.Is(err, fs.ErrNotExist) {
		return 0, ErrNotFound
	} else if err != nil {
		return 0, err
	}
	return f.File.WriteAt(data, offset)
}

// Finish makes a content object final. It can be repeated.
func (l *Local) Finish(_ context.Context, id string) (err error) {
	file, err := l.root.OpenFile(id+partialSuffix, os.O_RDWR, 0)
	if errors.Is(err, fs.ErrNotExist) {
		if _, statErr := l.root.Stat(id); statErr == nil {
			return nil
		}
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }() // also releases the lock
	// The lock waits for the block being written. The next blocks find that the object is finished.
	if err := lock(file, true); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := l.root.Rename(id+partialSuffix, id); err != nil {
		return err
	}
	return l.sync()
}

// Read opens a final content object.
func (l *Local) Read(_ context.Context, id string) (Content, error) {
	file, err := l.root.Open(id)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return file, nil
}

// ReadMeta returns a meta object.
func (l *Local) ReadMeta(_ context.Context, id string) ([]byte, error) {
	object, err := l.root.ReadFile(id + metaSuffix)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	return object, err
}

// WriteMeta creates or replaces a meta object in one operation.
func (l *Local) WriteMeta(_ context.Context, id string, object []byte) error {
	l.meta.Lock()
	defer l.meta.Unlock()
	file, err := l.root.OpenFile(id+temporarySuffix, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, fileMode)
	if err != nil {
		return err
	}
	_, err = file.Write(object)
	if err := errors.Join(err, file.Sync(), file.Close()); err != nil {
		return errors.Join(err, l.remove(id+temporarySuffix))
	}
	if err := l.root.Rename(id+temporarySuffix, id+metaSuffix); err != nil {
		return err
	}
	return l.sync()
}

// Delete removes the meta object first, then the content, finished or not. It can be repeated.
func (l *Local) Delete(_ context.Context, id string) error {
	for _, name := range []string{id + metaSuffix, id + temporarySuffix, id + partialSuffix, id} {
		if err := l.remove(name); err != nil {
			return err
		}
	}
	return nil
}

func (l *Local) remove(name string) error {
	if err := l.root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// sync writes the names of the folder to the disk, so a rename survives a crash.
func (l *Local) sync() error {
	folder, err := l.root.Open(".")
	if err != nil {
		return err
	}
	return errors.Join(folder.Sync(), folder.Close())
}

// Space reports the disk space.
func (l *Local) Space(_ context.Context) (Space, error) {
	space, err := diskSpace(l.root.Name())
	if err != nil {
		return Space{}, fmt.Errorf("disk space: %w", err)
	}
	return space, nil
}

// Empty tells whether the folder has no file.
func (l *Local) Empty(_ context.Context) (bool, error) {
	folder, err := l.root.Open(".")
	if err != nil {
		return false, err
	}
	defer func() { _ = folder.Close() }()
	_, err = folder.ReadDir(1)
	if errors.Is(err, io.EOF) {
		return true, nil
	}
	return false, err
}
