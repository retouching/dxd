package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"time"
)

const (
	folderMode = 0o700
	fileMode   = 0o600

	metaSuffix      = ".meta"
	thumbnailSuffix = ".thumb"
	partialSuffix   = ".part"
	temporarySuffix = ".tmp" // after the suffix of a meta or thumbnail object

	// deletionTimeout is far longer than Windows needs to delete a file.
	deletionTimeout = time.Second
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

// settle repeats an action on a name whose file is being deleted, until the name is free. Only Windows refuses these actions.
func settle(action func() error) error {
	for start := time.Now(); ; time.Sleep(time.Millisecond) {
		if err := action(); !beingDeleted(err) || time.Since(start) > deletionTimeout {
			return err
		}
	}
}

func (l *Local) open(name string, flag int) (file *os.File, err error) {
	err = settle(func() error {
		file, err = l.root.OpenFile(name, flag, fileMode)
		return err
	})
	return file, err
}

func (l *Local) stat(name string) (info fs.FileInfo, err error) {
	err = settle(func() error {
		info, err = l.root.Stat(name)
		return err
	})
	return info, err
}

func (l *Local) rename(from, to string) error {
	return settle(func() error { return l.root.Rename(from, to) })
}

// remove deletes a file. It can be repeated.
func (l *Local) remove(name string) error {
	if err := settle(func() error { return l.root.Remove(name) }); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Create makes an empty unfinished content object.
func (l *Local) Create(_ context.Context, id string) error {
	file, err := l.open(id+partialSuffix, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return err
	}
	return file.Close()
}

// Write opens an unfinished content object.
func (l *Local) Write(_ context.Context, id string) (ContentWriter, error) {
	file, err := l.open(id+partialSuffix, os.O_RDWR)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &partialFile{File: file, local: l, name: id + partialSuffix}, nil
}

// partialFile is an unfinished content object.
type partialFile struct {
	*os.File

	local *Local
	name  string
}

// WriteAt returns ErrNotFound once the object is finished or deleted: a finished object keeps the same inode, so a slow
// request could otherwise change it after its checks.
func (f *partialFile) WriteAt(data []byte, offset int64) (n int, err error) {
	if err := lock(f.File, false); err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, unlock(f.File)) }()
	if _, err := f.local.stat(f.name); errors.Is(err, fs.ErrNotExist) {
		return 0, ErrNotFound
	} else if err != nil {
		return 0, err
	}
	return f.File.WriteAt(data, offset)
}

// Finish calls edit, then makes a content object final. It can be repeated.
func (l *Local) Finish(_ context.Context, id string, edit func(object ContentEditor) error) error {
	for {
		if done, err := l.tryFinish(id, edit); done || err != nil {
			return err
		}
	}
}

// tryFinish returns false when another call finished or deleted the object first.
func (l *Local) tryFinish(id string, edit func(object ContentEditor) error) (done bool, err error) {
	name := id + partialSuffix
	file, err := l.open(name, os.O_RDWR)
	if errors.Is(err, fs.ErrNotExist) {
		if _, err := l.stat(id); errors.Is(err, fs.ErrNotExist) {
			return false, ErrNotFound
		} else if err != nil {
			return false, err
		}
		return true, nil
	}
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, file.Close()) }() // also releases the lock
	// The lock waits for the block being written. The next blocks find that the object is finished.
	if err := lock(file, true); err != nil {
		return false, err
	}
	if same, err := l.isNamed(file, name); err != nil || !same {
		return false, err
	}
	if err := edit(file); err != nil {
		return false, err
	}
	if err := file.Sync(); err != nil {
		return false, err
	}
	err = l.rename(name, id)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, syncName(l.root, file)
}

// Read opens a final content object.
func (l *Local) Read(_ context.Context, id string) (Content, error) {
	file, err := l.open(id, os.O_RDONLY)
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
	return l.readAll(id + metaSuffix)
}

// ReadThumbnail returns a thumbnail object.
func (l *Local) ReadThumbnail(_ context.Context, id string) ([]byte, error) {
	return l.readAll(id + thumbnailSuffix)
}

