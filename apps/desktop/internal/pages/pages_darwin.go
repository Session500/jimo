package pages

import (
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var loadPDFKit = sync.OnceValue(func() error {
	_, err := purego.Dlopen("/System/Library/Frameworks/PDFKit.framework/PDFKit", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	return err
})

type pdfDocument objc.ID

var sel = objc.RegisterName

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

// Every operation owns its autoreleased objects on the calling thread.
// Only the retained PDFDocument survives between operations.
func pool() func() {
	runtime.LockOSThread()
	p := class("NSAutoreleasePool").Send(sel("new"))
	return func() {
		p.Send(sel("drain"))
		runtime.UnlockOSThread()
	}
}

func open(data []byte, password string) (*Document, error) {
	if loadPDFKit() != nil {
		return nil, ErrUnsupported
	}
	defer pool()()
	ns := class("NSData").Send(sel("dataWithBytes:length:"), unsafe.SliceData(data), uintptr(len(data)))
	runtime.KeepAlive(data)
	doc := class("PDFDocument").Send(sel("alloc")).Send(sel("initWithData:"), ns)
	if doc == 0 {
		return nil, ErrInvalid
	}
	if objc.Send[bool](doc, sel("isLocked")) {
		if password == "" || !unlock(doc, password) {
			doc.Send(sel("release"))
			return nil, ErrLocked
		}
	}
	count := int(doc.Send(sel("pageCount")))
	if count <= 0 {
		doc.Send(sel("release"))
		return nil, ErrInvalid
	}
	if count > 100000 {
		doc.Send(sel("release"))
		return nil, ErrLimit
	}
	return &Document{pdf: pdfDocument(doc), count: count, canCopy: objc.Send[bool](doc, sel("allowsCopying"))}, nil
}

const utf8Encoding = 4 // NSUTF8StringEncoding

func unlock(doc objc.ID, password string) bool {
	ns := class("NSString").Send(sel("alloc")).Send(sel("initWithBytes:length:encoding:"), unsafe.StringData(password), uintptr(len(password)), uintptr(utf8Encoding))
	runtime.KeepAlive(password)
	if ns == 0 {
		return false
	}
	defer ns.Send(sel("release"))
	return objc.Send[bool](doc, sel("unlockWithPassword:"), ns)
}

func (d pdfDocument) close() {
	defer pool()()
	objc.ID(d).Send(sel("release"))
}

func (d pdfDocument) page(index int) objc.ID {
	return objc.ID(d).Send(sel("pageAtIndex:"), uintptr(index))
}

// Copy while the NSString is alive. Keep embedded NULs and enforce the
// byte limit before converting to a Go string.
func readString(ns objc.ID, limit int) (string, error) {
	if ns == 0 {
		return "", nil
	}
	n := int(ns.Send(sel("lengthOfBytesUsingEncoding:"), uintptr(utf8Encoding)))
	if n < 0 || n > limit {
		return "", ErrLimit
	}
	if n == 0 {
		return "", nil
	}
	p := objc.Send[*byte](ns, sel("UTF8String"))
	if p == nil {
		return "", ErrInvalid
	}
	return string(unsafe.Slice(p, n)), nil
}

func (d pdfDocument) text(index int, selection *drag) (string, error) {
	defer pool()()
	page := d.page(index)
	if page == 0 {
		return "", ErrPage
	}
	const maxText = 8 << 20
	if page.Send(sel("numberOfCharacters")) > maxText {
		return "", ErrLimit
	}
	target := page
	if selection != nil {
		box, err := pageBox(page)
		if err != nil {
			return "", err
		}
		target = page.Send(sel("selectionFromPoint:toPoint:"), box.position(selection.from), box.position(selection.to))
	}
	return readString(target.Send(sel("string")), maxText)
}

func (d pdfDocument) destination(index int, p point) (int, bool) {
	defer pool()()
	page := d.page(index)
	if page == 0 {
		return 0, false
	}
	b, err := pageBox(page)
	if err != nil {
		return 0, false
	}
	link := page.Send(sel("annotationAtPoint:"), b.position(p))
	if link == 0 || !objc.Send[bool](link, sel("shouldDisplay")) {
		return 0, false
	}
	kind, _ := readString(link.Send(sel("type")), 16)
	if strings.TrimPrefix(kind, "/") != "Link" {
		return 0, false
	}
	// PDFKit can return shouldDisplay=true for a hidden annotation.
	const hidden, noView = 1 << 1, 1 << 5
	key := class("NSString").Send(sel("stringWithUTF8String:"), "/F")
	flags := link.Send(sel("valueForAnnotationKey:"), key)
	if flags != 0 && (!objc.Send[bool](flags, sel("isKindOfClass:"), class("NSNumber")) ||
		flags.Send(sel("unsignedIntegerValue"))&(hidden|noView) != 0) {
		return 0, false
	}
	// Accept a direct /Dest or a local /GoTo. Never inspect a URL or
	// follow an action chain, including actions attached to local links.
	action := link.Send(sel("action"))
	if action != 0 && !objc.Send[bool](action, sel("isKindOfClass:"), class("PDFActionGoTo")) {
		return 0, false
	}
	target := link.Send(sel("destination")).Send(sel("page"))
	doc := objc.ID(d)
	if target == 0 || target.Send(sel("document")) != doc {
		return 0, false
	}
	n := doc.Send(sel("indexForPage:"), target)
	if n >= doc.Send(sel("pageCount")) {
		return 0, false
	}
	return int(n), true
}

func (d pdfDocument) outline() []Bookmark {
	defer pool()()
	doc := objc.ID(d)
	count := doc.Send(sel("pageCount"))
	var items []Bookmark
	// Limit visited nodes (not just successful destinations) and nesting.
	budget := 4096
	var walk func(objc.ID, int)
	walk = func(parent objc.ID, level int) {
		if level >= 32 || budget <= 0 {
			return
		}
		n := int(parent.Send(sel("numberOfChildren")))
		for i := 0; i < n && budget > 0; i++ {
			budget--
			node := parent.Send(sel("childAtIndex:"), uintptr(i))
			// PDFKit resolves internal GoTo actions. Never execute actions.
			page := node.Send(sel("destination")).Send(sel("page"))
			if page != 0 {
				index := doc.Send(sel("indexForPage:"), page)
				label, err := readString(node.Send(sel("label")), 4096)
				if err == nil && index < count && strings.TrimSpace(label) != "" {
					items = append(items, Bookmark{Title: label, Page: int(index), Level: level})
				}
			}
			walk(node, level+1)
		}
	}
	walk(doc.Send(sel("outlineRoot")), 0)
	return items
}
