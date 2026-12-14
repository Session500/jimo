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

type nsRange struct{ Location, Length uintptr }

func (d pdfDocument) text(index int, pick *pick) (Selection, error) {
	defer pool()()
	page := d.page(index)
	if page == 0 {
		return Selection{}, ErrPage
	}
	count := page.Send(sel("numberOfCharacters"))
	if count > MaxSelectionBytes {
		return Selection{}, ErrLimit
	}
	text, err := readString(page.Send(sel("string")), MaxSelectionBytes)
	if pick == nil || err != nil || text == "" {
		return Selection{Text: text}, err
	}
	b, err := pageBox(page)
	if err != nil {
		return Selection{}, err
	}
	var target objc.ID
	if pick.from != nil || pick.to != nil {
		// A point just outside a glyph is still a valid drag endpoint.
		endpoint := func(p *Point, index uintptr) Point {
			if p != nil {
				return b.position(*p)
			}
			r := objc.Send[rect](page, sel("characterBoundsAtIndex:"), index)
			fraction := 0.25
			if index > 0 {
				fraction = 0.75
			}
			return Point{r.X + r.Width*fraction, r.Y + r.Height/2}
		}
		if count == 0 {
			return Selection{}, nil
		}
		target = page.Send(sel("selectionFromPoint:toPoint:"), endpoint(pick.from, 0), endpoint(pick.to, uintptr(count-1)))
	} else {
		start, end := 0, int(count)
		if pick.end > 0 {
			start, end, err = pick.offsets(text)
		}
		if err != nil || start < 0 || end <= start || end > int(count) {
			return Selection{}, ErrPage
		}
		target = page.Send(sel("selectionForRange:"), nsRange{uintptr(start), uintptr(end - start)})
	}
	if target == 0 {
		return Selection{}, nil
	}
	ranges := target.Send(sel("numberOfTextRangesOnPage:"), page)
	if ranges == 0 {
		return Selection{}, nil
	}
	if ranges != 1 {
		return Selection{}, ErrPage
	}
	span := objc.Send[nsRange](target, sel("rangeAtIndex:onPage:"), uintptr(0), page)
	if span.Location > uintptr(count) || span.Length > uintptr(count)-span.Location {
		return Selection{}, ErrPage
	}
	if (pick.from == nil) != (pick.to == nil) {
		if pick.from == nil {
			span.Length += span.Location
			span.Location = 0
		}
		if pick.to == nil {
			span.Length = uintptr(count) - span.Location
		}
		target = page.Send(sel("selectionForRange:"), span)
	}
	s, err := fragment(text, int(span.Location), int(span.Location+span.Length))
	if err != nil {
		return Selection{}, err
	}
	// PDFKit may include a synthetic line break after the last glyph.
	// Preserve the exact search or excerpt offsets, including intentional breaks.
	if pick.end > 0 {
		if s.Start != pick.start || s.End < pick.end || strings.Trim(text[pick.end:s.End], "\r\n") != "" {
			return Selection{}, ErrPage
		}
		s.End = pick.end
		s.Text = s.Text[:s.End-s.Start]
	} else if pick.to != nil {
		s.Text = strings.TrimRight(s.Text, "\r\n")
		s.End = s.Start + len(s.Text)
	}
	lines := target.Send(sel("selectionsByLine"))
	n := int(lines.Send(sel("count")))
	if n > MaxSelectionBoxes {
		return Selection{}, ErrLimit
	}
	for i := 0; i < n; i++ {
		line := lines.Send(sel("objectAtIndex:"), uintptr(i))
		r := objc.Send[rect](line, sel("boundsForPage:"), page)
		s.add(b.display(r.X, r.Y), b.display(r.X+r.Width, r.Y+r.Height))
	}
	return s, nil
}

// Inverse of box.position, with PDFKit's page-space origin.
func (b box) display(x, y float64) Point {
	x, y = (x-b.X)/b.Width, (y-b.Y)/b.Height
	switch b.rotation {
	case 90:
		return Point{y, x}
	case 180:
		return Point{1 - x, y}
	case 270:
		return Point{1 - y, 1 - x}
	}
	return Point{x, 1 - y}
}

func (d pdfDocument) destination(index int, p Point) (int, bool) {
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
