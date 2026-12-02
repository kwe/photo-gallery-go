package jobs

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	thumbnailSize    = 800
	thumbnailQuality = 82

	// A small file can claim enormous dimensions, and decoding it would exhaust the worker's memory...
	maxPixels = 128 << 20
)

type thumbnail struct {
	jpeg []byte

	// The dimensions of the upright original...
	width, height int
}

func renderThumbnail(source []byte) (thumbnail, error) {
	config, _, err := image.DecodeConfig(bytes.NewReader(source))
	if err != nil {
		return thumbnail{}, fmt.Errorf("read image dimensions: %w", err)
	}
	if int64(config.Width)*int64(config.Height) > maxPixels {
		return thumbnail{}, fmt.Errorf("image is too large to decode: %d × %d pixels", config.Width, config.Height)
	}

	original, _, err := image.Decode(bytes.NewReader(source))
	if err != nil {
		return thumbnail{}, fmt.Errorf("decode image: %w", err)
	}

	orientation := readOrientation(source)

	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, orientation.apply(shrink(original)), &jpeg.Options{Quality: thumbnailQuality}); err != nil {
		return thumbnail{}, fmt.Errorf("encode thumbnail: %w", err)
	}

	width, height := original.Bounds().Dx(), original.Bounds().Dy()
	if orientation.swapsSides() {
		width, height = height, width
	}

	return thumbnail{jpeg: encoded.Bytes(), width: width, height: height}, nil
}

// shrink fits the image within the thumbnail size, on white because JPEG has no transparency.
func shrink(original image.Image) *image.RGBA {
	width, height := original.Bounds().Dx(), original.Bounds().Dy()

	if longest := max(width, height); longest > thumbnailSize {
		width = max(1, (width*thumbnailSize+longest/2)/longest)
		height = max(1, (height*thumbnailSize+longest/2)/longest)
	}

	small := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(small, small.Bounds(), image.White, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(small, small.Bounds(), original, original.Bounds(), draw.Over, nil)

	return small
}
