package metadata

import (
	"cmp"
	"encoding/binary"
	"errors"
	"math"
	"math/bits"
	"slices"
	"strings"
)

// box is a part of an MP4, QuickTime, HEIF or AVIF file. A box can hold other boxes.
type box struct {
	kind  string
	start int64
	body  int64 // position after the size and the type
	end   int64
}

// box reads the header of a box that ends before a limit.
func (f *file) box(start, limit int64) (box, error) {
	header := make([]byte, 4)
	size, err := f.number(start, 4)
	if err != nil {
		return box{}, err
	}
	if err := f.read(header, start+4); err != nil {
		return box{}, err
	}
	b := box{kind: string(header), start: start, body: start + 8, end: start + int64(size)} //nolint:gosec // 4 bytes fit
	switch size {
	case 0: // up to the end of the file
		b.end = limit
	case 1:
		large, err := f.number(start+8, 8)
		if err != nil || large > uint64(limit) { //nolint:gosec // a limit is never negative
			return box{}, malformed(err)
		}
		b.body, b.end = start+16, start+int64(large) //nolint:gosec // checked above
	}
	if b.end < b.body || b.end > limit {
		return box{}, errMalformed
	}
	return b, nil
}

func malformed(err error) error {
	if err != nil {
		return err
	}
	return errMalformed
}

// boxes calls an action with each box between two positions.
func (f *file) boxes(from, to int64, action func(b box) error) error {
	for from <= to-8 {
		b, err := f.box(from, to)
		if err != nil {
			return err
		}
		if err := action(b); err != nil {
			return err
		}
		from = b.end
	}
	return nil
}

// find returns the box at the end of a path, such as "mdia/hdlr". It returns false when there is none.
func (f *file) find(from, to int64, path string) (found box, ok bool, err error) {
	name, rest, more := strings.Cut(path, "/")
	err = f.boxes(from, to, func(b box) error {
		if b.kind == name && !ok {
			found, ok = b, true
		}
		return nil
	})
	if err != nil || !ok || !more {
		return found, ok, err
	}
	return f.find(found.body, found.end, rest)
}

// empty turns a box into free space.
func (f *file) empty(b box) error {
	if err := f.write([]byte("free"), b.start+4); err != nil {
		return err
	}
	return f.zero(b.body, b.end)
}

// Boxes with texts that describe the work and not its author.
const (
	movieFields = " chpl name kind ludt tsel tagc \xa9nam \xa9ART \xa9alb \xa9gen \xa9trk \xa9wrt \xa9cpy titl perf albm gnre yrrc cprt "
	listFields  = " \xa9nam \xa9ART aART \xa9alb \xa9gen gnre trkn disk \xa9wrt \xa9lyr cpil tmpo pgap \xa9grp cprt \xa9wrk \xa9mvn \xa9mvi \xa9mvc shwm" +
		" sonm soar soal soaa soco sosn rtng stik hdvd tvsh tvsn tves tven tvnn "
)

// cleanMP4 removes fields from the metadata of the movie and of its tracks. It empties the tracks of measures such as the position of a
// camera, the dates, and the EXIF and XMP items of an image. The rotation of a video is not in its metadata.
func cleanMP4(f *file) error {
	kept := []string{
		"ftyp", "styp", "mdat", "imda", "mini", "mfra", "sidx", "ssix", "emsg", "pdin", "wide", // the data and its indexes
	}
	m := &movie{}
	return f.boxes(0, f.size, func(b box) error {
		switch {
		case b.kind == "moov":
			return f.cleanMovie(b, m)
		case b.kind == "moof":
			return f.cleanFragment(b, m)
		case b.kind == "meta":
			// An image describes its items here. A video has only metadata.
			_, items, err := f.find(b.body+4, b.end, "iloc")
			if err != nil {
				return err
			}
			if items {
				return f.cleanItems(b)
			}
			return f.empty(b)
		case slices.Contains(kept, b.kind):
			return nil
		}
		return f.empty(b)
	})
}

// movie is what the parts of a movie share.
type movie struct {
	measures []span          // the data of the tracks of measures
	measured map[int64]bool  // the numbers of these tracks
	sizes    map[int64]int64 // the size of the samples of each track in the next parts of the file, by its number
}