func (l *Local) readAll(name string) ([]byte, error) {
	var object []byte
	err := settle(func() (err error) {
		object, err = l.root.ReadFile(name)
		return err
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	return object, err
}

// WriteMeta replaces the previous version of a meta object in one operation, or creates it when previous is nil.
func (l *Local) WriteMeta(ctx context.Context, id string, previous, object []byte) error {
	return l.replace(id+metaSuffix, object, func() error { return l.checkMeta(ctx, id, previous) })
}

// WriteThumbnail creates or replaces a thumbnail object, unless the content object is gone.
// Delete removes the content before the temporary file, then the thumbnail. So either this check fails, or the temporary file
// disappears before its new name, or Delete also removes the thumbnail.
func (l *Local) WriteThumbnail(_ context.Context, id string, object []byte) error {
	return l.replace(id+thumbnailSuffix, object, func() error {
		_, err := l.stat(id)
		if errors.Is(err, fs.ErrNotExist) {
			return ErrNotFound
		}
		return err
	})
}

// replace writes a whole object in one operation. The check runs when no other write of this object can start.
func (l *Local) replace(name string, object []byte, check func() error) error {
	for {
		if done, err := l.tryReplace(name, object, check); done || err != nil {
			return err
		}
	}
}

// tryReplace returns false when another write or a deletion took the temporary file first.
// Every process uses the same temporary name, so a crash leaves at most one file, which the next write or the deletion removes.
func (l *Local) tryReplace(name string, object []byte, check func() error) (done bool, err error) {
	temporary := name + temporarySuffix
	file, err := l.open(temporary, os.O_WRONLY|os.O_CREATE)
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, file.Close()) }() // also releases the lock
	if err := lock(file, true); err != nil {
		return false, err
	}
	if same, err := l.isNamed(file, temporary); err != nil || !same {
		return false, err
	}
	// The lock keeps the other writers away between this check and the rename.
	if err := check(); err != nil {
		return false, errors.Join(err, l.remove(temporary))
	}
	_, err = file.Write(object)
	if err := errors.Join(err, file.Truncate(int64(len(object))), file.Sync()); err != nil {
		return false, errors.Join(err, l.remove(temporary))
	}
	err = l.rename(temporary, name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, syncName(l.root, file)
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
	found, err := l.stat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	opened, err := file.Stat()
	return err == nil && os.SameFile(found, opened), err
}

// Delete removes the meta object first, then the content, finished or not, then the thumbnail. It can be repeated.
func (l *Local) Delete(_ context.Context, id string) error {
	for _, name := range []string{
		id + metaSuffix, id + metaSuffix + temporarySuffix, id + partialSuffix, id, id + thumbnailSuffix + temporarySuffix, id + thumbnailSuffix,
	} {
		if err := l.remove(name); err != nil {
			return err
		}
	}
	return nil
}

// Space reports the disk space.
func (l *Local) Space(_ context.Context) (Space, error) {
	space, err := diskSpace(l.root.Name())
	if err != nil {
		return Space{}, fmt.Errorf("disk space: %w", err)
	}
	if space.Disk, _, err = l.folderID(); err != nil {
		return Space{}, fmt.Errorf("disk of the folder: %w", err)
	}
	return space, nil
}

func (l *Local) folderID() (disk, id string, err error) {
	folder, err := l.root.Open(".")
	if err != nil {
		return "", "", err
	}
	defer func() { _ = folder.Close() }()
	return folderID(folder)
}

// Place names the running machine and the folder. File locks and renames are only reliable between processes of one machine, even in a
// folder shared on the network. Two containers of a machine can give different paths to the same folder.
func (l *Local) Place(_ context.Context) (string, error) {
	disk, id, err := l.folderID()
	if err != nil {
		return "", err
	}
	return machine() + "/" + disk + "/" + id, nil
}

// machine identifies this machine. When its number is unknown, no other server has the same place.
func machine() string {
	id, err := machineID()
	if err != nil {
		return rand.Text()
	}
	return id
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
