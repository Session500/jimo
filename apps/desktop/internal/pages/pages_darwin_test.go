package pages

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// Four views of the same off-center crop, a graphics-only page and nested
// local destinations. All fixtures are generated in memory.
func sample() []byte {
	stream := func(content string) string {
		return fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content)
	}
	page := func(rotation int) string {
		return fmt.Sprintf("<< /Type /Page /Parent 2 0 R /Rotate %d /CropBox [20 30 220 330] /Contents 9 0 R >>", rotation)
	}
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R /Outlines 11 0 R >>",
		"<< /Type /Pages /Count 5 /Kids [3 0 R 4 0 R 5 0 R 6 0 R 7 0 R] /MediaBox [0 0 300 400] /Resources << /Font << /F1 8 0 R >> >> >>",
		page(0), page(90), page(180), page(270),
		"<< /Type /Page /Parent 2 0 R /Contents 10 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		stream("0 0 1 rg 40 80 40 20 re f 0 g BT /F1 20 Tf 40 260 Td (Alpha) Tj 0 -110 Td (Bravo) Tj ET"),
		stream("0 1 0 rg 30 40 240 320 re f"),
		"<< /Type /Outlines /Count 2 /First 12 0 R /Last 12 0 R >>",
		"<< /Title (Start) /Parent 11 0 R /Dest [3 0 R /Fit] /Count 1 /First 13 0 R /Last 13 0 R >>",
		"<< /Title <FEFF7ED3675F> /Parent 12 0 R /A << /S /GoTo /D [7 0 R /Fit] >> >>",
	}
	return pdfBytes(objects)
}

func pdfBytes(objects []string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	var offsets []int
	for i, obj := range objects {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	start := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, o := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Root 1 0 R /Size %d >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, start)
	return b.Bytes()
}

func openSample(t testing.TB) *Document {
	t.Helper()
	raw := sample()
	d, err := Open(raw, "")
	if err != nil {
		t.Fatal(err)
	}
	clear(raw) // Open must not borrow the caller's backing array.
	t.Cleanup(d.Close)
	return d
}

func TestReadMixedPDF(t *testing.T) {
	d := openSample(t)
	if d.Count() != 5 || !d.CanCopy() {
		t.Fatalf("count=%d copy=%v", d.Count(), d.CanCopy())
	}
	if got := d.Outline(); !slices.Equal(got, []Bookmark{{"Start", 0, 0}, {"结束", 4, 1}}) {
		t.Fatalf("outline=%#v", got)
	}
	if s, err := d.Text(0); err != nil || !strings.Contains(s, "Alpha") || !strings.Contains(s, "Bravo") {
		t.Fatalf("text=%q err=%v", s, err)
	}
	if s, err := d.Text(4); err != nil || s != "" {
		t.Fatalf("graphics text=%q err=%v", s, err)
	}
	if s, err := d.Select(4, 0, 0, 1, 1); err != nil || s != "" {
		t.Fatalf("graphics selection=%q err=%v", s, err)
	}
}

func TestRotatedCrop(t *testing.T) {
	d := openSample(t)
	for i, c := range []struct {
		height, blueX, blueY int
		x1, y1, x2, y2       float64
	}{
		{900, 120, 720, .09, .21, .39, .21},
		{400, 120, 80, .79, .09, .79, .39},
		{900, 480, 180, .91, .79, .61, .79},
		{400, 480, 320, .21, .91, .21, .61},
	} {
		p, err := d.Render(i, 600)
		if err != nil {
			t.Fatal(i, err)
		}
		img, err := png.Decode(bytes.NewReader(p))
		if err != nil {
			t.Fatal(i, err)
		}
		if size := img.Bounds().Size(); size.X != 600 || size.Y != c.height {
			t.Errorf("page=%d size=%v", i, size)
		}
		r, g, b, a := img.At(c.blueX, c.blueY).RGBA()
		if r > 0x4000 || g > 0x4000 || b < 0xc000 || a != 0xffff {
			t.Errorf("page=%d expected blue, got %04x %04x %04x %04x", i, r, g, b, a)
		}
		s, err := d.Select(i, c.x1, c.y1, c.x2, c.y2)
		if err != nil || strings.TrimSpace(s) != "Alpha" {
			t.Errorf("page=%d selection=%q err=%v", i, s, err)
		}
	}
}

func TestBoundsAndClose(t *testing.T) {
	if d, err := Open([]byte("plain text"), ""); !errors.Is(err, ErrInvalid) || d != nil {
		t.Fatalf("invalid input: %v, %v", d, err)
	}
	d := openSample(t)
	if _, err := d.Text(-1); !errors.Is(err, ErrPage) {
		t.Fatal(err)
	}
	if _, err := d.Render(d.Count(), 120); !errors.Is(err, ErrPage) {
		t.Fatal(err)
	}
	if _, err := d.Render(0, 0); !errors.Is(err, ErrPage) {
		t.Fatal(err)
	}
	if _, err := d.Select(1, math.NaN(), 0, 1, 1); !errors.Is(err, ErrPage) {
		t.Fatal(err)
	}
	for _, r := range []rect{{Width: 1, Height: 1}, {Width: 2, Height: 3}, {Width: 5, Height: 1}, {Width: 1, Height: 100}} {
		w, h, _, err := (box{rect: r}).raster(math.MaxInt)
		if err != nil || w > maxWidth || h > maxHeight || w*h > maxPixels || w < 1 || h < 1 {
			t.Fatalf("box=%v size=%dx%d err=%v", r, w, h, err)
		}
	}
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if _, err := d.Text(0); err != nil && !errors.Is(err, ErrClosed) {
				t.Error(err)
			}
			if _, err := d.Render(1, 120); err != nil && !errors.Is(err, ErrClosed) {
				t.Error(err)
			}
			d.Outline()
		})
	}
	wg.Go(d.Close)
	wg.Wait()
	d.Close()
	if _, err := d.Render(0, 120); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if _, err := d.Text(0); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if items := d.Outline(); len(items) > 0 {
		t.Fatal(items)
	}
}

