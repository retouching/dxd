package metadata_test

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"os"
	"slices"
	"strings"
	"testing"
)

func little(value int) string { return string(binary.LittleEndian.AppendUint32(nil, uint32(value))) }

func big(value, length int) string {
	return string(binary.BigEndian.AppendUint32(nil, uint32(value))[4-length:])
}

// secretPicture is a JPEG with EXIF data, and keptPicture is the same one without it.
func secretPicture() string {
	return "\xff\xd8" + segment(0xe1, "Exif\x00\x00"+string(tiff(binary.BigEndian, 1))) + "\xff\xd9"
}

func keptPicture(t *testing.T) string {
	t.Helper()
	return string(clean(t, []byte(secretPicture())))
}

func wantFile(t *testing.T, name, before, want string) {
	t.Helper()
	if after := string(clean(t, []byte(before))); after != want {
		t.Errorf("%s = %q; want %q", name, after, want)
	}
}

// sevenBits writes the size of an ID3 tag.
func sevenBits(size int) string {
	return string([]byte{byte(size >> 21 & 0x7f), byte(size >> 14 & 0x7f), byte(size >> 7 & 0x7f), byte(size & 0x7f)})
}

func TestID3(t *testing.T) {
	t.Parallel()
	const sound = "\xff\xfb\x90\x00SOUND"
	tag := func(version, flags byte, content string) string {
		return "ID3" + string([]byte{version, 0, flags}) + sevenBits(len(content)) + content
	}
	old := func(kind, content string) string { return kind + big(len(content), 3) + content }
	third := func(kind, content string) string { return kind + big(len(content), 4) + "\x00\x00" + content }
	fourth := func(kind, content string) string { return kind + sevenBits(len(content)) + "\x00\x00" + content }
	long := strings.Repeat("a", 200)
	picture := keptPicture(t)
	secretArt := "\x00image/jpeg\x00\x03\x00"
	for name, tt := range map[string]struct {
		version, flags byte
		secret, kept   string
	}{
		"version 2": {2, 0, old("TEN", "\x00SECRET") + old("COM", "\x00eng\x00SECRET"), old("TT2", "\x00title") + old("TYE", "\x002019") + old("COM", "\x00engiTunNORM\x00 0001")},
		"version 3": {
			3, 0,
			third("PRIV", "SECRET") + third("COMM", "\x00eng\x00SECRET") + third("TXXX", "\x00device\x00SECRET") + third("TXXX", "\x01\xff\xfed\x00\x00\x00S\x00E\x00") + third("POPM", "SECRET@example.com\x00"),
			third("TIT2", "\x00"+long) + third("TYER", "\x01\xff\xfe2\x000\x001\x009\x00") + third("TXXX", "\x00replaygain_track_gain\x00-3 dB") + third("TXXX", "\x01\xff\xfem\x00o\x00o\x00d\x00\x00\x00o\x00k\x00") + third("COMM", "\x00eng\x00\x00")[:0],
		},
		"version 4": {4, 0, fourth("TENC", "\x03SECRET") + fourth("TSSE", "\x03SECRET"), fourth("TPE1", "\x03"+long) + fourth("TDRC", "\x032019-05-03")},
		"padding":   {3, 0, third("TOWN", "\x00SECRET"), third("TIT2", "\x00title")},
	} {
		padding := ""
		if name == "padding" {
			padding = strings.Repeat("\x00", 30)
		}
		empty := strings.Repeat("\x00", len(tt.secret))
		wantFile(t, name, tag(tt.version, tt.flags, tt.secret+tt.kept+padding)+sound, tag(tt.version, tt.flags, tt.kept+empty+padding)+sound)
	}
	wantFile(t, "version 4 with the sizes of the 3", tag(4, 0, third("TENC", "\x03SECRET")+third("TPE1", "\x03"+long)+third("APIC", secretArt+secretPicture()+long))+sound,
		tag(4, 0, fourth("TPE1", "\x03"+long)+fourth("APIC", secretArt+picture+strings.Repeat("\x00", len(long)))+strings.Repeat("\x00", len(third("TENC", "\x03SECRET"))))+sound)
	wantFile(t, "a date with a time", tag(4, 0, fourth("TDRC", "\x032026-07-01T12:00"))+sound, tag(4, 0, fourth("TDRC", "\x032026            "))+sound)
	wantFile(t, "a date in letters", tag(4, 0, fourth("TDRC", "\x03July 1st, 2026"))+sound, tag(4, 0, strings.Repeat("\x00", 25))+sound)
	wantFile(t, "the picture", tag(3, 0, third("APIC", secretArt+secretPicture()))+sound, tag(3, 0, third("APIC", secretArt+picture))+sound)
	wantFile(t, "the picture of the version 2", tag(2, 0, old("PIC", "\x00JPG\x03\x00"+secretPicture()))+sound, tag(2, 0, old("PIC", "\x00JPG\x03\x00"+picture))+sound)
	for name, unreadable := range map[string]string{
		"an extended header": tag(4, 0x40, "\x00\x00\x00\x06\x01\x00"+fourth("TIT2", "\x03SECRET")), "changed bytes": tag(3, 0x80, third("TIT2", "\x00SECRET")),
		"a compressed version 2": tag(2, 0x40, "SECRET"), "a wrong size": tag(3, 0, "TIT2\x00\x00\x01\x00\x00\x00\x00SECRET"), "a new version": tag(5, 0, "SECRET"),
	} {
		after := clean(t, []byte(unreadable+sound))
		wantNoSecret(t, name, []byte(unreadable+sound), after)
		if !bytes.HasSuffix(after, []byte(sound)) {
			t.Errorf("%s = %q; want the sound", name, after)
		}
	}
}

