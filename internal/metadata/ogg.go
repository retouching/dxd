package metadata

import (
	"bytes"
	"encoding/binary"
)

const (
	oggHeader   = 27
	oggFirst    = 0x02 // flag of the first page of a stream
	oggSum      = 22   // position of the sum
	maxOggPages = 4096 // for the comments
)

// oggFormats gives what comes before the comments in the second packet of a stream, from the start of its first packet.
func oggFormats() map[string]int64 {
	return map[string]int64{"OpusHead": 8, "\x01vorbis": 7, "\x80theora": 7, "\x7fFLAC": 4, "Speex   ": 0}
}

// oggStream is a sound or a video of an Ogg file.
type oggStream struct {
	packet   int     // number of the current packet
	comments []span  // where the second packet is
	pages    []int64 // which pages have it
	before   int64   // bytes before the comments
	vorbis   bool
}

// cleanOgg cleans the comments of each stream, which are its second packet. This packet can be on several pages, with others.
// It reads the header of every page, because a file can have other streams after the end of the first ones.
func cleanOgg(f *file) error {
	streams := map[uint32]*oggStream{} // those whose comments are still to clean
	for offset := int64(0); offset < f.size; {
		header := make([]byte, oggHeader)
		if err := f.read(header, offset); err != nil {
			return err
		}
		if !bytes.HasPrefix(header, []byte("OggS")) {
			return errMalformed
		}
		sizes := make([]byte, header[oggHeader-1])
		if err := f.read(sizes, offset+oggHeader); err != nil {
			return err
		}
		content := offset + oggHeader + int64(len(sizes))
		serial := binary.LittleEndian.Uint32(header[14:])
		if header[5]&oggFirst != 0 {
			known, err := f.oggStream(content)
			if err != nil {
				return err
			}
			delete(streams, serial)
			if known != nil {
				streams[serial] = known
			}
		}
		if stream := streams[serial]; stream != nil {
			if err := stream.add(offset, content, sizes); err != nil {
				return err
			}
			if stream.packet >= 2 {
				if err := f.cleanStream(stream); err != nil {
					return err
				}
				delete(streams, serial)
			}
		}
		offset = content
		for _, size := range sizes {
			offset += int64(size)
		}
	}
	return nil
}

// oggStream reads the format of a stream from its first packet. It returns nil for one without known comments.
func (f *file) oggStream(packet int64) (*oggStream, error) {
	for name, before := range oggFormats() {
		if found, err := f.has(name, packet); err != nil {
			return nil, err
		} else if found {
			return &oggStream{before: before, vorbis: name == "\x01vorbis"}, nil
		}
	}
	return nil, nil
}

// add notes which parts of a page have the comments.
func (s *oggStream) add(page, content int64, sizes []byte) error {
	from := content
	for _, size := range sizes { // a part under 255 bytes ends its packet
		content += int64(size)
		if size == 255 {
			continue
		}
		if err := s.note(page, from, content); err != nil {
			return err
		}
		from = content
		s.packet++
	}
	return s.note(page, from, content)
}

func (s *oggStream) note(page, from, to int64) error {
	if s.packet != 1 || from == to {
		return nil
	}
	if len(s.pages) == maxOggPages {
		return errMalformed
	}
	s.comments = append(s.comments, span{from, to})
	if len(s.pages) == 0 || s.pages[len(s.pages)-1] != page {
		s.pages = append(s.pages, page)
	}
	return nil
}

func (f *file) cleanStream(s *oggStream) error {
	err := f.inside(s.comments, func(inner *file) error {
		end, err := inner.cleanComments(s.before, inner.size)
		if err != nil || !s.vorbis || end == inner.size {
			return err
		}
		return inner.write([]byte{1}, end) // the comments of Vorbis end with a bit
	})
	if err != nil {
		return err
	}
	for _, page := range s.pages {
		if err := f.sumPage(page); err != nil {
			return err
		}
	}
	return nil
}

// sumPage writes the sum of a page after a change.
func (f *file) sumPage(offset int64) error {
	header := make([]byte, oggHeader)
	if err := f.read(header, offset); err != nil {
		return err
	}
	sizes := make([]byte, header[oggHeader-1])
	if err := f.read(sizes, offset+oggHeader); err != nil {
		return err
	}
	length := oggHeader + len(sizes)
	for _, size := range sizes {
		length += int(size)
	}
	page := make([]byte, length)
	if err := f.read(page, offset); err != nil {
		return err
	}
	clear(page[oggSum : oggSum+4])
	return f.write(binary.LittleEndian.AppendUint32(nil, oggChecksum(page)), offset+oggSum)
}

// oggChecksum is a CRC-32 whose bits are in the other order than the one of hash/crc32.
func oggChecksum(page []byte) uint32 {
	var sum uint32
	for _, value := range page {
		sum ^= uint32(value) << 24
		for range 8 {
			if sum&(1<<31) != 0 {
				sum = sum<<1 ^ 0x04c11db7
			} else {
				sum <<= 1
			}
		}
	}
	return sum
}