func (f *file) cleanMovie(b box, m *movie) error {
	m.measured, m.sizes = map[int64]bool{}, map[int64]int64{}
	failure := f.boxes(b.body, b.end, func(b box) error {
		switch b.kind {
		case "mvhd":
			return f.cleanDates(b)
		case "udta":
			return f.cleanUserData(b)
		case "meta", "uuid":
			return f.empty(b)
		case "trak":
			return f.cleanTrack(b, m)
		}
		return nil
	})
	if failure != nil && !errors.Is(failure, errMalformed) {
		return failure
	}
	// In order, so that no part of the file is read and written many times.
	slices.SortFunc(m.measures, func(a, b span) int { return cmp.Compare(a.from, b.from) })
	for _, s := range m.measures {
		if err := f.zero(s.from, s.to); err != nil {
			return err
		}
	}
	if failure != nil || len(m.measured) == 0 {
		return failure
	}
	extension, found, err := f.find(b.body, b.end, "mvex")
	if err != nil || !found {
		return err
	}
	return f.boxes(extension.body, extension.end, func(b box) error {
		if b.kind != "trex" {
			return nil
		}
		track, _, err := f.pair(b.body + 4)
		if err != nil {
			return err
		}
		size, err := f.number(b.body+16, 4)
		m.sizes[track] = int64(size) //nolint:gosec // 4 bytes fit
		return err
	})
}

// cleanFragment empties the tracks of measures in a part of a movie, with their data.
func (f *file) cleanFragment(fragment box, m *movie) error {
	if len(m.measured) == 0 {
		return nil
	}
	end := fragment.start // of the data of the previous track
	return f.boxes(fragment.body, fragment.end, func(b box) error {
		if b.kind != "traf" {
			return nil
		}
		header, found, err := f.find(b.body, b.end, "tfhd")
		if err != nil || !found {
			return err
		}
		flags, track, err := f.pair(header.body)
		if err != nil {
			return err
		}
		// A track says where its data is from the start of the file or of this part. Otherwise, it follows the previous track.
		base, size, next := end, m.sizes[track], header.body+8
		if flags&0x20000 != 0 {
			base = fragment.start
		}
		if flags&1 != 0 {
			position, err := f.number(next, 8)
			if err != nil || position > math.MaxInt64 {
				return malformed(err)
			}
			base, next = int64(position), next+8
		}
		next += int64(bits.OnesCount64(uint64(flags&0x0a))) * 4
		if flags&0x10 != 0 {
			if size, _, err = f.pair(next); err != nil {
				return err
			}
		}
		end = base
		err = f.boxes(b.body, b.end, func(b box) error {
			if b.kind != "trun" {
				return nil
			}
			data, err := f.run(b, base, end, size)
			if err != nil {
				return err
			}
			end = data.to
			if !m.measured[track] {
				return nil
			}
			return f.zero(data.from, data.to)
		})
		if err != nil || !m.measured[track] {
			return err
		}
		return f.empty(b)
	})
}

// run returns where the data of samples that follow each other is: at a distance from the base of their track, or after the previous run.
// It can be outside the file.
func (f *file) run(run box, base, previous, size int64) (span, error) {
	flags, count, err := f.pair(run.body)
	if err != nil {
		return span{}, err
	}
	from, next := previous, run.body+8
	if flags&1 != 0 {
		offset, err := f.number(next, 4)
		if err != nil {
			return span{}, err
		}
		from, next = base+int64(int32(offset)), next+4 //nolint:gosec // this number has a sign
	}
	if flags&4 != 0 {
		next += 4
	}
	length := count * size
	if flags&0x200 != 0 {
		fields := int64(bits.OnesCount64(uint64(flags & 0xf00)))
		sizes, err := f.table(run, next, count*fields, 4)
		if err != nil {
			return span{}, err
		}
		length = 0
		for i := range count {
			size, err := sizes.at(i*fields + flags>>8&1)
			if err != nil {
				return span{}, err
			}
			length += size
		}
	}
	if length < 0 {
		return span{}, errMalformed
	}
	return span{from, from + length}, nil
}

// cleanUserData removes fields from the metadata of a movie or of a track.
func (f *file) cleanUserData(data box) error {
	err := f.boxes(data.body, data.end, func(b box) error {
		switch {
		case b.kind == "meta":
			return f.cleanTags(b)
		case listed(movieFields, b.kind):
			return nil
		}
		return f.empty(b)
	})
	if errors.Is(err, errMalformed) {
		return f.empty(data)
	}
	return err
}

