package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/project"
)

func fixture(t *testing.T, name string, data []byte) document {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	d, err := readDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
func verifyFile(t *testing.T, path string, data []byte) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(b, data) {
		t.Fatalf("unexpected write to %s: %q (%v)", path, b, err)
	}
}
func openFixture(t *testing.T, d document, lang string) *nsgotest.App {
	t.Helper()
	root := func(cx *core.Scope) core.Node { return editorRoot(cx, launchRequest{doc: &d}) }
	// The headless default has no desktop focus chain for the PDF canvas.
	if d.format == pdfFormat && nsgotest.Target() == "" {
		return nsgotest.Start(t, root, nsgotest.Size(1100, 780), nsgotest.Locale(lang), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	}
	return nsgotest.Start(t, root, nsgotest.Size(1100, 780), nsgotest.Locale(lang))
}
func captureFormat(t *testing.T, app *nsgotest.App, name string) {
	if dir := os.Getenv("JIMO_CAPTURE"); dir != "" && nsgotest.Target() == "macos" {
		app.Advance(500 * time.Millisecond)
		if err := os.WriteFile(filepath.Join(dir, name+".png"), app.CapturePNG(), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
func wordFile(t *testing.T) []byte {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for name, content := range map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"_rels/.rels":         `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="r1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/document.xml":   `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:pPr><w:outlineLvl w:val="0"/></w:pPr><w:r><w:t>Report</w:t></w:r></w:p><w:p><w:r><w:t>Word quote</w:t></w:r><w:del><w:r><w:delText>privateDeleted</w:delText></w:r></w:del></w:p></w:body></w:document>`,
	} {
		part, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func readerPDF(n int) []byte {
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", ""}
	var kids []string
	for i := range n {
		kids = append(kids, fmt.Sprintf("%d 0 R", 2*i+3))
		page := fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 420 590] /Resources << /Font << /F << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> >> /Contents %d 0 R >>", 2*i+4)
		text := fmt.Sprintf("BT /F 24 Tf 42 510 Td (Reading page %d.) Tj ET", i+1)
		objects = append(objects, page, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(text), text))
	}
	objects[1] = fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", n, strings.Join(kids, " "))
	return testPDF(objects...)
}

func TestLiteralWindow(t *testing.T) {
	d := fixture(t, "notes.TXT", []byte("\ufeff# 中文\r\nمرحبا\nThird\r\n"))
	app := openFixture(t, d, "ar")
	app.WaitFor("id:source", time.Second)
	for _, id := range []string{"section-0", "mode", "pdf", "toggleBold"} {
		if app.Exists("id:" + id) {
			t.Fatal("Markdown action leaked into TXT", id)
		}
	}
	app.Key("mod+/")
	app.Key("mod+p")
	app.Press("id:wrap")
	app.WaitFor("id:source", time.Second)
	captureFormat(t, app, "plain-rtl")
	app.Press("id:search")
	app.Type("id:query", "Third")
	app.Type("id:replacement", "Last")
	app.Press("id:replace-all")
	app.Press("id:close-search")
	app.Key("mod+s")
	verifyFile(t, d.path, []byte("\ufeff# 中文\r\nمرحبا\nLast\r\n"))
	app.Key("mod+z")
	app.Key("mod+s")
	verifyFile(t, d.path, d.disk)
}
func TestWordWindow(t *testing.T) {
	d := fixture(t, "Review.docx", wordFile(t))
	app := openFixture(t, d, "en")
	app.WaitFor("id:section-0", time.Second)
	app.Press("id:section-0")
	app.Key("mod+s")
	app.Key("mod+shift+s")
	app.Key("mod+f")
	app.Type("id:query", "quote")
	if app.Exists("id:replace") || app.Exists("id:save") {
		t.Fatal("reader offered edits")
	}
	app.Press("id:next")
	app.Press("id:close-search")
	captureFormat(t, app, "word")
	app.Key("mod+shift+e")
	app.Press("id:clips")
	app.WaitFor("id:clip-0-source", 2*time.Second)
	verifyFile(t, d.path, d.disk)
}
func TestPDFReaderWindow(t *testing.T) {
	d := fixture(t, "Reading.pdf", readerPDF(3))
	app := openFixture(t, d, "en")
	app.WaitFor("id:page-image", 5*time.Second)
	captureFormat(t, app, "pages")
	app.Key("mod+s")
	app.Key("mod+shift+s")
	app.Key("mod+p")
	app.Key("mod+shift+e")
	if app.Exists("id:clip-0-source") || app.Exists("id:pdf-preview") || app.Exists("id:save") {
		t.Fatal("image became editable")
	}
	app.Press("id:page-next")
	app.WaitFor("id:page-image", 5*time.Second)
	app.Press("id:page-zoom-in")
	app.WaitFor("id:page-image", 5*time.Second)
	app.Press("id:search")
	app.Type("id:query", "page 3")
	app.Press("id:next")
	app.WaitFor("id:page-highlight-2", 5*time.Second)
	if app.Exists("id:page-source") || !app.Exists("id:page-list") {
		t.Fatal("left PDF view")
	}
	app.Press("id:close-search")
	app.Key("mod+shift+e")
	app.Press("id:clips")
	app.WaitFor("id:clip-0-source", 2*time.Second)
	app.WaitFor("text:page 3 >> nth=0", time.Second)
	app.Press("id:new")
	app.Press("id:clip-0-source")
	app.WaitFor("id:page-highlight-2", 5*time.Second)
	if app.Exists("id:page-source") || !app.Exists("id:page-list") {
		t.Fatal("left PDF view")
	}
	verifyFile(t, d.path, d.disk)
}
func TestWordImport(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("mock picker")
	}
	orig := fixture(t, "Report.docx", wordFile(t))
	dir := filepath.Dir(orig.path)
	app := openFixture(t, orig, "en")
	app.Press("id:import-word")
	app.Answer(0)
	app.WaitFor("id:writing", time.Second)
	alias, link := filepath.Join(dir, "alias.md"), filepath.Join(dir, "link.md")
	if err := os.Link(orig.path, alias); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(orig.path, link); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{orig.path, alias, link, filepath.Join(dir, "wrong.txt")} {
		app.SaveFile = func(nsgotest.FileSave) string { return name }
		app.Key("mod+s")
		if len(app.Alerts()) == 0 {
			t.Fatal("no refusal", name)
		}
		app.Answer(0)
		verifyFile(t, orig.path, orig.disk)
	}
	path := filepath.Join(dir, "copy.md")
	count := 0
	app.SaveFile = func(nsgotest.FileSave) string { count++; return path }
	app.ChooseMenu("File", "Save")
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), "# Report") || strings.Contains(string(b), "private") || count != 1 {
		t.Fatal(err, string(b), count)
	}
}
func TestFormatRouting(t *testing.T) {
	d := fixture(t, "Source.tex", []byte("# sample"))
	if d.format != latex {
		t.Fatal(d.format)
	}
	cli(t, 0, "\nHello", "append", d.path)
	verifyFile(t, d.path, []byte("# sample\nHello"))
	for _, s := range []string{"bad.pdf", "bad.docx", "bad.doc", "bad.xls"} {
		path := filepath.Join(t.TempDir(), s)
		cli(t, 1, "", "new", path)
		cli(t, 1, "", "append", path)
		if _, err := decodeDocument(path, []byte("# text")); err == nil {
			t.Fatal(s)
		}
	}
	md := fixture(t, "Source.md", []byte("# sample"))
	for _, s := range []string{"bad.doc", "bad.docx", "bad.tex", "bad.txt", "bad.md"} {
		dest := filepath.Join(filepath.Dir(md.path), s)
		cli(t, 1, "", "export", md.path, "-o", dest, "--force")
		if _, err := os.Stat(dest); !os.IsNotExist(err) {
			t.Fatal(dest)
		}
	}
}
func TestLiteralDelivery(t *testing.T) {
	body := "~~~\n![x](secret.png)\n[x][id]\n~~~~~~~"
	out := combine([]excerpt{{body: body, format: plain}, {body: "[id]: https://example.org"}}, true)
	if strings.Count(out, "~~~~~~~~") != 2 || !strings.Contains(out, body) || len(clipProblems(out)) > 0 {
		t.Fatal(out, clipProblems(out))
	}
}

func TestFormatAssociations(t *testing.T) {
	cfg, err := project.Load(".")
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, f := range cfg.FileTypes {
		for _, ext := range f.Extensions {
			key := "." + ext
			if names[key] != "" {
				t.Fatalf("duplicate extension %s", ext)
			}
			names[key] = f.Role
		}
	}
	seen := map[formatID]bool{}
	for _, p := range formats {
		if seen[p.id] || p.decode == nil || p.limit <= 0 {
			t.Fatalf("bad provider %s", p.id)
		}
		seen[p.id] = true
		role := "viewer"
		if p.encode != nil {
			role = "editor"
		}
		for _, ext := range p.extensions {
			if names[ext] != role || formatFor("test"+ext).id != p.id {
				t.Fatalf("role mismatch %s %s %s", ext, names[ext], role)
			}
			delete(names, ext)
		}
	}
	if len(names) != 0 {
		t.Fatal(names)
	}
}

func TestCrossFormatHandoff(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("mock picker")
	}
	txt := fixture(t, "draft.txt", []byte("![photo](local.png)\n"))
	pdf := fixture(t, "notes.pdf", readerPDF(3))
	wordDoc := fixture(t, "comment.docx", wordFile(t))
	dir := t.TempDir()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return editorWithData(cx, launchRequest{doc: &txt}, dir) }, nsgotest.Size(1100, 780), nsgotest.Locale("en"))
	app.Key("mod+a")
	app.ChooseMenu("Clips", "Add clip")
	app.Press("id:clips")
	app.WaitFor("id:clip-0-source", time.Second)
	app.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{{Path: pdf.path}, {Path: wordDoc.path}} }
	app.Key("mod+o")
	app.WaitFor("id:page-image", 4*time.Second)
	app.Press("id:page-text")
	app.WaitFor("id:page-source", time.Second)
	app.Key("mod+a")
	app.ChooseMenu("Edit", "Copy")
	if app.Clipboard != "Reading page 1." {
		t.Fatal("copy", app.Clipboard)
	}
	app.Key("mod+shift+e")
	app.WaitFor("id:clip-1-source", time.Second)
	app.Press("id:open-next")
	app.WaitFor("id:word-coverage", 2*time.Second)
	app.Key("mod+f")
	app.Type("id:query", "quote")
	app.Press("id:next")
	app.Press("id:close-search")
	app.Key("mod+shift+e")
	app.WaitFor("id:clip-2-source", time.Second)
	app.Advance(time.Second)
	checkpoints, _ := filepath.Glob(filepath.Join(dir, "Drafts", "draft-*.json"))
	if len(checkpoints) != 1 {
		t.Fatal(checkpoints)
	}
	b, err := os.ReadFile(checkpoints[0])
	var snapshot draft
	if err != nil || json.Unmarshal(b, &snapshot) != nil || snapshot.Schema != 3 || snapshot.Source != "" || len(snapshot.Clips) != 3 || snapshot.Clips[1].Format != pdfFormat || bytes.Contains(b, []byte("Report")) || bytes.Contains(b, []byte("privateDeleted")) {
		t.Fatalf("checkpoint %s %v", b, err)
	}
	app.Press("id:review-clips")
	app.Press("id:clips-copy")
	if app.Clipboard != combine([]excerpt{{format: plain, body: txt.original}, {format: pdfFormat, body: "Reading page 1."}, {format: docx, body: "quote"}}, false) {
		t.Fatalf("handoff %q", app.Clipboard)
	}
	app.Press("id:clip-0-source")
	app.WaitFor("id:wrap", time.Second)
	app.Key("mod+c")
	if app.Clipboard != txt.original {
		t.Fatalf("return %q", app.Clipboard)
	}
	for _, d := range []document{txt, pdf, wordDoc} {
		verifyFile(t, d.path, d.disk)
	}
}

func TestFormatOverride(t *testing.T) {
	d := fixture(t, "doc.txt", []byte("# Hello"))
	cli(t, 1, "", "outline", d.path)
	if got := cli(t, 0, "", "outline", "--format", "markdown", d.path); got != "1\tHello\n" {
		t.Fatal(got)
	}
	noExt := fixture(t, "README", []byte("# Hello"))
	if noExt.format != plain || cli(t, 0, "", "outline", noExt.path) != "1\tHello\n" {
		t.Fatal("implicit format")
	}
	var req launchRequest
	if runCLI([]string{"open", "--format", "markdown", d.path}, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}, func(r launchRequest) { req = r }) != 0 || !req.separate || req.doc == nil || req.doc.path != "" || req.doc.importedFrom != d.path || req.doc.format != mdFormat {
		t.Fatal(req)
	}
}

func TestReaderOpenFailure(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses mock alerts")
	}
	original := fixture(t, "draft.md", []byte("# Working draft"))
	app := openFixture(t, original, "en")
	path := filepath.Join(filepath.Dir(original.path), "broken.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.4\ninvalid"), 0600); err != nil {
		t.Fatal(err)
	}
	app.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{{Path: path}} }
	app.Key("mod+o")
	app.WaitUntil(2*time.Second, func() bool { return len(app.Alerts()) > 0 })
	app.Answer(0)
	app.Find("id:writing")
	app.Find("id:section-0")
}

func TestTeXWindow(t *testing.T) {
	d := fixture(t, "paper.tex", []byte("% Title\n\\section{One}\nEnd\n"))
	app := openFixture(t, d, "en")
	app.WaitFor("id:source", time.Second)
	if app.Exists("id:pdf") || app.Exists("id:mode") || app.Exists("id:writing") {
		t.Fatal("TeX inherited Markdown")
	}
	app.Press("id:go-line")
	app.Type("id:go-line-input", "2")
	app.Key("enter")
	app.WaitForGone("id:line-dialog", time.Second)
	app.Type("role:textbox", "% ")
	app.Key("mod+s")
	verifyFile(t, d.path, []byte("% Title\n% \\section{One}\nEnd\n"))
}

func TestPDFContinuous(t *testing.T) {
	d := fixture(t, "long.pdf", readerPDF(15))
	app := openFixture(t, d, "en")
	app.WaitFor("id:page-image", 4*time.Second)
	app.Press("id:page-fit")
	app.WaitFor("id:page-image", 3*time.Second)
	app.Scroll("id:page-list", 1300)
	app.WaitFor("id:page-image-1", 3*time.Second)
	app.WaitFor("id:thumbnail-2", 3*time.Second)
	app.Press("id:page-next")
	app.WaitFor("id:page-image", 3*time.Second)
	app.Press("id:page-text")
	app.WaitFor("id:page-source", 2*time.Second)
	app.Find("text:Reading page 3.")
}

func TestLiteralPopup(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("mock context menu")
	}
	d := fixture(t, "notes.txt", []byte("# literal"))
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return editorRoot(cx, launchRequest{doc: &d}) }, nsgotest.Size(1100, 780), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}), nsgotest.Locale("en"))
	app.Key("mod+a")
	app.RightClick("id:editor-text")
	app.ChoosePopup("Copy")
	if app.Clipboard != d.original {
		t.Fatal("copy via context menu", app.Clipboard)
	}
	app.RightClick("id:editor-text")
	app.ChoosePopup("Add clip")
	app.Press("id:clips")
	app.WaitFor("id:clip-0-source", time.Second)
	if app.Exists("id:clip-section") {
		t.Fatal("section command in plain text")
	}
}

func TestRecoverFormat(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("mock pickers and alerts")
	}
	for _, f := range []formatID{plain, latex, mdFormat} {
		t.Run(f.provider().extensions[0], func(t *testing.T) {
			dir := t.TempDir()
			d := draft{Schema: 3, Format: f, Source: "# notes\nBody\n"}
			if f == mdFormat {
				src := fixture(t, "src.docx", wordFile(t))
				d.ImportedFrom = src.path
			} else {
				d.Encoded = "\ufeff# notes\r\nBody\n"
			}
			if err := writeDraft(filepath.Join(dir, "Drafts", "kept-new.json"), d); err != nil {
				t.Fatal(err)
			}
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return editorWithData(cx, launchRequest{}, dir) }, nsgotest.Size(1100, 780), nsgotest.Locale("en"))
			app.Press("id:file-menu")
			app.Hover("id:recent-menu")
			app.Advance(550 * time.Millisecond)
			app.Press("id:recover-draft")
			app.Answer(0)
			if f == mdFormat {
				alias := filepath.Join(dir, "alias.md")
				if err := os.Link(d.ImportedFrom, alias); err != nil {
					t.Fatal(err)
				}
				app.SaveFile = func(nsgotest.FileSave) string { return alias }
				app.Key("mod+s")
				if len(app.Alerts()) == 0 {
					t.Fatal("missing source guard")
				}
				app.Answer(0)
			} else {
				app.Find("id:source")
			}
			path := filepath.Join(dir, "restored"+f.provider().extensions[0])
			app.SaveFile = func(nsgotest.FileSave) string { return path }
			app.Key("mod+s")
			want := d.Encoded
			if f == mdFormat {
				want = d.Source
			}
			verifyFile(t, path, []byte(want))
		})
	}
}
