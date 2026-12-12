package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestEditRanges(t *testing.T) {
	texts := []string{"", "你", "你好", "你好吗", "é🌍", "e\u0301🌏", "文本\n\n", "مرحبا", "aあb", "aアb"}
	for _, a := range texts {
		for _, b := range texts {
			s := changedRange(a, b)
			if s.apply(a) != b || s.reverse().apply(b) != a {
				t.Fatalf("%q → %q → %q", a, b, s.reverse().apply(b))
			}
		}
	}
	h := editHistory{}
	for i := range maxEditSteps + 7 {
		h.record(strings.Repeat("x", i+1), false)
	}
	if h.cursor != maxEditSteps || h.bytes != maxEditSteps {
		t.Fatal(h.cursor, h.bytes)
	}
}

func TestHistoryBranchAndMerge(t *testing.T) {
	h := editHistory{text: "α"}
	h.record("αx", false)
	h.record("αxy", true)
	if len(h.steps) != 1 || h.bytes != 2 || h.steps[0].reverse().apply(h.text) != "α" {
		t.Fatalf("typing group: %#v", h)
	}
	h.record("α", true)
	if h.cursor != 0 || len(h.steps) != 0 || h.bytes != 0 {
		t.Fatalf("cancelled edit: %#v", h)
	}
	h.record("β", false)
	h.cursor, h.text = 0, "α"
	h.record("αx", false)
	if len(h.steps) != 1 || h.bytes != 1 || h.steps[0].apply("α") != "αx" {
		t.Fatalf("stale redo branch: %#v", h)
	}
}

func TestHistoryAcrossModes(t *testing.T) {
	app := nsgotest.Start(t, root, nsgotest.Locale("en"), nsgotest.Size(1040, 720))
	app.Key("mod+n")
	app.Type("role:textbox", "first")
	app.Key("mod+/")
	app.Key("mod+a")
	app.Type("role:textbox", "second")
	app.Key("mod+/")
	richText := func(text string) { t.Helper(); app.WaitFor("id:rich-editor-content >> text:"+text, time.Second) }
	richText("second")
	app.Key("mod+z")
	richText("first")
	app.Key("mod+shift+z")
	richText("second")
	app.Key("mod+/")
	app.Key("mod+z")
	app.Key("mod+/")
	richText("first")
	app.Key("mod+z")
	app.WaitForGone("id:rich-editor-content >> text:first", time.Second)
	app.Key("mod+shift+z")
	richText("first")
	app.Key("mod+shift+z")
	richText("second")
	app.Key("mod+z")
	app.Key("mod+a")
	app.Type("role:textbox", "third")
	app.Key("mod+shift+z")
	richText("third")
}

func TestHistoryDocumentBoundary(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses the mock clipboard")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "source.md")
	const original = "\ufeff# 同名\r\n\r\n*保留*    \r\n"
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := readDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return editorRoot(cx, launchRequest{doc: &d}) }, nsgotest.Size(1040, 720), nsgotest.Locale("en"))
	replace := func(s string) { app.Key("mod+a"); app.Type("role:textbox", s) }
	check := func(s string) {
		t.Helper()
		app.Key("mod+shift+c")
		if app.Clipboard != s {
			t.Fatalf("got %q want %q", app.Clipboard, s)
		}
	}
	app.Key("mod+/")
	replace("alpha")
	app.Key("mod+s")
	app.Key("mod+/")
	app.Key("mod+z")
	check(d.original)
	app.Key("mod+s")
	if b, err := os.ReadFile(path); err != nil || string(b) != original {
		t.Fatalf("roundtrip %q %v", b, err)
	}
	app.Key("mod+shift+z")
	check("alpha")
	app.Key("mod+n")
	app.Answer(1)
	app.Key("mod+z")
	app.Key("mod+shift+z")
	app.Type("role:textbox", "separate")
	check("separate\n")
}

func TestHistoryAcrossLanguage(t *testing.T) {
	app := nsgotest.Start(t, root, nsgotest.Locale("en"), nsgotest.Size(1040, 720))
	app.Key("mod+n")
	app.Type("role:textbox", "alpha")
	app.Key("mod+/")
	app.Key("mod+a")
	app.Type("role:textbox", "beta")
	app.Press("id:language")
	app.Type("id:language-results >> role:textbox", "ar")
	app.WaitFor("id:lang-ar", time.Second)
	app.Key("enter")
	app.WaitForGone("id:language-results", time.Second)
	app.Advance(400 * time.Millisecond)
	app.Key("mod+z")
	app.Key("mod+/")
	app.WaitFor("id:rich-editor-content >> text:alpha", time.Second)
	app.Key("mod+shift+z")
	app.WaitFor("id:rich-editor-content >> text:beta", time.Second)
}

func TestHistoryWithEqualSource(t *testing.T) {
	app := nsgotest.Start(t, root, nsgotest.Locale("en"), nsgotest.Size(1040, 720))
	app.Key("mod+n")
	app.Type("role:textbox", "original")
	app.Key("mod+/")
	app.Key("mod+a")
	app.Type("role:textbox", "middle")
	app.Key("mod+a")
	app.Type("role:textbox", "original")
	app.Key("enter")
	app.Key("mod+/")
	app.Key("mod+z")
	app.Key("mod+z")
	app.WaitFor("id:rich-editor-content >> text:middle", time.Second)
}

func TestHistorySourceOnly(t *testing.T) {
	const formula = "$x^2$"
	doc := document{original: formula}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return editorRoot(cx, launchRequest{doc: &doc})
	}, nsgotest.Size(1040, 720), nsgotest.Locale("en"))
	app.WaitFor("id:source", time.Second)
	app.Key("mod+a")
	app.Type("role:textbox", "plain")
	app.Key("mod+/")
	app.WaitFor("id:rich-editor-content >> text:plain", time.Second)
	app.Key("mod+z")
	app.WaitFor("id:source", time.Second)
	if nsgotest.Target() == "" {
		app.Key("mod+shift+c")
		if app.Clipboard != formula {
			t.Fatalf("formula lost: %q", app.Clipboard)
		}
	}
	app.Key("mod+shift+z")
	app.Key("mod+/")
	app.WaitFor("id:rich-editor-content >> text:plain", time.Second)
}

func TestHistoryWelcomeRedo(t *testing.T) {
	app := nsgotest.Start(t, root, nsgotest.Locale("en"), nsgotest.Size(1040, 720))
	app.Key("mod+/")
	app.Key("mod+a")
	app.Type("role:textbox", "changed")
	app.Key("mod+z")
	app.Press("id:language")
	app.Type("id:language-results >> role:textbox", "ar")
	app.WaitFor("id:lang-ar", time.Second)
	app.Key("enter")
	app.WaitForGone("id:language-results", time.Second)
	app.Advance(400 * time.Millisecond)
	app.Key("mod+shift+z")
	app.Key("mod+/")
	app.WaitFor("id:rich-editor-content >> text:changed", time.Second)
}