// cleanTags removes fields from the tags of iTunes, which most programs write. It empties the tags of cameras, which have other names.
func (f *file) cleanTags(meta box) error {
	from := meta.body
	if versioned, err := f.has("hdlr", from+8); err != nil {
		return err
	} else if versioned { // a QuickTime file has no version here
		from += 4
	}
	if _, cameras, err := f.find(from, meta.end, "keys"); err != nil {
		return err
	} else if cameras {
		return f.empty(meta)
	}
	return f.boxes(from, meta.end, func(b box) error {
		switch b.kind {
		case "hdlr":
			return nil
		case "ilst":
			return f.cleanList(b)
		}
		return f.empty(b)
	})
}

// cleanList moves the fields that stay to the start of the list, and puts free space after it.
func (f *file) cleanList(list box) error {
	end := list.body
	err := f.boxes(list.body, list.end, func(b box) error {
		keep, err := f.keepsItem(b)
		if err != nil || !keep {
			return err
		}
		if err := f.move(b.start, b.end, end); err != nil {
			return err
		}
		end += b.end - b.start
		return nil
	})
	free := list.end - end
	if err != nil || free == 0 {
		return err
	}
	if list.body-list.start != 8 || free < 8 || free > math.MaxUint32 {
		return errMalformed
	}
	if err := f.writeNumber(end-list.start, list.start, 4); err != nil {
		return err
	}
	if err := f.writeNumber(free, end, 4); err != nil {
		return err
	}
	return f.empty(box{start: end, body: end + 8, end: list.end})
}

// keepsItem tells whether a field of the tags stays.
func (f *file) keepsItem(item box) (bool, error) {
	const header = 8 // the kind and the language of the data
	switch item.kind {
	case "----": // a field with its name inside
		named, found, err := f.find(item.body, item.end, "name")
		if err != nil || !found {
			return false, err
		}
		name, _, err := f.name(named.body+4, named.end, "")
		if err != nil {
			return false, err
		}
		data, found, err := f.find(item.body, item.end, "data")
		if err != nil || !found || data.end-data.body < header {
			return false, err
		}
		return f.keeps(name, data.body+header, data.end)
	case "\xa9day":
		data, found, err := f.find(item.body, item.end, "data")
		if err != nil || !found || data.end-data.body < header {
			return false, err
		}
		return f.keepsDate(data.body+header, data.end)
	case "covr":
		return true, f.boxes(item.body, item.end, func(b box) error {
			return f.cleanAttached(b.body+header, b.end)
		})
	}
	return listed(listFields, item.kind), nil
}

// cleanDates removes the dates of creation and of change of a header.
func (f *file) cleanDates(b box) error {
	version, err := f.number(b.body, 1)
	if err != nil {
		return err
	}
	size := int64(4)
	if version == 1 {
		size = 8
	}
	from := b.body + 4 // after the version and the flags
	if from+2*size > b.end {
		return errMalformed
	}
	return f.zero(from, from+2*size)
}

// cleanTrack notes where the data of a track of measures is, and empties this track.
func (f *file) cleanTrack(track box, m *movie) error {
	handler, found, err := f.find(track.body, track.end, "mdia/hdlr")
	if err != nil {
		return err
	}
	if found {
		// A "meta" track holds measures over time, such as those of GoPro, DJI and Android cameras.
		if measured, err := f.has("meta", handler.body+8); err != nil {
			return err
		} else if measured {
			if m.measures, err = f.samples(track, m.measures); err != nil && !errors.Is(err, errMalformed) {
				return err
			}
			if err := f.noteFragments(track, m); err != nil {
				return err
			}
			return f.empty(track)
		}
	}
	return f.boxes(track.body, track.end, func(b box) error {
		switch b.kind {
		case "tkhd":
			return f.cleanDates(b)
		case "udta":
			return f.cleanUserData(b)
		case "meta":
			return f.empty(b)
		case "mdia":
			header, found, err := f.find(b.body, b.end, "mdhd")
			if err != nil || !found {
				return err
			}
			return f.cleanDates(header)
		}
		return nil
	})
}

// span is a part of the file.
type span struct{ from, to int64 }

// noteFragments remembers the number of a track, because the next parts of the file can have data for it.
func (f *file) noteFragments(track box, m *movie) error {
	header, found, err := f.find(track.body, track.end, "tkhd")
	if err != nil || !found {
		return err
	}
	version, err := f.number(header.body, 1)
	if err != nil {
		return err
	}
	number, _, err := f.pair(header.body + 12 + int64(version&1)*8) // after the flags and two dates of 4 or 8 bytes
	m.measured[number] = true
	return err
}

