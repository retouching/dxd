package thumbnail

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
)

const (
	riffHeader     = 12 // "RIFF", the size of what follows, "WEBP"
	chunkHeader    = 8  // type and size
	frameHeader    = 16 // position, size, duration and flags of a frame of an animation
	extendedHeader = 10 // flags and size of an image, in its first chunk

	animated    = 0x02
	transparent = 0x10
)

// firstFrame returns a WebP image, or the first frame of an animation as an image of its own: the decoder does not know animations.
func firstFrame(content *source) (io.Reader, error) {
	start := make([]byte, riffHeader+chunkHeader+1)
	if _, err := content.ReadAt(start, 0); err != nil {
		return nil, err
	}
	if string(start[riffHeader:riffHeader+4]) != "VP8X" || start[riffHeader+chunkHeader]&animated == 0 {
		return content.start()
	}
	header := make([]byte, chunkHeader+frameHeader+4)
	for offset := int64(riffHeader); ; {
		if _, err := content.ReadAt(header, offset); err != nil {
			return nil, err
		}
		size := int64(binary.LittleEndian.Uint32(header[4:]))
		if string(header[:4]) != "ANMF" {
			offset += chunkHeader + size + size%2
			continue
		}
		if size < frameHeader || size > content.size-offset-chunkHeader {
			return nil, fmt.Errorf("%w: frame of %d bytes", errNoPicture, size)
		}
		frame, inside := header[chunkHeader:], size-frameHeader
		var image bytes.Buffer
		image.WriteString("RIFF")
		_ = binary.Write(&image, binary.LittleEndian, uint32(4+chunkHeader+extendedHeader+inside)) //nolint:gosec // the frame fits in the file
		image.WriteString("WEBPVP8X")
		_ = binary.Write(&image, binary.LittleEndian, uint32(extendedHeader))
		flags := []byte{0, 0, 0, 0}
		if string(frame[frameHeader:]) == "ALPH" {
			flags[0] = transparent
		}
		image.Write(flags)
		image.Write(frame[6:12]) // width and height
		return io.MultiReader(&image, io.NewSectionReader(content, offset+chunkHeader+frameHeader, inside)), nil
	}
}
