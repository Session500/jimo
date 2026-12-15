package main

import (
	"strings"
	"testing"
	"time"

	"jimo/apps/desktop/locales"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestFocusToolbar(t *testing.T) {
	d := fixture(t, strings.Repeat("report-", 9)+".txt", []byte("A small draft"))
	m := locales.In("ar")
	a := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return editorRoot(cx, launchRequest{doc: &d})
	}, nsgotest.Locale("ar"), nsgotest.Size(800, 480))
	a.WaitFor("id:source", time.Second)
	before := a.Find("id:workspace").Bounds()
	if v := a.WaitFor("id:focus", time.Second); v.Props.Label != m.FocusMode() {
		t.Fatalf("focus label %q", v.Props.Label)
	}
	captureFormat(t, a, "focus-rtl-before")
	a.Press("id:focus")
	exit := a.WaitFor("id:exit-focus", time.Second)
	if exit.Props.Label != m.ExitFocus() {
		t.Fatalf("exit label %q", exit.Props.Label)
	}
	b := exit.Bounds()
	if !exit.Props.Selected || b.Origin.X < 0 || b.Origin.X+b.Size.Width > before.Size.Width || b.Size.Width < 24 {
		t.Fatalf("exit must be selected and reachable: selected=%v bounds=%v", exit.Props.Selected, b)
	}
	if a.Find("id:workspace").Bounds() != before || !a.Exists("id:source") || a.Exists("id:focus") {
		t.Fatal("focus should hide the toolbar and preserve the window and editor")
	}
	captureFormat(t, a, "focus-rtl-active")
	a.Press("id:exit-focus")
	a.WaitFor("id:focus", time.Second)
	a.Press("id:file-menu")
	a.Press("id:focus-from-menu")
	a.WaitFor("id:exit-focus", time.Second)
	a.Key("escape")
	a.WaitFor("id:focus", time.Second)
	if a.Find("id:workspace").Bounds() != before || !a.Exists("id:source") {
		t.Fatal("lost original workspace")
	}
	verifyFile(t, d.path, d.disk)
}

func TestMacCloseUnsaved(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("CloseWindow runs headless")
	}
	d := fixture(t, "file.md", []byte("# Document\n"))
	dir := t.TempDir()
	a := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return editorWithData(cx, launchRequest{doc: &d, source: true}, dir)
	}, nsgotest.Locale("en"), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	a.Type("id:source", "unsaved")
	if a.CloseWindow() || len(a.Alerts()) != 1 {
		t.Fatal("missing close confirmation")
	}
	a.Answer(2)
	if a.Quits != 0 || !a.Exists("id:source") {
		t.Fatal("cancel closed the editor")
	}
	verifyFile(t, d.path, d.disk)
	if a.CloseWindow() || len(a.Alerts()) != 1 {
		t.Fatal("close was blocked after cancel")
	}
	a.Answer(1)
	if len(a.Alerts()) != 0 || a.Exists("id:source") {
		t.Fatal("discard did not close the window")
	}
	verifyFile(t, d.path, d.disk)
}
