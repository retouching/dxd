package metadata

import (
	"bytes"
	"errors"
	"slices"
	"strings"
)

const (
	id3Header  = 10
	id3Changed = 0x80 // flag of a tag with a zero after some of its bytes, so that it does not look like the start of a sound
	maxFrames  = 10_000
)

// Fields of an ID3 tag that describe the work. The version 2 of the format has names of 3 letters.
const (
	id3Fields = " TIT1 TIT2 TIT3 TPE1 TPE2 TPE3 TPE4 TALB TRCK TPOS TCON TCOM TEXT TOLY TOPE TOAL TPUB TCOP TBPM TKEY TLAN TLEN TMED TMOO TSRC" +
		" TCMP TSST TSOA TSOP TSOT TSO2 TSOC TDAT GRP1 MVNM MVIN USLT SYLT RVA2 RVAD EQU2 EQUA MCDI ETCO MLLT SYTC CHAP CTOC" +
		" TT1 TT2 TT3 TP1 TP2 TP3 TP4 TAL TRK TPA TCO TCM TXT TOL TOA TOT TPB TCR TBP TKE TLA TLE TMT TRC TCP" +
		" TSA TSP TST TS2 TSC TDA ULT SLT RVA EQU MCI ETC MLL STC "
	id3Dates    = " TDRC TDRL TDOR TYER TORY TYE TOR "
	id3Pictures = " APIC PIC "
	id3Named    = " TXXX TXX COMM COM " // fields with a name in their content
)

// frame is a field of an ID3 tag.
type frame struct {
	kind             string
	start, body, end int64
	coded            bool // its content is compressed, encrypted or after another number
	changed          bool // zeros are between some of its bytes
	resize           bool // its size does not have 7 bits in each byte, as its version wants
}

// cleanID3 removes fields from an ID3v2 tag. It returns the position after the tag, or the same one when there is none.
func (f *file) cleanID3(offset, limit int64) (int64, error) {
	if found, err := f.has("ID3", offset); err != nil || !found {
		return offset, err
	}
	header := make([]byte, id3Header)
	if err := f.read(header, offset); err != nil {
		return 0, err
	}
	size, ok := sevenBits(header[6:])
	from := offset + id3Header
	to := from + size
	if !ok || to > limit {
		return 0, errMalformed
	}
	const extended, footer = 0x40, 0x10
	version, flags := header[3], header[5]
	end := to
	if version == 4 && flags&footer != 0 { // the header is repeated after the tag
		end = min(to+id3Header, limit)
	}
	// Before the version 4, the sizes of the fields do not count the bytes that the first flag adds.
	if version >= 2 && version <= 4 && flags&extended == 0 && (flags&id3Changed == 0 || version == 4) {
		frames, err := f.frames(from, to, version, flags&id3Changed != 0)
		if err == nil {
			return end, f.cleanFrames(frames, version, from, to)
		}
		if !errors.Is(err, errMalformed) {
			return 0, err
		}
	}
	// The fields cannot be read, so all of them go. Zeros are the padding of an empty tag.
	if err := f.zero(from, to); err != nil {
		return 0, err
	}
	return end, f.write([]byte{flags & footer}, offset+5)
}

// sevenBits reads a number that has 7 bits in each byte.
func sevenBits(data []byte) (value int64, ok bool) {
	for _, part := range data {
		if part > 0x7f {
			return 0, false
		}
		value = value<<7 | int64(part)
	}
	return value, true
}

// frames lists the fields of a tag. Some programs write the sizes of the version 4 as those of the version 3. These sizes must change:
// a program knows them because what follows a field makes no sense otherwise, and here it can become zeros.
func (f *file) frames(from, to int64, version byte, changed bool) ([]frame, error) {
	frames, err := f.framesOf(from, to, version, version == 4)
	if errors.Is(err, errMalformed) && version == 4 {
		frames, err = f.framesOf(from, to, version, false)
		for i := range frames {
			frames[i].resize = true
		}
	}
	for i := range frames {
		frames[i].changed = frames[i].changed || changed
	}
	return frames, err
}

