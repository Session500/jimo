package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/editor"
	rich "github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestSelectionCopy(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses mock clipboard")
	}
	const raw = "private\n\n[repeat](https://example.org/repeat) 中😀 **repeat** end\n"
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return editorRoot(cx, launchRequest{doc: &document{original: raw}}) }, nsgotest.Locale("en"), nsgotest.Size(1040, 720))
	app.Press("id:search")
	app.Type("id:query", "repeat")
	app.Press("id:next")
	app.Press("id:next")
	app.Press("id:close-search")
	app.Key("mod+shift+c")
	if app.Clipboard != "**repeat**" {
		t.Fatalf("before switch: %q", app.Clipboard)
	}
	app.Key("mod+/")
	app.Find("id:source")
	app.Key("mod+shift+c")
	if app.Clipboard != "repeat" {
		t.Fatalf("after switch: %q", app.Clipboard)
	}
}

func TestSelectionLocations(t *testing.T) {
	for _, tc := range []struct {
		src, text         string
		hit, line, column int
	}{
		{readerSample, "08:30", 0, 6, 7},
		{readerSample, "大厅", 0, 11, 2},
		{"𠀀中文**Ab**c", "Ab", 0, 0, 6},
		{"[name](https://example.com/name) ![name](x.png) name", "name", 1, 0, 48},
		{"# 🌟 مرحبا بالعالم\n\nمرحبًا **بالعالم**", "بالعالم", 1, 2, 9},
		{"> - [x] test\n> - [ ] test\n", "test", 1, 1, 8},
		{"foo\n  bar\n\nbar\n", "bar", 0, 1, 2},
		{"foo  \nbar", "bar", 0, 1, 0},
		{"```go\n🌍x\n  abc\n```\n", "abc", 0, 2, 2},
		{"Visit <https://example.com> and https://example.com now", "example", 1, 0, 40},
		{"x `same` same", "same", 0, 0, 3},
	} {
		t.Run(tc.text, func(t *testing.T) {
			m := openText(t, tc.src)
			hits := matches(m.base, tc.text)
			if len(hits) <= tc.hit {
				t.Fatalf("hits: %v", hits)
			}
			match := hits[tc.hit]
			m.selectRange(match.end, match.start)
			want := editor.Selection{Head: editor.Position{Line: tc.line, Column: tc.column}, Anchor: editor.Position{Line: tc.line, Column: tc.column + units(tc.text)}}
			got, ok := m.sourceSelection()
			if !ok || got != want {
				t.Fatalf("to source: got %+v %v, want %+v", got, ok, want)
			}
			m.selectRange(match.start, match.start)
			if !m.restoreSelection(got) {
				t.Fatal("range lost")
			}
			sel := m.State().Selection
			if sel.Anchor() != match.end || sel.Head() != match.start || m.value() != tc.src || m.selectionMarkdown() != tc.text {
				t.Fatal(sel.Anchor(), sel.Head(), m.selectionMarkdown())
			}
			if rich.UndoDepth(m.State()) != 0 {
				t.Fatal("selection became an edit")
			}
		})
	}
}

func TestSelectionBoundaries(t *testing.T) {
	const src = "# 甲😀\n\npara\n\n[public](https://example.org/private) tail\n"
	m := openText(t, src)
	selectText := func(text string) editor.Selection {
		start := strings.Index(src, text)
		return editor.Selection{Anchor: sourcePosition(src, start), Head: sourcePosition(src, start+len(text))}
	}
	if m.restoreSelection(selectText("private")) || m.restoreSelection(selectText("# ")) {
		t.Fatal("selected hidden syntax as text")
	}
	if !m.restoreSelection(selectText("public")) || m.selectionMarkdown() != "public" {
		t.Fatal("included destination")
	}
	marked := selectText("[public](https://example.org/private)")
	if !m.restoreSelection(marked) {
		t.Fatal("lost complete link")
	}
	if got, ok := m.sourceSelection(); !ok || got != marked {
		t.Fatal(got)
	}
	m = openText(t, src)
	a, b := matches(m.base, "甲")[0], matches(m.base, "para")[0]
	m.selectRange(b.end, a.start)
	got, ok := m.sourceSelection()
	want := selectText("甲😀\n\npara")
	if !ok || got.Head != want.Anchor || got.Anchor != want.Head || !m.restoreSelection(got) {
		t.Fatal(got)
	}
	h := matches(m.base, "public")[0]
	m.selectRange(h.start+1, h.end+3)
	if _, ok := m.sourceSelection(); ok {
		t.Fatal("unsafe partial link selection")
	}
	m = openText(t, "![alt](x.png)\n")
	if !m.restoreSelection(editor.Selection{}) {
		t.Fatal("cannot leave source in an image-only file")
	}
	if s, ok := m.sourceSelection(); !ok || s.Head.Column != 13 || s.Anchor != (editor.Position{}) {
		t.Fatal(s)
	}
}

func TestSelectionReplace(t *testing.T) {
	testSelectionReplace(t, "下一步", true)
}

