package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"os"
	"sync"

	"github.com/disintegration/imaging"
	"github.com/egoist/mygo/ui"
	"github.com/fogleman/gg"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

//go:embed resources/menu.jpg
var menuJPEG []byte

type photo struct {
	img    image.Image
	bitmap *ui.Bitmap
}

func newPhoto(img image.Image) *photo { return &photo{img, ui.NewBitmap(img)} }

var sample = sync.OnceValue(func() *photo {
	img, err := jpeg.Decode(bytes.NewReader(menuJPEG))
	if err != nil {
		panic(err)
	}
	return newPhoto(img)
})

const maxPhotoBytes = 64 << 20
const maxPhotoEdge = 2400

func decodePhoto(data []byte) (image.Image, error) {
	if len(data) > maxPhotoBytes {
		return nil, errors.New("图片文件超过 64 MiB")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 12000 || cfg.Height > 12000 || cfg.Width*cfg.Height > 50_000_000 {
		return nil, errors.New("图片尺寸过大")
	}
	var tiff []byte
	switch format {
	case "jpeg":
		tiff = jpegEXIF(data)
	case "png", "webp":
		tiff = albumEXIF(data, format)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	// Compact before rotating. Never retain the full camera buffer in a photo
	// or allocate a second full-resolution bitmap to apply orientation.
	img = compactPhoto(img)
	oriented := orientAlbum(img, tiff)
	if oriented != img {
		return compactPhoto(oriented), nil
	}
	return img, nil
}

func compactPhoto(src image.Image) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if long := max(w, h); long > maxPhotoEdge {
		w = max(1, (w*maxPhotoEdge+long/2)/long)
		h = max(1, (h*maxPhotoEdge+long/2)/long)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.Black, image.Point{}, draw.Src)
	if w == b.Dx() && h == b.Dy() {
		draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Over)
	} else {
		// This scaler does not allocate a full-width intermediate raster.
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	}
	return dst
}

// APP1 is shared by EXIF and XMP. Inspect every segment before scan data.
func jpegEXIF(data []byte) []byte {
	if !bytes.HasPrefix(data, []byte{0xff, 0xd8}) {
		return nil
	}
	data = data[2:]
	for len(data) >= 4 && data[0] == 0xff {
		for len(data) > 0 && data[0] == 0xff {
			data = data[1:]
		}
		if len(data) < 3 || data[0] == 0xda || data[0] == 0xd9 {
			break
		}
		marker := data[0]
		data = data[1:]
		n := int(binary.BigEndian.Uint16(data))
		if n < 2 || n > len(data) {
			break
		}
		if marker == 0xe1 && bytes.HasPrefix(data[2:n], []byte("Exif\x00\x00")) {
			return data[8:n]
		}
		data = data[n:]
	}
	return nil
}

// PNG and WebP carry the orientation in eXIf and EXIF chunks.
func albumEXIF(data []byte, format string) []byte {
	if len(data) < 12 {
		return nil
	}
	if format == "png" {
		data = data[8:]
	} else {
		data = data[12:]
	}
	for len(data) >= 8 {
		var size, span int
		var exif bool
		if format == "png" {
			size = int(binary.BigEndian.Uint32(data))
			span = 12 + size // includes CRC
			exif = string(data[4:8]) == "eXIf"
		} else {
			size = int(binary.LittleEndian.Uint32(data[4:]))
			span = 8 + size + size%2 // RIFF is word-aligned
			exif = string(data[:4]) == "EXIF"
		}
		if size < 0 || span < 8 || span > len(data) || size > len(data)-8 {
			return nil
		}
		if exif {
			return bytes.TrimPrefix(data[8:8+size], []byte("Exif\x00\x00"))
		}
		data = data[span:]
	}
	return nil
}