func (f *file) framesOf(from, to int64, version byte, seven bool) ([]frame, error) {
	letters, length := int64(4), int64(10)
	if version == 2 {
		letters, length = 3, 6
	}
	frames := []frame{}
	for from < to {
		header := make([]byte, min(length, to-from))
		if err := f.read(header, from); err != nil {
			return nil, err
		}
		if header[0] == 0 { // the padding
			return frames, nil
		}
		if int64(len(header)) < length || len(frames) == maxFrames {
			return nil, errMalformed
		}
		if slices.ContainsFunc(header[:letters], func(c byte) bool { return (c < 'A' || c > 'Z') && (c < '0' || c > '9') }) {
			return nil, errMalformed
		}
		size, ok := sevenBits(header[letters : 2*letters])
		if !seven {
			size = 0
			for _, part := range header[letters : 2*letters] {
				size = size<<8 | int64(part)
			}
		} else if !ok {
			return nil, errMalformed
		}
		next := frame{kind: string(header[:letters]), start: from, body: from + length, end: from + length + size}
		switch version {
		case 3:
			next.coded = header[9] != 0
		case 4:
			next.coded, next.changed = header[9]&^2 != 0, header[9]&2 != 0
		}
		if next.end > to {
			return nil, errMalformed
		}
		frames = append(frames, next)
		from = next.end
	}
	return frames, nil
}

// cleanFrames moves the fields that stay to the start of the tag, and puts zeros after them.
func (f *file) cleanFrames(frames []frame, version byte, from, to int64) error {
	for _, field := range frames {
		keep, err := f.keepsFrame(field, version)
		if errors.Is(err, errMalformed) {
			keep, err = false, nil
		}
		if err != nil {
			return err
		}
		if !keep {
			continue
		}
		if err := f.move(field.start, field.end, from); err != nil {
			return err
		}
		if field.resize {
			size := field.end - field.body
			if err := f.write([]byte{byte(size >> 21 & 0x7f), byte(size >> 14 & 0x7f), byte(size >> 7 & 0x7f), byte(size & 0x7f)}, from+4); err != nil {
				return err
			}
		}
		from += field.end - field.start
	}
	return f.zero(from, to)
}

func (f *file) keepsFrame(field frame, version byte) (bool, error) {
	switch {
	case listed(id3Fields, field.kind):
		return true, nil
	case listed(id3Pictures, field.kind):
		if field.coded || field.changed {
			return true, nil
		}
		return true, f.cleanFramePicture(field, version)
	case field.coded || field.body == field.end:
		return false, nil
	case !listed(id3Dates, field.kind) && !listed(id3Named, field.kind):
		return false, nil
	}
	encoding, err := f.number(field.body, 1)
	if err != nil {
		return false, err
	}
	wide := encoding == 1 || encoding == 2 // 2 bytes for each letter
	from := field.body + 1
	if listed(id3Dates, field.kind) {
		const year = 2 + 2*4 + 2 // the order of the bytes, the digits and the end
		if wide {
			return field.end-from <= year, nil
		}
		return f.keepsDate(from, field.end)
	}
	if strings.HasPrefix(field.kind, "COM") {
		from += 3 // the language
	}
	name, value, err := f.name(from, field.end, textEnd(wide))
	if err != nil {
		return false, err
	}
	name = strings.TrimPrefix(strings.TrimPrefix(name, "\xff\xfe"), "\xfe\xff") // the order of the bytes
	if wide && listed(dates, strings.ToUpper(name)) {
		return false, nil
	}
	return f.keeps(name, value, field.end)
}

func textEnd(wide bool) string {
	if wide {
		return "\x00\x00"
	}
	return "\x00"
}

// cleanFramePicture removes the metadata of a picture, which comes after its type and its description.
func (f *file) cleanFramePicture(field frame, version byte) error {
	const longest = 1024
	data := make([]byte, min(field.end-field.body, longest))
	if err := f.read(data, field.body); err != nil {
		return err
	}
	offset := 1 + 3 // the encoding of the text and the 3 letters of the format
	if version != 2 {
		if offset = bytes.IndexByte(data[min(1, len(data)):], 0) + 2; offset == 1 {
			return nil
		}
	}
	offset++ // what the picture shows
	if offset > len(data) {
		return nil
	}
	for _, signature := range []string{"\xff\xd8\xff", pngSignature} {
		if i := bytes.Index(data[offset:], []byte(signature)); i >= 0 {
			return f.cleanAttached(field.body+int64(offset+i), field.end)
		}
	}
	return nil
}