// maxSpans is far more than the parts of a real track, which has one or two of them each second.
const maxSpans = 1_000_000

// table reads a list of numbers of a track by blocks.
type table struct {
	file  *file
	start int64
	count int64
	width int64
	first int64 // number of the first entry in the block
	block []byte
}

// table checks that a list is inside its box.
func (f *file) table(b box, start, count, width int64) (*table, error) {
	if b.kind == "" || count > (b.end-start)/width {
		return nil, errMalformed
	}
	return &table{file: f, start: start, count: count, width: width}, nil
}

func (t *table) at(i int64) (int64, error) {
	if i >= t.count {
		return 0, errMalformed
	}
	if i < t.first || (i-t.first+1)*t.width > int64(len(t.block)) {
		t.first, t.block = i, make([]byte, min(t.count-i, 4096)*t.width)
		if err := t.file.read(t.block, t.start+i*t.width); err != nil {
			return 0, err
		}
	}
	entry := t.block[(i-t.first)*t.width:]
	if t.width == 4 {
		return int64(binary.BigEndian.Uint32(entry)), nil
	}
	return int64(min(binary.BigEndian.Uint64(entry), math.MaxInt64)), nil
}

// samples lists where the data of a track is. It is in the middle of the data of the other tracks.
func (f *file) samples(track box, spans []span) ([]span, error) {
	stbl, found, err := f.find(track.body, track.end, "mdia/minf/stbl")
	if err != nil || !found {
		return spans, err
	}
	boxes := map[string]box{}
	err = f.boxes(stbl.body, stbl.end, func(b box) error {
		if listed(" stsz stsc stco co64 ", b.kind) {
			boxes[b.kind] = b
		}
		return nil
	})
	if err != nil || boxes["stsz"].kind == "" { // a fragmented file has its tables elsewhere
		return spans, err
	}
	same, count, err := f.pair(boxes["stsz"].body + 4) // the size of every sample, or 0 when each one has its own
	if err != nil {
		return spans, err
	}
	sizes, err := f.table(boxes["stsz"], boxes["stsz"].body+12, count, 4)
	if same != 0 {
		sizes, err = nil, nil
	}
	if err != nil {
		return spans, err
	}
	place, width := boxes["stco"], int64(4)
	if place.kind == "" {
		place, width = boxes["co64"], 8
	}
	places, err := f.counted(place, 1, width)
	if err != nil {
		return spans, err
	}
	groups, err := f.counted(boxes["stsc"], 3, 4)
	if err != nil {
		return spans, err
	}
	sample, group, perChunk, nextGroup := int64(0), int64(0), int64(0), int64(1)
	for chunk := range places.count {
		for group < groups.count/3 && chunk+1 >= nextGroup { // a group starts at a chunk and lasts until the next one
			if perChunk, err = groups.at(group*3 + 1); err != nil {
				return spans, err
			}
			group++
			nextGroup = math.MaxInt64
			if group < groups.count/3 {
				if nextGroup, err = groups.at(group * 3); err != nil {
					return spans, err
				}
			}
		}
		from, err := places.at(chunk)
		if err != nil {
			return spans, err
		}
		samples := min(perChunk, count-sample)
		length := samples * same // at most the square of a number of 4 bytes, minus 1: it can only become negative
		if same == 0 {
			for i := range samples {
				size, err := sizes.at(sample + i)
				if err != nil {
					return spans, err
				}
				length += size
			}
		}
		sample += samples
		if length < 0 || from > f.size || length > f.size-from || len(spans) == maxSpans {
			return spans, errMalformed
		}
		if length > 0 {
			spans = append(spans, span{from, from + length})
		}
	}
	return spans, nil
}

// pair reads two numbers of 4 bytes.
func (f *file) pair(offset int64) (first, second int64, err error) {
	value, err := f.number(offset, 8)
	return int64(value >> 32), int64(value & math.MaxUint32), err
}

// counted returns the table of a box that starts with a version and a number of entries.
func (f *file) counted(b box, fields, width int64) (*table, error) {
	if b.kind == "" {
		return nil, errMalformed
	}
	count, err := f.number(b.body+4, 4)
	if err != nil {
		return nil, err
	}
	return f.table(b, b.body+8, int64(count)*fields, width) //nolint:gosec // 4 bytes fit
}
