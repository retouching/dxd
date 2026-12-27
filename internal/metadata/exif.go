package metadata

import "encoding/binary"

const (
	exifHeader     = "Exif\x00\x00"
	orientationTag = 0x0112
	shortType      = 3
	smallTIFFSize  = 26
)

// orientation reads how to turn an image, from 1 to 8, in the TIFF data of its EXIF. 1 is an image that stays as it is.
func (f *file) orientation(from, to int64) (uint16, error) {
	header := make([]byte, 8)
	if to-from < smallTIFFSize {
		return 1, nil
	}
	if err := f.read(header, from); err != nil {
		return 0, err
	}
	var order binary.ByteOrder = binary.BigEndian
	if string(header[:2]) == "II" {
		order = binary.LittleEndian
	}
	if order.Uint16(header[2:]) != 42 {
		return 1, nil
	}
	table := from + int64(order.Uint32(header[4:]))
	if table > to-2 {
		return 1, nil
	}
	if err := f.read(header[:2], table); err != nil {
		return 0, err
	}
	entry := make([]byte, 12)
	for i := range int64(order.Uint16(header)) {
		offset := table + 2 + i*12
		if offset > to-12 {
			break
		}
		if err := f.read(entry, offset); err != nil {
			return 0, err
		}
		if order.Uint16(entry) == orientationTag && order.Uint16(entry[2:]) == shortType {
			if value := order.Uint16(entry[8:]); value >= 1 && value <= 8 {
				return value, nil
			}
		}
	}
	return 1, nil
}

// cleanEXIF replaces an EXIF by the orientation alone, with or without the name before its TIFF data.
// It returns false when nothing is left of it.
func (f *file) cleanEXIF(from, to int64) (kept bool, err error) {
	start := from
	if named, err := f.has(exifHeader, from); err != nil {
		return false, err
	} else if named {
		start += int64(len(exifHeader))
	}
	if start > to {
		return false, errMalformed
	}
	return f.cleanTIFF(start, to)
}

// cleanTIFF replaces the TIFF data of an EXIF by the orientation alone. It returns false when nothing is left of it.
func (f *file) cleanTIFF(from, to int64) (kept bool, err error) {
	value, err := f.orientation(from, to)
	if err != nil {
		return false, err
	}
	if err := f.zero(from, to); err != nil || value == 1 {
		return false, err
	}
	return true, f.write(smallTIFF(value), from)
}

// smallTIFF returns the smallest TIFF data that turns an image.
func smallTIFF(orientation uint16) []byte {
	data := append(make([]byte, 0, smallTIFFSize), "MM\x00*\x00\x00\x00\x08"...)
	data = binary.BigEndian.AppendUint16(data, 1) // number of entries
	data = binary.BigEndian.AppendUint16(data, orientationTag)
	data = binary.BigEndian.AppendUint16(data, shortType)
	data = binary.BigEndian.AppendUint32(data, 1) // number of values
	data = binary.BigEndian.AppendUint16(data, orientation)
	return append(data, 0, 0, 0, 0, 0, 0) // end of the value, then no other table
}
