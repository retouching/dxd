package thumbnail

import (
	"bufio"
	"io"
)

// Markers of a JPEG file.
const (
	markerFrame       = 0xc0 // start of an image, with the next one and markerProgressive
	markerProgressive = 0xc2
	markerRestart     = 0xd0 // the first of 8
	markerLastRestart = 0xd7
	markerStart       = 0xd8
	markerAdobe       = 0xee
)

// jpegMemory returns the memory that decoding a JPEG image takes, in bytes.
func jpegMemory(content io.Reader) (int64, error) {
	reader := bufio.NewReader(content)
	for converted := false; ; {
		marker, err := nextMarker(reader)
		if err != nil {
			return 0, err
		}
		if marker == markerStart || marker >= markerRestart && marker <= markerLastRestart {
			continue
		}
		segment, err := readSegment(reader)
		if err != nil {
			return 0, err
		}
		if marker >= markerFrame && marker <= markerProgressive {
			return frameMemory(segment, marker == markerProgressive, converted)
		}
		converted = converted || marker == markerAdobe
	}
}

func nextMarker(reader *bufio.Reader) (byte, error) {
	for {
		value, err := reader.ReadByte()
		if err != nil {
			return 0, err
		}
		if value != 0xff {
			continue
		}
		for value == 0xff { // a marker can have several of these bytes before it
			if value, err = reader.ReadByte(); err != nil {
				return 0, err
			}
		}
		if value != 0 {
			return value, nil
		}
	}
}

func readSegment(reader *bufio.Reader) ([]byte, error) {
	length := make([]byte, 2)
	if _, err := io.ReadFull(reader, length); err != nil {
		return nil, err
	}
	size := int(length[0])<<8 + int(length[1]) - len(length)
	if size < 0 {
		return nil, errNoPicture
	}
	segment := make([]byte, size)
	_, err := io.ReadFull(reader, segment)
	return segment, err
}

// frameMemory reads the size of an image and the share of each color in it. A progressive image keeps 4 more bytes for each value,
// and some colors need a second image of 4 bytes per pixel.
func frameMemory(frame []byte, progressive, converted bool) (int64, error) {
	if len(frame) < 6 || len(frame) < 6+3*int(frame[5]) {
		return 0, errNoPicture
	}
	height, width, colors := int64(frame[1])<<8+int64(frame[2]), int64(frame[3])<<8+int64(frame[4]), int(frame[5])
	var wide, high, values int64
	for i := range colors {
		ratio := frame[7+3*i]
		h, v := int64(ratio>>4), int64(ratio&0x0f)
		wide, high, values = max(wide, h), max(high, v), values+h*v
	}
	if values == 0 {
		return 0, errNoPicture
	}
	if colors == 1 {
		wide, high, values = 1, 1, 1
	}
	wide, high = max(wide, 1)*8, max(high, 1)*8 // the image is stored in whole blocks
	memory := ((width + wide - 1) / wide) * ((height + high - 1) / high) * 64 * values
	if progressive {
		memory *= 5
	}
	if converted || colors == 4 || frame[6] == 'R' {
		memory += 4 * width * height
	}
	return memory, nil
}
