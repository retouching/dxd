package metadata

import (
	"encoding/binary"
	"errors"
	"slices"
)

const (
	webpEXIF = 0x08 // flags of the VP8X chunk
	webpXMP  = 0x04
)

// riff calls an action with each chunk of a WebP, WAV or AVI file. The position is the one of its content.
func (f *file) riff(from, end int64, action func(kind string, from, to int64) error) error {
	header := make([]byte, 8)
	for offset := from; offset <= end-8; {
		if err := f.read(header, offset); err != nil {
			return err
		}
		size := int64(binary.LittleEndian.Uint32(header[4:]))
		if size > end-offset-8 {
			return errMalformed
		}
		if err := action(string(header[:4]), offset+8, offset+8+size); err != nil {
			return err
		}
		offset += 8 + size + size%2
	}
	return nil
}

// riffEnd returns the end of the chunks. The first header has the size of all of them.
func (f *file) riffEnd() (int64, error) {
	size := make([]byte, 4)
	err := f.read(size, 4)
	return min(8+int64(binary.LittleEndian.Uint32(size)), f.size), err
}

func (f *file) emptyChunk(from, to int64) error {
	if err := f.zero(from, to); err != nil {
		return err
	}
	return f.write([]byte("JUNK"), from-8)
}

// cleanWebP empties the EXIF, the XMP and the unknown chunks, then what follows the image.
func cleanWebP(f *file) error {
	end, err := f.riffEnd()
	if err != nil {
		return err
	}
	if err := f.zero(end, f.size); err != nil {
		return err
	}
	flags, turned := int64(0), false
	err = f.riff(12, end, func(kind string, from, to int64) error {
		switch {
		case kind == "VP8X" && to > from:
			flags = from
		case kind == "EXIF":
			kept, err := f.cleanEXIF(from, to)
			if err != nil {
				return err
			}
			if kept {
				turned = true
				return nil
			}
			return f.emptyChunk(from, to)
		case !slices.Contains([]string{"VP8 ", "VP8L", "VP8X", "ALPH", "ANIM", "ANMF", "ICCP"}, kind):
			return f.emptyChunk(from, to)
		}
		return nil
	})
	if err != nil || flags == 0 {
		return err
	}
	value, err := f.number(flags, 1)
	if err != nil {
		return err
	}
	value &^= webpXMP
	if !turned {
		value &^= webpEXIF
	}
	return f.write([]byte{byte(value)}, flags) //nolint:gosec // 1 byte fits
}

// cleanWAV keeps the sound, the positions in it and the texts that describe it.
func cleanWAV(f *file) error {
	end, err := f.riffEnd()
	if err != nil {
		return err
	}
	return f.riff(12, end, func(kind string, from, to int64) error {
		switch {
		case kind == "LIST":
			return f.cleanTexts(from, to, "adtl", "wavl") // the names of the positions, and the sound in several parts
		case kind == "id3 " || kind == "ID3 ":
			_, err := f.cleanID3(from, to)
			return err
		case slices.Contains([]string{"fmt ", "data", "fact", "cue ", "plst", "smpl", "inst", "acid", "PEAK"}, kind):
			return nil
		}
		return f.emptyChunk(from, to)
	})
}

// cleanAVI keeps the pictures, the sound, their headers and the texts that describe them. Cameras write in the other chunks.
func cleanAVI(f *file) error {
	end, err := f.riffEnd()
	if err != nil {
		return err
	}
	return f.riff(12, end, func(kind string, from, to int64) error {
		if kind == "idx1" {
			return nil
		}
		if kind != "LIST" {
			return f.emptyChunk(from, to)
		}
		if headers, err := f.has("hdrl", from); err != nil {
			return err
		} else if !headers {
			return f.cleanTexts(from, to, "movi")
		}
		return f.riff(from+4, to, func(kind string, from, to int64) error {
			if kind == "LIST" {
				if stream, err := f.has("strl", from); err != nil {
					return err
				} else if stream {
					return f.riff(from+4, to, f.cleanDecoderData)
				}
				return f.cleanTexts(from, to, "odml")
			}
			if kind == "avih" {
				return nil
			}
			return f.emptyChunk(from, to)
		})
	})
}

// cleanDecoderData empties the data for the decoder of an AVI stream when a camera wrote its EXIF or its own fields there.
func (f *file) cleanDecoderData(kind string, from, to int64) error {
	if kind != "strd" {
		return nil
	}
	for _, camera := range []string{"AVIF", "CASI", "Zora"} {
		if found, err := f.has(camera, from); err != nil {
			return err
		} else if found {
			return f.emptyChunk(from, to)
		}
	}
	return nil
}

// cleanTexts removes fields from a list of texts. It keeps the lists of these kinds, and empties the others.
func (f *file) cleanTexts(from, to int64, kept ...string) error {
	if to-from < 4 {
		return f.emptyChunk(from, to)
	}
	kind, _, err := f.name(from, from+4, "")
	if err != nil || slices.Contains(kept, kind) {
		return err
	}
	if kind != "INFO" {
		return f.emptyChunk(from, to)
	}
	err = f.riff(from+4, to, func(kind string, from, to int64) error {
		keep := slices.Contains([]string{"INAM", "IART", "IPRD", "IGNR", "ITRK", "IPRT", "ICOP", "ILNG"}, kind)
		if kind == "ICRD" {
			if keep, err = f.keepsDate(from, to); err != nil {
				return err
			}
		}
		if keep {
			return nil
		}
		return f.emptyChunk(from, to)
	})
	if errors.Is(err, errMalformed) {
		return f.emptyChunk(from, to)
	}
	return err
}