// TestSoundEnd has the tags that come after a sound.
func TestSoundEnd(t *testing.T) {
	t.Parallel()
	sound := "\xff\xfb\x90\x00" + strings.Repeat("SOUND", 60)
	first := func(comment string) string {
		return "TAG" + strings.Repeat("t", 30) + strings.Repeat("a", 30) + strings.Repeat("b", 30) + "2019" + comment + "\x11"
	}
	none := strings.Repeat("\x00", 28)
	item := func(name, value string) string { return little(len(value)) + little(0) + name + "\x00" + value }
	ape := func(items string) string {
		return items + "APETAGEX" + little(2000) + little(len(items)+32) + little(2) + little(0) + little(0) + little(0)
	}
	wantFile(t, "ID3v1", sound+first("SECRET"+strings.Repeat("x", 24)), sound+first(none+"\x00\x00"))
	wantFile(t, "ID3v1 with a number", sound+first("SECRET"+strings.Repeat("x", 22)+"\x00\x07"), sound+first(none+"\x00\x07"))
	extended := "TAG+" + strings.Repeat("t", 223)
	before := ape(item("Title", "title")+item("Comment", "SECRET")+item("MP3GAIN_MINMAX", "1,2")+item("Year", "2026-07-01 12:00")) + extended
	after := ape(item("Title", "title")+item("Comment", "\x00\x00\x00\x00\x00\x00")+item("MP3GAIN_MINMAX", "1,2")+item("Year", "2026            ")) + extended
	wantFile(t, "APE", sound+before+first(none+"\x00\x07"), sound+after+first(none+"\x00\x07"))
	cover := func(picture string) string { return ape(item("Cover Art (Front)", "cover.jpg\x00"+picture)) }
	wantFile(t, "APE with a cover", sound+cover(secretPicture()), sound+cover(keptPicture(t)))
	broken := ape(item("Title", "title") + little(1000) + little(0) + "Artist\x00SECRET")
	wantNoSecret(t, "a wrong size", []byte(sound+broken), clean(t, []byte(sound+broken)))
}

// comments returns the content of the comments of a sound.
func comments(fields ...string) string {
	text := little(7) + "encoder" + little(len(fields))
	for _, field := range fields {
		text += little(len(field)) + field
	}
	return text
}

