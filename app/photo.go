package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"math"
	"os"
	"sync"

	"github.com/disintegration/imaging"
	"github.com/egoist/mygo/ui"
	"github.com/fogleman/gg"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

var (
	errPhotoSize         = errors.New("图片文件超过 64 MiB")
	errPhotoDimensions   = errors.New("图片尺寸过大")
	errInvalidDimensions = errors.New("无效图片尺寸")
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
		return nil, errPhotoSize
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 12000 || cfg.Height > 12000 || cfg.Width*cfg.Height > 50_000_000 {
		return nil, errPhotoDimensions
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

const (
	brushWidthDIP      = 24.0
	closeGapDIP        = 40.0
	closeGapLenRatio   = 0.15
	closeMinAreaDIP2   = 60.0 * 60.0
	minStrokeLenDIP    = 8.0
	selectionWashAlpha = 0.18
	exportMaxEdge      = 1280
	exportJPEGQuality  = 82
	maskPadding        = 4
)

// A point is a fraction of the fitted photograph, excluding letterboxing.
type Point struct{ X, Y float32 }
type stroke struct {
	points []Point
	zoom   float32
	fitW   float32
}

func (line stroke) fitDims(b image.Rectangle, fallbackW float32) (float32, float32) {
	fw := line.fitW
	if fw <= 0 {
		fw = fallbackW
	}
	return fw, fw * float32(b.Dy()) / float32(b.Dx())
}

// A contour is implicitly closed, with the finest brush zoom in its component.
type contour struct {
	points []Point
	zoom   float32
}

func (line stroke) length(baseW, baseH float32) float64 {
	z := max(1, line.zoom)
	var length float64
	for i := 1; i < len(line.points); i++ {
		a, b := line.points[i-1], line.points[i]
		length += math.Hypot(float64((b.X-a.X)*baseW*z), float64((b.Y-a.Y)*baseH*z))
	}
	return length
}

func (line stroke) isClosed(baseW, baseH float32) bool {
	if len(line.points) < 3 {
		return false
	}
	z := float64(max(1, line.zoom))
	w, h := float64(baseW)*z, float64(baseH)*z
	first, last := line.points[0], line.points[len(line.points)-1]
	gap := math.Hypot(float64(last.X-first.X)*w, float64(last.Y-first.Y)*h)
	if gap > max(closeGapDIP, closeGapLenRatio*line.length(baseW, baseH)) {
		return false
	}
	// The common scale factors out of the shoelace sum.
	var twiceArea float64
	prev := last
	for _, p := range line.points {
		twiceArea += float64(prev.X)*float64(p.Y) - float64(p.X)*float64(prev.Y)
		prev = p
	}
	return math.Abs(twiceArea)*w*h/2 >= closeMinAreaDIP2
}

type photoView struct {
	scale, panX, panY float32
}

func zoomedRect(box, base ui.Rect, v photoView) ui.Rect {
	axis := func(origin, size, length, pan float32) float32 {
		if length <= size {
			return origin + (size-length)/2
		}
		return origin + min(0, max(size-length, (size-length)/2+pan))
	}
	scale := min(5, max(1, v.scale))
	w, h := base.W*scale, base.H*scale
	return ui.Rect{X: axis(box.X, box.W, w, v.panX), Y: axis(box.Y, box.H, h, v.panY), W: w, H: h}
}

// Move the photo point at the previous midpoint to the new one, retaining only reachable pan.
func (v photoView) transform(box, base ui.Rect, from, to Point, factor float32) photoView {
	old := zoomedRect(box, base, v)
	prev := max(1, v.scale)
	v.scale = min(5, max(1, prev*factor))
	ratio := v.scale / prev
	pan := func(origin, size, start, length, before, after float32) float32 {
		limit := max(0, (length*ratio-size)/2)
		target := after - (before-start)*ratio
		return min(limit, max(-limit, target-origin+limit))
	}
	v.panX = pan(box.X, box.W, old.X, old.W, from.X, to.X)
	v.panY = pan(box.Y, box.H, old.Y, old.H, from.Y, to.Y)
	return v
}

// Both renderers follow the same quadratic midpoint curve with round ends.
func (line stroke) curve(quad func(Point, Point), end func(Point)) {
	for i := 1; i < len(line.points); i++ {
		a, b := line.points[i-1], line.points[i]
		quad(a, Point{(a.X + b.X) / 2, (a.Y + b.Y) / 2})
	}
	end(line.points[len(line.points)-1])
}

func selectionContours(b image.Rectangle, lines []stroke, baseFitWidth float32) []contour {
	if len(lines) == 0 || b.Empty() || baseFitWidth <= 0 {
		return nil
	}
	long := max(b.Dx(), b.Dy())
	edge := min(960, max(480, long))
	w, h := max(1, (b.Dx()*edge+long/2)/long), max(1, (b.Dy()*edge+long/2)/long)
	// Rasterize only the photo, so even a brush centered on an edge leaves
	// all four sides of the flood-fill padding empty.
	mask := image.NewRGBA(image.Rect(0, 0, w, h))
	dc := gg.NewContextForRGBA(mask)
	dc.SetColor(color.White)
	dc.SetLineCapRound()
	dc.SetLineJoinRound()
	dc.SetFillRule(gg.FillRuleWinding)
	xy := func(p Point) (float64, float64) { return float64(p.X) * float64(w), float64(p.Y) * float64(h) }
	type seed struct {
		pt    Point
		scale float32 // effective fitW * zoom in DIPs
	}
	var seeds []seed
	for _, line := range lines {
		fw, fh := line.fitDims(b, baseFitWidth)
		if fw <= 0 || len(line.points) < 2 || line.length(fw, fh) < minStrokeLenDIP {
			continue
		}
		eff := fw * max(1, line.zoom)
		bw := brushWidthDIP * float64(w) / float64(eff)
		dc.SetLineWidth(max(2, bw))
		dc.MoveTo(xy(line.points[0]))
		line.curve(func(a, b Point) {
			x, y := xy(a)
			u, v := xy(b)
			dc.QuadraticTo(x, y, u, v)
		}, func(p Point) { dc.LineTo(xy(p)) })
		if line.isClosed(fw, fh) {
			dc.ClosePath()
			dc.FillPreserve()
		}
		dc.Stroke()
		seeds = append(seeds, seed{pt: line.points[0], scale: eff / baseFitWidth})
	}
	inside := fillEnclosed(mask)
	loops := traceContours(inside, w, h)
	for i := range loops {
		// Each continuous stroke belongs to the component containing its
		// round start cap. Sample just inside the photo for clipped caps.
		var best float32
		for _, s := range seeds {
			p := s.pt
			dx, dy := .5/float32(w), .5/float32(h)
			p.X, p.Y = min(1-dx, max(dx, p.X)), min(1-dy, max(dy, p.Y))
			if loops[i].contains(p) {
				best = max(best, s.scale)
			}
		}
		if best > 0 {
			loops[i].zoom = best
		}
	}
	return loops
}

func (loop contour) contains(p Point) bool {
	inside := false
	a := loop.points[len(loop.points)-1]
	for _, b := range loop.points {
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < a.X+(p.Y-a.Y)*(b.X-a.X)/(b.Y-a.Y) {
			inside = !inside
		}
		a = b
	}
	return inside
}

// Flood the four-connected exterior. Both the ink and every trapped
// pocket of background are part of the selection.
func fillEnclosed(mask *image.RGBA) []bool {
	w, h := mask.Rect.Dx()+2*maskPadding, mask.Rect.Dy()+2*maskPadding
	const (
		inkPixel = 1
		exterior = 2
	)
	grid := make([]byte, w*h)
	for y := range mask.Rect.Dy() {
		for x := range mask.Rect.Dx() {
			if mask.Pix[y*mask.Stride+4*x+3] >= 128 {
				grid[(y+maskPadding)*w+x+maskPadding] = inkPixel
			}
		}
	}
	// Keep only two breadth-first layers in memory.
	front, next := []int{0}, []int{}
	grid[0] = exterior
	visit := func(i int) {
		if grid[i] == 0 {
			grid[i] = exterior
			next = append(next, i)
		}
	}
	for len(front) > 0 {
		for _, i := range front {
			if i%w > 0 {
				visit(i - 1)
			}
			if i%w < w-1 {
				visit(i + 1)
			}
			if i >= w {
				visit(i - w)
			}
			if i < len(grid)-w {
				visit(i + w)
			}
		}
		front, next = next, front[:0]
	}
	inside := make([]bool, len(grid))
	for i, v := range grid {
		inside[i] = v != exterior
	}
	return inside
}

// Marching squares. Edges and corners run clockwise from top and top
// left respectively. Enter each cell with the selection on the right.
func traceContours(inside []bool, w, h int) []contour {
	stride := w + 2*maskPadding
	visited := make([]bool, len(inside))
	var loops []contour
	delta := [4]int{-stride, 1, stride, -1}
	// Grid samples are pixel centers, so crossings lie between centers.
	mid := [4]Point{{1, .5}, {1.5, 1}, {1, 1.5}, {.5, 1}}
	for start := 0; start < len(inside)-stride-1; start++ {
		// Every component has a left boundary entering from the bottom.
		if visited[start] || inside[start+stride] || !inside[start+stride+1] {
			continue
		}
		var points []Point
		cell, entry := start, 2
		for {
			if entry == 2 {
				visited[cell] = true
			}
			x := float32(cell%stride-maskPadding) + mid[entry].X
			y := float32(cell/stride-maskPadding) + mid[entry].Y
			points = append(points, Point{x, y})
			corner := [4]bool{inside[cell], inside[cell+1], inside[cell+stride+1], inside[cell+stride]}
			// At a saddle turn around the outside corner. This connects
			// diagonal ink, matching the four-connected exterior flood.
			exit := (entry + 3) % 4
			if corner[(entry+2)%4] {
				exit = (entry + 1) % 4
			} else if corner[(entry+3)%4] {
				exit = (entry + 2) % 4
			}
			cell += delta[exit]
			entry = (exit + 2) % 4
			if cell == start && entry == 2 {
				break
			}
		}
		// Taubin zero-shrinkage low-pass filter removes grid staircases on
		// steep diagonals while preserving thin smear widths, followed by Chaikin.
		smooth := chaikin(taubinSmooth(points, 8))
		loop := contour{points: points[:0], zoom: 1}
		a := smooth[len(smooth)-1]
		for i, b := range smooth {
			c := smooth[(i+1)%len(smooth)]
			cross := float64(b.X-a.X)*float64(c.Y-b.Y) - float64(b.Y-a.Y)*float64(c.X-b.X)
			if math.Abs(cross) > 1e-4 {
				loop.points = append(loop.points, Point{b.X / float32(w), b.Y / float32(h)})
				a = b
			}
		}
		if len(loop.points) >= 3 {
			loops = append(loops, loop)
		}
	}
	return loops
}

func taubinSmooth(points []Point, iterations int) []Point {
	n := len(points)
	if n < 4 {
		return points
	}
	src := append([]Point(nil), points...)
	dst := make([]Point, n)
	step := func(in, out []Point, weight float32) {
		for i := range n {
			prev, cur, next := in[(i+n-1)%n], in[i], in[(i+1)%n]
			mx, my := .5*(prev.X+next.X), .5*(prev.Y+next.Y)
			out[i] = Point{cur.X + weight*(mx-cur.X), cur.Y + weight*(my-cur.Y)}
		}
	}
	for range iterations {
		step(src, dst, 0.50)
		step(dst, src, -0.52)
	}
	return src
}

func chaikin(points []Point) []Point {
	out := make([]Point, 0, 2*len(points))
	a := points[len(points)-1]
	for _, b := range points {
		out = append(out, Point{.75*a.X + .25*b.X, .75*a.Y + .25*b.Y},
			Point{.25*a.X + .75*b.X, .25*a.Y + .75*b.Y})
		a = b
	}
	return out
}

func compositeImage(img image.Image, lines []stroke, baseFitWidth float32) ([]byte, error) {
	b := img.Bounds()
	if b.Empty() || baseFitWidth <= 0 {
		return nil, errInvalidDimensions
	}
	w, h := b.Dx(), b.Dy()
	if max(w, h) > exportMaxEdge {
		side := max(w, h)
		w, h = max(1, (w*exportMaxEdge+side/2)/side), max(1, (h*exportMaxEdge+side/2)/side)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.Black, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
	dc := gg.NewContextForRGBA(dst)
	dc.SetLineCapRound()
	dc.SetLineJoinRound()
	xy := func(pt Point) (float64, float64) { return float64(pt.X) * float64(w), float64(pt.Y) * float64(h) }
	for _, loop := range selectionContours(b, lines, baseFitWidth) {
		scale := float64(w) / (float64(baseFitWidth) * float64(max(0.01, loop.zoom)))
		dc.MoveTo(xy(loop.points[0]))
		for _, pt := range loop.points[1:] {
			dc.LineTo(xy(pt))
		}
		dc.ClosePath()
		dc.SetColor(color.NRGBA{255, 255, 255, 235})
		dc.SetLineWidth(max(2.0, 10*scale))
		dc.StrokePreserve()
		dc.SetRGB255(10, 10, 10)
		dc.SetLineWidth(max(1.0, 5*scale))
		dc.Stroke()
	}
	var buf bytes.Buffer
	err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: exportJPEGQuality})
	return buf.Bytes(), err
}
