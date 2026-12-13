package main

import (
	"bytes"
	"crypto/sha256"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"encoding/json"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPrintDocument(t *testing.T) {
	content, err := printDocument("<Test>", "", "# Test\n\n[here](#security-compliance)\n\n## Security & Compliance\n\n```json\n{\"a\": 18}\n```\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{`<title>&lt;Test&gt;</title>`, `id="security-compliance"`, `href="#security-compliance"`, "#164", "default-src 'none'", "data:font/ttf;base64,"} {
		if !bytes.Contains(content, []byte(needle)) {
			t.Fatal(needle)
		}
	}
	for _, src := range []string{"<img src=\"x\">", "![](https://example.com/a.png)", "[foo](#missing)", "[bad](javascript:alert)", "![](../secret.png)"} {
		if _, err := printDocument("x", "", src); err == nil {
			t.Errorf("expected error for %s", src)
		}
	}
}

func TestProofChecksImages(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "demo.md")
	src := "![ok](a%20b.png)"
	if err := os.WriteFile(path, []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := readDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	writeImg := func(name string, c color.Color) {
		f, err := os.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		im := image.NewRGBA(image.Rect(0, 0, 1, 1))
		im.Set(0, 0, c)
		if err = png.Encode(f, im); err != nil {
			t.Fatal(err)
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	name := filepath.Join(dir, "a b.png")
	writeImg(name, color.White)
	content, err := printDocument("demo", d.path, src)
	if err != nil || !bytes.Contains(content, []byte("src=\"data:image/png;base64,")) {
		t.Fatalf("image error %v", err)
	}
	p := proof{path: d.path, sourceHash: textHash(src), title: "demo", digest: sha256.Sum256(content)}
	if err = p.check(d, src); err != nil {
		t.Fatal(err)
	}
	if p.check(d, src+"more") == nil {
		t.Fatal("stale source")
	}
	writeImg(name, color.Black)
	if p.check(d, src) == nil {
		t.Fatal("stale image")
	}
	other := filepath.Join(t.TempDir(), "private.png")
	writeImg(other, color.Black)
	if err := os.Symlink(other, filepath.Join(dir, "escape.png")); err != nil {
		t.Fatal(err)
	}
	if _, err := printDocument("demo", path, "![](escape.png)"); err == nil {
		t.Fatal("escaped folder")
	}
}

func TestPDFWorkflow(t *testing.T) {
	if runtime.GOOS != "darwin" || os.Getenv("JIMO_TEST_PDF") == "" {
		t.Skip("opt-in test requiring Chrome or Chromium on macOS")
	}
	app := nsgotest.Start(t, root, nsgotest.Locale("zh-TW"), nsgotest.Size(1100, 780))
	app.Key("mod+p")
	for i := 0; i < 100; i++ {
		app.Advance(100 * time.Millisecond)
		if app.Exists("id:pdf-save") {
			break
		}
		time.Sleep(75 * time.Millisecond)
	}
	app.WaitFor("id:pdf-save", time.Second)
	captureTest(t, app, "pdf-preview")
	app.Press("id:pdf-zoom")
	app.WaitFor("id:pdf-fit", time.Second)
	captureTest(t, app, "zoom")
	app.Press("id:pdf-fit")
	app.Press("id:paper-size")
	app.WaitFor("text:A5", time.Second)
	app.Press("text:A5")
	wait := func(numbers bool) {
		for range 150 {
			app.Advance(100 * time.Millisecond)
			var l pageLayout
			saved, _ := app.Storage().GetItem(layoutKey)
			if json.Unmarshal([]byte(saved), &l) == nil && l.Paper == "A5" && l.Numbers == numbers {
				return
			}
			time.Sleep(60 * time.Millisecond)
		}
		t.Fatal("A5 preview did not settle", app.Alerts())
	}
	wait(false)
	app.Press("id:page-numbers")
	wait(true)
	captureTest(t, app, "a5")
	if nsgotest.Target() != "" {
		return
	}
	out := filepath.Join(t.TempDir(), "proof.pdf")
	var selected []byte
	calls := 0
	app.SaveFile = func(f nsgotest.FileSave) string { calls++; selected = f.Data; return out }
	app.Key("mod+s")
	pdf, err := os.ReadFile(out)
	if err != nil || calls != 1 || !bytes.Equal(pdf, selected) || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatalf("bad pdf %v", err)
	}
}