func TestFLAC(t *testing.T) {
	t.Parallel()
	const last = 0x80
	block := func(kind int, content string) string { return big(kind<<24|len(content), 4) + content }
	information := block(0, strings.Repeat("i", 34))
	image := func(data string) string {
		return big(3, 4) + big(10, 4) + "image/jpeg" + big(5, 4) + "cover" + strings.Repeat("\x00", 16) + big(len(data), 4) + data
	}
	before := comments("TITLE=title", "comment=SECRET", "Album Artist=name", "no name SECRET", "DATE=2026-07-01T12:00", "ENCODER=SECRET")
	after := comments("TITLE=title", "Album Artist=name", "DATE=2026            ")
	padding := block(1, strings.Repeat("\x00", len(before)-len(after)-4))
	picture := keptPicture(t)
	wantFile(t, "FLAC", "fLaC"+information+block(4, before)+block(2, "appSECRET")+block(last|6, image(secretPicture()))+"SOUND",
		"fLaC"+information+block(4, after)+padding+block(1, strings.Repeat("\x00", 9))+block(last|6, image(picture))+"SOUND")
	wantFile(t, "FLAC that ends with its comments", "fLaC"+information+block(last|4, before)+"SOUND",
		"fLaC"+information+block(4, after)+block(last|1, strings.Repeat("\x00", len(before)-len(after)-4))+"SOUND")
	wantFile(t, "FLAC with nothing to remove", "fLaC"+information+block(last|4, after)+"SOUND", "fLaC"+information+block(last|4, after)+"SOUND")
	cut := comments("TITLE=title") + "\xff\xff\x00\x00SECRET"
	wrong := strings.Replace(cut, "encoder\x01", "encoder\x02", 1)
	wantFile(t, "FLAC with a wrong length", "fLaC"+information+block(4, wrong)+block(last|1, "")+"SOUND",
		"fLaC"+information+block(4, comments("TITLE=title"))+block(1, strings.Repeat("\x00", 6))+block(last|1, "")+"SOUND")
}

// TestCoversInText has covers written in base64 in the comments of a sound.
func TestCoversInText(t *testing.T) {
	t.Parallel()
	picture := keptPicture(t)
	for _, description := range []string{"", "a", "ab"} { // each gives another end to the base64
		cover := func(image string) string {
			block := big(3, 4) + big(10, 4) + "image/jpeg" + big(len(description), 4) + description + strings.Repeat("\x00", 16) + big(len(image), 4) + image
			return base64.StdEncoding.EncodeToString([]byte(block))
		}
		file := func(image, last string) string {
			packet := "OpusTags" + comments("TITLE=title", "METADATA_BLOCK_PICTURE="+cover(image), "COVERART="+base64.StdEncoding.EncodeToString([]byte(image)), last)
			return oggPage(1, 2, "OpusHead") + oggPage(1, 0, packet[:255]) + oggPage(1, 1, packet[255:]) + oggPage(1, 0, "SOUND")
		}
		wantFile(t, "Opus with a cover", file(secretPicture()+description, "ALBUM=album"), file(picture+strings.Repeat("\x00", len(description)), "ALBUM=album"))
	}
	broken := "fLaC" + big(0x84<<24|len(comments("COVERART=SECRET")), 4) + comments("COVERART=SECRET") + "SOUND"
	wantNoSecret(t, "a cover that is not in base64", []byte(broken), clean(t, []byte(broken)))
}

// oggSum computes the sum of a page bit by bit, from the end of its definition: the remainder of a division by a polynomial.
func oggSum(page []byte) uint32 {
	var remainder uint64
	for _, value := range append(slices.Clone(page), 0, 0, 0, 0) {
		for bit := 7; bit >= 0; bit-- {
			remainder = remainder<<1 | uint64(value>>bit&1)
			if remainder>>32 != 0 {
				remainder ^= 0x104c11db7
			}
		}
	}
	return uint32(remainder)
}

// oggPages splits an Ogg file and checks the sums of its pages.
func oggPages(t *testing.T, data []byte) []string {
	t.Helper()
	pages := []string{}
	for len(data) > 0 {
		length := 27 + int(data[26])
		for _, size := range data[27:length] {
			length += int(size)
		}
		page := slices.Clone(data[:length])
		sum := binary.LittleEndian.Uint32(page[22:])
		clear(page[22:26])
		if got := oggSum(page); got != sum {
			t.Errorf("page %d has the sum %#x; want %#x", len(pages), sum, got)
		}
		pages = append(pages, string(data[:length]))
		data = data[length:]
	}
	return pages
}

// oggPage makes a page. A packet that continues on the next page has a last part of 255 bytes.
func oggPage(serial int, flags byte, packets ...string) string {
	sizes, content := []byte{}, ""
	for i, packet := range packets {
		content += packet
		for len(packet) >= 255 {
			sizes, packet = append(sizes, 255), packet[255:]
		}
		if len(packet) > 0 || i < len(packets)-1 {
			sizes = append(sizes, byte(len(packet)))
		}
	}
	page := []byte("OggS\x00" + string([]byte{flags}) + strings.Repeat("\x00", 8) + little(serial) + little(0) + "\x00\x00\x00\x00" + string([]byte{byte(len(sizes))}) + string(sizes) + content)
	binary.LittleEndian.PutUint32(page[22:], oggSum(page))
	return string(page)
}

