package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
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

// WriteMeta replaces the previous version of a meta object in one operation, or creates it when previous is nil.
func (l *Local) WriteMeta(ctx context.Context, id string, previous, object []byte) error {
	for {
		if done, err := l.replaceMeta(ctx, id, previous, object); done || err != nil {
			return err
		}
	}
}

// replaceMeta returns false when another write or a deletion took the temporary file first.
// Every process uses the same temporary name, so a crash leaves at most one file, which the next write or the deletion removes.
func (l *Local) replaceMeta(ctx context.Context, id string, previous, object []byte) (done bool, err error) {
	name := id + temporarySuffix
	file, err := l.root.OpenFile(name, os.O_WRONLY|os.O_CREATE, fileMode)
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, file.Close()) }() // also releases the lock
	if err := lock(file, true); err != nil {
		return false, err
	}
	if same, err := l.isNamed(file, name); err != nil || !same {
		return false, err
	}
	// The lock keeps the other writers away between this check and the rename.
	if err := l.checkMeta(ctx, id, previous); err != nil {
		return false, errors.Join(err, l.remove(name))
	}
	_, err = file.Write(object)
	if err := errors.Join(err, file.Truncate(int64(len(object))), file.Sync()); err != nil {
		return false, errors.Join(err, l.remove(name))
	}
	err = l.root.Rename(name, id+metaSuffix)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, l.sync()
}

// checkMeta returns ErrChanged when the stored meta object is not this version. Nil means that there is none yet.
func (l *Local) checkMeta(ctx context.Context, id string, version []byte) error {
	stored, err := l.ReadMeta(ctx, id)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	if (err == nil) != (version != nil) || !bytes.Equal(stored, version) {
		return ErrChanged
	}
	return nil
}

// isNamed tells whether an open file still has this name.
func (l *Local) isNamed(file *os.File, name string) (bool, error) {
	found, err := l.root.Stat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	opened, err := file.Stat()
	return err == nil && os.SameFile(found, opened), err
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
