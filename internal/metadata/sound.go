package metadata

import "bytes"

// cleanSound cleans the tags at the start and at the end of an MP3, AAC or FLAC file.
func cleanSound(f *file) error {
	offset := int64(0)
	for {
		next, err := f.cleanID3(offset, f.size)
		if err != nil {
			return err
		}
		if next == offset {
			break
		}
		offset = next
	}
	if flac, err := f.has("fLaC", offset); err != nil {
		return err
	} else if flac {
		if err := f.cleanFLAC(offset + 4); err != nil {
			return err
		}
	}
	return f.cleanEnd()
}

// cleanEnd cleans the ID3v1 and APE tags at the end of the file.
func (f *file) cleanEnd() error {
	const id3Size, extendedSize = 128, 227
	end := f.size
	if end >= id3Size {
		if found, err := f.has("TAG", end-id3Size); err != nil {
			return err
		} else if found {
			end -= id3Size
			if err := f.cleanID3v1(end); err != nil {
				return err
			}
			if extended, err := f.has("TAG+", max(end-extendedSize, 0)); err != nil {
				return err
			} else if extended { // the end of long names
				end = max(end-extendedSize, 0)
			}
		}
	}
	return f.cleanAPE(end)
}

// cleanID3v1 empties the comment. The number of the track can be in its last byte, after a zero.
func (f *file) cleanID3v1(tag int64) error {
	const comment, length = 97, 30
	last, err := f.number(tag+comment+length-2, 2)
	if err != nil {
		return err
	}
	to := tag + comment + length
	if last>>8 == 0 {
		to--
	}
	return f.zero(tag+comment, to)
}

// cleanAPE empties fields of the APE tag that ends at a position.
func (f *file) cleanAPE(end int64) error {
	const footer = 32
	if end < footer {
		return nil
	}
	if found, err := f.has("APETAGEX", end-footer); err != nil || !found {
		return err
	}
	size, err := f.little(end - footer + 12) // with the footer and without the header
	if err != nil {
		return err
	}
	if size < footer || size > end {
		return errMalformed
	}
	for offset := end - size; offset < end-footer; {
		length, err := f.little(offset)
		if err != nil {
			return err
		}
		name, value, err := f.name(offset+8, end-footer, "\x00") // after the length and the flags
		if err != nil {
			return err
		}
		next := value + length
		if name == "" || next > end-footer {
			return f.zero(offset, end-footer)
		}
		keep, err := f.keeps(name, value, next)
		if err != nil {
			return err
		}
		if !keep {
			if err := f.zero(value, next); err != nil {
				return err
			}
		}
		offset = next
	}
	return nil
}

// cleanFLAC removes fields from the comments, and turns the data of programs into padding.
func (f *file) cleanFLAC(offset int64) error {
	const padding, program, comments, picture, last = 1, 2, 4, 6, 0x80
	for {
		header, err := f.number(offset, 4)
		if err != nil {
			return err
		}
		kind, final := int64(header>>24&0x7f), int64(header>>24&last)
		from := offset + 4
		to := from + int64(header&0xffffff)
		if to > f.size {
			return errMalformed
		}
		switch kind {
		case program:
			if err := f.block(padding|final, offset, to); err != nil {
				return err
			}
		case comments:
			end, err := f.cleanComments(from, to)
			if err != nil {
				return err
			}
			// A field has at least 4 bytes, so there is enough place for another block.
			if to-end >= 4 {
				if err := f.writeNumber(comments<<24|(end-from), offset, 4); err != nil {
					return err
				}
				if err := f.block(padding|final, end, to); err != nil {
					return err
				}
			}
		case picture:
			if err := f.cleanBlockPicture(from, to); err != nil {
				return err
			}
		}
		if final != 0 {
			return nil
		}
		offset = to
	}
}

// block writes an empty block of a FLAC file.
func (f *file) block(kind, from, to int64) error {
	if err := f.writeNumber(kind<<24|(to-from-4), from, 4); err != nil {
		return err
	}
	return f.zero(from+4, to)
}

// cleanBlockPicture removes the metadata of a picture, which comes after its type, its format, its description and 5 numbers.
func (f *file) cleanBlockPicture(from, to int64) error {
	offset := from + 4
	for range 2 {
		length, err := f.number(offset, 4)
		if err != nil {
			return err
		}
		offset += 4 + int64(length) //nolint:gosec // 4 bytes fit
	}
	return f.cleanAttached(offset+5*4, to)
}

// isSound tells whether these are the first bytes of an MP3 or AAC sound without a tag, or of a tag or a FLAC sound.
func isSound(head []byte) bool {
	return bytes.HasPrefix(head, []byte("ID3")) || bytes.HasPrefix(head, []byte("fLaC")) || head[0] == 0xff && head[1]&0xe0 == 0xe0
}
