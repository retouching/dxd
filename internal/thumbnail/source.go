package thumbnail

import (
	"errors"
	"fmt"
	"io"

	"github.com/retouching/dxd.moe/internal/fileformat"
)

// source is the plain content of a file. It tells a damaged file, which has no thumbnail, from a storage that does not answer.
type source struct {
	reader  *fileformat.Reader
	size    int64
	stopped func() error // the reason why the work must stop
	failure error        // the first one that does not come from the end of the file
}

// Read decrypts the next bytes.
func (s *source) Read(p []byte) (int, error) {
	n, err := s.reader.Read(p)
	if stopped := s.stopped(); stopped != nil {
		n, err = 0, stopped
	}
	if err != nil && !errors.Is(err, io.EOF) && s.failure == nil {
		s.failure = err
	}
	return n, err
}

// Seek moves the position of the next read.
func (s *source) Seek(offset int64, whence int) (int64, error) { return s.reader.Seek(offset, whence) }

// ReadAt decrypts the bytes at a position. It also moves the position of the next read.
func (s *source) ReadAt(p []byte, offset int64) (int, error) {
	if _, err := s.Seek(offset, io.SeekStart); err != nil {
		return 0, err
	}
	n, err := io.ReadFull(s, p)
	if errors.Is(err, io.ErrUnexpectedEOF) {
		err = io.EOF
	}
	return n, err
}

// start goes back to the first byte.
func (s *source) start() (io.Reader, error) {
	_, err := s.Seek(0, io.SeekStart)
	return s, err
}

// cause returns the reason of the error of a decoder: the storage, the end of the work, or the content of the file.
func (s *source) cause(err error) error {
	if s.failure != nil {
		return s.failure
	}
	if errors.Is(err, errNoPicture) {
		return err
	}
	return fmt.Errorf("%w: %w", errNoPicture, err)
}