// Exercise keyboard dispatch and the saved Markdown, including cases where
// the editor handles the selection before falling back to character deletion.
func TestDeleteAfterTyping(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		keys        []string
		want        string
	}{
		{"backspace", "abc", []string{"backspace"}, "ab\n"},
		{"forward", "abc", []string{"left", "left", "delete"}, "ac\n"},
		{"selection", "abc", []string{"shift+left", "shift+left", "backspace"}, "a\n"},
		{"chinese", "中文", []string{"backspace"}, "中\n"},
		{"emoji", "ab👩\u200d💻", []string{"backspace"}, "ab\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, check := openSelectionFile(t, "", false)
			app.WaitFor("id:writing", time.Second)
			app.Type("role:textbox", tc.input)
			for _, key := range tc.keys {
				app.Key(key)
			}
			check(tc.want)
		})
	}
}

func TestSourceBackspace(t *testing.T) {
	app, check := openSelectionFile(t, "", true)
	app.WaitFor("id:source", time.Second)
	app.Type("role:textbox", "abc")
	app.Key("backspace")
	check("ab")
}

func TestSelectionTyping(t *testing.T) {
	testSelectionReplace(t, "next", false)
}

func TestSelectionTypingAcrossParagraphs(t *testing.T) {
	const src = "first\n\nkeep old tail\n\nlast\n"
	app, check := openSelectionFile(t, src, true)
	app.Press("id:search")
	app.Type("id:query", "old")
	app.Press("id:next")
	app.Press("id:close-search")
	app.Key("right")
	for range len("rst\n\nkeep old") {
		app.Key("shift+left")
	}
	app.Key("mod+/")
	app.WaitFor("id:writing", time.Second)
	app.Type("role:textbox", "你好a")
	const changed = "fi你好a tail\n\nlast\n"
	check(changed)
	app.Key("mod+z")
	check(src)
	app.Key("mod+shift+z")
	check(changed)
}

func openSelectionFile(t *testing.T, src string, source bool) (*nsgotest.App, func(string)) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "repeat.md")
	if err := os.WriteFile(path, []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := readDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return editorRoot(cx, launchRequest{doc: &d, source: source}) }, nsgotest.Locale("en"), nsgotest.Size(1040, 720))
	check := func(want string) {
		t.Helper()
		app.Key("mod+s")
		app.Advance(150 * time.Millisecond)
		if b, err := os.ReadFile(path); err != nil || string(b) != want {
			t.Fatalf("saved %q, want %q (%v)", b, want, err)
		}
	}
	return app, check
}

func testSelectionReplace(t *testing.T, replacement string, compose bool) {
	t.Helper()
	const src = "private\n\n[repeat](https://example.org/repeat) 中😀 **repeat** end\n"
	app, check := openSelectionFile(t, src, false)
	app.Press("id:search")
	app.Type("id:query", "repeat")
	app.Press("id:next")
	app.Press("id:next")
	app.Press("id:close-search")
	app.Key("mod+/")
	app.WaitFor("id:source", time.Second)
	app.Type("role:textbox", "new")
	changed := strings.Replace(src, "**repeat**", "**new**", 1)
	check(changed)
	for range 3 {
		app.Key("shift+left")
	}
	app.Key("mod+/")
	app.WaitFor("id:writing", time.Second)
	if compose {
		app.Compose("role:textbox", "xia")
		app.Commit("role:textbox", replacement)
	} else {
		app.Type("role:textbox", replacement)
	}
	check(strings.Replace(changed, "**new**", "**"+replacement+"**", 1))
	app.Key("mod+z")
	check(changed)
	app.Key("mod+/")
	app.Key("mod+z")
	check(src)
	app.Key("mod+/")
	app.Key("mod+shift+z")
	check(changed)
}

func TestSelectionSourceCopy(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses mock clipboard")
	}
	const raw = "private\n\nbefore [public](https://example.org/private) after"
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return editorRoot(cx, launchRequest{doc: &document{original: raw}, source: true})
	}, nsgotest.Locale("en"), nsgotest.Size(1040, 720))
	choose := func(q string) {
		t.Helper()
		app.Press("id:search")
		app.Type("id:query", q)
		app.Press("id:next")
		app.Press("id:close-search")
		app.Key("mod+shift+c")
		if app.Clipboard != q {
			t.Fatalf("search for %q selected %q", q, app.Clipboard)
		}
	}
	choose("example.org")
	app.Key("mod+/")
	app.Find("id:source")
	app.Find("text:Clear the selection to switch modes.")
	app.Key("mod+shift+c")
	if app.Clipboard != "example.org" {
		t.Fatal(app.Clipboard)
	}
	choose("public")
	app.Key("mod+/")
	app.Find("id:writing")
	app.Key("mod+shift+c")
	if app.Clipboard != "public" {
		t.Fatalf("copied hidden URL: %q", app.Clipboard)
	}
	app.Key("mod+/")
	app.Key("mod+shift+c")
	if app.Clipboard != "public" {
		t.Fatalf("source round trip: %q", app.Clipboard)
	}
	choose("after")
	app.Key("mod+/")
	app.Key("mod+shift+c")
	if app.Clipboard != "after" {
		t.Fatalf("same block: %q", app.Clipboard)
	}
	app.Key("mod+/")
	app.Key("mod+a")
	app.Key("mod+/")
	app.Key("mod+shift+c")
	if app.Clipboard != raw {
		t.Fatalf("select all: %q", app.Clipboard)
	}
	app.Key("mod+n")
	app.Type("role:textbox", "draft")
	app.Key("mod+/")
	app.Key("mod+shift+c")
	if strings.TrimSuffix(app.Clipboard, "\n") != "draft" {
		t.Fatalf("another manuscript: %q", app.Clipboard)
	}
}
