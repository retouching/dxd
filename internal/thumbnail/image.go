package thumbnail

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"

	"golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	"golang.org/x/image/webp"

	"github.com/retouching/dxd.moe/internal/metadata"
)

const (
	// side is the longest side of a thumbnail in pixels.
	side = 512
	// middleSide is the longest side of the copy that is made first from a larger image. The precise filter then has less to read.
	middleSide = 4 * side
	// maxMemory is what decoding one image can take in bytes. It fits a photo of 200 megapixels.
	maxMemory = 300 << 20

	jpegQuality = 82
)

// errNoPicture is returned for a file that will never have a thumbnail.
var errNoPicture = errors.New("no picture to show")

// decoder reads one type of image.
type decoder struct {
	config func(io.Reader) (image.Config, error)
	decode func(io.Reader) (image.Image, error)
	// perPixel is the most memory that decode uses for one pixel of 8 bits per color, in bytes.
	perPixel int64
}

// memory returns the most memory that decoding an image takes, in bytes.
func (d *decoder) memory(config image.Config) int64 {
	memory := int64(config.Width) * int64(config.Height) * d.perPixel
	switch config.ColorModel {
	case color.Gray16Model, color.RGBA64Model, color.NRGBA64Model:
		memory *= 2
	}
	return memory
}

// decoderOf returns the decoder of a type of image, or nil when Go has none.
func decoderOf(kind string) *decoder {
	switch kind {
	case "image/jpeg":
		return &decoder{config: jpeg.DecodeConfig, decode: jpeg.Decode} // its memory depends on the file
	case "image/png", "image/vnd.mozilla.apng":
		return &decoder{config: png.DecodeConfig, decode: png.Decode, perPixel: 6} // half of it again for an interlaced image
	case "image/gif":
		return &decoder{config: gif.DecodeConfig, decode: gif.Decode, perPixel: 2}
	case "image/webp":
		return &decoder{config: webp.DecodeConfig, decode: webp.Decode, perPixel: 8}
	case "image/bmp":
		return &decoder{config: bmp.DecodeConfig, decode: bmp.Decode, perPixel: 4}
	}
	return nil
}

// decodeImage returns the first picture of an image, upright and at the size of a thumbnail.
func decodeImage(content *source, kind string) (*image.RGBA, error) {
	decoder := decoderOf(kind)
	if decoder == nil {
		return nil, fmt.Errorf("%w: type %s", errNoPicture, kind)
	}
	open := content.start
	if kind == "image/webp" {
		open = func() (io.Reader, error) { return firstFrame(content) }
	}
	reader, err := open()
	if err != nil {
		return nil, content.cause(err)
	}
	config, err := decoder.config(reader)
	if err != nil {
		return nil, content.cause(err)
	}
	needed := decoder.memory(config)
	if kind == "image/jpeg" {
		if reader, err = open(); err == nil {
			needed, err = jpegMemory(reader)
		}
		if err != nil {
			return nil, content.cause(err)
		}
	}
	if config.Width <= 0 || config.Height <= 0 || needed > maxMemory {
		return nil, fmt.Errorf("%w: %d by %d pixels", errNoPicture, config.Width, config.Height)
	}
	if reader, err = open(); err != nil {
		return nil, content.cause(err)
	}
	picture, err := decoder.decode(reader)
	if err != nil {
		return nil, content.cause(err)
	}
	orientation, err := metadata.Orientation(content, content.size)
	if err != nil {
		return nil, content.cause(err)
	}
	return turn(shrink(picture), orientation), nil
}

// fit returns the size of an image once its longest side is at most this long.
func fit(width, height, longest int) (fitWidth, fitHeight int) {
	if width <= longest && height <= longest {
		return width, height
	}
	if width >= height {
		return longest, max(1, (height*longest+width/2)/width)
	}
	return max(1, (width*longest+height/2)/height), longest
}

// shrink copies an image at the size of a thumbnail. A small image keeps its size.
func shrink(picture image.Image) *image.RGBA {
	bounds := picture.Bounds()
	if width, height := fit(bounds.Dx(), bounds.Dy(), middleSide); width < bounds.Dx() || height < bounds.Dy() {
		middle := image.NewRGBA(image.Rect(0, 0, width, height))
		draw.ApproxBiLinear.Scale(middle, middle.Bounds(), picture, bounds, draw.Src, nil)
		picture, bounds = middle, middle.Bounds()
	}
	width, height := fit(bounds.Dx(), bounds.Dy(), side)
	small := image.NewRGBA(image.Rect(0, 0, width, height))
	if width == bounds.Dx() && height == bounds.Dy() {
		draw.Draw(small, small.Bounds(), picture, bounds.Min, draw.Src)
	} else {
		draw.CatmullRom.Scale(small, small.Bounds(), picture, bounds, draw.Src, nil)
	}
	return small
}

// turn applies an EXIF orientation.
func turn(picture *image.RGBA, orientation uint16) *image.RGBA {
	if orientation == metadata.Upright {
		return picture
	}
	width, height := picture.Rect.Dx(), picture.Rect.Dy()
	right, bottom := width-1, height-1
	// from gives the pixel to copy to a position.
	from := map[uint16]func(x, y int) (int, int){
		2: func(x, y int) (int, int) { return right - x, y },
		3: func(x, y int) (int, int) { return right - x, bottom - y },
		4: func(x, y int) (int, int) { return x, bottom - y },
		5: func(x, y int) (int, int) { return y, x },
		6: func(x, y int) (int, int) { return y, bottom - x },
		7: func(x, y int) (int, int) { return right - y, bottom - x },
		8: func(x, y int) (int, int) { return right - y, x },
	}[orientation]
	if from == nil {
		return picture
	}
	if orientation >= 5 {
		width, height = height, width
	}
	turned := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			turned.SetRGBA(x, y, picture.RGBAAt(from(x, y)))
		}
	}
	return turned
}

// encode writes a thumbnail in JPEG, or in PNG when a part of it is transparent.
func encode(picture *image.RGBA) ([]byte, error) {
	var data bytes.Buffer
	var err error
	if picture.Opaque() {
		err = jpeg.Encode(&data, picture, &jpeg.Options{Quality: jpegQuality})
	} else {
		err = png.Encode(&data, picture)
	}
	return data.Bytes(), err
}
