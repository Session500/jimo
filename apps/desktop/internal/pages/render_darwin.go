package pages

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	cropBox = int64(1) // kPDFDisplayBoxCropBox
)

func pageBox(page objc.ID) (box, error) {
	r := objc.Send[rect](page, sel("boundsForBox:"), cropBox)
	angle := int(page.Send(sel("rotation")))
	if !(r.Width > 0 && r.Height > 0 && r.Width <= 1e6 && r.Height <= 1e6 && math.Abs(r.X) <= 1e6 && math.Abs(r.Y) <= 1e6) ||
		angle < 0 || angle >= 360 || angle%90 != 0 {
		return box{}, ErrPage
	}
	return box{r, angle}, nil
}

// Undo clockwise display rotation and convert to unrotated PDF coordinates.
func (b box) position(p Point) Point {
	x, y := p.X, 1-p.Y
	switch b.rotation {
	case 90:
		x, y = p.Y, p.X
	case 180:
		x, y = 1-p.X, p.Y
	case 270:
		x, y = 1-p.Y, 1-p.X
	}
	return Point{b.X + x*b.Width, b.Y + y*b.Height}
}

// Bound both axes and the total pixel count before allocating the bitmap.
// Encoding directly from CoreGraphics works identically on macOS and iOS
// without relying on AppKit's NSBitmapImageRep.
var cg struct {
	deviceRGB      func() uintptr
	releaseRGB     func(uintptr)
	bitmap         func(uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uint32) uintptr
	bitmapData     func(uintptr) *byte
	bytesPerRow    func(uintptr) uintptr
	releaseContext func(uintptr)
	fillColor      func(uintptr, float64, float64, float64, float64)
	fillRect       func(uintptr, rect)
	scale          func(uintptr, float64, float64)
}

var loadGraphics = sync.OnceValue(func() error {
	lib, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return err
	}
	purego.RegisterLibFunc(&cg.deviceRGB, lib, "CGColorSpaceCreateDeviceRGB")
	purego.RegisterLibFunc(&cg.releaseRGB, lib, "CGColorSpaceRelease")
	purego.RegisterLibFunc(&cg.bitmap, lib, "CGBitmapContextCreate")
	purego.RegisterLibFunc(&cg.bitmapData, lib, "CGBitmapContextGetData")
	purego.RegisterLibFunc(&cg.bytesPerRow, lib, "CGBitmapContextGetBytesPerRow")
	purego.RegisterLibFunc(&cg.releaseContext, lib, "CGContextRelease")
	purego.RegisterLibFunc(&cg.fillColor, lib, "CGContextSetRGBFillColor")
	purego.RegisterLibFunc(&cg.fillRect, lib, "CGContextFillRect")
	purego.RegisterLibFunc(&cg.scale, lib, "CGContextScaleCTM")
	return nil
})

func (d pdfDocument) render(index, width int) ([]byte, error) {
	if loadGraphics() != nil {
		return nil, ErrUnsupported
	}
	defer pool()()
	page := d.page(index)
	if page == 0 {
		return nil, ErrPage
	}
	b, err := pageBox(page)
	if err != nil {
		return nil, err
	}
	w, h, scale, err := b.raster(width)
	if err != nil {
		return nil, err
	}
	rgb := cg.deviceRGB()
	if rgb == 0 {
		return nil, ErrRender
	}
	defer cg.releaseRGB(rgb)
	const premultipliedLast = 1
	ctx := cg.bitmap(0, uintptr(w), uintptr(h), 8, uintptr(w*4), rgb, premultipliedLast)
	if ctx == 0 {
		return nil, ErrRender
	}
	defer cg.releaseContext(ctx)
	cg.fillColor(ctx, 1, 1, 1, 1)
	cg.fillRect(ctx, rect{Width: float64(w), Height: float64(h)})
	cg.scale(ctx, scale, scale)
	page.Send(sel("drawWithBox:toContext:"), cropBox, ctx)
	data := cg.bitmapData(ctx)
	stride := int(cg.bytesPerRow(ctx))
	if data == nil || stride < w*4 {
		return nil, ErrRender
	}
	rgba := &image.RGBA{
		Pix:    unsafe.Slice(data, stride*h),
		Stride: stride,
		Rect:   image.Rect(0, 0, w, h),
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, rgba); err != nil {
		return nil, ErrRender
	}
	return buf.Bytes(), nil
}
