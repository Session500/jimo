package word

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

const (
	mainFile = "word/document.xml"
	typeFile = "[Content_Types].xml"
	rootRels = "_rels/.rels"
	mainRels = "word/_rels/document.xml.rels"
)

func parts(content string) map[string]string {
	return map[string]string{
		typeFile: `<Types xmlns="` + contentNS + `"><Override PartName="/word/document.xml" ContentType="` + documentType + `"/></Types>`,
		rootRels: `<Relationships xmlns="` + relNS + `"><Relationship Id="r1" Type="` + officeNS + `officeDocument" Target="word/document.xml"/></Relationships>`,
		mainFile: `<w:document xmlns:w="` + wordNS + `"><w:body>` + content + `</w:body></w:document>`,
	}
}

func pack(t testing.TB, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, content := range files {
		entry, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func readFixture(t *testing.T, p map[string]string) *Document {
	t.Helper()
	b := pack(t, p)
	before := bytes.Clone(b)
	d, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, b) {
		t.Fatal("modified original")
	}
	return d
}

func para(s string) string {
	var b bytes.Buffer
	if err := xml.EscapeText(&b, []byte(s)); err != nil {
		panic(err)
	}
	return "<w:p><w:r><w:t>" + b.String() + "</w:t></w:r></w:p>"
}

func TestBodyAndOutline(t *testing.T) {
	p := parts(`
	<w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>测试</w:t><w:t>标题</w:t></w:r></w:p>
	<w:p><w:r><w:t xml:space="preserve">One </w:t><w:t>&amp; two</w:t><w:br/><w:t>سطر</w:t><w:tab/><w:t>三</w:t></w:r></w:p>
	<w:sdt><w:sdtContent><w:p><w:pPr><w:pStyle w:val="Derived"/></w:pPr><w:r><w:t>مرحبا</w:t></w:r></w:p></w:sdtContent></w:sdt>
	<w:p><w:pPr><w:pStyle w:val="Heading1"/><w:outlineLvl w:val="9"/></w:pPr><w:r><w:t>Ordinary text</w:t></w:r></w:p>
	<w:p><w:pPr><w:outlineLvl w:val="8"/></w:pPr><w:r><w:t>Deep</w:t></w:r></w:p>`)
	p[mainRels] = `<Relationships xmlns="` + relNS + `"><Relationship Id="r2" Type="` + officeNS + `styles" Target="/word/format.xml"/></Relationships>`
	p["word/format.xml"] = `<w:styles xmlns:w="` + wordNS + `">
	<w:style w:styleId="Derived"><w:basedOn w:val="Base"/></w:style>
	<w:style w:styleId="Base"><w:pPr><w:outlineLvl w:val="2"/></w:pPr></w:style></w:styles>`
	d := readFixture(t, p)
	want := "测试标题\n\nOne & two\nسطر\t三\n\nمرحبا\n\nOrdinary text\n\nDeep"
	if d.Text != want {
		t.Fatalf("%q", d.Text)
	}
	if !slices.Equal(d.Headings, []Heading{{"测试标题", 1, 0}, {"مرحبا", 3, 5}, {"Deep", 9, 9}}) {
		t.Fatal(d.Headings)
	}
	for _, h := range d.Headings {
		if strings.Split(d.Text, "\n")[h.Line] != h.Title {
			t.Fatal("stale location", h)
		}
	}
	if md := d.Markdown(); md != "# 测试标题\n\nOne \\& two  \nسطر\t三\n\n### مرحبا\n\nOrdinary text\n\n###### Deep\n" {
		t.Fatalf("%q", md)
	}
	if !slices.Equal(d.Losses, []string{"outlineLvl", "sdt"}) {
		t.Fatal(d.Losses)
	}
}

func TestOmittedContent(t *testing.T) {
	p := parts(`<w:p>
	<w:commentRangeStart w:id="0"/>
	<w:del><w:r><w:delText>SECRET</w:delText><w:t>SECRET</w:t></w:r></w:del>
	<w:ins><w:r><w:t>New</w:t></w:r></w:ins>
	<w:commentRangeEnd w:id="0"/>
	<w:r><w:rPr><w:vanish/></w:rPr><w:t>SECRET</w:t></w:r>
	<w:r><w:t>SECRET</w:t><w:rPr><w:webHidden/></w:rPr></w:r>
	<w:r><w:rPr><w:vanish w:val="0"/></w:rPr><w:t> </w:t></w:r>
	<w:moveFrom><w:r><w:t>SECRET</w:t></w:r></w:moveFrom>
	<w:moveTo><w:r><w:t>location</w:t></w:r></w:moveTo>
	<w:moveFromRangeStart/><w:r><w:t>SECRET</w:t></w:r><w:moveFromRangeEnd/>
	<w:hyperlink><w:r><w:t> label</w:t></w:r></w:hyperlink>
	<w:r><w:drawing><w:txbxContent><w:p><w:r><w:t>SECRET</w:t></w:r></w:p></w:txbxContent></w:drawing></w:r>
	<m:AlternateContent xmlns:m="urn:other"><w:r><w:t>SECRET</w:t></w:r></m:AlternateContent>
	<w:r><w:commentReference w:id="0"/></w:r>
	</w:p><w:altChunk/>`)
	for _, name := range []string{"comments.xml", "header1.xml", "footer1.xml", "footnotes.xml", "endnotes.xml", "embeddings/object.bin"} {
		p["word/"+name] = "SECRET"
	}
	p[mainRels] = `<Relationships xmlns="` + relNS + `"><Relationship Id="r2" Type="` + officeNS + `hyperlink" TargetMode="External" Target="https://example.invalid/SECRET"/></Relationships>`
	d := readFixture(t, p)
	if d.Text != "New location label" || d.Markdown() != d.Text+"\n" {
		t.Fatalf("%q / %q", d.Text, d.Markdown())
	}
	want := []string{"AlternateContent", "altChunk", "comments", "del", "drawing", "endnotes", "external", "footer", "footnotes", "header", "hyperlink", "ins", "moveFrom", "moveTo", "object", "vanish"}
	if !slices.Equal(d.Losses, want) {
		t.Fatal(d.Losses)
	}
}

func TestFieldResultsAndInheritedHiddenText(t *testing.T) {
	p := parts(`<w:p>
	<w:r><w:rPr><w:rStyle w:val="HiddenChild"/></w:rPr><w:t>SECRET</w:t></w:r>
	<w:r><w:fldChar w:fldCharType="begin"/><w:instrText>SECRET</w:instrText></w:r>
	<w:r><w:fldChar w:fldCharType="begin"/><w:t>SECRET</w:t><w:fldChar w:fldCharType="separate"/><w:t>SECRET</w:t><w:fldChar w:fldCharType="end"/></w:r>
	<w:r><w:fldChar w:fldCharType="separate"/><w:t>Visible</w:t><w:fldChar w:fldCharType="end"/></w:r>
	<w:fldSimple w:instr="SECRET"><w:r><w:t> result</w:t></w:r></w:fldSimple>
	</w:p>
	<w:p><w:pPr><w:pStyle w:val="HiddenChild"/></w:pPr><w:r><w:t>SECRET</w:t></w:r></w:p>`)
	p["word/styles.xml"] = `<w:styles xmlns:w="` + wordNS + `">
	<w:style w:styleId="HiddenChild"><w:basedOn w:val="Invisible"/></w:style>
	<w:style w:styleId="Invisible"><w:rPr><w:vanish/></w:rPr></w:style></w:styles>`
	d := readFixture(t, p)
	if d.Text != "Visible result" || d.Markdown() != d.Text+"\n" || !slices.Contains(d.Losses, "vanish") {
		t.Fatalf("%q %q %v", d.Text, d.Markdown(), d.Losses)
	}
}

func TestTablesAndRevisions(t *testing.T) {
	cell := func(s string) string { return "<w:tc>" + para(s) + "</w:tc>" }
	tbl := "<w:tbl><w:tr>" + cell("Name") + cell("Value") + "</w:tr>" +
		"<w:tr><w:trPr><w:del/></w:trPr>" + cell("SECRET") + "</w:tr>" +
		"<w:tr>" + cell("a|b") + "<w:tc>" + para("one") + para("two") + "</w:tc></w:tr>" +
		"<w:tr><w:tc><w:tcPr><w:cellDel/></w:tcPr>" + para("SECRET") + "</w:tc>" + cell("ok") + "</w:tr>" +
		`<w:tr><w:tc><w:tcPr><w:gridSpan w:val="2"/></w:tcPr>` + para("both") + "</w:tc></w:tr></w:tbl>"
	d := readFixture(t, parts(tbl+para("after")))
	if d.Text != "Name\tValue\na|b\tone two\nok\nboth\t\n\nafter" {
		t.Fatalf("%q", d.Text)
	}
	want := "| Name | Value |\n| --- | --- |\n| a\\|b | one two |\n| ok |  |\n| both |  |\n\nafter\n"
	if d.Markdown() != want {
		t.Fatalf("%q", d.Markdown())
	}
	if !slices.Equal(d.Losses, []string{"cellDel", "del", "gridSpan", "tc"}) {
		t.Fatal(d.Losses)
	}
}

func TestLiteralMarkdown(t *testing.T) {
	const untrusted = "![alt](lost.png) [x][ref] [x](file:///tmp/a) <img src=x> <!-- hidden --> &lt; <tag> **a** _b_ ~~c~~ `x` $x$ https://example.org www.example.org mail@example.org"
	var body strings.Builder
	for _, line := range []string{"# fake", "> quote", "    ```mermaid", "~~~", "- list", "1. list", "2) list", "---", "===", "[ref]: /path", "[^1]: note", untrusted, "a\n# b\n![](file)", "a\r- list"} {
		body.WriteString(para(line))
	}
	body.WriteString("<w:tbl><w:tr><w:tc>" + para("Column 1") + "</w:tc><w:tc>" + para("Column 2") + "</w:tc></w:tr><w:tr><w:tc>" + para("a\\|b") + "</w:tc><w:tc>" + para(untrusted) + "</w:tc></w:tr></w:tbl>")
	d := readFixture(t, parts(body.String()))
	md := d.Markdown()
	if !strings.Contains(d.Text, untrusted) || strings.Contains(md, "$x$") {
		t.Fatal(md)
	}
	// Use Jimo's existing GFM dependency only in tests. A visual inspection
	// of backslashes cannot tell whether a reference became an active link.
	parser := goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote)).Parser()
	root := parser.Parse(text.NewReader([]byte(md + "\n[ref]: private.md\n")))
	tables, cells, definitions := 0, 0, 0
	err := ast.Walk(root, func(n ast.Node, enter bool) (ast.WalkStatus, error) {
		if enter {
			switch n.Kind() {
			case ast.KindDocument, ast.KindParagraph, ast.KindText, east.KindTableHeader, east.KindTableRow:
			case ast.KindLinkReferenceDefinition:
				def := n.(*ast.LinkReferenceDefinition)
				if string(def.Label) != "ref" || string(def.Destination) != "private.md" {
					t.Fatalf("unexpected reference %q -> %q", def.Label, def.Destination)
				}
				definitions++
			case east.KindTable:
				tables++
			case east.KindTableCell:
				cells++
			default:
				t.Fatalf("unexpected %s in %q", n.Kind(), md)
			}
		}
		return ast.WalkContinue, nil
	})
	if err != nil || tables != 1 || cells != 4 || definitions != 1 {
		t.Fatal(err, tables, cells, definitions)
	}
}