// Ask PDFKit to encrypt a fresh document. Resolve its constant pointers
// from the framework instead of guessing the strings behind the option keys.
func restrictedSample(t *testing.T) []byte {
	d := openSample(t)
	defer pool()()
	lib, err := purego.Dlopen("/System/Library/Frameworks/PDFKit.framework/PDFKit", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		t.Fatal(err)
	}
	defer purego.Dlclose(lib)
	var lookup func(uintptr, string) *objc.ID
	purego.RegisterLibFunc(&lookup, purego.RTLD_DEFAULT, "dlsym")
	options := class("NSMutableDictionary").Send(sel("dictionary"))
	set := func(key string, value objc.ID) {
		p := lookup(lib, key)
		if p == nil || *p == 0 {
			t.Fatalf("missing PDFKit option %s", key)
		}
		options.Send(sel("setObject:forKey:"), value, *p)
	}
	set("PDFDocumentOwnerPasswordOption", class("NSString").Send(sel("stringWithUTF8String:"), "sample-owner"))
	set("PDFDocumentUserPasswordOption", class("NSString").Send(sel("stringWithUTF8String:"), "sample-user"))
	set("PDFDocumentAccessPermissionsOption", class("NSNumber").Send(sel("numberWithUnsignedInteger:"), uintptr(1)))
	data := objc.ID(d.pdf.(pdfDocument)).Send(sel("dataRepresentationWithOptions:"), options)
	size := int(data.Send(sel("length")))
	if size == 0 {
		t.Fatal("empty encrypted fixture")
	}
	return bytes.Clone(unsafe.Slice(objc.Send[*byte](data, sel("bytes")), size))
}

func TestLockedAndRestricted(t *testing.T) {
	data := restrictedSample(t)
	for _, password := range []string{"", "wrong"} {
		if d, err := Open(data, password); !errors.Is(err, ErrLocked) || d != nil {
			t.Fatalf("locked: %v, %v", d, err)
		}
	}
	d, err := Open(data, "sample-user")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if d.CanCopy() {
		t.Fatal("restricted document allowed copy")
	}
	if _, err := d.Render(0, 240); err != nil {
		t.Fatal(err)
	}
	if s, err := d.Text(0); !errors.Is(err, ErrCopyDenied) || s != "" {
		t.Fatalf("text=%q err=%v", s, err)
	}
	if s, err := d.Select(0, 0, 0, 1, 1); !errors.Is(err, ErrCopyDenied) || s != "" {
		t.Fatalf("selection=%q err=%v", s, err)
	}
}

func BenchmarkRender(b *testing.B) {
	d := openSample(b)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := d.Render(0, 1200); err != nil {
			b.Fatal(err)
		}
	}
}

func TestLocalLinks(t *testing.T) {
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Count 4 /Kids [3 0 R 4 0 R 5 0 R 6 0 R] /MediaBox [0 0 300 400] /CropBox [20 30 220 330] >>",
	}
	targets := []string{
		"/Dest [6 0 R /Fit]",
		"/A << /S /GoTo /D [3 0 R /Fit] >>",
		"/A << /S /URI /URI (https://example.invalid/) >>",
		"/A << /S /GoToR /F (elsewhere.pdf) /D [1 /Fit] >>",
		"/A << /S /JavaScript /JS (null) >>",
		"/A << /S /Launch /F (elsewhere.pdf) >>",
		"/F 2 /Dest [6 0 R /Fit]", // hidden
	}
	// Reserve page objects 3–6 and give each page its own link annotations.
	objects = append(objects, make([]string, 4)...)
	for page, rotation := range []int{0, 90, 180, 270} {
		var refs []string
		for i, target := range targets {
			x := 40 + 25*i
			objects = append(objects, fmt.Sprintf("<< /Type /Annot /Subtype /Link /Rect [%d 82 %d 98] %s >>", x-8, x+8, target))
			refs = append(refs, fmt.Sprintf("%d 0 R", len(objects)))
		}
		objects[2+page] = fmt.Sprintf("<< /Type /Page /Parent 2 0 R /Rotate %d /Annots [%s] >>", rotation, strings.Join(refs, " "))
	}
	d, err := Open(pdfBytes(objects), "")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	// Two hits per rotation. The second destination is the first page, so it must be distinguishable from a miss.
	for index, c := range [][4]float64{
		{.1, .8, .225, .8}, {.2, .1, .2, .225}, {.9, .2, .775, .2}, {.8, .9, .8, .775},
	} {
		if page, ok := d.Destination(index, c[0], c[1]); !ok || page != 3 {
			t.Errorf("page %d direct link = %d,%v", index, page, ok)
		}
		if page, ok := d.Destination(index, c[2], c[3]); !ok || page != 0 {
			t.Errorf("page %d GoTo link = %d,%v", index, page, ok)
		}
	}
	for _, x := range []float64{.35, .475, .6, .725, .85, .99, -1, math.NaN()} {
		if page, ok := d.Destination(0, x, .8); ok {
			t.Errorf("unexpected target %d at x=%g", page, x)
		}
	}
	if _, ok := d.Destination(4, .1, .8); ok {
		t.Error("linked from missing page")
	}
	d.Close()
	if _, ok := d.Destination(0, .1, .8); ok {
		t.Error("linked after close")
	}
}
