package upload

import (
	"strings"
	"testing"
)

const (
	png   = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"
	elf   = "\x7fELF\x02\x01\x01\x00\x00\x00\x00\x00\x00\x00\x00\x00\x03\x00\x3e\x00" // a shared library, like most Linux programs
	exe   = "MZ\x90\x00\x03\x00\x00\x00"
	html  = "<!DOCTYPE html><html><body></body></html>"
	noise = "\x01\x02\x03\x04\xff\xfe\x00\x00\x9c"
)

func TestDetect(t *testing.T) {
	t.Parallel()
	tests := []struct {
		head, extension string
		name, category  string
	}{
		{png, "png", "image/png", categoryImage},
		{png, "txt", "image/png", categoryImage},
		{html, "txt", "text/html; charset=utf-8", categoryDocument},
		{"body { color: red }", "css", "text/css; charset=utf-8", categoryDocument},
		{"body { color: red }", "png", "text/plain; charset=utf-8", categoryDocument},
		{"", "", "text/plain", categoryDocument},
		{noise, "mp3", "audio/mpeg", categoryAudio},
		{noise, "css", "application/octet-stream", categoryOther},
		{noise, "", "application/octet-stream", categoryOther},
		{"%PDF-1.7\n", "", "application/pdf", categoryDocument},
		{"caf\xe9 cr\xe8me br\xfbl\xe9e", "md", "text/markdown; charset=iso-8859-1", categoryDocument},
		{"name,power\ncaf\xe9,1\nth\xe9,2\n", "csv", "text/csv; charset=iso-8859-1", categoryDocument},
		{"name,power\ncafé,1\nthé,2\n", "csv", "text/csv", categoryDocument},
		{"name,power\n" + strings.Repeat("caf,1\n", 680) + "abcdé", "csv", "text/csv", categoryDocument}, // the last character is cut
	}
	for _, tt := range tests {
		got := detect([]byte(tt.head)[:min(len(tt.head), sniffSize)], tt.extension)
		if got.name != tt.name || got.category() != tt.category {
			t.Errorf("detect(%q, %q) = %q, %q; want %q, %q", tt.head, tt.extension, got.name, got.category(), tt.name, tt.category)
		}
		if again := Category(got.name); again != tt.category {
			t.Errorf("Category(%q) = %q; want %q", got.name, again, tt.category)
		}
	}
}

func TestDisplay(t *testing.T) {
	t.Parallel()
	const plain = "text/plain; charset=utf-8"
	for kind, want := range map[string]struct {
		announced string
		shown     bool
	}{
		"text/plain; charset=utf-16le": {"text/plain; charset=utf-16le", true}, "text/plain": {plain, true}, "text/csv": {plain, true}, "text/markdown; charset=utf-8": {plain, true},
		"text/x-python": {plain, true}, "application/json": {plain, true}, "application/yaml; charset=utf-8": {plain, true}, "application/toml": {plain, true},
		"application/x-subrip; charset=iso-8859-1": {"text/plain; charset=iso-8859-1", true}, "application/geo+json": {plain, true}, "message/rfc822": {plain, true},
		// An uploaded page never runs.
		"text/html; charset=utf-8": {plain, true}, "TEXT/HTML": {plain, true}, "application/xhtml+xml": {plain, true}, "text/xml; charset=utf-8": {plain, true},
		"application/atom+xml": {plain, true}, "text/html; charset": {plain, true},
		// No other site can load an uploaded script or style.
		"text/css; charset=utf-8": {plain, true}, "text/javascript": {plain, true},
		"image/png": {"image/png", true}, "image/jpeg": {"image/jpeg", true}, "image/svg+xml": {"image/svg+xml", true}, "application/pdf": {"application/pdf", true},
		"image/heic": {"image/heic", false}, "image/tiff": {"image/tiff", false}, "image/x-portable-bitmap": {"image/x-portable-bitmap", false},
		"video/mp4": {"video/mp4", false}, "audio/mpeg": {"audio/mpeg", false}, "text/rtf": {"text/rtf", false}, "application/zip": {"application/zip", false},
		"application/octet-stream": {"application/octet-stream", false}, "": {"application/octet-stream", false}, "x/unknown": {"x/unknown", false},
	} {
		if announced, shown := Display(kind); announced != want.announced || shown != want.shown {
			t.Errorf("Display(%q) = %q, %t; want %q, %t", kind, announced, shown, want.announced, want.shown)
		}
	}
}

func TestBlocked(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		head, extension string
		list            []string
		want            bool
	}{
		"nothing":            {png, "png", nil, false},
		"extension":          {png, "png", []string{"png"}, true},
		"type":               {png, "dat", []string{"image/png"}, true},
		"renamed program":    {exe, "png", []string{"exe", "application/vnd.microsoft.portable-executable"}, true},
		"precise type":       {elf, "", []string{"application/x-elf"}, true},
		"type of extension":  {"a{}", "css", []string{"text/css"}, true},
		"generic text":       {html, "html", []string{"text/plain"}, false},
		"generic text alone": {"hello", "", []string{"text/plain"}, true},
		"empty extension":    {png, "", []string{""}, false},
	}
	for name, tt := range tests {
		if got := detect([]byte(tt.head), tt.extension).blocked(tt.extension, tt.list); got != tt.want {
			t.Errorf("%s: blocked(%q, %q) = %v; want %v", name, tt.extension, tt.list, got, tt.want)
		}
	}
}

