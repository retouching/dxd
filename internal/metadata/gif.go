package metadata

const (
	gifExtension   = 0x21
	gifImage       = 0x2c
	gifEnd         = 0x3b
	gifComment     = 0xfe
	gifApplication = 0xff
)

// cleanGIF empties the comments and the data of programs, except the loop of the animation and the color profile, then what follows
// the image.
func cleanGIF(f *file) error {
	header := make([]byte, 13)
	if err := f.read(header, 0); err != nil {
		return err
	}
	offset := int64(len(header)) + colorTable(header[10])
	for {
		kind, err := f.number(offset, 1)
		if err != nil {
			return err
		}
		switch kind {
		case gifEnd:
			return f.zero(offset+1, f.size)
		case gifImage:
			flags, err := f.number(offset+9, 1)
			if err != nil {
				return err
			}
			// The descriptor, the colors, then the size of the codes.
			if offset, err = f.endOfBlocks(offset + 10 + colorTable(byte(flags)) + 1); err != nil { //nolint:gosec // 1 byte fits
				return err
			}
		case gifExtension:
			if offset, err = f.cleanExtension(offset); err != nil {
				return err
			}
		default:
			return errMalformed
		}
	}
}

// colorTable returns the size of the table that the flags announce.
func colorTable(flags byte) int64 {
	if flags&0x80 == 0 {
		return 0
	}
	return 3 << (flags&7 + 1)
}

// endOfBlocks returns the position after a list of blocks. Each one starts with its size, and an empty one ends the list.
func (f *file) endOfBlocks(offset int64) (int64, error) {
	for {
		size, err := f.number(offset, 1)
		if err != nil {
			return 0, err
		}
		offset += 1 + int64(size) //nolint:gosec // 1 byte fits
		if size == 0 {
			return offset, nil
		}
	}
}

// cleanExtension empties an extension when it holds metadata. It returns the position after it.
func (f *file) cleanExtension(offset int64) (int64, error) {
	label, err := f.number(offset+1, 1)
	if err != nil {
		return 0, err
	}
	from := offset + 2
	to, err := f.endOfBlocks(from)
	if err != nil || label != gifComment && label != gifApplication {
		return to, err
	}
	if label == gifApplication {
		for _, name := range []string{"\x0bNETSCAPE2.0", "\x0bANIMEXTS1.0", "\x0bICCRGBG1012"} {
			if kept, err := f.has(name, from); err != nil || kept {
				return to, err
			}
		}
		if err := f.write([]byte{gifComment}, offset+1); err != nil {
			return 0, err
		}
	}
	if err := f.zero(from, to); err != nil {
		return 0, err
	}
	// Blocks of zeros take the same place. A block needs 2 bytes, so the last one never has only one left.
	for left := to - from - 1; left > 0; {
		size := min(left, 256)
		if left-size == 1 {
			size--
		}
		if err := f.write([]byte{byte(size - 1)}, from); err != nil {
			return 0, err
		}
		from, left = from+size, left-size
	}
	return to, nil
}
