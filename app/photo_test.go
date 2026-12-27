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
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func ellipse(cx, cy, rx, ry, cut float64) stroke {
	line := stroke{zoom: 1}
	for i := range 65 {
		angle := cut + (2*math.Pi-2*cut)*float64(i)/64
		line.points = append(line.points, Point{float32(cx + rx*math.Cos(angle)), float32(cy + ry*math.Sin(angle))})
	}
	return line
}

func TestSelectionContours(t *testing.T) {
	bounds := image.Rect(0, 0, 800, 800)
	one := func(lines ...stroke) contour {
		t.Helper()
		loops := selectionContours(bounds, lines, 400)
		if len(loops) != 1 || len(loops[0].points) < 3 {
			t.Fatalf("want one outer boundary, got %d", len(loops))
		}
		return loops[0]
	}
	for _, cut := range []float64{0, math.Asin(15.0 / 120)} {
		// A tall column and a C with a 30 DIP gap, wider than the brush.
		column := ellipse(.5, .5, .14, .3, cut)
		if !column.isClosed(400, 400) {
			t.Fatal("did not close column", cut)
		}
		loop := one(column)
		if !loop.contains(Point{.5, .5}) || !loop.contains(Point{.64, .5}) || loop.contains(Point{.7, .5}) {
			t.Fatal("column coverage", cut)
		}
	}
	if ellipse(.5, .5, .05, .05, 0).isClosed(400, 400) || ellipse(.5, .5, .2, .2, 1).isClosed(400, 400) {
		t.Fatal("closed a small or wide-open stroke")
	}
	if !ellipse(.5, .5, .05, .05, 0).isClosed(400, 400*3) {
		t.Fatal("area must include fit height")
	}
	// A 60 DIP gap exceeds the fixed threshold but fits the length rule.
	if !ellipse(.5, .5, .3, .3, math.Asin(30.0/120)).isClosed(400, 400) {
		t.Fatal("ignored relative closure threshold")
	}
	short := stroke{points: []Point{{.5, .5}, {.515625, .5}}}
	if len(selectionContours(bounds, []stroke{short}, 256)) != 0 {
		t.Fatal("4 DIP stub entered mask")
	}
	short.zoom = 2
	if short.length(256, 256) != 8 || len(selectionContours(bounds, []stroke{short}, 256)) != 1 {
		t.Fatal("8 DIP stroke discarded at 2x")
	}
	smear := stroke{points: []Point{{.25, .5}, {.75, .5}}, zoom: 1}
	for _, z := range []float32{1, 2} {
		smear.zoom = z
		loop := one(smear)
		r := float32(12) / 400 / z
		if loop.zoom != z || !loop.contains(Point{.5, .5 + .9*r}) || loop.contains(Point{.5, .5 + 1.1*r}) ||
			!loop.contains(Point{.25 - .9*r, .5}) || loop.contains(Point{.25 - .9*r, .5 + .9*r}) {
			t.Fatalf("wrong band width or round cap at %.0fx", z)
		}
	}
	// A loop with a tail cannot close by endpoint distance. Only the
	// exterior flood can remove its trapped, unpainted background.
	nine := ellipse(.5, .35, .18, .18, 0)
	nine.points = append(nine.points, Point{.68, .9})
	merged := one(nine, smear)
	if nine.isClosed(400, 400) || !merged.contains(Point{.5, .35}) || merged.zoom != 2 {
		t.Fatal("hole or wrong zoom on merged strokes")
	}
}

func TestSelectionEdgesAndSaddles(t *testing.T) {
	// A diagonal contact must stay connected with no repeated vertex.
	mask := image.NewRGBA(image.Rect(0, 0, 2, 2))
	mask.Set(0, 0, color.White)
	mask.Set(1, 1, color.White)
	loops := traceContours(fillEnclosed(mask), 2, 2)
	if len(loops) != 1 {
		t.Fatal("split saddle", len(loops))
	}
	seen := map[Point]bool{}
	for _, pt := range loops[0].points {
		if seen[pt] || pt.X < 0 || pt.X > 1 || pt.Y < 0 || pt.Y > 1 {
			t.Fatal(pt)
		}
		seen[pt] = true
	}
	for _, size := range []int{100, 400, 2000} {
		lines := []stroke{{points: []Point{{0, 0}, {1, 0}}, zoom: 3}}
		loops := selectionContours(image.Rect(0, 0, size, size/2), lines, 400)
		if len(loops) != 1 || loops[0].zoom != 3 || !loops[0].contains(Point{.5, .01}) {
			t.Fatal("edge stroke", size)
		}
	}
}

