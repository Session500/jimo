package pages

import (
	"bytes"
	"math"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	cropBox   = int64(1) // kPDFDisplayBoxCropBox
	maxWidth  = 4096
	maxHeight = 8192
	maxPixels = 12 << 20
)

type rect struct{ X, Y, Width, Height float64 }
type box struct {
	rect
	rotation int
}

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
func (b box) position(p point) point {
	x, y := p.X, 1-p.Y
	switch b.rotation {
	case 90:
		x, y = p.Y, p.X
	case 180:
		x, y = 1-p.X, p.Y
	case 270:
		x, y = 1-p.Y, 1-p.X
	}
	return point{b.X + x*b.Width, b.Y + y*b.Height}
}

// Bound both axes and the total pixel count before allocating the bitmap.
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

// Explicit bitmap dimensions avoid the screen-dependent scale and extra
// TIFF copy of NSImage.thumbnailOfSize.
var cg struct {
	deviceRGB      func() uintptr
	releaseRGB     func(uintptr)
	bitmap         func(uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uint32) uintptr
	releaseContext func(uintptr)
	fillColor      func(uintptr, float64, float64, float64, float64)
	fillRect       func(uintptr, rect)
	scale          func(uintptr, float64, float64)
	image          func(uintptr) uintptr
	releaseImage   func(uintptr)
}

var loadGraphics = sync.OnceValue(func() error {
	lib, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return err
	}
	purego.RegisterLibFunc(&cg.deviceRGB, lib, "CGColorSpaceCreateDeviceRGB")
	purego.RegisterLibFunc(&cg.releaseRGB, lib, "CGColorSpaceRelease")
	purego.RegisterLibFunc(&cg.bitmap, lib, "CGBitmapContextCreate")
	purego.RegisterLibFunc(&cg.releaseContext, lib, "CGContextRelease")
	purego.RegisterLibFunc(&cg.fillColor, lib, "CGContextSetRGBFillColor")
	purego.RegisterLibFunc(&cg.fillRect, lib, "CGContextFillRect")
	purego.RegisterLibFunc(&cg.scale, lib, "CGContextScaleCTM")
	purego.RegisterLibFunc(&cg.image, lib, "CGBitmapContextCreateImage")
	purego.RegisterLibFunc(&cg.releaseImage, lib, "CGImageRelease")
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
	img := cg.image(ctx)
	if img == 0 {
		return nil, ErrRender
	}
	defer cg.releaseImage(img)
	rep := class("NSBitmapImageRep").Send(sel("alloc")).Send(sel("initWithCGImage:"), img)
	if rep == 0 {
		return nil, ErrRender
	}
	defer rep.Send(sel("release"))
	const pngType = 4
	png := rep.Send(sel("representationUsingType:properties:"), uintptr(pngType), class("NSDictionary").Send(sel("dictionary")))
	n := int(png.Send(sel("length")))
	p := objc.Send[*byte](png, sel("bytes"))
	if p == nil || n <= 0 || n > 64<<20 {
		return nil, ErrRender
	}
	return bytes.Clone(unsafe.Slice(p, n)), nil
}
