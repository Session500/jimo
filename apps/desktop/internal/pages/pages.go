// Package pages provides read-only access to one PDF snapshot.
package pages

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"math"
	"sync"
)

// MaxFileSize bounds the native copy of the input. Check it before reading files too.
const MaxFileSize = 256 << 20

var (
	ErrUnsupported = errors.New("PDF reader unavailable")
	ErrInvalid     = errors.New("invalid PDF")
	ErrLocked      = errors.New("PDF requires a password")
	ErrCopyDenied  = errors.New("PDF disallows copying")
	ErrClosed      = errors.New("PDF document closed")
	ErrPage        = errors.New("invalid PDF page or coordinates")
	ErrLimit       = errors.New("PDF resource limit exceeded")
	ErrRender      = errors.New("could not render PDF page")
)

// Page and Level are zero based. Only local page destinations are returned.
type Bookmark struct {
	Title       string
	Page, Level int
}

// Point uses normalized coordinates in the displayed page, from the top left.
type Point struct{ X, Y float64 }

func (p Point) valid() bool {
	return p.X >= 0 && p.X <= 1 && p.Y >= 0 && p.Y <= 1
}

const (
	maxWidth  = 4096
	maxHeight = 8192
	maxPixels = 12 << 20
)

type rect struct{ X, Y, Width, Height float64 }
type box struct {
	rect
	rotation int
}

func (b box) raster(width int) (int, int, float64, error) {
	w, h := b.Width, b.Height
	if b.rotation == 90 || b.rotation == 270 {
		w, h = h, w
	}
	scale := min(float64(min(width, maxWidth))/w, maxHeight/h, math.Sqrt(maxPixels/(w*h)))
	x, y := int(math.Floor(w*scale+1e-8)), int(math.Floor(h*scale+1e-8))
	if x < 1 || y < 1 || x > maxWidth || y > maxHeight || x*y > maxPixels {
		return 0, 0, 0, ErrLimit
	}
	return x, y, scale, nil
}

type reader interface {
	close()
	render(index, width int) (*image.RGBA, error)
	text(index int, pick *pick) (Selection, error)
	destination(index int, p Point) (int, bool)
	outline() []Bookmark
}

// Document serializes native operations, including Close. Do not copy it.
// Count and CanCopy are immutable and do not block while a page renders.
type Document struct {
	mu      sync.Mutex
	pdf     reader
	count   int
	canCopy bool
}

// Open takes its own snapshot. The caller must close the returned document.
func Open(data []byte, password string) (*Document, error) {
	if len(data) == 0 {
		return nil, ErrInvalid
	}
	if len(data) > MaxFileSize {
		return nil, ErrLimit
	}
	return open(data, password)
}

func (d *Document) Count() int    { return d.count }
func (d *Document) CanCopy() bool { return d.canCopy }

func (d *Document) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.pdf != nil {
		d.pdf.close()
		d.pdf = nil
	}
}

func (d *Document) check(index int) error {
	if d.pdf == nil {
		return ErrClosed
	}
	if index < 0 || index >= d.count {
		return ErrPage
	}
	return nil
}

// Render returns a PNG of the rotated crop box, scaled down if needed to
// stay within the raster budget. All page indices start at zero.
// PNG encoding runs after releasing the document lock so background renders
// do not stall interactive selection or text queries.
func (d *Document) Render(index, width int) ([]byte, error) {
	img, err := d.raster(index, width)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, ErrRender
	}
	return buf.Bytes(), nil
}

func (d *Document) raster(index, width int) (*image.RGBA, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.check(index); err != nil {
		return nil, err
	}
	if width < 1 {
		return nil, ErrPage
	}
	return d.pdf.render(index, width)
}

// Text returns an empty string for pages without a text layer.
func (d *Document) Text(index int) (string, error) {
	s, err := d.read(index, nil)
	return s.Text, err
}

// Select returns the text between two points on the displayed page.
// Each axis runs from 0 to 1, with (0,0) at the top left of the PNG.
func (d *Document) Select(index int, x1, y1, x2, y2 float64) (string, error) {
	s, err := d.Drag(index, &Point{x1, y1}, &Point{x2, y2})
	return s.Text, err
}

// Drag selects a single page fragment. A nil endpoint extends to the
// corresponding page boundary when the gesture crosses a page break.
func (d *Document) Drag(index int, from, to *Point) (Selection, error) {
	if from != nil && !from.valid() || to != nil && !to.valid() {
		return Selection{}, ErrPage
	}
	return d.read(index, &pick{from: from, to: to})
}

// Range resolves a half-open UTF-8 byte range in Text(index).
func (d *Document) Range(index, start, end int) (Selection, error) {
	if start < 0 || end <= start {
		return Selection{}, ErrPage
	}
	return d.read(index, &pick{start: start, end: end})
}

// Destination resolves a link to a page in this document. Coordinates use
// the same top-left origin as Select. No action is ever executed.
func (d *Document) Destination(index int, x, y float64) (int, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	p := Point{x, y}
	if d.check(index) != nil || !p.valid() {
		return 0, false
	}
	return d.pdf.destination(index, p)
}

func (d *Document) read(index int, selection *pick) (Selection, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.check(index); err != nil {
		return Selection{}, err
	}
	if !d.canCopy {
		return Selection{}, ErrCopyDenied
	}
	s, err := d.pdf.text(index, selection)
	s.Page = index
	return s, err
}

func (d *Document) Outline() []Bookmark {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.pdf == nil {
		return nil
	}
	return d.pdf.outline()
}
