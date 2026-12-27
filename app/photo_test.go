package main

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCompositeImage(t *testing.T) {
	img := image.NewRGBA(image.Rect(20, 10, 2020, 1010))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.Gray{128}), image.Point{}, draw.Src)
	c, err := compositeImage(img, []stroke{{points: []Point{{.1, .5}, {.5, .5}, {.9, .5}}}}, 400)
	if err != nil {
		t.Fatal(err)
	}
	out, err := jpeg.Decode(bytes.NewReader(c))
	if err != nil || out.Bounds() != image.Rect(0, 0, 1600, 800) {
		t.Fatal("wrong JPEG dimensions", err)
	}
	at := func(y int) uint8 { return color.GrayModel.Convert(out.At(800, y)).(color.Gray).Y }
	if at(400) > 25 || at(415) < 220 || at(451) < 125 || at(451) > 131 {
		t.Errorf("core %d outline %d photo %d", at(400), at(415), at(451))
	}
	if img.RGBAAt(1020, 510).R != 128 {
		t.Error("modified photo")
	}
	small, err := compositeImage(centerCrop(img), nil, 390)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(small))
	if err != nil || cfg.Width != 1000 || cfg.Height != 500 {
		t.Error("crop or upscaling")
	}
	fit := fitRect(ui.Rect{X: 10, Y: 20, W: 400, H: 800}, img)
	if fit != (ui.Rect{X: 10, Y: 320, W: 400, H: 200}) {
		t.Error("letterboxing", fit)
	}
}

func TestEXIF(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 40, 20))
	draw.Draw(src, image.Rect(0, 0, 20, 20), image.White, image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, nil); err != nil {
		t.Fatal(err)
	}
	// JPEG APP1, little-endian TIFF, IFD0 orientation 6 (90° clockwise).
	marker := []byte{0xff, 0xe1, 0, 34, 'E', 'x', 'i', 'f', 0, 0, 'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 0x12, 1, 3, 0, 1, 0, 0, 0, 6, 0, 0, 0, 0, 0, 0, 0}
	xmp := []byte{0xff, 0xe1, 0, 5, 'X', 'M', 'P'}
	oriented, err := decodePhoto(bytes.Join([][]byte{buf.Bytes()[:2], xmp, marker, buf.Bytes()[2:]}, nil))
	if err != nil || oriented.Bounds() != image.Rect(0, 0, 20, 40) {
		t.Fatal("rotation", err)
	}
	top, _, _, _ := oriented.At(8, 5).RGBA()
	bottom, _, _, _ := oriented.At(8, 35).RGBA()
	if top < 60000 || bottom > 5000 {
		t.Error("incorrect rotation direction")
	}
	buf.Reset()
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	chunk := binary.BigEndian.AppendUint32(nil, uint32(len(marker)-10))
	chunk = append(chunk, "eXIf"...)
	chunk = append(chunk, marker[10:]...)
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(chunk[4:]))
	b := buf.Bytes()
	pic, err := decodePhoto(bytes.Join([][]byte{b[:33], chunk, b[33:]}, nil))
	if err != nil || pic.Bounds() != oriented.Bounds() {
		t.Fatal("PNG eXIf", err)
	}
	riff := append(make([]byte, 12), "EXIF"...)
	riff = binary.LittleEndian.AppendUint32(riff, uint32(len(marker)-4))
	riff = append(riff, marker[4:]...)
	if !bytes.Equal(albumEXIF(riff, "webp"), marker[10:]) {
		t.Fatal("WebP EXIF")
	}
	for i := range riff {
		if orientAlbum(src, albumEXIF(riff[:i], "webp")) != src {
			t.Fatal("applied truncated EXIF")
		}
	}
	if _, err := decodePhoto([]byte("bad")); err == nil {
		t.Fatal("accepted invalid data")
	}
}

