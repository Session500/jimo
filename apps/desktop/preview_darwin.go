package main

import (
	"jimo/apps/desktop/locales"

	"bytes"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var loadPDFKit = sync.OnceValue(func() error {
	_, err := purego.Dlopen("/System/Library/Frameworks/PDFKit.framework/PDFKit", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	return err
})

// PDFKit renders one page of the finished document. No persistent temp file or web view.
func pdfPage(data []byte, index int) ([]byte, int, error) {
	if err := loadPDFKit(); err != nil {
		return nil, 0, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	sel := objc.RegisterName
	class := func(name string) objc.ID { return objc.ID(objc.GetClass(name)) }
	pool := class("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))
	ns := class("NSData").Send(sel("dataWithBytes:length:"), unsafe.Pointer(unsafe.SliceData(data)), uintptr(len(data)))
	runtime.KeepAlive(data)
	doc := class("PDFDocument").Send(sel("alloc")).Send(sel("initWithData:"), ns)
	defer doc.Send(sel("release"))
	count := int(doc.Send(sel("pageCount")))
	if index < 0 || index >= count {
		return nil, 0, issue(locales.Messages.PageInvalid)
	}
	page := doc.Send(sel("pageAtIndex:"), uintptr(index))
	size := struct{ Width, Height float64 }{1190, 1684}
	img := page.Send(sel("thumbnailOfSize:forBox:"), size, int64(0))
	rep := class("NSBitmapImageRep").Send(sel("imageRepWithData:"), img.Send(sel("TIFFRepresentation")))
	png := rep.Send(sel("representationUsingType:properties:"), uintptr(4), class("NSDictionary").Send(sel("dictionary")))
	length := int(png.Send(sel("length")))
	if length == 0 {
		return nil, 0, issue(locales.Messages.PreviewFailed)
	}
	ptr := objc.Send[*byte](png, sel("bytes"))
	return bytes.Clone(unsafe.Slice(ptr, length)), count, nil
}
