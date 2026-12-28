package metadata

import (
	"errors"
	"math/bits"
)

// IDs of the elements of a Matroska or WebM file.
const (
	idVoid     = 0xec
	idCRC      = 0xbf
	idSegment  = 0x18538067
	idSeekHead = 0x114d9b74
	idSeek     = 0x4dbb
	idSeekID   = 0x53ab
	idSeekPos  = 0x53ac
	idInfo     = 0x1549a966
	idDate     = 0x4461
	idFileName = 0x7384
	idPrevious = 0x3c83ab // name of the previous file
	idNext     = 0x3e83bb // name of the next file
	idTags     = 0x1254c367
	idTag      = 0x7373
	idField    = 0x67c8
	idName     = 0x45a3
	idText     = 0x4487
	idFiles    = 0x1941a469
	idFile     = 0x61a7
	idData     = 0x465c
)

// longestHeader is the most that the ID and the size of an element take.
const longestHeader = 4 + 8

// element is a part of a Matroska file.
type element struct {
	id        uint64
	start     int64
	body, end int64
	open      bool // its size is unknown, as in a live recording
}

// element reads the header of an element that ends before a limit.
func (f *file) element(start, limit int64) (element, error) {
	id, width, err := f.variable(start, 4)
	if err != nil {
		return element{}, err
	}
	sizeAt := start + int64(width)
	size, sizeWidth, err := f.variable(sizeAt, 8)
	if err != nil {
		return element{}, err
	}
	size &^= 1 << (7 * sizeWidth) // the bit that gives the width
	e := element{id: id, start: start, body: sizeAt + int64(sizeWidth)}
	if size == 1<<(7*sizeWidth)-1 {
		e.end, e.open = limit, true
		return e, nil
	}
	if e.body > limit || size > uint64(limit-e.body) { //nolint:gosec // checked just before
		return element{}, errMalformed
	}
	e.end = e.body + int64(size) //nolint:gosec // checked above
	return e, nil
}

// variable reads a number whose first bits give its width. The number keeps these bits.
func (f *file) variable(offset int64, longest int) (value uint64, width int, err error) {
	first, err := f.number(offset, 1)
	if err != nil {
		return 0, 0, err
	}
	width = bits.LeadingZeros8(uint8(first)) + 1 //nolint:gosec // 1 byte fits
	if width > longest {
		return 0, 0, errMalformed
	}
	value, err = f.number(offset, width)
	return value, width, err
}

func (f *file) elements(from, to int64, action func(e element) (more bool, err error)) error {
	for from < to {
		e, err := f.element(from, to)
		if err != nil {
			return err
		}
		if more, err := action(e); err != nil || !more {
			return err
		}
		from = e.end
	}
	return nil
}

// void turns an element into free space.
func (f *file) void(e element) error {
	if err := f.zero(e.start, e.end); err != nil {
		return err
	}
	length := uint64(e.end - e.start) //nolint:gosec // never negative
	if length-2 < 127 {
		return f.write([]byte{idVoid, 0x80 | byte(length-2)}, e.start)
	}
	size := length - 9
	return f.write([]byte{
		idVoid, 0x01, byte(size >> 48), byte(size >> 40), byte(size >> 32), byte(size >> 24), byte(size >> 16), byte(size >> 8), byte(size), //nolint:gosec // one byte each
	}, e.start)
}

// cleanMatroska removes fields from the tags, the date, the names of the files, and the metadata of the attached files.
func cleanMatroska(f *file) error {
	return f.elements(0, f.size, func(e element) (bool, error) {
		if e.id != idSegment {
			return true, nil
		}
		return true, f.cleanSegmentOf(e)
	})
}

// cleanSegmentOf cleans the elements of a Matroska segment in their order. Pictures of unknown size, or a malformed element, hide the next
// ones: only the index leads there. It also removes the entries of the index that lead to tags without anything left.
func (f *file) cleanSegmentOf(segment element) error {
	references := []reference{}
	emptied := map[int64]bool{} // the positions of the lists of tags without any tag left
	clean := func(e element) (err error) {
		switch e.id {
		case idTags:
			emptied[e.start], err = f.cleanTagList(e)
		case idInfo:
			err = f.voidIn(e, idCRC, idDate, idFileName, idPrevious, idNext)
		case idFiles:
			err = f.cleanFiles(e)
		case idSeekHead:
			var found []reference
			found, err = f.index(e, segment)
			references = append(references, found...)
		}
		return wellFormed(err) // the end of the element is known, so the next ones can be read
	}
	hidden := segment.body + longestHeader
	err := f.elements(segment.body, segment.end, func(e element) (bool, error) {
		if e.open {
			hidden = e.body
			return false, nil
		}
		hidden = e.end + longestHeader
		return true, clean(e)
	})
	if err := wellFormed(err); err != nil {
		return err
	}
	seen := map[int64]bool{}
	for i := 0; i < len(references); i++ { // an index can lead to a second one
		at := references[i].position
		if at >= hidden && !seen[at] {
			seen[at] = true
			e, err := f.element(at, segment.end)
			if err == nil && !e.open {
				err = clean(e)
			}
			if err := wellFormed(err); err != nil { // a wrong position does not stop the work
				return err
			}
		}
		if emptied[at] {
			if err := f.void(references[i].entry); err != nil {
				return err
			}
		}
	}
	return nil
}