func TestOgg(t *testing.T) {
	t.Parallel()
	const first, continued = 2, 1
	secret, long := strings.Repeat("SECRET", 100), strings.Repeat("l", 400)
	fields := []string{"COMMENT=" + secret, "LYRICS=" + long, "LOCATION=" + secret, "TITLE=title"}
	for name, tt := range map[string]struct{ start, before, after string }{
		"Opus": {"OpusHead", "OpusTags", ""}, "Vorbis": {"\x01vorbis", "\x03vorbis", "\x01"}, "Theora": {"\x80theora", "\x81theora", ""},
		"FLAC": {"\x7fFLAC", "\x84\x00\x06\x00", ""}, "Speex": {"Speex   ", "", ""},
	} {
		packet := tt.before + comments(fields...) + tt.after
		want := tt.before + comments(fields[1], fields[3]) + tt.after
		want += strings.Repeat("\x00", len(packet)-len(want))
		file := func(packet string) string {
			return oggPage(1, first, tt.start+" and numbers") + oggPage(2, first, "OpusHead") + oggPage(3, first, "unknown SECRET") +
				oggPage(1, 0, packet[:510]) + oggPage(2, 0, "OpusTags"+comments("TITLE=other")) + oggPage(1, continued, packet[510:1020]) +
				oggPage(1, continued, packet[1020:], "SOUND comment=SECRET") + oggPage(1, 0, "SOUND")
		}
		wantFile(t, name, file(packet), file(want))
		oggPages(t, clean(t, []byte(file(packet))))
	}
}

// TestOggStreams has streams that start after an index, and after the end of another stream.
func TestOggStreams(t *testing.T) {
	t.Parallel()
	const first, last = 2, 4
	sound := func(serial int, fields ...string) string {
		packet := "\x03vorbis" + comments(fields...) + "\x01"
		return oggPage(serial, first, "\x01vorbis and numbers") + oggPage(serial, 0, packet) + oggPage(serial, last, "SOUND")
	}
	const index = 9
	for name, before := range map[string]string{
		"an index":                         oggPage(index, first, "fishead\x00") + sound(1, "COMMENT=SECRET", "TITLE=title"),
		"another sound":                    sound(1, "TITLE=first") + sound(2, "COMMENT=SECRET", "TITLE=title"),
		"another sound of the same number": sound(1, "TITLE=first") + sound(1, "COMMENT=SECRET", "TITLE=title"),
	} {
		after := clean(t, []byte(before))
		wantNoSecret(t, name, []byte(before), after)
		if !bytes.Contains(after, []byte("TITLE=title")) || strings.Contains(before, "TITLE=first") && !bytes.Contains(after, []byte("TITLE=first")) {
			t.Errorf("%s = %q; want its titles", name, after)
		}
		oggPages(t, after)
	}
}

func riff(kind string, chunks ...string) string {
	content := strings.Join(chunks, "")
	return "RIFF" + little(len(content)+4) + kind + content
}

func part(kind, content string) string {
	return kind + little(len(content)) + content + strings.Repeat("\x00", len(content)%2)
}

func TestWAV(t *testing.T) {
	t.Parallel()
	sound := part("fmt ", strings.Repeat("f", 16)) + part("data", "SOUND")
	labels := part("LIST", "adtl"+part("labl", "\x01\x00\x00\x00intro\x00")) + part("cue ", "\x00\x00\x00\x00")
	tag := func(content string) string { return "ID3\x03\x00\x00" + sevenBits(len(content)) + content }
	title, owner := "TIT2\x00\x00\x00\x06\x00\x00\x00title", "TOWN\x00\x00\x00\x07\x00\x00\x00SECRET"
	wantFile(t, "WAV",
		riff("WAVE", part("bext", "SECRET recorder"), sound, labels, part("LIST", "INFO"+part("INAM", "title")+part("ICMT", "SECRET")+part("ICRD", "2026-07-01 12:00")), part("id3 ", tag(owner+title)), part("iXML", "SECRET"), part("LIST", "SECRET")),
		riff("WAVE", part("JUNK", strings.Repeat("\x00", 15)), sound, labels, part("LIST", "INFO"+part("INAM", "title")+part("JUNK", "\x00\x00\x00\x00\x00\x00")+part("ICRD", "2026            ")),
			part("id3 ", tag(title+strings.Repeat("\x00", len(owner)))), part("JUNK", "\x00\x00\x00\x00\x00\x00"), part("JUNK", "\x00\x00\x00\x00\x00\x00")))
}