func TestStrictVocabulary(t *testing.T) {
	p := parts(para("🦊 مرحبا"))
	p[rootRels] = strings.Replace(p[rootRels], officeNS, strictOfficeNS, 1)
	p[mainFile] = strings.Replace(p[mainFile], wordNS, strictWordNS, 1)
	d := readFixture(t, p)
	if d.Text != "🦊 مرحبا" || len(d.Losses) != 0 {
		t.Fatal(d)
	}
}

// Optional cross-check with independent DOCX writers. Both fixtures live in
// pipes and use generated content only. No installed office app is opened.
func TestIndependentWriters(t *testing.T) {
	if os.Getenv("JIMO_TEST_WORD") != "1" {
		t.Skip("set JIMO_TEST_WORD=1 for local DOCX writers")
	}
	t.Run("textutil", func(t *testing.T) {
		if runtime.GOOS != "darwin" {
			t.Skip("macOS only")
		}
		cmd := exec.Command("/usr/bin/textutil", "-convert", "docx", "-format", "txt", "-stdin", "-stdout")
		cmd.Stdin = strings.NewReader("Alpha 你好\n\nBeta\n")
		input, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		d, err := Parse(input)
		if err != nil || d.Text != "Alpha 你好\n\nBeta" {
			t.Fatal(d, err)
		}
	})
	t.Run("python-docx", func(t *testing.T) {
		input, err := exec.Command("python3", "-B", "-c", `
from docx import Document
import sys,io
d=Document()
d.add_heading("第一章",level=1)
p=d.add_paragraph("Visible")
d.add_comment(p.runs,"SECRET")
d.sections[0].header.paragraphs[0].text="SECRET"
d.sections[0].footer.paragraphs[0].text="SECRET"
t=d.add_table(rows=2,cols=2)
for i,s in enumerate(["Name","Price","Apple","25"]):
    t.cell(i//2,i%2).text=s
b=io.BytesIO()
d.save(b)
sys.stdout.buffer.write(b.getvalue())
`).Output()
		if err != nil {
			t.Fatal(err)
		}
		d, err := Parse(input)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(d.Markdown(), "# 第一章\n\nVisible\n\n| Name | Price |") || !strings.Contains(d.Text, "Apple\t25") || strings.Contains(d.Text+d.Markdown(), "SECRET") {
			t.Fatal(d.Text, d.Markdown())
		}
		for _, key := range []string{"comments", "header", "footer"} {
			if !slices.Contains(d.Losses, key) {
				t.Errorf("missing %s: %v", key, d.Losses)
			}
		}
	})
}