// wellFormed ignores the error of a malformed element, and keeps those of the disk.
func wellFormed(err error) error {
	if errors.Is(err, errMalformed) {
		return nil
	}
	return err
}

// cleanTagList removes fields from the tags. It empties a tag without any field, and the list without any tag.
func (f *file) cleanTagList(list element) (empty bool, err error) {
	tags := 0
	err = f.elements(list.body, list.end, func(tag element) (bool, error) {
		if tag.id != idTag {
			if tag.id == idCRC {
				return true, f.void(tag)
			}
			return true, nil
		}
		left := 0
		err := f.elements(tag.body, tag.end, func(e element) (bool, error) {
			switch e.id {
			case idCRC:
				return true, f.void(e)
			case idField:
				keep, err := f.keepsTag(e)
				if err != nil {
					return false, err
				}
				if !keep {
					return true, f.void(e)
				}
				left++
			}
			return true, nil
		})
		if errors.Is(err, errMalformed) {
			left, err = 0, nil
		}
		if err != nil {
			return false, err
		}
		if left == 0 {
			return true, f.void(tag)
		}
		tags++
		return true, nil
	})
	if errors.Is(err, errMalformed) {
		tags, err = 0, nil
	}
	if err != nil || tags > 0 {
		return false, err
	}
	return true, f.void(list)
}

// keepsTag tells whether a field of a tag stays. The fields inside this one do not stay.
func (f *file) keepsTag(field element) (bool, error) {
	name := ""
	var text element
	err := f.elements(field.body, field.end, func(e element) (more bool, err error) {
		switch e.id {
		case idName:
			name, _, err = f.name(e.body, e.end, "")
		case idText:
			text = e
		case idField, idCRC:
			err = f.void(e)
		}
		return true, err
	})
	if err != nil {
		return false, err
	}
	return f.keeps(name, text.body, text.end)
}

// cleanFiles removes the metadata of the attached files, such as a cover.
func (f *file) cleanFiles(list element) error {
	return f.elements(list.body, list.end, func(attached element) (bool, error) {
		if attached.id == idCRC {
			return true, f.void(attached)
		}
		if attached.id != idFile {
			return true, nil
		}
		return true, f.elements(attached.body, attached.end, func(e element) (bool, error) {
			switch e.id {
			case idCRC:
				return true, f.void(e)
			case idData:
				return true, f.cleanAttached(e.body, e.end)
			}
			return true, nil
		})
	})
}

// voidIn empties the children of an element that have one of these IDs.
func (f *file) voidIn(parent element, ids ...uint64) error {
	return f.elements(parent.body, parent.end, func(e element) (bool, error) {
		for _, id := range ids {
			if e.id == id {
				return true, f.void(e)
			}
		}
		return true, nil
	})
}

// reference is an entry of an index.
type reference struct {
	entry    element
	position int64
}

// index returns the references to what can have metadata. It removes the sum of the index, because its entries can change.
func (f *file) index(index, segment element) (references []reference, err error) {
	err = f.elements(index.body, index.end, func(e element) (bool, error) {
		switch e.id {
		case idCRC:
			return true, f.void(e)
		case idSeek:
		default:
			return true, nil
		}
		var id, position uint64
		err := f.elements(e.body, e.end, func(child element) (more bool, err error) {
			width := int(child.end - child.body)
			if width < 1 || width > 8 {
				return true, nil
			}
			switch child.id {
			case idSeekID:
				id, err = f.number(child.body, width)
			case idSeekPos:
				position, err = f.number(child.body, width)
			}
			return true, err
		})
		if err != nil {
			return false, err
		}
		if id != idTags && id != idInfo && id != idFiles && id != idSeekHead || position > uint64(segment.end-segment.body) { //nolint:gosec // never negative
			return true, nil
		}
		references = append(references, reference{e, segment.body + int64(position)})
		return true, nil
	})
	return references, err
}