func TestTransparentPhoto(t *testing.T) {
	for _, width := range []int{200, 4800} {
		src := image.NewNRGBA(image.Rect(0, 0, width, 128))
		draw.Draw(src, src.Bounds(), image.NewUniform(color.NRGBA{R: 255, A: 0}), image.Point{}, draw.Src)
		draw.Draw(src, image.Rect(width/2, 0, width, 128), image.NewUniform(color.NRGBA{R: 255, A: 128}), image.Point{}, draw.Src)
		var buf bytes.Buffer
		if err := png.Encode(&buf, src); err != nil {
			t.Fatal(err)
		}
		img, err := decodePhoto(buf.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		rgba, ok := img.(*image.RGBA)
		if !ok || rgba.Bounds().Dx() != min(width, 2400) || !rgba.Opaque() {
			t.Fatalf("got %T %v", img, img.Bounds())
		}
		if p := rgba.RGBAAt(0, 0); p != (color.RGBA{A: 255}) {
			t.Error(p)
		}
		if p := rgba.RGBAAt(rgba.Bounds().Dx()-1, 10); p.R < 127 || p.R > 129 || p.G != 0 || p.B != 0 {
			t.Error(p)
		}
		comp, err := compositeImage(img, nil, 390)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := jpeg.Decode(bytes.NewReader(comp))
		if err != nil {
			t.Fatal(err)
		}
		if r, g, b, _ := decoded.At(5, 5).RGBA(); max(r, g, b) > 512 {
			t.Error("JPEG lost black background", r, g, b)
		}
	}
}

func TestPhotoLimits(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	for _, dims := range [][2]uint32{{12001, 1}, {1, 12001}, {8000, 8000}} {
		b := buf.Bytes()
		binary.BigEndian.PutUint32(b[16:], dims[0])
		binary.BigEndian.PutUint32(b[20:], dims[1])
		binary.BigEndian.PutUint32(b[29:], crc32.ChecksumIEEE(b[12:29]))
		if _, err := decodePhoto(b); err == nil || err.Error() != "图片尺寸过大" {
			t.Errorf("dimensions %v: %v", dims, err)
		}
	}
	if _, err := decodePhoto(make([]byte, maxPhotoBytes+1)); err == nil || err.Error() != "图片文件超过 64 MiB" {
		t.Error(err)
	}
	img := image.NewGray(image.Rect(0, 0, 3, 2))
	if fit := fitRect(ui.Rect{W: 391, H: 844}, img); fit != (ui.Rect{Y: 292, W: 391, H: 261}) {
		t.Error(fit)
	}
}

func TestPhotoViewBounds(t *testing.T) {
	box := ui.Rect{X: 10, Y: 20, W: 400, H: 800}
	base := ui.Rect{X: 10, Y: 320, W: 400, H: 200}
	v := photoView{scale: 2, panX: 999, panY: 999}
	if r := zoomedRect(box, base, v); r != (ui.Rect{X: 10, Y: 220, W: 800, H: 400}) {
		t.Fatal(r)
	}
	v = v.transform(box, base, Point{100, 200}, Point{-5000, -5000}, 10)
	if r := zoomedRect(box, base, v); v.scale != 5 || r != (ui.Rect{X: -1590, Y: -180, W: 2000, H: 1000}) {
		t.Fatal(v, r)
	}
	v = v.transform(box, base, Point{}, Point{}, .1)
	if v != (photoView{scale: 1}) || zoomedRect(box, base, v) != base {
		t.Fatal(v)
	}
}

func TestCompositeStrokeZoom(t *testing.T) {
	// On a 1200px export of a 600px fit, 1x -> 10px, 3x -> 3.33px, 5x -> 2px black core.
	img := image.NewRGBA(image.Rect(0, 0, 1200, 240))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	var lines []stroke
	for i, z := range []float32{1, 3, 5} {
		y := float32(40+i*80) / 240
		lines = append(lines, stroke{points: []Point{{.1, y}, {.9, y}}, zoom: z})
	}
	data, err := compositeImage(img, lines, 600)
	if err != nil {
		t.Fatal(err)
	}
	out, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	width := func(center int) int {
		n := 0
		for y := center - 12; y <= center+12; y++ {
			if color.GrayModel.Convert(out.At(600, y)).(color.Gray).Y < 128 {
				n++
			}
		}
		return n
	}
	if !(width(40) > width(120) && width(120) > width(200) && width(200) >= 1) {
		t.Fatal(width(40), width(120), width(200))
	}
}
