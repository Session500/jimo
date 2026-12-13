package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"jimo/apps/desktop/locales"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func testPDF(objects ...string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	var offsets []int
	for i, obj := range objects {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	start := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, start)
	return b.Bytes()
}

func TestGlyphEncoding(t *testing.T) {
	const fonts = "<< /F << /Subtype /Type3 /Encoding << /Differences [0 /g7 42 /g0 /.notdef] >> >> /C << /Subtype /Type0 /Encoding /Identity-H /DescendantFonts [<< /Subtype /CIDFontType2 /CIDToGIDMap /Identity >>] >> >>"
	stream := func(dict, ops string) string {
		return fmt.Sprintf("<< %s /Length %d >>\nstream\n%s\nendstream", dict, len(ops), ops)
	}
	makePDF := func(ops string) []byte {
		return testPDF(
			"<< /Type /Catalog /Pages 2 0 R >>",
			"<< /Type /Pages /Count 2 /Kids [3 0 R 4 0 R] >>",
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] >>",
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font "+fonts+" /XObject << /Nested 7 0 R >> >> /Contents [5 0 R 6 0 R] >>",
			stream("", "BT /F 12 Tf"),
			stream("", ops+" ET"),
			stream("/Subtype /Form /Resources << /Font << /F << /Subtype /Type3 /Encoding << /Differences [0 /g0] >> >> >> >>", "BT /F 12 Tf <00> Tj ET"),
		)
	}
	for _, ops := range []string{"<00> Tj", "/C 9 Tf <01000001> Tj", "q 3 Tr <2a> Tj Q", "q /C 9 Tf Q <00> Tj", "/Unknown 11 Tf <00> Tj"} {
		if err := validatePrintedGlyphs(makePDF(ops)); err != nil {
			t.Errorf("false positive for %s: %v", ops, err)
		}
	}
	m := locales.In("ar")
	for _, ops := range []string{"[<00> -10 <2a>] TJ", "<2b> '", "0 0 <2a> \"", "/C 10 Tf <01000000> Tj", "/Nested Do", "q 7 Tr Q <2a> Tj"} {
		err := validatePrintedGlyphs(makePDF(ops))
		if err == nil || describeError(m, err) != m.MissingGlyph()+" · "+m.PdfPage()+" 2" {
			t.Errorf("missed glyph on page 2 for %s: %v", ops, err)
		}
	}
	err := validatePrintedGlyphs(makePDF("/Span << /ActualText <FEFF0378> >> BDC <2a> Tj EMC"))
	if err == nil || !strings.Contains(err.Error(), "U+0378") {
		t.Fatalf("missing code point: %v", err)
	}
	for _, data := range [][]byte{[]byte("%PDF-broken\n%%EOF"), makePDF("<< /bad")} {
		if err := validatePrintedGlyphs(data); err == nil || describeError(m, err) != m.PdfInvalid() {
			t.Errorf("broken PDF: %v", err)
		}
	}
}

func TestPrintedGlyphs(t *testing.T) {
	if runtime.GOOS != "darwin" || os.Getenv("JIMO_TEST_PDF") == "" || nsgotest.Target() != "" {
		t.Skip("requires local Chrome on macOS")
	}
	var src strings.Builder
	src.WriteString("👩🏻‍💻 e\u0301 é\n\n")
	for _, lang := range locales.Catalog.Languages() {
		m := locales.In(lang)
		fmt.Fprintf(&src, "## %s\n\n%s\n\n", m.LanguageName(), m.WelcomeBody())
	}
	cli(t, 0, src.String(), "export", "-", "--pdf")
	out := filepath.Join(t.TempDir(), "existing.pdf")
	if err := os.WriteFile(out, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LC_ALL", "ar")
	var stdout, stderr bytes.Buffer
	status := runCLI([]string{"export", "-", "--force", "-o", out}, strings.NewReader("# Missing\n\nx\u0378y"), &stdout, &stderr, nil)
	m := locales.In("ar")
	if status != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), m.MissingGlyph()+" · "+m.PdfPage()+" 1") {
		t.Fatalf("expected an Arabic page diagnostic, got %d, %q", status, stderr.String())
	}
	if data, err := os.ReadFile(out); err != nil || string(data) != "original" {
		t.Fatalf("replaced old export: %v", err)
	}
}

func TestMissingGlyphPreview(t *testing.T) {
	if runtime.GOOS != "darwin" || os.Getenv("JIMO_TEST_PDF") == "" {
		t.Skip("requires local Chrome on macOS")
	}
	doc := document{original: "# Test\n\nx\u0378y"}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return editorRoot(cx, launchRequest{doc: &doc})
	}, nsgotest.Size(1000, 680), nsgotest.Locale("ar"))
	app.Key("mod+p")
	for range 150 {
		app.Advance(100 * time.Millisecond)
		if app.Exists("id:print-error") || app.Exists("id:pdf-save") {
			break
		}
		time.Sleep(70 * time.Millisecond)
	}
	msg := app.WaitFor("id:print-error", time.Second).Text
	if !strings.Contains(msg, locales.In("ar").MissingGlyph()) || !app.Find("id:pdf-save").Props.Disabled {
		t.Fatalf("missing glyph should block saving: %q", msg)
	}
	if nsgotest.Target() == "" {
		app.SaveFile = func(nsgotest.FileSave) string { t.Fatal("invalid preview reached a writer"); return "" }
		app.Key("mod+s")
		app.Key("mod+shift+s")
		app.Find("id:print-error")
	}
	captureTest(t, app, "glyph-ar")
}
