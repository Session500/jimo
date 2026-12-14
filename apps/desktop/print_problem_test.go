package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"jimo/apps/desktop/locales"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPrintLocations(t *testing.T) {
	path := filepath.Join(t.TempDir(), "note.md")
	for _, tc := range []struct {
		md   string
		pick bool
	}{
		{"<section>text</section>", false}, {"ok <em>x</em>", false},
		{"[x](file.md)", false}, {"[x](bad%2)", false},
		{"![a](https://example.org/a.png)", false}, {"![a](../skip.png)", false},
		{"![a][x]\n\n[x]: missing.png", false},
		{"![a](missing.png \"title\")", false}, {"![a](missing.png)", true},
		{"中 ![](missing.png)", true},
	} {
		src := "# 标题\n\n" + tc.md
		_, err := printDocument("Test", path, src)
		p, ok := err.(*printProblem)
		if !ok || p.line != 2 || (p.image != nil) != tc.pick || !strings.Contains(describeError(locales.In("ar"), err), "L3") {
			t.Errorf("%q got %v", tc.md, err)
		}
	}
}

const missingImageSource = "# Demo\n\n`![x](lost.png)` 中 ![x](lost.png)\n"

func imageFixture(t *testing.T) (document, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "note.md")
	img := filepath.Join(dir, "图 (2).png")
	png, err := os.ReadFile("assets/Icon.png")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(img, png, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte(missingImageSource), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := readDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	return d, img
}

func TestPrintReplacement(t *testing.T) {
	d, img := imageFixture(t)
	_, err := printDocument("Test", d.path, d.original)
	p, ok := err.(*printProblem)
	if !ok || p.image == nil {
		t.Fatal(err)
	}
	r, err := p.replacement(d.path, d.original, img)
	if err != nil || !r.image.valid(d.path) || !strings.HasSuffix(r.after, "![x](%E5%9B%BE%20%282%29.png)\n") || strings.Count(r.after, "lost.png") != 1 {
		t.Fatal(err, r)
	}
	if _, err = printDocument("Test", d.path, r.after); err != nil {
		t.Fatal(err)
	}
	outside, err := filepath.Abs("assets/Icon.png")
	if err != nil {
		t.Fatal(err)
	}
	escape := filepath.Join(filepath.Dir(img), "link.png")
	if err = os.Symlink(outside, escape); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{outside, escape, d.path} {
		if _, err := p.replacement(d.path, d.original, path); err == nil {
			t.Fatal(path)
		}
	}
	if err = os.Remove(img); err != nil || r.image.valid(d.path) {
		t.Fatal("accepted vanished file", err)
	}
}

func TestPrintRepair(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses a mock image picker and clipboard")
	}
	d, img := imageFixture(t)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return editorWithData(cx, launchRequest{doc: &d}, filepath.Dir(d.path))
	}, nsgotest.Locale("zh-Hans"), nsgotest.Size(1100, 780))
	app.Key("mod+p")
	app.WaitFor("id:print-image", 2*time.Second)
	if !app.Find("id:pdf-save").Props.Disabled {
		t.Fatal("invalid proof offered for saving")
	}
	app.PickFiles = func(nsgotest.FilePick) []core.File { return nil }
	app.Press("id:print-image")
	app.WaitFor("id:print-image", time.Second)
	app.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{{Path: img}} }
	app.Press("id:print-image")
	app.WaitFor("id:use-0", time.Second)
	app.Press("id:apply-review")
	app.WaitFor("id:writing", time.Second)
	app.Advance(400 * time.Millisecond)
	app.Key("mod+shift+c")
	want := strings.TrimSuffix(d.original, "lost.png)\n") + imageLink(filepath.Base(img)) + ")\n"
	if app.Clipboard != want || !unchanged(d) {
		t.Fatalf("after repair %q", app.Clipboard)
	}
	app.Key("mod+z")
	app.Key("mod+shift+c")
	if app.Clipboard != d.original {
		t.Fatalf("after undo %q", app.Clipboard)
	}
}

func TestPrintReturn(t *testing.T) {
	const src = "# Start\n\n[manual](notes.md)\n\nmore\n"
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return editorRoot(cx, launchRequest{doc: &document{original: src}}) }, nsgotest.Locale("ar"), nsgotest.Size(960, 720))
	app.Key("mod+p")
	app.WaitFor("id:print-source", 2*time.Second)
	if app.Exists("id:print-image") || app.Exists("id:pdf-zoom") || !strings.Contains(app.Find("id:print-error").Text, "L3") {
		t.Fatal("wrong target")
	}
	captureTest(t, app, "pdf-return-ar")
	app.Press("id:print-source")
	app.WaitFor("id:writing", time.Second)
	app.Advance(400 * time.Millisecond)
	if nsgotest.Target() == "" {
		app.Key("shift+right")
		app.Key("mod+shift+c")
		if app.Clipboard != "[m](notes.md)" {
			t.Fatalf("jumped to %q", app.Clipboard)
		}
	}
}