func TestCompositeImage(t *testing.T) {
	img := image.NewRGBA(image.Rect(20, 10, 2020, 1010))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.Gray{128}), image.Point{}, draw.Src)
	lines := []stroke{ellipse(.22, .5, .1, .27, 0), {points: []Point{{.45, .5}, {.9, .5}}}}
	c, err := compositeImage(img, lines, 400)
	if err != nil {
		t.Fatal(err)
	}
	out, err := jpeg.Decode(bytes.NewReader(c))
	if err != nil || out.Bounds() != image.Rect(0, 0, 1280, 640) {
		t.Fatal("wrong JPEG dimensions", err)
	}
	at := func(x, y int) uint8 { return color.GrayModel.Convert(out.At(x, y)).(color.Gray).Y }
	for _, p := range []image.Point{{282, 320}, {282, 180}, {800, 320}, {900, 330}, {800, 400}} {
		if got := at(p.X, p.Y); got != 128 {
			t.Errorf("tinted photo at %v: %d", p, got)
		}
	}
	for _, edge := range []image.Point{{282, 110}, {800, 282}, {800, 358}} {
		if at(edge.X, edge.Y) > 30 || at(edge.X, edge.Y-12) < 215 || at(edge.X, edge.Y+12) < 215 {
			t.Errorf("missing core or halo at %v: %d %d %d", edge, at(edge.X, edge.Y), at(edge.X, edge.Y-12), at(edge.X, edge.Y+12))
		}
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
	// At a 600 DIP fit, each 1x edge has a 10px core, 2x has 5px.
	img := image.NewRGBA(image.Rect(0, 0, 1200, 320))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	var lines []stroke
	for i, z := range []float32{1, 2, 3, 5} {
		y := float32(40+i*80) / 320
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
		for y := center - 36; y < center; y++ {
			if color.GrayModel.Convert(out.At(600, y)).(color.Gray).Y < 128 {
				n++
			}
		}
		return n
	}
	for i, want := range []int{10, 5, 3, 2} {
		if got := width(40 + 80*i); got < want-1 || got > want+1 {
			t.Errorf("core %d: got %dpx, want about %dpx", i, got, want)
		}
	}
}

func TestSelectionContourResizeInvariance(t *testing.T) {
	b := image.Rect(0, 0, 1200, 1600)
	// A smear stroke and a near-closed loop recorded at portrait fitW=360.
	lines := []stroke{
		{points: []Point{{.15, .20}, {.85, .20}}, zoom: 1, fitW: 360},
		{points: []Point{{.25, .45}, {.75, .45}, {.75, .65}, {.25, .65}, {.25, .52}}, zoom: 1, fitW: 360},
	}
	portrait := selectionContours(b, lines, 360)
	resized := selectionContours(b, lines, 720)
	if len(portrait) != 2 || len(resized) != len(portrait) {
		t.Fatalf("contours: portrait=%d resized=%d, want 2 each", len(portrait), len(resized))
	}
	for i := range portrait {
		if len(portrait[i].points) != len(resized[i].points) {
			t.Fatalf("loop %d vertex count changed after resize: %d vs %d", i, len(portrait[i].points), len(resized[i].points))
		}
	}
	img := image.NewRGBA(b)
	draw.Draw(img, b, image.White, image.Point{}, draw.Src)
	jpgA, err := compositeImage(img, lines, 360)
	if err != nil {
		t.Fatal(err)
	}
	jpgB, err := compositeImage(img, lines, 720)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(jpgA, jpgB) {
		t.Fatal("exported composite JPEG changed when baseFitWidth changed after stroke capture")
	}
}