func TestAVI(t *testing.T) {
	t.Parallel()
	stream, movie := part("LIST", "strl"+part("strh", "header")), part("LIST", "movi"+part("00dc", "PICTURE"))+part("idx1", "index")
	wantFile(t, "AVI",
		riff("AVI ", part("LIST", "hdrl"+part("avih", "header")+stream+part("IDIT", "SECRET")+part("LIST", "ncdtSECRET")), part("JUNK", "SECRET camera"), movie, part("_PMX", "<SECRET/>"))+riff("AVIX", movie),
		riff("AVI ", part("LIST", "hdrl"+part("avih", "header")+stream+part("JUNK", "\x00\x00\x00\x00\x00\x00")+part("JUNK", strings.Repeat("\x00", 10))), part("JUNK", strings.Repeat("\x00", 13)), movie, part("JUNK", strings.Repeat("\x00", 9)))+riff("AVIX", movie))
	headers := func(kind, data string) string {
		return riff("AVI ", part("LIST", "hdrl"+part("avih", "header")+part("LIST", "strl"+part("strh", "header")+part(kind, data))), movie)
	}
	for _, camera := range []string{"AVIF", "CASI", "Zora"} {
		wantFile(t, "AVI with the data of "+camera, headers("strd", camera+"\x00\x00\x00\x00SECRET"), headers("JUNK", strings.Repeat("\x00", 14)))
	}
	wantFile(t, "AVI with data for its decoder", headers("strd", "codec"), headers("strd", "codec"))
}

func TestMP4Fields(t *testing.T) {
	t.Parallel()
	data := func(text string) string { return box("data", number(1, 0), text) }
	named := func(name, text string) string {
		return box("----", box("mean", number(0), "com.apple.iTunes"), box("name", number(0), name), data(text))
	}
	file := func(user string) string {
		return box("ftyp", "M4A ", number(0)) + box("moov", box("trak", box("mdia", box("hdlr", number(0, 0), "soun", number(0, 0, 0), "track\x00")), box("udta", box("name", "track"))), user)
	}
	handler := box("hdlr", number(0, 0), "mdirappl", number(0, 0), "\x00")
	picture := keptPicture(t)
	kept := box("\xa9nam", data("title")) + named("iTunSMPB", " 00000000 00000840") + box("\xa9day", data("2019-05-03T07:00:00Z")) + box("covr", data(secretPicture()))
	secret := box("apID", data("SECRET@example.com")) + named("device", "SECRET") + box("\xa9cmt", data("SECRET"))
	after := box("\xa9nam", data("title")) + named("iTunSMPB", " 00000000 00000840") + box("\xa9day", data("2019                ")) + box("covr", data(picture))
	for name, version := range map[string]string{"MP4": number(0), "QuickTime": ""} {
		before := file(box("udta", box("meta", version, handler, box("ilst", secret, kept), box("free", "SECRET")), box("\xa9nam", "title"), box("\xa9xyz", "SECRET")))
		want := file(box("udta", box("meta", version, handler, box("ilst", after), box("free", strings.Repeat("\x00", len(secret)-8)), box("free", strings.Repeat("\x00", 6))), box("\xa9nam", "title"), box("free", strings.Repeat("\x00", 6))))
		wantFile(t, name, before, want)
	}
	for name, user := range map[string]string{
		"the names of a camera": box("udta", box("meta", number(0), handler, box("keys", number(0), "SECRET"), box("ilst", box("\x00\x00\x00\x01", data("SECRET"))))),
		"a wrong size":          box("udta", box("\xa9xyz", "SECRET"), "\x00\x00\xff\xff\xa9namSECRET"),
	} {
		before := []byte(file(user))
		wantNoSecret(t, name, before, clean(t, before))
	}
}

// matroska makes an element with an ID of any length and a size on 2 bytes.
func matroska(id string, parts ...string) string {
	content := strings.Join(parts, "")
	return id + big(0x4000|len(content), 2) + content
}

