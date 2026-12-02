package feature_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"golang.org/x/image/bmp"
	"golang.org/x/image/webp"

	"app/database/factories"
	"app/jobs"
	"app/models"
	"app/tests"
)

var (
	red   = color.RGBA{R: 255, A: 255}
	green = color.RGBA{G: 255, A: 255}
	blue  = color.RGBA{B: 255, A: 255}
	white = color.RGBA{R: 255, G: 255, B: 255, A: 255}
)

func TestItStoresASmallJPEGAndRecordsTheDimensions(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	source := encode(t, png.Encode, image.NewRGBA(image.Rect(0, 0, 1200, 2400)))

	photo, thumbnail := generateThumbnail(t, client, source)

	if *photo.ThumbnailPath != photo.ThumbnailDestination() {
		t.Errorf("thumbnail path = %q", *photo.ThumbnailPath)
	}
	assertSize(t, "original", image.Pt(*photo.Width, *photo.Height), image.Pt(1200, 2400))
	assertSize(t, "thumbnail", thumbnail.Bounds().Size(), image.Pt(400, 800))
}

func TestItKeepsSmallImagesAtTheirOwnSize(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())

	_, thumbnail := generateThumbnail(t, client, encode(t, png.Encode, quadrants(60, 40)))

	assertSize(t, "thumbnail", thumbnail.Bounds().Size(), image.Pt(60, 40))
}

func TestItReadsEveryAcceptedFormat(t *testing.T) {
	sources := map[string][]byte{
		"jpeg": encode(t, encodeJPEG, quadrants(60, 40)),
		"png":  encode(t, png.Encode, quadrants(60, 40)),
		"gif":  encode(t, encodeGIF, quadrants(60, 40)),
		"bmp":  encode(t, bmp.Encode, quadrants(60, 40)),
		"webp": readSky(t),
	}

	for format, source := range sources {
		t.Run(format, func(t *testing.T) {
			generateThumbnail(t, tests.New(t, laraveltest.FakeDisk()), source)
		})
	}
}

func TestItTurnsPhotosUpright(t *testing.T) {
	// The stored image is red and green on top, blue and white below...
	orientations := []struct {
		value             uint16
		topLeft, topRight color.RGBA
		sideways          bool
	}{
		{1, red, green, false},
		{2, green, red, false},
		{3, white, blue, false},
		{4, blue, white, false},
		{5, red, blue, true},
		{6, blue, red, true},
		{7, white, green, true},
		{8, green, white, true},
	}

	formats := map[string]func(t *testing.T, orientation uint16) []byte{
		"jpeg": jpegWithOrientation,
		"png":  pngWithOrientation,
	}

	for format, source := range formats {
		for _, orientation := range orientations {
			t.Run(fmt.Sprintf("%s %d", format, orientation.value), func(t *testing.T) {
				client := tests.New(t, laraveltest.FakeDisk())

				photo, thumbnail := generateThumbnail(t, client, source(t, orientation.value))

				size := image.Pt(60, 40)
				if orientation.sideways {
					size = image.Pt(40, 60)
				}
				assertSize(t, "original", image.Pt(*photo.Width, *photo.Height), size)
				assertSize(t, "thumbnail", thumbnail.Bounds().Size(), size)
				assertColor(t, "top left", thumbnail.At(5, 5), orientation.topLeft)
				assertColor(t, "top right", thumbnail.At(size.X-6, 5), orientation.topRight)
			})
		}
	}
}

func TestItTurnsWebPPhotosUpright(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	source := readSky(t)
	stored, err := webp.DecodeConfig(bytes.NewReader(source))
	if err != nil {
		t.Fatal(err)
	}

	photo, _ := generateThumbnail(t, client, webpWithOrientation(source, stored, 6))

	assertSize(t, "original", image.Pt(*photo.Width, *photo.Height), image.Pt(stored.Height, stored.Width))
}

func TestItIgnoresMalformedOrientations(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	source := jpegWithEXIF(t, []byte("MM\x00*\xff\xff\xff\xff"))

	photo, _ := generateThumbnail(t, client, source)

	assertSize(t, "original", image.Pt(*photo.Width, *photo.Height), image.Pt(60, 40))
}

func TestItFailsWhenTheFileIsNotAReadableImage(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	photo := client.Create(factories.Photo)
	putFile(t, client, photo.Path, "definitely not a png")

	client.Attempt(jobs.GeneratePhotoThumbnail{Photo: photo}).AssertFailedWith(image.ErrFormat)
}

func TestItRefusesToDecodeEnormousImages(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	source := encode(t, png.Encode, quadrants(60, 40))
	binary.BigEndian.PutUint32(source[16:], 50_000)
	binary.BigEndian.PutUint32(source[20:], 50_000)
	binary.BigEndian.PutUint32(source[29:], crc32.ChecksumIEEE(source[12:29]))
	photo := client.Create(factories.Photo)
	putFile(t, client, photo.Path, string(source))

	client.Attempt(jobs.GeneratePhotoThumbnail{Photo: photo}).AssertFailed()
}

func TestAPhotoIsMarkedWhenItsThumbnailFails(t *testing.T) {
	client := tests.New(t)
	photo := client.Create(factories.Photo)

	job := jobs.GeneratePhotoThumbnail{Photo: photo}
	if err := job.Failed(client.Context(), errors.New("unreadable")); err != nil {
		t.Fatal(err)
	}

	photo = findPhoto(t, client, photo.ID)
	if !photo.ThumbnailFailed || photo.ThumbnailPath != nil {
		t.Errorf("thumbnail failed = %v, path = %v", photo.ThumbnailFailed, photo.ThumbnailPath)
	}
}

