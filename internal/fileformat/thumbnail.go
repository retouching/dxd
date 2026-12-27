package fileformat

import (
	"bytes"
	"crypto/cipher"
	"fmt"
)

const (
	// MaxThumbnail is the size of the largest thumbnail in bytes.
	MaxThumbnail = 2 << 20

	thumbnailMagic   = "DXT"
	thumbnailVersion = 1
	thumbnailHeader  = 4
	thumbnailInfo    = "dxd/v1/thumbnail"
)

// EncodeThumbnail builds the thumbnail object of a file from an image.
func EncodeThumbnail(id string, key FileKey, image []byte) ([]byte, error) {
	if len(image) > MaxThumbnail {
		return nil, fmt.Errorf("thumbnail has %d bytes, want at most %d", len(image), MaxThumbnail)
	}
	aead, err := thumbnailKey(key)
	if err != nil {
		return nil, err
	}
	object := make([]byte, thumbnailHeader, thumbnailHeader+len(image)+overhead)
	copy(object, thumbnailMagic)
	object[3] = thumbnailVersion
	return aead.Seal(object, nil, image, thumbnailData(object, id)), nil //nolint:gosec // NewGCMWithRandomNonce makes the nonce itself
}

// DecodeThumbnail decrypts and authenticates a thumbnail object.
func DecodeThumbnail(id string, key FileKey, object []byte) ([]byte, error) {
	if len(object) < thumbnailHeader+overhead || string(object[:3]) != thumbnailMagic || object[3] != thumbnailVersion {
		return nil, ErrCorrupt
	}
	aead, err := thumbnailKey(key)
	if err != nil {
		return nil, err
	}
	image, err := aead.Open(nil, nil, object[thumbnailHeader:], thumbnailData(object, id))
	if err != nil {
		return nil, ErrCorrupt
	}
	return image, nil
}

func thumbnailKey(key FileKey) (cipher.AEAD, error) { return derive(key[:], thumbnailInfo) }

func thumbnailData(object []byte, id string) []byte {
	return append(bytes.Clone(object[:thumbnailHeader]), id...)
}
