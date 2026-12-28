// Package metadata removes from images, videos and sounds what they tell about their author: place, date, device, account and comments.
// An image keeps its orientation and its colors. A video or a sound keeps the fields that describe the work, such as its title.
//
// It writes over the metadata in place, so a file keeps its size, and its pictures and its sound are not encoded again.
package metadata

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
)

// Content is a file that can be changed in place.
type Content interface {
	io.ReaderAt
	io.WriterAt
}

const (
	blockSize = 64 * 1024 // what the caller reads or writes at least, because it encrypts by blocks

	// maxSteps and maxMoves stop the work on a file made to take a long time. A real file needs far fewer reads and writes.
	maxSteps = 5_000_000
	maxMoves = 20_000 // to another block, on top of 4 passes over the file
)

// errMalformed ends the work on a file that does not follow its format.
var errMalformed = errors.New("malformed file")

// Clean removes the metadata of an image, a video or a sound of this size.
// Other files stay as they are. In a damaged file, only what comes before the damage is removed.
func Clean(content Content, size int64) error {
	f := newFile(content, size)
	clean, err := f.format()
	if err == nil && clean != nil {
		err = clean(f)
	}
	if errors.Is(err, errMalformed) {
		return nil
	}
	return err
}

func newFile(content Content, size int64) *file {
	return &file{content: content, size: size, work: &work{steps: maxSteps, moves: maxMoves + 4*(size/blockSize)}}
}

// format returns the function that knows the format of the file, from its first bytes.
func (f *file) format() (func(*file) error, error) {
	head := make([]byte, 12)
	if f.size < int64(len(head)) {
		return nil, nil
	}
	if err := f.read(head, 0); err != nil {
		return nil, err
	}
	switch {
	case bytes.HasPrefix(head, []byte{0xff, 0xd8, 0xff}):
		return cleanJPEG, nil
	case bytes.HasPrefix(head, []byte(pngSignature)):
		return cleanPNG, nil
	case bytes.HasPrefix(head, []byte("GIF87a")), bytes.HasPrefix(head, []byte("GIF89a")):
		return cleanGIF, nil
	case bytes.HasPrefix(head, []byte("OggS")):
		return cleanOgg, nil
	case isSound(head):
		return cleanSound, nil
	case bytes.HasPrefix(head, []byte("RIFF")):
		switch string(head[8:]) {
		case "WEBP":
			return cleanWebP, nil
		case "WAVE":
			return cleanWAV, nil
		case "AVI ":
			return cleanAVI, nil
		}
		return nil, nil
	case bytes.HasPrefix(head, []byte{0x1a, 0x45, 0xdf, 0xa3}):
		return cleanMatroska, nil
	}
	switch string(head[4:8]) {
	case "ftyp", "moov", "mdat", "wide": // old QuickTime files can start without "ftyp"
		return cleanMP4, nil
	case "free", "skip", "pnot": // they can also start with these, but so can a text
		if head[0] == 0 {
			return cleanMP4, nil
		}
	}
	return nil, nil
}

// file checks every position before it is used, and counts the reads and the writes.
type file struct {
	content Content
	size    int64
	work    *work
	inner   bool // it is attached to another file
}

// work is what can still be done on a file.
type work struct {
	steps, moves int64
	block        int64 // the last one
}

func (f *file) check(length int, offset int64) error {
	if offset < 0 || offset > f.size-int64(length) {
		return errMalformed
	}
	f.work.steps--
	first, last := offset/blockSize, (offset+int64(max(length, 1))-1)/blockSize
	if first != f.work.block {
		f.work.moves--
	}
	f.work.moves -= last - first
	f.work.block = last
	if f.work.steps < 0 || f.work.moves < 0 {
		return errMalformed
	}
	return nil
}

func (f *file) read(data []byte, offset int64) error {
	if err := f.check(len(data), offset); err != nil {
		return err
	}
	_, err := f.content.ReadAt(data, offset)
	return err
}

func (f *file) write(data []byte, offset int64) error {
	if err := f.check(len(data), offset); err != nil {
		return err
	}
	_, err := f.content.WriteAt(data, offset)
	return err
}

// fill writes the same byte from one position to another. A position after the end of the file is not valid.
func (f *file) fill(from, to int64, value byte) error {
	if from > to || to > f.size {
		return errMalformed
	}
	block := bytes.Repeat([]byte{value}, int(min(to-from, blockSize)))
	for from < to {
		n := min(to-from, int64(len(block)))
		if err := f.write(block[:n], from); err != nil {
			return err
		}
		from += n
	}
	return nil
}

func (f *file) zero(from, to int64) error { return f.fill(from, to, 0) }

// has tells whether this text is at a position.
func (f *file) has(text string, offset int64) (bool, error) {
	if offset > f.size-int64(len(text)) {
		return false, nil
	}
	data := make([]byte, len(text))
	err := f.read(data, offset)
	return string(data) == text, err
}

// number reads a big-endian number of 1 to 8 bytes.
func (f *file) number(offset int64, length int) (uint64, error) {
	var data [8]byte
	if err := f.read(data[8-length:], offset); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint64(data[:]), nil
}

// writeNumber writes a big-endian number of 1 to 8 bytes.
func (f *file) writeNumber(value, offset int64, length int) error {
	return f.write(binary.BigEndian.AppendUint64(nil, uint64(value))[8-length:], offset) //nolint:gosec // never negative
}
