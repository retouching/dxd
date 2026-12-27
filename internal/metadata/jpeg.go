package metadata

import "bytes"

// Markers of a JPEG file.
const (
	markerAPP0    = 0xe0
	markerAPP1    = 0xe1
	markerAPP2    = 0xe2
	markerAPP14   = 0xee
	markerAPP15   = 0xef
	markerComment = 0xfe
	markerEnd     = 0xd9
)

// cleanJPEG keeps the segments that change the pixels: JFIF, color profile and Adobe. It empties the other application segments and
// the comments, then what follows the image, such as the previews and the videos that phones add.
func cleanJPEG(f *file) error {
	scanner := &markers{file: f}
	for offset := int64(2); ; {
		marker, offsetOfMarker, err := scanner.next(offset)
		if err != nil {
			return err
		}
		if marker == markerEnd {
			return f.zero(offsetOfMarker+2, f.size)
		}
		length, err := f.number(offsetOfMarker+2, 2)
		if err != nil {
			return err
		}
		from, to := offsetOfMarker+4, offsetOfMarker+2+int64(length) //nolint:gosec // 2 bytes fit
		if to < from || to > f.size {
			return errMalformed
		}
		if marker >= markerAPP0 && marker <= markerAPP15 || marker == markerComment {
			if err := f.cleanSegment(marker, from, to); err != nil {
				return err
			}
			scanner.block = nil // it can hold what was removed
		}
		offset = to
	}
}

func (f *file) cleanSegment(marker byte, from, to int64) error {
	kept := map[byte]string{markerAPP0: "JFIF\x00", markerAPP2: "ICC_PROFILE\x00", markerAPP14: "Adobe"}
	if name, found := kept[marker]; found {
		if ok, err := f.has(name, from); err != nil || ok {
			return err
		}
	}
	if exif, err := f.has(exifHeader, from); err != nil {
		return err
	} else if marker == markerAPP1 && exif {
		if kept, err := f.cleanEXIF(from, to); err != nil || kept {
			return err
		}
	}
	return f.zero(from, to)
}

// markers finds the markers of a JPEG file. Between two of them, it can go through the compressed pixels.
type markers struct {
	file  *file
	start int64 // position of the block
	block []byte
}

// next returns the first marker from this position that starts a segment or ends the image.
func (m *markers) next(offset int64) (marker byte, position int64, err error) {
	for {
		if offset < m.start || offset >= m.start+int64(len(m.block))-1 {
			if err := m.load(offset); err != nil {
				return 0, 0, err
			}
		}
		rest := m.block[offset-m.start:]
		i := bytes.IndexByte(rest[:len(rest)-1], 0xff)
		if i < 0 {
			offset += int64(len(rest)) - 1
			continue
		}
		offset += int64(i)
		switch marker := rest[i+1]; {
		case marker == 0xff: // a marker can have several of these bytes before it
			offset++
		case marker <= 0x01, marker >= 0xd0 && marker <= 0xd8: // a byte of the pixels, or a marker without a segment
			offset += 2
		default:
			return marker, offset, nil
		}
	}
}

func (m *markers) load(offset int64) error {
	length := min(m.file.size-offset, 64*1024)
	if length < 2 {
		return errMalformed
	}
	m.start, m.block = offset, make([]byte, length)
	return m.file.read(m.block, offset)
}
