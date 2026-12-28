package metadata

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"slices"
	"strings"
)

// The names are between spaces, so that a search finds whole names.
const (
	// fields describe a work and not its author. Every other field is removed.
	fields = " TITLE SUBTITLE VERSION ARTIST ARTISTS ALBUM ALBUMARTIST PERFORMER COMPOSER LYRICIST CONDUCTOR ARRANGER REMIXER GENRE MOOD STYLE" +
		" TRACK TRACKNUMBER TRACKTOTAL TOTALTRACKS DISC DISCNUMBER DISCTOTAL TOTALDISCS PARTNUMBER TOTALPARTS COMPILATION GROUPING WORK" +
		" TITLESORT ARTISTSORT ALBUMSORT ALBUMARTISTSORT COMPOSERSORT LABEL PUBLISHER COPYRIGHT LICENSE ISRC BARCODE CATALOGNUMBER" +
		" LANGUAGE BPM INITIALKEY LYRICS UNSYNCEDLYRICS SYNCEDLYRICS CUESHEET" +
		" METADATABLOCKPICTURE COVERART COVERARTMIME COVERART(FRONT) COVERART(BACK)" +
		" WAVEFORMATEXTENSIBLECHANNELMASK ITUNSMPB ITUNNORM" +
		" BPS DURATION NUMBEROFFRAMES NUMBEROFBYTES STATISTICSTAGS "
	dates = " DATE YEAR ORIGINALDATE ORIGINALYEAR RELEASEDATE DATERELEASED "
)

// listed tells whether a name is in one of the lists above.
func listed(names, name string) bool { return name != "" && strings.Contains(names, " "+name+" ") }

// keeps tells whether a field stays. The formats write the same name in several ways, such as "ALBUM_ARTIST" and "Album Artist".
func (f *file) keeps(name string, from, to int64) (bool, error) {
	name = strings.ToUpper(strings.NewReplacer(" ", "", "_", "", "-", "").Replace(name))
	if listed(dates, name) {
		return f.keepsDate(from, to)
	}
	switch name {
	case "METADATABLOCKPICTURE":
		return f.keepsCover(from, to, func(inner *file) error { return inner.cleanBlockPicture(0, inner.size) })
	case "COVERART":
		return f.keepsCover(from, to, func(inner *file) error { return inner.cleanAttached(0, inner.size) })
	case "COVERART(FRONT)", "COVERART(BACK)": // the name of a file, then its content
		_, picture, err := f.name(from, to, "\x00")
		if err != nil {
			return false, err
		}
		return true, f.cleanAttached(picture, to)
	}
	for _, family := range []string{"REPLAYGAIN", "R128", "MP3GAIN", "CHAPTER", "MUSICBRAINZ"} {
		if strings.HasPrefix(name, family) {
			return true, nil
		}
	}
	return listed(fields, name), nil
}

// keepsDate leaves a year or a day. A date with a time tells when a file was recorded or bought, so only its year stays.
func (f *file) keepsDate(from, to int64) (bool, error) {
	const day, year, longest = 10, 4, 64 // characters of "2006-01-02", of "2006" and of a date with a time
	if from > to {
		return false, errMalformed
	}
	text := make([]byte, min(to-from, longest))
	if err := f.read(text, from); err != nil {
		return false, err
	}
	if len(text) < longest && len(bytes.TrimRight(text, "\x00 ")) <= day {
		return true, nil
	}
	if slices.ContainsFunc(text[:year], func(c byte) bool { return c < '0' || c > '9' }) {
		return false, nil
	}
	return true, f.fill(from+year, to, ' ')
}

// keepsCover cleans a picture written in base64. Without valid base64, no program can show it, so it goes.
func (f *file) keepsCover(from, to int64, clean func(inner *file) error) (bool, error) {
	err := f.decoded(from, to, clean)
	if errors.Is(err, errMalformed) {
		return false, nil
	}
	return err == nil, err
}

// name reads the text between two positions, up to a separator and without its zeros. It is short, because no known name is long.
// It returns the position after the separator.
func (f *file) name(from, to int64, separator string) (name string, after int64, err error) {
	const longest = 256
	if from > to {
		return "", 0, errMalformed
	}
	data := make([]byte, min(to-from, longest))
	if err := f.read(data, from); err != nil {
		return "", 0, err
	}
	i := len(data)
	if separator != "" {
		i = bytes.Index(data, []byte(separator))
		if i < 0 {
			return "", to, nil
		}
	}
	return strings.ReplaceAll(string(data[:i]), "\x00", ""), from + int64(i+len(separator)), nil
}

// little reads a little-endian number of 4 bytes.
func (f *file) little(offset int64) (int64, error) {
	data := make([]byte, 4)
	err := f.read(data, offset)
	return int64(binary.LittleEndian.Uint32(data)), err
}

// move copies a part of the file to an earlier position.
func (f *file) move(from, to, earlier int64) error {
	if from == earlier {
		return nil
	}
	block := make([]byte, min(to-from, blockSize))
	for from < to {
		n := min(to-from, int64(len(block)))
		if err := f.read(block[:n], from); err != nil {
			return err
		}
		if err := f.write(block[:n], earlier); err != nil {
			return err
		}
		from, earlier = from+n, earlier+n
	}
	return nil
}

