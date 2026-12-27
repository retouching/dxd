package fileformat

import (
	"crypto/cipher"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Chunks returns the number of chunks of a file.
func Chunks(size int64) int64 { return max(1, (size+ChunkSize-1)/ChunkSize) }

// ContentSize returns the size of the content object of a file.
func ContentSize(size int64) int64 { return size + Chunks(size)*overhead }

// chunkData authenticates the position of a chunk: its index, then 1 for the last chunk.
func chunkData(index int64, last bool) []byte {
	data := make([]byte, 9)
	binary.BigEndian.PutUint64(data, uint64(index)) //nolint:gosec // an index is never negative
	if last {
		data[8] = 1
	}
	return data
}

// Writer encrypts the content of a file at any position.
type Writer struct {
	aead cipher.AEAD
	dst  io.WriterAt
}

// NewWriter returns a writer for one content object.
func NewWriter(dst io.WriterAt, key FileKey) (*Writer, error) {
	aead, err := derive(key[:], contentInfo)
	if err != nil {
		return nil, err
	}
	return &Writer{aead: aead, dst: dst}, nil
}

func (w *Writer) write(index int64, last bool, plain, buffer []byte) error {
	sealed := w.aead.Seal(buffer[:0], nil, plain, chunkData(index, last)) //nolint:gosec // NewGCMWithRandomNonce makes the nonce itself
	_, err := w.dst.WriteAt(sealed, index*encryptedChunk)
	return err
}

// WritePart encrypts length bytes of a file of a known size. The offset is a multiple of ChunkSize.
func (w *Writer) WritePart(src io.Reader, offset, length, size int64) error {
	if offset%ChunkSize != 0 || offset+length > size {
		return fmt.Errorf("invalid part: %d bytes at %d of %d", length, offset, size)
	}
	plain, sealed := make([]byte, ChunkSize), make([]byte, 0, encryptedChunk)
	last := Chunks(size) - 1
	index := offset / ChunkSize
	for {
		n := min(length, ChunkSize)
		if _, err := io.ReadFull(src, plain[:n]); err != nil {
			return err
		}
		if err := w.write(index, index == last, plain[:n], sealed); err != nil {
			return err
		}
		length -= n
		index++
		if length <= 0 {
			return nil
		}
	}
}

// WriteAll encrypts a file of an unknown size and returns this size.
func (w *Writer) WriteAll(src io.Reader) (int64, error) {
	current, next := make([]byte, ChunkSize), make([]byte, ChunkSize)
	sealed := make([]byte, 0, encryptedChunk)
	n, done, err := fill(src, current)
	if err != nil {
		return 0, err
	}
	var size int64
	for index := int64(0); ; index++ {
		// The last chunk is only known once the next read finds nothing.
		following := 0
		if !done {
			if following, done, err = fill(src, next); err != nil {
				return 0, err
			}
		}
		last := following == 0
		if err := w.write(index, last, current[:n], sealed); err != nil {
			return 0, err
		}
		size += int64(n)
		if last {
			return size, nil
		}
		current, next, n = next, current, following
	}
}

// fill reads until the buffer is full or the source ends. Unlike io.ReadFull, it returns an error for a source that was cut.
func fill(src io.Reader, buffer []byte) (n int, done bool, err error) {
	for n < len(buffer) {
		read, err := src.Read(buffer[n:])
		n += read
		if err == io.EOF { // a wrapped EOF is not the normal end of a source
			return n, true, nil
		}
		if err != nil {
			return n, false, err
		}
	}
	return n, false, nil
}

// Reader decrypts the content of a file from any position. It is not safe for concurrent use.
type Reader struct {
	aead   cipher.AEAD
	src    io.ReaderAt
	size   int64
	offset int64
	sealed []byte
	plain  []byte
	loaded int64 // index of the chunk in plain, or -1
}

// NewReader returns a reader for a file of this plain size.
func NewReader(src io.ReaderAt, key FileKey, size int64) (*Reader, error) {
	aead, err := derive(key[:], contentInfo)
	if err != nil {
		return nil, err
	}
	return &Reader{aead: aead, src: src, size: size, loaded: -1}, nil
}

// Read decrypts the next bytes.
func (r *Reader) Read(p []byte) (int, error) {
	if r.offset >= r.size {
		return 0, io.EOF
	}
	if len(p) == 0 {
		return 0, nil
	}
	index := r.offset / ChunkSize
	if index != r.loaded {
		if err := r.load(index); err != nil {
			return 0, err
		}
	}
	n := copy(p, r.plain[r.offset%ChunkSize:])
	r.offset += int64(n)
	return n, nil
}

func (r *Reader) load(index int64) error {
	r.loaded = -1
	length := min(ChunkSize, r.size-index*ChunkSize)
	if r.sealed == nil {
		r.sealed, r.plain = make([]byte, encryptedChunk), make([]byte, 0, ChunkSize)
	}
	sealed := r.sealed[:length+overhead]
	if n, err := r.src.ReadAt(sealed, index*encryptedChunk); n < len(sealed) {
		if errors.Is(err, io.EOF) {
			return ErrCorrupt
		}
		return err
	}
	plain, err := r.aead.Open(r.plain[:0], nil, sealed, chunkData(index, index == Chunks(r.size)-1))
	if err != nil {
		return ErrCorrupt
	}
	r.plain, r.loaded = plain, index
	return nil
}

// Seek moves the position of the next read.
func (r *Reader) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += r.offset
	case io.SeekEnd:
		offset += r.size
	default:
		return 0, errors.New("invalid whence")
	}
	if offset < 0 {
		return 0, errors.New("negative position")
	}
	r.offset = offset
	return offset, nil
}
