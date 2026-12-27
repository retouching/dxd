package fileformat

import (
	"errors"
	"fmt"
	"io"
)

// Editor changes the plain content of a file whose upload is ending. The size of the file stays the same.
// It is not safe for concurrent use, and it keeps the last change in memory until Flush.
type Editor struct {
	reader  *Reader
	writer  *Writer
	sealed  []byte
	changed bool // the chunk in the reader is newer than the object
}

// NewEditor returns an editor for a content object of a file of this plain size.
func NewEditor(object interface {
	io.ReaderAt
	io.WriterAt
}, key FileKey, size int64) (*Editor, error) {
	reader, err := NewReader(object, key, size)
	if err != nil {
		return nil, err
	}
	writer, err := NewWriter(object, key)
	if err != nil {
		return nil, err
	}
	return &Editor{reader: reader, writer: writer, sealed: make([]byte, 0, encryptedChunk)}, nil
}

// each calls an action with each part of a range that is in one chunk.
func (e *Editor) each(length int, offset int64, action func(chunk []byte, done int) int) error {
	if offset < 0 || offset+int64(length) > e.reader.size {
		return fmt.Errorf("%d bytes at %d are outside the %d of the file", length, offset, e.reader.size)
	}
	for done := 0; done < length; {
		position := offset + int64(done)
		if index := position / ChunkSize; index != e.reader.loaded {
			if err := errors.Join(e.Flush(), e.reader.load(index)); err != nil {
				return err
			}
		}
		done += action(e.reader.plain[position%ChunkSize:], done)
	}
	return nil
}

// ReadAt reads plain bytes. Unlike most readers, it returns an error for a range that ends after the file.
func (e *Editor) ReadAt(p []byte, offset int64) (int, error) {
	if err := e.each(len(p), offset, func(chunk []byte, done int) int { return copy(p[done:], chunk) }); err != nil {
		return 0, err
	}
	return len(p), nil
}

// WriteAt replaces plain bytes.
func (e *Editor) WriteAt(p []byte, offset int64) (int, error) {
	err := e.each(len(p), offset, func(chunk []byte, done int) int {
		e.changed = true
		return copy(chunk, p[done:])
	})
	if err != nil {
		return 0, err
	}
	return len(p), nil
}

// Flush encrypts the last changed chunk again, with a new nonce, and writes it.
func (e *Editor) Flush() error {
	if !e.changed {
		return nil
	}
	index := e.reader.loaded
	if err := e.writer.write(index, index == Chunks(e.reader.size)-1, e.reader.plain, e.sealed); err != nil {
		return err
	}
	e.changed = false
	return nil
}
