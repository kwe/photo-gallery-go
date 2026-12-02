package jobs

import (
	"bytes"
	"encoding/binary"
	"image"
)

// orientation is the EXIF value, from 1 to 8, that says how to turn a stored image upright.
type orientation int

const (
	upright        orientation = 1
	orientationTag             = 0x0112
)

func (o orientation) swapsSides() bool {
	return o >= 5
}

func (o orientation) apply(stored *image.RGBA) *image.RGBA {
	if o == upright {
		return stored
	}

	right, bottom := stored.Bounds().Dx()-1, stored.Bounds().Dy()-1

	bounds := stored.Bounds()
	if o.swapsSides() {
		bounds = image.Rect(0, 0, bounds.Dy(), bounds.Dx())
	}

	turned := image.NewRGBA(bounds)
	for y := range bounds.Dy() {
		for x := range bounds.Dx() {
			var from image.Point

			switch o {
			case 2:
				from = image.Pt(right-x, y)
			case 3:
				from = image.Pt(right-x, bottom-y)
			case 4:
				from = image.Pt(x, bottom-y)
			case 5:
				from = image.Pt(y, x)
			case 6:
				from = image.Pt(y, bottom-x)
			case 7:
				from = image.Pt(right-y, bottom-x)
			case 8:
				from = image.Pt(right-y, x)
			}

			turned.SetRGBA(x, y, stored.RGBAAt(from.X, from.Y))
		}
	}

	return turned
}

// readOrientation returns upright when the image has no EXIF data, or its EXIF data is malformed.
func readOrientation(source []byte) orientation {
	tiff := exifData(source)
	if len(tiff) < 8 {
		return upright
	}

	var order binary.ByteOrder
	switch string(tiff[:4]) {
	case "II*\x00":
		order = binary.LittleEndian
	case "MM\x00*":
		order = binary.BigEndian
	default:
		return upright
	}

	directory := int(order.Uint32(tiff[4:]))
	if directory+2 > len(tiff) {
		return upright
	}

	entries := tiff[directory+2:]
	for range order.Uint16(tiff[directory:]) {
		if len(entries) < 12 {
			return upright
		}

		if order.Uint16(entries) == orientationTag {
			if value := orientation(order.Uint16(entries[8:])); value >= 1 && value <= 8 {
				return value
			}

			return upright
		}

		entries = entries[12:]
	}

	return upright
}

func exifData(source []byte) []byte {
	switch {
	case bytes.HasPrefix(source, []byte("\xff\xd8")):
		return jpegEXIF(source[2:])
	case bytes.HasPrefix(source, []byte("\x89PNG\r\n\x1a\n")):
		return pngEXIF(source[8:])
	case len(source) >= 12 && string(source[:4]) == "RIFF" && string(source[8:12]) == "WEBP":
		return webpEXIF(source[12:])
	default:
		return nil
	}
}

func jpegEXIF(segments []byte) []byte {
	const app1, startOfScan = 0xe1, 0xda

	for len(segments) >= 4 && segments[0] == 0xff {
		marker := segments[1]
		if marker == 0xff {
			segments = segments[1:]
			continue
		}

		end := 2 + int(binary.BigEndian.Uint16(segments[2:]))
		if marker == startOfScan || end < 4 || end > len(segments) {
			return nil
		}

		if exif, found := bytes.CutPrefix(segments[4:end], []byte("Exif\x00\x00")); found && marker == app1 {
			return exif
		}

		segments = segments[end:]
	}

	return nil
}

func pngEXIF(chunks []byte) []byte {
	for len(chunks) >= 12 {
		end := 8 + int(binary.BigEndian.Uint32(chunks))
		if end+4 > len(chunks) {
			return nil
		}

		if string(chunks[4:8]) == "eXIf" {
			return chunks[8:end]
		}

		chunks = chunks[end+4:]
	}

	return nil
}

func webpEXIF(chunks []byte) []byte {
	for len(chunks) >= 8 {
		size := int(binary.LittleEndian.Uint32(chunks[4:]))
		end := 8 + size
		if end > len(chunks) {
			return nil
		}

		if string(chunks[:4]) == "EXIF" {
			return bytes.TrimPrefix(chunks[8:end], []byte("Exif\x00\x00"))
		}

		chunks = chunks[min(end+size%2, len(chunks)):]
	}

	return nil
}