func TestTablesHaveValidTypes(t *testing.T) {
	t.Parallel()
	for _, table := range []map[string]string{textTypes(), binaryTypes()} {
		for extension, kind := range table {
			if !ValidExtension(extension) || !ValidBlockedType(kind) {
				t.Errorf("%q: %q is not a valid entry", extension, kind)
			}
		}
	}
}

func TestNames(t *testing.T) {
	t.Parallel()
	extensions := map[string]string{
		"photo.PNG": "png", "archive.tar.gz": "gz", "none": "", "dot.": "", ".bashrc": "bashrc", "a.p n": "", "a.é": "",
		"a." + strings.Repeat("a", 16): strings.Repeat("a", 16), "a." + strings.Repeat("a", 17): "",
	}
	for name, want := range extensions {
		if got := extensionOf(name); got != want {
			t.Errorf("extensionOf(%q) = %q; want %q", name, got, want)
		}
	}
	valid := map[string]bool{
		"photo.png": true, "été ✨.png": true, "": false, "  ": false, "a/b": false, `a\b`: false, "a\nb": false, "a\x00": false, "\xff": false,
		"a.exe.": false, "a.exe ": false, "a.exe. .": false, "a.exe\u00a0": false, "..": false, " a b.png": true,
		"a\u202egnp.exe": false, "שלום\u200f.png": true, strings.Repeat("a", 255): true, strings.Repeat("a", 256): false,
	}
	for name, want := range valid {
		if got := ValidName(name); got != want {
			t.Errorf("ValidName(%q) = %v; want %v", name, got, want)
		}
	}
}

func TestValidBlockedType(t *testing.T) {
	t.Parallel()
	for entry, want := range map[string]bool{
		"exe": true, "application/x-elf": true, "": false, "EXE": false, ".exe": false, "Application/x-elf": false, "text/plain; charset=utf-8": false, "a/b/c": false, "/": false,
	} {
		if got := ValidBlockedType(entry); got != want {
			t.Errorf("ValidBlockedType(%q) = %v; want %v", entry, got, want)
		}
	}
}

func TestParseRange(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"192.0.2.1": "192.0.2.1/32", "192.0.2.77/24": "192.0.2.0/24", "2001:db8::1": "2001:db8::1/128", "2001:db8::1/48": "2001:db8::/48",
		"::ffff:192.0.2.1": "192.0.2.1/32", "": "", "example.com": "", "192.0.2.1/33": "", "fe80::1%eth0": "", "::ffff:192.0.2.0/120": "",
	} {
		got, ok := ParseRange(text)
		if ok != (want != "") || (ok && got.String() != want) {
			t.Errorf("ParseRange(%q) = %v, %v; want %q", text, got, ok, want)
		}
	}
}

func FuzzFile(f *testing.F) {
	for _, head := range []string{png, elf, exe, html, noise, "", "%PDF-1.7\n", "{}", "PK\x03\x04"} {
		f.Add([]byte(head), "photo.PNG", "application/x-elf")
	}
	f.Add([]byte("a{}"), "../été.css", "css")
	f.Add([]byte("echo"), "setup.exe. ", "exe")
	f.Fuzz(func(t *testing.T, head []byte, name, entry string) {
		extension := extensionOf(name)
		if extension != "" && (!ValidExtension(extension) || !strings.HasSuffix(strings.ToLower(name), "."+extension)) {
			t.Errorf("extensionOf(%q) = %q; want the end of the name", name, extension)
		}
		if ValidName(name) && (len(name) > 255 || strings.ContainsAny(name, "/\\\x00\r\n")) {
			t.Errorf("ValidName(%q) = true; want false", name)
		}
		// Windows removes the dots and the spaces at the end.
		if saved := strings.ToLower(strings.TrimRight(name, ". ")); ValidName(name) && strings.HasSuffix(saved, ".exe") && !BlockedName(name, []string{"exe"}) {
			t.Errorf("the name %q is allowed while its extension is blocked", name)
		}
		kind := detect(head, extension)
		if !ValidBlockedType(kind.base()) {
			t.Errorf("detect(%q, %q) = %q; want a type that admins can block", head, extension, kind.name)
		}
		if !kind.blocked(extension, []string{kind.base()}) {
			t.Errorf("a file of type %q is allowed while this type is blocked", kind.name)
		}
		if extension != "" && !kind.blocked(extension, []string{extension}) {
			t.Errorf("a file with the extension %q is allowed while it is blocked", extension)
		}
		if ValidBlockedType(entry) {
			kind.blocked(extension, []string{entry})
		}
	})
}