func generateThumbnail(t *testing.T, client *laraveltest.Client, source []byte) (models.Photo, image.Image) {
	t.Helper()

	photo := client.Create(factories.Photo)
	putFile(t, client, photo.Path, string(source))

	client.Attempt(jobs.GeneratePhotoThumbnail{Photo: photo}).AssertSucceeded()

	contents, err := storage.Get(client.Context(), photo.ThumbnailDestination())
	if err != nil {
		t.Fatal(err)
	}

	thumbnail, err := jpeg.Decode(bytes.NewReader(contents))
	if err != nil {
		t.Fatal(err)
	}

	return findPhoto(t, client, photo.ID), thumbnail
}

func findPhoto(t *testing.T, client *laraveltest.Client, id int64) models.Photo {
	t.Helper()

	photo, err := model.Find[models.Photo](client.Context(), id)
	if err != nil {
		t.Fatal(err)
	}

	return photo
}

func quadrants(width, height int) *image.RGBA {
	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	middle := image.Pt(width/2, height/2)

	for corner, fill := range map[image.Point]color.RGBA{
		image.Pt(0, 0):          red,
		image.Pt(width, 0):      green,
		image.Pt(0, height):     blue,
		image.Pt(width, height): white,
	} {
		draw.Draw(picture, image.Rectangle{Min: corner, Max: middle}.Canon(), image.NewUniform(fill), image.Point{}, draw.Src)
	}

	return picture
}

func encode(t *testing.T, encoder func(io.Writer, image.Image) error, picture image.Image) []byte {
	t.Helper()

	var encoded bytes.Buffer
	if err := encoder(&encoded, picture); err != nil {
		t.Fatal(err)
	}

	return encoded.Bytes()
}

func encodeJPEG(w io.Writer, picture image.Image) error {
	return jpeg.Encode(w, picture, &jpeg.Options{Quality: 95})
}

func encodeGIF(w io.Writer, picture image.Image) error {
	return gif.Encode(w, picture, nil)
}

func jpegWithOrientation(t *testing.T, orientation uint16) []byte {
	return jpegWithEXIF(t, exif(binary.BigEndian, "MM", orientation))
}

func jpegWithEXIF(t *testing.T, tiff []byte) []byte {
	source := encode(t, encodeJPEG, quadrants(60, 40))
	payload := append([]byte("Exif\x00\x00"), tiff...)
	segment := binary.BigEndian.AppendUint16([]byte{0xff, 0xe1}, uint16(len(payload)+2))

	return bytes.Join([][]byte{source[:2], segment, payload, source[2:]}, nil)
}

func pngWithOrientation(t *testing.T, orientation uint16) []byte {
	const headerEnd = 33

	source := encode(t, png.Encode, quadrants(60, 40))
	tiff := exif(binary.LittleEndian, "II", orientation)
	body := append([]byte("eXIf"), tiff...)
	chunk := append(binary.BigEndian.AppendUint32(nil, uint32(len(tiff))), body...)
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(body))

	return bytes.Join([][]byte{source[:headerEnd], chunk, source[headerEnd:]}, nil)
}

func readSky(t *testing.T) []byte {
	t.Helper()

	source, err := os.ReadFile("../../resources/images/sky.webp")
	if err != nil {
		t.Fatal(err)
	}

	return source
}

func webpWithOrientation(source []byte, size image.Config, orientation uint16) []byte {
	const hasEXIF = 0x08

	header := []byte{hasEXIF, 0, 0, 0}
	for _, side := range []int{size.Width - 1, size.Height - 1} {
		header = append(header, byte(side), byte(side>>8), byte(side>>16))
	}

	chunks := []byte("WEBP")
	chunks = append(chunks, webpChunk("VP8X", header)...)
	chunks = append(chunks, webpImageChunk(source)...)
	chunks = append(chunks, webpChunk("EXIF", exif(binary.LittleEndian, "II", orientation))...)

	return webpChunk("RIFF", chunks)
}

func webpImageChunk(source []byte) []byte {
	for chunks := source[12:]; ; {
		size := int(binary.LittleEndian.Uint32(chunks[4:]))
		if name := string(chunks[:4]); name == "VP8 " || name == "VP8L" {
			return webpChunk(name, chunks[8:8+size])
		}
		chunks = chunks[8+size+size%2:]
	}
}

func webpChunk(name string, body []byte) []byte {
	chunk := binary.LittleEndian.AppendUint32([]byte(name), uint32(len(body)))
	chunk = append(chunk, body...)

	return append(chunk, make([]byte, len(body)%2)...)
}

// exif builds a TIFF header and a directory whose only entry is the orientation.
func exif(order binary.AppendByteOrder, mark string, orientation uint16) []byte {
	tiff := order.AppendUint16([]byte(mark), 42)
	tiff = order.AppendUint32(tiff, 8)
	tiff = order.AppendUint16(tiff, 1)
	tiff = order.AppendUint16(tiff, 0x0112)
	tiff = order.AppendUint16(tiff, 3)
	tiff = order.AppendUint32(tiff, 1)
	tiff = order.AppendUint16(tiff, orientation)

	return append(tiff, 0, 0, 0, 0, 0, 0)
}

func assertSize(t *testing.T, name string, got, want image.Point) {
	t.Helper()

	if got != want {
		t.Errorf("%s size = %v, want %v", name, got, want)
	}
}

func assertColor(t *testing.T, name string, got color.Color, want color.RGBA) {
	t.Helper()

	r, g, b, _ := got.RGBA()
	for i, channel := range []uint32{r, g, b} {
		wanted := []uint8{want.R, want.G, want.B}[i]
		if difference := int(channel>>8) - int(wanted); difference > 40 || difference < -40 {
			t.Errorf("%s = %v, want about %v", name, got, want)
			return
		}
	}
}
