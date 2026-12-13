package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const technicalSource = "# Editorial review\n\n$x_1 = \\frac{a}{b}$ and $5 or $10. `$ignored$` [^note]\n\n$$\n\\sum_{i=1}^n i=\\frac{n(n+1)}{2}\n$$\n\n```mermaid\nflowchart LR\n  A[Draft] --> B[Review] --> C[Publish]\n```\n\n[^note]: Local footnote.\n"

func TestTechnicalDocument(t *testing.T) {
	raw, err := printDocument("math", "", technicalSource)
	if err != nil {
		t.Fatal(err)
	}
	if len(slots.FindAll(raw, -1)) != 3 {
		t.Fatal("unexpected slots", string(raw[bytes.Index(raw, []byte("<body>")):]))
	}
	for _, part := range []string{"$5 or $10", "$ignored$", "Local footnote.", `href="#fn:1"`, `href="#fnref:1"`} {
		if !bytes.Contains(raw, []byte(part)) {
			t.Errorf("missing %q", part)
		}
	}
	for _, src := range []string{"$$", "$$\nunclosed\n", "$5 or $10", "`$foo$`", "```txt\n$5$\n```", "\\$escaped$"} {
		b, err := printDocument("plain", "", src)
		if err != nil || slots.Match(b) {
			t.Errorf("%q unexpected job or error %v", src, err)
		}
	}
	if _, err := parse("$x^2$", nil); err == nil {
		t.Fatal("unprotected TeX")
	}
	p := proof{title: "math", sourceHash: textHash(technicalSource), digest: sha256.Sum256(raw)}
	if err := p.check(document{}, technicalSource); err != nil {
		t.Fatal(err)
	}
	p.layout.Numbers = true
	if p.check(document{}, technicalSource) == nil {
		t.Fatal("reused proof with different page settings")
	}
	for _, args := range [][]string{{"--pdf", "--paper", "A1"}, {"--pdf", "--margin-mm", "41"}, {"--page-numbers"}} {
		cli(t, 2, "# title", append([]string{"export", "-"}, args...)...)
	}
}

func TestReaderLinks(t *testing.T) {
	html, err := readerHTML(context.Background(), "", "", "# Anchor\n\n[jump](#anchor) [remote](https://example.org/a) <https://example.com> [file](doc.md)")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(html, []byte(`href="#anchor"`)) || bytes.Count(html, []byte(`href="`)) != 1 || bytes.Contains(html, []byte("<script")) {
		t.Fatal("external navigation or missing heading")
	}
}

func TestTypesetLocal(t *testing.T) {
	if os.Getenv("JIMO_TEST_PDF") == "" {
		t.Skip("requires local Chromium")
	}
	html, err := exportHTML("math", technicalSource)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(html, []byte("<math ")) != 2 || !bytes.Contains(html, []byte("data:image/svg+xml;base64,")) || slots.Match(html) || bytes.Contains(html, []byte("<script")) {
		t.Fatal("incomplete static output")
	}
	for _, bad := range []string{"$\\notARealCommand{x}$", "```mermaid\n%%{init:{}}%%\nflowchart LR\nA-->B\n```"} {
		if _, err := exportHTML("test", bad); err == nil {
			t.Fatal("unexpected success", bad)
		}
	}
	pdf := cli(t, 0, technicalSource, "export", "-", "--pdf", "--paper", "a5", "--margin-mm", "15", "--page-numbers")
	if !strings.HasPrefix(pdf, "%PDF-") {
		t.Fatal("missing PDF")
	}
}

func TestReaderWindow(t *testing.T) {
	if os.Getenv("JIMO_TEST_PDF") == "" {
		t.Skip("requires local Chromium")
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return editorRoot(cx, launchRequest{doc: &document{original: technicalSource}})
	}, nsgotest.Locale("en"), nsgotest.Size(1100, 780))
	app.Key("mod+shift+r")
	for range 150 {
		app.Advance(80 * time.Millisecond)
		if app.Exists("id:reader-page") {
			break
		}
		time.Sleep(60 * time.Millisecond)
	}
	app.WaitFor("id:reader-page", time.Second)
	if nsgotest.Target() != "" {
		time.Sleep(650 * time.Millisecond)
	}
	captureTest(t, app, "reader")
	app.Press("id:close-reader")
	app.WaitForGone("id:reader-page", time.Second)
	app.Find("id:source")
}

func TestPreflightWidth(t *testing.T) {
	if os.Getenv("JIMO_TEST_PDF") == "" {
		t.Skip("requires local Chromium")
	}
	row := "|" + strings.Repeat("XYZ|", 28) + "\n"
	src := row + "|" + strings.Repeat("---|", 28) + "\n" + row
	doc, err := printLayout("check", "", src, pageLayout{Paper: "A5", Margin: 40})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if err := checkPrintWidth(ctx, t.TempDir(), doc); err == nil || !strings.Contains(err.Error(), "table #") {
		t.Fatal("wide table", err)
	}
	if bytes.Contains(doc, []byte("<script")) {
		t.Fatal("script leaked into print")
	}
}
