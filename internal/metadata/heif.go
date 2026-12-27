package metadata

import (
	"bytes"
	"strings"
)

const (
	// emptyEXIF is the content of an item without any entry: the position of the TIFF data, its header and an empty table.
	emptyEXIF = "\x00\x00\x00\x00MM\x00*\x00\x00\x00\x08\x00\x00\x00\x00\x00\x00"
	emptyXMP  = `<x:xmpmeta xmlns:x="adobe:ns:meta/"/>`
)

// cleanItems empties the EXIF and XMP items of a HEIF or AVIF image. Its orientation is a property of the image, so it stays.
func (f *file) cleanItems(meta box) error {
	from := meta.body + 4 // after the version and the flags
	infos, found, err := f.find(from, meta.end, "iinf")
	if err != nil || !found {
		return err
	}
	contents, err := f.itemKinds(infos)
	if err != nil {
		return err
	}
	places, _, err := f.find(from, meta.end, "iloc")
	if err != nil {
		return err
	}
	data, _, err := f.find(from, meta.end, "idat")
	if err != nil {
		return err
	}
	return f.itemSpans(places, data, func(id uint64, spans []span) error {
		content, found := contents[id]
		if !found {
			return nil
		}
		for i, s := range spans {
			if err := f.fill(s.from, s.to, content.padding); err != nil {
				return err
			}
			if i == 0 && s.to-s.from >= int64(len(content.start)) {
				if err := f.write([]byte(content.start), s.from); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// itemContent is what replaces the metadata of an item.
type itemContent struct {
	start   string
	padding byte
}

// itemKinds returns the items to empty, by their number.
func (f *file) itemKinds(infos box) (map[uint64]itemContent, error) {
	contents := map[uint64]itemContent{}
	err := f.items(infos, func(id uint64, kind string, rest []byte) {
		switch kind {
		case "Exif":
			contents[id] = itemContent{start: emptyEXIF}
		case "mime":
			_, kind, _ := bytes.Cut(rest, []byte{0})
			if strings.HasPrefix(string(kind), "application/rdf+xml") {
				contents[id] = itemContent{start: emptyXMP, padding: ' '}
			}
		}
	})
	return contents, err
}

// items calls an action with the number and the type of each item, and with what follows: its name, then the type of a "mime" item.
func (f *file) items(infos box, action func(id uint64, kind string, rest []byte)) error {
	version, err := f.number(infos.body, 1)
	if err != nil {
		return err
	}
	first := infos.body + 6 // after the version, the flags and the number of items
	if version != 0 {
		first += 2
	}
	return f.boxes(first, infos.end, func(b box) error {
		version, err := f.number(b.body, 1)
		if err != nil || b.kind != "infe" || version < 2 {
			return err
		}
		width := 2
		if version > 2 {
			width = 4
		}
		id, err := f.number(b.body+4, width)
		if err != nil {
			return err
		}
		from := b.body + 4 + int64(width) + 2
		if b.end-from < 4 {
			return errMalformed
		}
		rest := make([]byte, min(b.end-from, 1024))
		if err := f.read(rest, from); err != nil {
			return err
		}
		action(id, string(rest[:4]), rest[4:])
		return nil
	})
}

// itemSpans calls an action with the parts of the file that hold each item.
func (f *file) itemSpans(places, data box, action func(id uint64, spans []span) error) error {
	next := places.body
	var failure error
	number := func(width int) uint64 { // reads the next number, unless one failed before
		if failure != nil || width == 0 {
			return 0
		}
		var value uint64
		if next+int64(width) > places.end || width > 8 {
			failure = errMalformed
			return 0
		}
		value, failure = f.number(next, width)
		next += int64(width)
		return value
	}
	version := number(4) >> 24
	sizes := number(2) // of an offset, a length, a base and an index, 4 bits each
	idWidth, indexWidth := 2, 0
	if version >= 1 {
		indexWidth = int(sizes & 15)
	}
	if version >= 2 {
		idWidth = 4
	}
	for range number(idWidth) {
		id := number(idWidth)
		method := uint64(0)
		if version >= 1 {
			method = number(2) & 15
		}
		number(2) // where the data is: always this file
		base := number(int(sizes >> 4 & 15))
		spans := []span{}
		for range number(2) {
			number(indexWidth)
			from := base + number(int(sizes>>12&15))
			length := number(int(sizes >> 8 & 15))
			if method == 1 {
				from += uint64(data.body) //nolint:gosec // a position is never negative
			}
			if failure != nil {
				return failure
			}
			if from > uint64(f.size) || length > uint64(f.size)-from { //nolint:gosec // a size is never negative
				return errMalformed
			}
			spans = append(spans, span{int64(from), int64(from + length)}) //nolint:gosec // checked above
		}
		if failure != nil {
			return failure
		}
		if method > 1 { // the item is made from other items
			continue
		}
		if err := action(id, spans); err != nil {
			return err
		}
	}
	return failure
}
