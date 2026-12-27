package metadata_test

import (
	"errors"
	"testing"

	"github.com/retouching/dxd.moe/internal/metadata"
)

func TestMainPicture(t *testing.T) {
	t.Parallel()
	item := func(id uint16, kind string) string { return box("infe", "\x02\x00\x00\x00", short(id, 0), kind+"\x00") }
	image := func(parts ...string) []byte {
		meta := number(0)
		for _, part := range parts {
			meta += part
		}
		return []byte(box("ftyp", "avif", number(0)) + box("meta", meta))
	}
	infos := box("iinf", number(0), short(4), item(1, "grid"), item(2, "av01"), item(7, "grid"), item(3, "Exif"))
	for name, test := range map[string]struct {
		data  []byte
		want  metadata.Picture
		found bool
	}{
		"one piece":       {image(box("pitm", number(0), short(2)), infos), metadata.Picture{Item: 2, Grid: -1}, true},
		"tiles":           {image(infos, box("pitm", number(0), short(7))), metadata.Picture{Item: 7, Grid: 1}, true},
		"large number":    {image(box("pitm", number(1<<24), number(1)), infos), metadata.Picture{Item: 1, Grid: 0}, true},
		"unknown item":    {image(box("pitm", number(0), short(9)), infos), metadata.Picture{Item: 9, Grid: -1}, false},
		"no main picture": {image(infos), metadata.Picture{}, false},
		"no items":        {image(box("pitm", number(0), short(2))), metadata.Picture{Item: 2}, false},
		"cut":             {image(box("pitm", number(0), short(2)), infos)[:60], metadata.Picture{}, false},
		"another format":  {[]byte("GIF89a and other bytes"), metadata.Picture{}, false},
	} {
		picture, found, err := metadata.MainPicture(&memory{data: test.data}, int64(len(test.data)))
		if err != nil || found != test.found || found && picture != test.want {
			t.Errorf("%s: MainPicture() = %+v, %v, %v; want %+v, %v", name, picture, found, err, test.want, test.found)
		}
	}
	failure := errors.New("disk failure")
	if _, _, err := metadata.MainPicture(&memory{data: image(infos), failure: failure}, int64(len(image(infos)))); !errors.Is(err, failure) {
		t.Errorf("MainPicture() error = %v; want the one of the storage", err)
	}
}
