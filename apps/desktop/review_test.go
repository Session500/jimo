package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	basediff "github.com/nsgo-dev/nsgo/base/diff"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMergeSelected(t *testing.T) {
	a, b := "α\nold\nβ\n", "α\nnew\nβ\ntail"
	h := []basediff.Hunk{{Index: 0, OldStart: 2, OldLines: 1, NewStart: 2, NewLines: 1}, {Index: 1, OldStart: 3, NewStart: 4, NewLines: 1}}
	for mask, want := range []string{a, "α\nnew\nβ\n", a + "tail", b} {
		got, err := mergeSelected(a, b, h, map[int]bool{0: mask&1 != 0, 1: mask&2 != 0})
		if err != nil || got != want {
			t.Fatalf("%d: %q, %v", mask, got, err)
		}
	}
	if _, err := mergeSelected(a, b, h[:1], nil); err == nil {
		t.Fatal("missed truncated diff")
	}
	got, err := mergeSelected("x\nz", "x\n", []basediff.Hunk{{OldStart: 2, OldLines: 1, NewStart: 1}}, map[int]bool{0: true})
	if err != nil || got != "x\n" {
		t.Fatal(got, err)
	}
}

func TestReviewApplyUndo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "review.md")
	write := func(s string) {
		if err := os.WriteFile(path, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const before = "# Draft\n\none\n\n## Second\n\ntwo\n"
	const after = "# Draft\n\nONE\n\n## Second\n\nTWO\n"
	write(before)
	d, err := readDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return editorRoot(cx, launchRequest{doc: &d}) }, nsgotest.Size(1100, 780), nsgotest.Locale("en"))
	write(after)
	for range 5 {
		app.Advance(1300 * time.Millisecond)
		time.Sleep(25 * time.Millisecond)
	}
	app.WaitFor("id:compare", 2*time.Second)
	app.Press("id:compare")
	app.WaitFor("id:use-0", time.Second)
	app.Press("id:use-0")
	captureTest(t, app, "revision")
	app.Press("id:apply-review")
	app.WaitFor("id:source", time.Second)
	app.Advance(250 * time.Millisecond)
	if nsgotest.Target() == "" {
		app.Key("mod+shift+c")
		if app.Clipboard != "# Draft\n\none\n\n## Second\n\nTWO\n" {
			t.Fatalf("selection: %q (alerts: %v)", app.Clipboard, app.Alerts())
		}
	}
	app.Key("mod+/")
	app.WaitFor("id:rich-editor-content >> text:one", time.Second)
	app.Key("mod+z")
	app.WaitFor("id:rich-editor-content >> text:ONE", time.Second)
	if nsgotest.Target() == "" {
		app.Key("mod+shift+c")
		if app.Clipboard != after {
			t.Fatalf("undo: %q", app.Clipboard)
		}
	}
	if !unchanged(document{path: d.path, disk: []byte(after)}) || unchanged(d) {
		t.Fatal("disk changed or stale version accepted")
	}
}

func TestStaleReview(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses mock file picker and alerts")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "source.md")
	other := filepath.Join(dir, "second.md")
	write := func(path, body string) {
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(path, "# Before")
	write(other, "# After")
	d, err := readDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return editorRoot(cx, launchRequest{doc: &d}) }, nsgotest.Size(1100, 780), nsgotest.Locale("en"))
	app.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{{Path: other}} }
	menu := func(id string) {
		app.Press("id:file-menu")
		app.Hover("id:compare-menu")
		app.Advance(450 * time.Millisecond)
		app.Press("id:" + id)
		app.WaitFor("id:use-0", time.Second)
		app.Press("id:use-0")
	}
	menu("compare-file")
	write(other, "# Third")
	app.Press("id:apply-review")
	if len(app.Alerts()) != 1 || !app.Exists("id:disk-diff") {
		t.Fatal("stale proposal applied")
	}
	app.Answer(0)
	app.Key("escape")
	app.Advance(time.Second)
	app.Clipboard = "# Clipboard"
	menu("compare-clipboard")
	write(path, "# Newer")
	app.Press("id:apply-review")
	if len(app.Alerts()) != 1 || !app.Exists("id:disk-diff") {
		t.Fatal("stale baseline accepted")
	}
	app.Answer(0)
	app.Key("escape")
	if b, _ := os.ReadFile(path); string(b) != "# Newer" {
		t.Fatal("changed source")
	}
	if b, _ := os.ReadFile(other); string(b) != "# Third" {
		t.Fatal("changed candidate")
	}
}

func TestRepairAnchor(t *testing.T) {
	const src = "# Start\n\n[Read](#missing)\n\n## Result\n"
	_, err := printDocument("review", "", src)
	l, ok := err.(*missingLink)
	if !ok || l.line != 2 || l.start < 0 {
		t.Fatalf("link not located: %+v", l)
	}
	got, err := l.replace("result")
	if err != nil || got != "# Start\n\n[Read](#result)\n\n## Result\n" {
		t.Fatal(got, err)
	}
	if _, err := printDocument("review", "", got); err != nil {
		t.Fatal(err)
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return editorRoot(cx, launchRequest{doc: &document{original: src}}) }, nsgotest.Size(1100, 780), nsgotest.Locale("en"))
	app.Key("mod+p")
	app.WaitFor("id:anchor-target", 2*time.Second)
	app.Press("id:anchor-target")
	app.Press("text:Result   ·   #result")
	app.Press("id:review-link")
	app.WaitFor("id:use-0", time.Second)
	app.Press("id:apply-review")
	app.WaitFor("id:source", time.Second)
	app.Advance(350 * time.Millisecond)
	if nsgotest.Target() == "" {
		app.Key("mod+shift+c")
		if app.Clipboard != got {
			t.Fatalf("repair: %q", app.Clipboard)
		}
		app.Key("mod+z")
		app.Key("mod+shift+c")
		if app.Clipboard != src {
			t.Fatal("failed to undo link repair")
		}
	}
}