func TestMatroska(t *testing.T) {
	t.Parallel()
	const (
		header, segment, index, entry, info, tags, tag, field   = "\x1a\x45\xdf\xa3", "\x18\x53\x80\x67", "\x11\x4d\x9b\x74", "\x4d\xbb", "\x15\x49\xa9\x66", "\x12\x54\xc3\x67", "\x73\x73", "\x67\xc8"
		name, text, title, date, program, files, attached, data = "\x45\xa3", "\x44\x87", "\x7b\xa9", "\x44\x61", "\x57\x41", "\x19\x41\xa4\x69", "\x61\xa7", "\x46\x5c"
	)
	void := func(length int) string {
		if length < 129 {
			return "\xec" + string([]byte{0x80 | byte(length-2)}) + strings.Repeat("\x00", length-2)
		}
		return "\xec\x01\x00\x00\x00" + big(length-9, 4) + strings.Repeat("\x00", length-9)
	}
	simple := func(key, value string, inside ...string) string {
		return matroska(field, matroska(name, key), matroska(text, value), strings.Join(inside, ""))
	}
	pictures := matroska("\x1f\x43\xb6\x75", "PICTURES")
	reference := func(id string, position int) string {
		return matroska(entry, matroska("\x53\xab", id), matroska("\x53\xac", big(position, 4)))
	}
	build := func(information, fields, cover string, listed bool) string {
		size := len(matroska(index, reference(info, 0), reference(tags, 0), reference(files, 0)))
		last := reference(tags, size+len(information)+len(pictures))
		if !listed {
			last = void(len(last))
		}
		return matroska(header) + matroska(segment, matroska(index, reference(info, size), last, reference(files, size+len(information)+len(pictures)+len(fields))), information, pictures, fields, cover)
	}
	picture := keptPicture(t)
	cover := func(content string) string {
		return matroska(files, matroska(attached, matroska("\x46\x6e", "cover.jpg"), matroska(data, content)))
	}
	day, secret, nested := matroska(date, "SECRET.."), simple("LOCATION", "SECRET"), matroska(field, matroska(name, "SECRET"))
	before := matroska(info, matroska(title, "title"), day, matroska(program, "program"))
	after := matroska(info, matroska(title, "title"), void(len(day)), matroska(program, "program"))
	alone := matroska(tag, secret)
	wantFile(t, "with a title",
		build(before, matroska(tags, matroska(tag, secret, simple("TITLE", "title", nested)), alone), cover(secretPicture()), true),
		build(after, matroska(tags, matroska(tag, void(len(secret)), simple("TITLE", "title", void(len(nested)))), void(len(alone))), cover(picture), true))
	wantFile(t, "without any tag left", build(before, matroska(tags, alone), cover(secretPicture()), true), build(after, void(len(matroska(tags, alone))), cover(picture), false))
	wantFile(t, "with tags that are not in the index", build(before, matroska(tags, alone), cover(secretPicture()), false), build(after, void(len(matroska(tags, alone))), cover(picture), false))
	list, one := matroska(tags, alone), len(reference(tags, 0))
	start := len(matroska(index))
	toTags := reference(tags, start+2*one)
	wantFile(t, "with tags that are twice in the index", matroska(header)+matroska(segment, matroska(index, toTags, toTags), list),
		matroska(header)+matroska(segment, matroska(index, void(one), void(one)), void(len(list))))
	// The first entry leads to the second one.
	wantFile(t, "with an index that leads to itself", matroska(header)+matroska(segment, matroska(index, reference(info, start+one), toTags), list),
		matroska(header)+matroska(segment, matroska(index, reference(info, start+one), void(one)), void(len(list))))
	broken := matroska(info, day, "\x00")
	wantFile(t, "with a malformed element", matroska(header)+matroska(segment, broken, pictures, list), matroska(header)+matroska(segment, matroska(info, void(len(day)), "\x00"), pictures, void(len(list))))
	pictures = "\x1f\x43\xb6\x75\xff" + "PICTURES"
	inPictures := reference(files, start+2*one+len(pictures)-len("PICTURES"))
	afterPictures := start + 2*one + len(pictures)
	wantFile(t, "with a wrong position in the index", matroska(header)+matroska(segment, matroska(index, inPictures, reference(tags, afterPictures)), pictures, list),
		matroska(header)+matroska(segment, matroska(index, inPictures, void(one)), pictures, void(len(list))))
	wantFile(t, "with pictures of unknown size", build(before, matroska(tags, alone), cover(secretPicture()), true), build(after, void(len(matroska(tags, alone))), cover(picture), false))
}

func TestAttachedOnce(t *testing.T) {
	t.Parallel()
	sample, err := os.ReadFile("testdata/video.mkv")
	if err != nil {
		t.Fatal(err)
	}
	inner := bytes.Index(sample, []byte("\xff\xd8\xff\xe1"))
	if after := clean(t, sample); inner < 0 || !bytes.HasPrefix(after[inner:], []byte("\xff\xd8\xff")) || !bytes.Contains(after[inner:], []byte(turned(6))) {
		t.Error("the attached picture lost its orientation")
	}
}