// cleanComments removes fields from the comments of a FLAC, Vorbis, Opus, Theora or Speex sound, and puts zeros after the others.
// It returns the position of these zeros.
func (f *file) cleanComments(from, to int64) (end int64, err error) {
	program, err := f.little(from) // the length of the name of the encoder
	if err != nil {
		return 0, err
	}
	counter := from + 4 + program
	count, err := f.little(counter)
	if err != nil {
		return 0, err
	}
	end = counter + 4
	if end > to {
		return 0, errMalformed
	}
	kept := uint32(0)
	for offset := end; count > 0; count-- {
		next, keep, err := f.comment(offset, to)
		if errors.Is(err, errMalformed) {
			break // what follows cannot be read, so it goes
		}
		if err != nil {
			return 0, err
		}
		if keep {
			if err := f.move(offset, next, end); err != nil {
				return 0, err
			}
			end += next - offset
			kept++
		}
		offset = next
	}
	if err := f.write(binary.LittleEndian.AppendUint32(nil, kept), counter); err != nil {
		return 0, err
	}
	return end, f.zero(end, to)
}

// comment reads a field such as "TITLE=text", which starts with its length.
func (f *file) comment(offset, limit int64) (next int64, keep bool, err error) {
	if offset+4 > limit {
		return 0, false, errMalformed
	}
	length, err := f.little(offset)
	if err != nil {
		return 0, false, err
	}
	next = offset + 4 + length
	if next > limit {
		return 0, false, errMalformed
	}
	name, value, err := f.name(offset+4, next, "=")
	if err != nil {
		return 0, false, err
	}
	keep, err = f.keeps(name, value, next)
	return next, keep, err
}

// parts is a file made of parts of another one.
type parts struct {
	content Content
	spans   []span
	starts  []int64 // position of each part in this file
}

func (p *parts) each(data []byte, offset int64, action func(data []byte, offset int64) (int, error)) (done int, err error) {
	i, found := slices.BinarySearch(p.starts, offset)
	if !found {
		i--
	}
	for ; done < len(data); i++ {
		from := p.spans[i].from + offset + int64(done) - p.starts[i]
		n := int(min(int64(len(data)-done), p.spans[i].to-from))
		if _, err := action(data[done:done+n], from); err != nil {
			return done, err
		}
		done += n
	}
	return done, nil
}

func (p *parts) ReadAt(data []byte, offset int64) (int, error) {
	return p.each(data, offset, p.content.ReadAt)
}

func (p *parts) WriteAt(data []byte, offset int64) (int, error) {
	return p.each(data, offset, p.content.WriteAt)
}

// inside runs an action on parts of the file, as if they were a whole file.
func (f *file) inside(spans []span, action func(inner *file) error) error {
	content := &parts{content: f.content, spans: spans}
	inner := &file{content: content, work: f.work, inner: f.inner}
	for _, s := range spans {
		if s.from >= s.to || s.to > f.size {
			return errMalformed
		}
		content.starts = append(content.starts, inner.size)
		inner.size += s.to - s.from
	}
	return action(inner)
}

// encoded is the content of a file written in base64: 4 letters for 3 bytes.
type encoded struct {
	content Content
	from    int64
}

// decode returns the bytes around a part of the file, and the position of the first one. It also returns where their letters are.
func (e *encoded) decode(length int, offset int64) (plain []byte, start, letters int64, err error) {
	first, last := offset/3, (offset+int64(length)+2)/3
	text := make([]byte, (last-first)*4)
	letters = e.from + first*4
	if _, err := e.content.ReadAt(text, letters); err != nil {
		return nil, 0, 0, err
	}
	plain = make([]byte, len(text)/4*3)
	n, err := base64.StdEncoding.Decode(plain, text)
	if err != nil || first*3+int64(n) < offset+int64(length) {
		return nil, 0, 0, errMalformed
	}
	return plain[:n], first * 3, letters, nil
}

func (e *encoded) ReadAt(data []byte, offset int64) (int, error) {
	plain, start, _, err := e.decode(len(data), offset)
	if err != nil {
		return 0, err
	}
	return copy(data, plain[offset-start:]), nil
}

func (e *encoded) WriteAt(data []byte, offset int64) (int, error) {
	plain, start, letters, err := e.decode(len(data), offset)
	if err != nil {
		return 0, err
	}
	copy(plain[offset-start:], data)
	if _, err := e.content.WriteAt(base64.StdEncoding.AppendEncode(nil, plain), letters); err != nil {
		return 0, err
	}
	return len(data), nil
}

// decoded runs an action on a file written in base64 between two positions.
func (f *file) decoded(from, to int64, action func(inner *file) error) error {
	const padding = 2 // the most that can be at the end
	if to-from < 4 || (to-from)%4 != 0 {
		return errMalformed
	}
	end := make([]byte, padding)
	if err := f.read(end, to-padding); err != nil {
		return err
	}
	size := (to-from)/4*3 - int64(bytes.Count(end, []byte("=")))
	return action(&file{content: &encoded{f.content, from}, size: size, work: f.work, inner: f.inner})
}

// cleanAttached removes the metadata of a file that is in this one, such as the picture of an album.
func (f *file) cleanAttached(from, to int64) error {
	if f.inner {
		return nil
	}
	err := f.inside([]span{{from, to}}, func(inner *file) error {
		inner.inner = true
		clean, err := inner.format()
		if err != nil || clean == nil {
			return err
		}
		return clean(inner)
	})
	if errors.Is(err, errMalformed) {
		return nil
	}
	return err
}
