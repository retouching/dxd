package metadata

import (
	"errors"
	"io"
)

// Picture is the main picture of a HEIF or AVIF image, which can hold others.
type Picture struct {
	Item uint64 // number of its item
	Grid int    // position among the pictures that are made of tiles, or -1 when it is in one piece
}

// MainPicture returns the main picture of a HEIF or AVIF image, and false when the image does not name one.
func MainPicture(content io.ReaderAt, size int64) (picture Picture, found bool, err error) {
	picture, found, err = newFile(readOnly{content}, size).mainPicture()
	if errors.Is(err, errMalformed) {
		return Picture{}, false, nil
	}
	return picture, found, err
}

func (f *file) mainPicture() (picture Picture, found bool, err error) {
	meta, found, err := f.find(0, f.size, "meta")
	if err != nil || !found {
		return picture, false, err
	}
	from := meta.body + 4 // after the version and the flags
	primary, found, err := f.find(from, meta.end, "pitm")
	if err != nil || !found {
		return picture, false, err
	}
	version, err := f.number(primary.body, 1)
	if err != nil {
		return picture, false, err
	}
	width := 2
	if version != 0 {
		width = 4
	}
	if picture.Item, err = f.number(primary.body+4, width); err != nil {
		return picture, false, err
	}
	infos, found, err := f.find(from, meta.end, "iinf")
	if err != nil || !found {
		return picture, false, err
	}
	grids := 0
	picture.Grid, found = -1, false
	err = f.items(infos, func(id uint64, kind string, _ []byte) {
		if id == picture.Item && !found {
			found = true
			if kind == "grid" {
				picture.Grid = grids
			}
		}
		if kind == "grid" {
			grids++
		}
	})
	return picture, found, err
}
