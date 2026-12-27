package metadata

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
)

// Upright is the orientation of an image that stays as it is.
const Upright = 1

const markerScan = 0xda

// Orientation returns how to turn a JPEG, PNG or WebP image, from 1 to 8, as its EXIF says. It returns Upright without a valid EXIF.
func Orientation(content io.ReaderAt, size int64) (uint16, error) {
	f := newFile(readOnly{content}, size)
	head := make([]byte, 12)
	if size < int64(len(head)) {
		return Upright, nil
	}
	if err := f.read(head, 0); err != nil {
		return 0, err
	}
	find := func(*file) (uint16, error) { return Upright, nil }
	switch {
	case bytes.HasPrefix(head, []byte{0xff, 0xd8, 0xff}):
		find = orientationOfJPEG
	case bytes.HasPrefix(head, []byte(pngSignature)):
		find = orientationOfPNG
	case bytes.HasPrefix(head, []byte("RIFF")) && string(head[8:]) == "WEBP":
		find = orientationOfWebP
	}
	value, err := find(f)
	if errors.Is(err, errMalformed) {
		return Upright, nil
	}
	return value, err
}

// readOnly is a file that Orientation does not change.
type readOnly struct{ io.ReaderAt }

func (readOnly) WriteAt([]byte, int64) (int, error) { return 0, errors.New("read-only file") }

func orientationOfJPEG(f *file) (uint16, error) {
	scanner := &markers{file: f}
	for offset := int64(2); ; {
		marker, position, err := scanner.next(offset)
		if err != nil || marker == markerScan || marker == markerEnd {
			return Upright, err
		}
		length, err := f.number(position+2, 2)
		if err != nil {
			return 0, err
		}
		if length < 2 {
			return 0, errMalformed
		}
		from, to := position+4, position+2+int64(length) //nolint:gosec // 2 bytes fit
		if exif, err := f.has(exifHeader, from); err != nil {
			return 0, err
		} else if marker == markerAPP1 && exif {
			return f.orientation(from+int64(len(exifHeader)), min(to, f.size))
		}
		offset = to
	}
}

func orientationOfPNG(f *file) (uint16, error) {
	header := make([]byte, 8)
	for offset := int64(len(pngSignature)); ; {
		if err := f.read(header, offset); err != nil {
			return 0, err
		}
		from, to := offset+8, offset+8+int64(binary.BigEndian.Uint32(header))
		switch string(header[4:]) {
		case "eXIf":
			return f.orientation(from, min(to, f.size))
		case "IEND":
			return Upright, nil
		}
		offset = to + 4
	}
}

func orientationOfWebP(f *file) (uint16, error) {
	end, err := f.riffEnd()
	if err != nil {
		return 0, err
	}
	value := uint16(Upright)
	err = f.riff(12, end, func(kind string, from, to int64) error {
		if kind != "EXIF" {
			return nil
		}
		// Some programs keep the name that comes before the TIFF data in a JPEG file.
		named, err := f.has(exifHeader, from)
		if err != nil {
			return err
		}
		if named {
			from += int64(len(exifHeader))
		}
		value, err = f.orientation(from, to)
		return err
	})
	return value, err
}
