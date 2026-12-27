package metadata

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"strings"
)

const (
	pngSignature = "\x89PNG\r\n\x1a\n"
	// pngChunks are the optional chunks that change the pixels or the animation.
	pngChunks = "tRNS cHRM gAMA iCCP sBIT sRGB cICP mDCV cLLI bKGD hIST pHYs sPLT acTL fcTL fdAT"
	// emptyChunk is a type that no program knows. The names of the types say that programs ignore it.
	emptyChunk = "frEe"
)

// cleanPNG empties the texts, the date, the EXIF and the chunks of programs, then what follows the image.
func cleanPNG(f *file) error {
	header := make([]byte, 8)
	for offset := int64(len(pngSignature)); ; {
		if err := f.read(header, offset); err != nil {
			return err
		}
		length, kind := int64(binary.BigEndian.Uint32(header)), string(header[4:])
		from, to := offset+8, offset+8+length
		if to+4 > f.size {
			return errMalformed
		}
		if kind == "IEND" {
			return f.zero(to+4, f.size)
		}
		optional := kind[0]&0x20 != 0
		if optional && kind != emptyChunk && !strings.Contains(pngChunks, kind) {
			if err := f.cleanChunk(kind, from, to); err != nil {
				return err
			}
		}
		offset = to + 4
	}
}

func (f *file) cleanChunk(kind string, from, to int64) error {
	turned := false
	if kind == "eXIf" {
		kept, err := f.cleanTIFF(from, to)
		if err != nil {
			return err
		}
		turned = kept
	}
	if !turned {
		kind = emptyChunk
		if err := f.zero(from, to); err != nil {
			return err
		}
		if err := f.write([]byte(kind), from-4); err != nil {
			return err
		}
	}
	sum := crc32.NewIEEE()
	_, _ = sum.Write([]byte(kind))
	if turned {
		start := make([]byte, smallTIFFSize)
		if err := f.read(start, from); err != nil {
			return err
		}
		_, _ = sum.Write(start)
		from += smallTIFFSize
	}
	zeros := bytes.Repeat([]byte{0}, int(min(to-from, 64*1024)))
	for left := to - from; left > 0; left -= int64(len(zeros)) {
		_, _ = sum.Write(zeros[:min(left, int64(len(zeros)))])
	}
	return f.write(sum.Sum(nil), to)
}
