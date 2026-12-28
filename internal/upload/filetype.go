package upload

import (
	"mime"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gabriel-vasile/mimetype"

	"github.com/retouching/dxd.moe/internal/fileformat"
)

// Categories of files in the statistics.
const (
	categoryImage    = "image"
	categoryVideo    = "video"
	categoryAudio    = "audio"
	categoryDocument = "document"
	categoryOther    = "other"
)

const (
	// sniffSize is the number of bytes that mimetype reads.
	sniffSize = 4096

	typeText   = "text/plain"
	typeBinary = "application/octet-stream"

	maxExtension = 16
)

// textTypes gives the type of a text file that the content does not reveal.
func textTypes() map[string]string {
	return map[string]string{
		"css": "text/css", "csv": "text/csv", "ics": "text/calendar", "js": "text/javascript", "json": "application/json",
		"md": "text/markdown", "mjs": "text/javascript", "srt": "application/x-subrip", "svg": "image/svg+xml", "toml": "application/toml",
		"tsv": "text/tab-separated-values", "vcf": "text/vcard", "vtt": "text/vtt", "xml": "text/xml", "yaml": "application/yaml", "yml": "application/yaml",
	}
}

// binaryTypes gives the type of a binary file that the content does not reveal.
func binaryTypes() map[string]string {
	return map[string]string{
		"aac": "audio/aac", "avi": "video/x-msvideo", "avif": "image/avif", "flac": "audio/flac", "m4a": "audio/mp4", "mkv": "video/matroska",
		"mov": "video/quicktime", "mp3": "audio/mpeg", "mp4": "video/mp4", "ogg": "audio/ogg", "opus": "audio/ogg", "ts": "video/mp2t",
		"wav": "audio/wav", "webm": "video/webm",
	}
}

// fileType is the type of a file, from its content or from its extension.
type fileType struct {
	name     string // with the charset of a text
	detected *mimetype.MIME
}

// detect finds the type of a file from its first bytes. The extension decides when the content is ambiguous.
func detect(head []byte, extension string) fileType {
	detected := mimetype.Detect(head)
	result := fileType{name: detected.String(), detected: detected}
	base, params, err := mime.ParseMediaType(result.name)
	if err != nil {
		return result
	}
	switch base {
	case typeText:
		if known := textTypes()[extension]; known != "" {
			result.name = mime.FormatMediaType(known, params)
		}
	case typeBinary:
		if known := binaryTypes()[extension]; known != "" {
			result.name = known
		}
	default:
		// mimetype only finds the charset of plain texts, HTML and XML. A browser needs the one of the other texts too, such as tables.
		if params["charset"] == "" && isText(base) && !startsInUTF8(head) {
			result.name = mime.FormatMediaType(base, map[string]string{"charset": "iso-8859-1"})
		}
	}
	return result
}

// startsInUTF8 tells whether the first bytes of a file are UTF-8. Their end can cut a character.
func startsInUTF8(head []byte) bool {
	if len(head) < sniffSize {
		return utf8.Valid(head)
	}
	for cut := range utf8.UTFMax {
		if utf8.Valid(head[:len(head)-cut]) {
			return true
		}
	}
	return false
}

func (t fileType) base() string {
	base, _, _ := strings.Cut(t.name, ";")
	return strings.TrimSpace(base)
}

// Category returns the category of a stored file, from its type.
func Category(kind string) string { return fileType{name: kind}.category() }

func (t fileType) category() string {
	base := t.base()
	kind, _, _ := strings.Cut(base, "/")
	switch kind {
	case categoryImage, categoryVideo, categoryAudio:
		return kind
	case "text":
		return categoryDocument
	}
	for _, document := range []string{
		"application/pdf", "application/msword", "application/vnd.ms-", "application/vnd.openxmlformats-officedocument", "application/vnd.oasis.opendocument",
		"application/epub+zip", "application/rtf", "application/json", "application/yaml", "application/toml", "application/x-subrip",
	} {
		if strings.HasPrefix(base, document) {
			return categoryDocument
		}
	}
	return categoryOther
}

// blocked tells whether the list has this extension or this type. A type also covers the more precise ones,
// such as shared libraries for application/x-elf, except for generic types such as application/zip.
func (t fileType) blocked(extension string, list []string) bool {
	if blockedExtension(extension, list) {
		return true
	}
	if slices.Contains(list, t.base()) {
		return true
	}
	for current := t.detected; current != nil; current = current.Parent() {
		if current != t.detected && generic(current) {
			continue
		}
		if slices.ContainsFunc(list, func(entry string) bool { return strings.Contains(entry, "/") && current.Is(entry) }) {
			return true
		}
	}
	return false
}

func blockedExtension(extension string, list []string) bool {
	return extension != "" && slices.Contains(list, extension)
}

func generic(kind *mimetype.MIME) bool {
	return slices.ContainsFunc([]string{typeText, typeBinary, "application/zip", "application/x-ole-storage", "application/json", "text/xml"}, kind.Is)
}

// BlockedName tells whether the extension of a name is in the list.
func BlockedName(name string, list []string) bool { return blockedExtension(extensionOf(name), list) }

// ValidName tells whether a file can have this name: 1 to 255 bytes of text, without slashes, control characters
// or characters that change the direction of the text, which can hide an extension. A name cannot end with a dot or a
// space either: Windows removes them, so "a.exe." would become a program.
func ValidName(name string) bool {
	return name != "" && len(name) <= fileformat.MaxName && utf8.ValidString(name) && strings.TrimRightFunc(name, endsBadly) == name &&
		!strings.ContainsFunc(name, func(r rune) bool { return unicode.IsControl(r) || r == '/' || r == '\\' || ChangesDirection(r) })
}

func endsBadly(r rune) bool { return r == '.' || unicode.IsSpace(r) }

// ChangesDirection tells whether a character changes the direction of the text around it.
func ChangesDirection(r rune) bool {
	return (r >= '\u202a' && r <= '\u202e') || (r >= '\u2066' && r <= '\u2069')
}

// extensionOf returns the extension of a name in lowercase, or nothing when it cannot be in a link.
func extensionOf(name string) string {
	dot := strings.LastIndexByte(name, '.')
	if dot < 0 {
		return ""
	}
	extension := strings.ToLower(name[dot+1:])
	if ValidExtension(extension) {
		return extension
	}
	return ""
}

// ValidExtension tells whether a text has the format of the extensions kept in links: 1 to 16 lowercase letters or digits.
func ValidExtension(extension string) bool {
	return extension != "" && len(extension) <= maxExtension &&
		!strings.ContainsFunc(extension, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') })
}

// ValidBlockedType tells whether an admin can add this entry to the blocked types: an extension or a known type.
func ValidBlockedType(entry string) bool {
	if !strings.Contains(entry, "/") {
		return ValidExtension(entry)
	}
	base, params, err := mime.ParseMediaType(entry)
	return err == nil && len(params) == 0 && base == entry
}