func orientAlbum(img image.Image, tiff []byte) image.Image {
	if len(tiff) < 8 {
		return img
	}
	var order binary.ByteOrder
	switch string(tiff[:4]) {
	case "II*\x00":
		order = binary.LittleEndian
	case "MM\x00*":
		order = binary.BigEndian
	default:
		return img
	}
	offset := order.Uint32(tiff[4:])
	if offset > uint32(len(tiff)-2) {
		return img
	}
	count := int(order.Uint16(tiff[offset:]))
	fields := tiff[offset+2:]
	for i := range min(count, len(fields)/12) {
		entry := fields[12*i:]
		if order.Uint16(entry) != 0x112 || order.Uint16(entry[2:]) != 3 || order.Uint32(entry[4:]) != 1 {
			continue
		}
		switch order.Uint16(entry[8:]) {
		case 2:
			return imaging.FlipH(img)
		case 3:
			return imaging.Rotate180(img)
		case 4:
			return imaging.FlipV(img)
		case 5:
			return imaging.Transpose(img)
		case 6:
			return imaging.Rotate270(img)
		case 7:
			return imaging.Transverse(img)
		case 8:
			return imaging.Rotate90(img)
		}
	}
	return img
}

func readPhoto(path string, temporary bool) (image.Image, error) {
	if temporary {
		defer os.Remove(path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxPhotoBytes+1))
	if err != nil {
		return nil, err
	}
	return decodePhoto(b)
}

func centerCrop(img image.Image) image.Image {
	b := img.Bounds()
	return imaging.CropCenter(img, max(1, b.Dx()/2), max(1, b.Dy()/2))
}

// A point is a fraction of the fitted photograph, excluding letterboxing.
type Point struct{ X, Y float32 }
type stroke []Point

// Both renderers follow the same quadratic midpoint curve with round ends.
func (line stroke) curve(quad func(Point, Point), end func(Point)) {
	for i := 1; i < len(line); i++ {
		a, b := line[i-1], line[i]
		quad(a, Point{(a.X + b.X) / 2, (a.Y + b.Y) / 2})
	}
	end(line[len(line)-1])
}

type composite struct {
	data          []byte
	width, height int
	thumb         *ui.Bitmap
}

func (c composite) info() string {
	return fmt.Sprintf("%d×%d · %d KB", c.width, c.height, (len(c.data)+1023)/1024)
}

func compositeImage(img image.Image, lines []stroke, viewWidth float32) (composite, error) {
	b := img.Bounds()
	if b.Empty() || viewWidth <= 0 {
		return composite{}, errors.New("无效图片尺寸")
	}
	w, h := b.Dx(), b.Dy()
	if max(w, h) > 1600 {
		side := max(w, h)
		w, h = max(1, (w*1600+side/2)/side), max(1, (h*1600+side/2)/side)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.Black, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
	dc := gg.NewContextForRGBA(dst)
	dc.SetLineCapRound()
	dc.SetLineJoinRound()
	scale := float64(w) / float64(viewWidth)
	xy := func(pt Point) (float64, float64) { return float64(pt.X) * float64(w), float64(pt.Y) * float64(h) }
	for _, line := range lines {
		if len(line) < 2 {
			continue
		}
		dc.MoveTo(xy(line[0]))
		line.curve(func(a, b Point) {
			x, y := xy(a)
			u, v := xy(b)
			dc.QuadraticTo(x, y, u, v)
		}, func(p Point) { dc.LineTo(xy(p)) })
		dc.SetColor(color.NRGBA{255, 255, 255, 235})
		dc.SetLineWidth(10 * scale)
		dc.StrokePreserve()
		dc.SetRGB255(10, 10, 10)
		dc.SetLineWidth(5 * scale)
		dc.Stroke()
	}
	gray := image.NewGray(image.Rect(0, 0, max(1, 160*w/max(w, h)), max(1, 160*h/max(w, h))))
	draw.ApproxBiLinear.Scale(gray, gray.Bounds(), dst, dst.Bounds(), draw.Src, nil)
	var buf bytes.Buffer
	err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 85})
	return composite{buf.Bytes(), w, h, ui.NewBitmap(gray)}, err
}
