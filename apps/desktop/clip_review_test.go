package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"jimo/apps/desktop/locales"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestClipProblems(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []clipProblem
	}{
		{"relative", "## Note\n\n[see](../notes.md#plan) ![图](pic%20one.png)\n\n[file](file:///tmp/out.txt)",
			[]clipProblem{{clipAttachment, 2, "../notes.md#plan"}, {clipAttachment, 2, "pic%20one.png"}, {clipAttachment, 4, "file:///tmp/out.txt"}}},
		{"remote", "[OK](https://example.org) ![web](http://e.com/x.png) <mailto:hi@example.org> <hi@example.org> https://example.com [call](tel:12345) ![inline](data:image/png;base64,QQ==)", nil},
		{"code", "`[^x] [a][b] [go](story.md)`\n\n```md\n[^a] ![alt](foo.png)\n```\n\n    [foo](file.md)\n\n$[^x]$ ", nil},
		{"escaped", "\\[^a] \\[link][x] [ordinary] - [ ] task\n\n- [x] done", nil},
		{"footnotes", "x[^a] y[^A] z[^c]\n\n[^a]: [see](./a.md)\n",
			[]clipProblem{{clipDefinition, 0, "[^A]"}, {clipDefinition, 0, "[^c]"}, {clipAttachment, 2, "./a.md"}}},
		{"markdown", "[Help][guide] [more][] ![image][icon]\n\n[icon]: files/logo.png",
			[]clipProblem{{clipDefinition, 0, "[Help][guide]"}, {clipDefinition, 0, "[more][]"}, {clipAttachment, 0, "files/logo.png"}}},
		{"duplicates", "Use[^x]\n\n[^x]: early\n\n[^x]: late\n\n[A]: /first\n\n[a]: /second",
			[]clipProblem{{clipDuplicate, 4, "[^x]"}, {clipDuplicate, 8, "[a]"}}},
		{"anchors", "[安全](#%E5%AE%89%E5%85%A8) [go](#next-1) [lost](#third)\n\n## 安全\n\n## Next\n\n## Next\n",
			[]clipProblem{{clipAnchor, 0, "#third"}}},
		{"cells", "|Key|When|\n|---|---|\n|ABC|08:30[^time]|", []clipProblem{{clipDefinition, 2, "[^time]"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := clipProblems(tc.src); !slices.Equal(got, tc.want) {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestClipCombinedReferences(t *testing.T) {
	parts := []excerpt{
		{body: "Read [help][guide] [return](#arrival) at 08:30[^time].", note: "[internal](private.md)", resolved: true},
		{title: "Arrival", body: "[^time]: UTC+7\n\n[guide]: https://example.org"},
	}
	if got := clipProblems(combine(parts, true)); len(got) != 0 {
		t.Fatal(got)
	}
	parts[0].resolved = false
	want := []clipProblem{{clipAnchor, 0, "#arrival"}, {clipAttachment, 2, "private.md"}}
	if got := clipProblems(combine(parts, false)); !slices.Equal(got, want) {
		t.Fatal(got)
	}
}

const clipExample = "# Travel\n\n[Map](maps/main.md) and [meet](#gate) at 08:30[^time].\n\n# Other\n\nNot for sharing.\n"

func openClipReview(t *testing.T, doc document, lang string) *nsgotest.App {
	t.Helper()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return editorRoot(cx, launchRequest{doc: &doc}) }, nsgotest.Locale(lang), nsgotest.Size(800, 480))
	app.Press("id:clips")
	app.Press("id:clip-section")
	app.Press("id:review-clips")
	app.WaitFor("id:clips-text", time.Second)
	app.Advance(350 * time.Millisecond)
	return app
}

func editCopy(app *nsgotest.App, text string) {
	app.Focus("id:clips-text")
	app.Key("mod+a")
	app.Type("id:clips-text", text)
}

func TestClipReviewCopy(t *testing.T) {
	app := openClipReview(t, document{original: clipExample}, "zh-Hans")
	for i, target := range []string{"maps/main.md", "#gate", "[^time]", "maps/main.md"} {
		msg := app.WaitFor("id:clip-problem", time.Second).Text
		if !strings.Contains(msg, target) || !strings.Contains(msg, "L3") {
			t.Fatalf("%d: %q", i, msg)
		}
		if i == 0 {
			captureTest(t, app, "clip-warning")
		}
		if i < 3 {
			app.Press("id:clip-next")
		}
	}
	app.Press("id:clip-prev")
	if msg := app.Find("id:clip-problem").Text; !strings.Contains(msg, "[^time]") {
		t.Fatal("previous", msg)
	}
	app.Press("id:clip-jump")
	if msg := app.Find("id:clip-problem").Text; !strings.Contains(msg, "[^time]") {
		t.Fatal("jump", msg)
	}
	sel := app.Find("id:clips-text").Selection
	if nsgotest.Target() == "" && sel.End-sel.Start != len("[^time]") {
		t.Fatalf("jump selection %+v", sel)
	}
	editCopy(app, "[map](https://example.org) · 08:30")
	app.WaitForGone("id:clip-problem", time.Second)
	captureTest(t, app, "clip-ready")
	if nsgotest.Target() != "" {
		return
	}
	app.Press("id:clips-copy")
	if app.Clipboard != "[map](https://example.org) · 08:30" {
		t.Fatalf("clipboard %q", app.Clipboard)
	}
	app.WaitForGone("id:clips-preview", time.Second)
	app.Press("id:review-clips")
	app.WaitFor("id:clip-problem", time.Second)
	app.Press("id:clips-copy")
	if app.Clipboard != strings.Split(clipExample, "\n\n# Other")[0]+"\n" {
		t.Fatalf("clip mutated or extra bytes: %q", app.Clipboard)
	}
	app.WaitForGone("id:clips-preview", time.Second)
	app.Advance(400 * time.Millisecond)
	app.Key("mod+shift+c")
	if app.Clipboard != clipExample {
		t.Fatal("original changed", app.Clipboard)
	}
}

func TestClipReviewRTL(t *testing.T) {
	app := openClipReview(t, document{original: "# الدليل\n\n[الخريطة](files/map.png) [عودة](#gate) [^time]\n"}, "ar")
	msg := app.WaitFor("id:clip-problem", time.Second).Text
	if !strings.Contains(msg, locales.In("ar").Dependency()) {
		t.Error(msg)
	}
	captureTest(t, app, "clip-ar")
	app.Press("id:clip-next")
	if !strings.Contains(app.Find("id:clip-problem").Text, "#gate") {
		t.Error("failed to advance")
	}
}

func TestClipReviewSave(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("mock file picker and alerts")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "source.md")
	if err := os.WriteFile(path, []byte(clipExample), 0600); err != nil {
		t.Fatal(err)
	}
	doc, err := readDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	app := openClipReview(t, doc, "en")
	editCopy(app, "   ")
	if !app.Find("id:clips-copy").Props.Disabled || !app.Find("id:clips-save").Props.Disabled {
		t.Fatal("empty draft was deliverable")
	}
	const revised = "08:30 · Meet at the gate."
	editCopy(app, revised)
	app.SaveFile = func(nsgotest.FileSave) string { return "" }
	app.Press("id:clips-save")
	app.WaitFor("id:clips-text", time.Second)
	out := filepath.Join(dir, "new.md")
	const update = "# New plan\n"
	app.SaveFile = func(nsgotest.FileSave) string {
		if err := os.WriteFile(path, []byte(update), 0600); err != nil {
			t.Fatal(err)
		}
		return out
	}
	app.Press("id:clips-save")
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("stale draft written", err)
	}
	if len(app.Alerts()) == 0 {
		t.Fatal("no changed source warning")
	}
	app.Answer(0)
	app.WaitFor("id:clips-text", time.Second)
	app.Press("id:clips-copy")
	app.Answer(1)
	if app.Clipboard == revised {
		t.Fatal("copied before confirmation")
	}
	app.Press("id:clips-save")
	app.Answer(0)
	app.WaitFor("id:clips-text", time.Second)
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("keeping snapshot also saved")
	}
	app.SaveFile = func(nsgotest.FileSave) string { return out }
	app.Press("id:clips-save")
	if data, err := os.ReadFile(out); err != nil || string(data) != revised {
		t.Fatalf("lost draft %q %v", data, err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != update {
		t.Fatal("overwrote source")
	}
}

func TestClipReviewDismiss(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("mock alerts")
	}
	app := openClipReview(t, document{original: clipExample}, "en")
	editCopy(app, "revised")
	app.Key("escape")
	if len(app.Alerts()) == 0 {
		t.Fatal("escape discarded edits")
	}
	app.Answer(1)
	app.WaitFor("id:clips-text", time.Second)
	app.RequestQuit(false)
	if len(app.Alerts()) != 1 || !app.Exists("id:clips-text") {
		t.Fatal("quit lost the edited copy")
	}
	app.Answer(1)
	app.Press("id:clips-copy")
	if app.Clipboard != "revised" {
		t.Fatal("draft lost after cancel")
	}
	app.Press("id:review-clips")
	editCopy(app, "second")
	app.Press("id:clips-cancel")
	app.Answer(0)
	app.WaitForGone("id:clips-preview", time.Second)
	app.Press("id:review-clips")
	app.WaitFor("id:clip-problem", time.Second)
}

func TestClipSelection(t *testing.T) {
	const src = "🌏 First\nمرحبا [链接](notes/图片.png) and [info][pdf].\n"
	p := clipProblem{clipAttachment, 1, "notes/图片.png"}
	start, end := p.selection(src)
	if start != units("🌏 First\nمرحبا [链接](") || end-start != units(p.target) {
		t.Errorf("selection %d–%d", start, end)
	}
	p.target = "elsewhere.pdf"
	start, end = p.selection(src)
	if start != units("🌏 First\n") || end != start {
		t.Error("no fallback", start, end)
	}
}

func TestClipLanguages(t *testing.T) {
	for _, tag := range locales.Catalog.Languages() {
		m := locales.In(tag)
		if m.EditCopy() == "" || m.Dependency() == "" || m.MissingDefinition() == m.DuplicateDefinition() || m.MissingDefinition() == "" || m.DuplicateDefinition() == "" {
			t.Errorf("missing or ambiguous copy labels for %q", tag)
		}
	}
}

func TestClipReviewShortcuts(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("mock file picker and clipboard")
	}
	dir := t.TempDir()
	original := filepath.Join(dir, "source.md")
	if err := os.WriteFile(original, []byte(clipExample), 0600); err != nil {
		t.Fatal(err)
	}
	doc, err := readDocument(original)
	if err != nil {
		t.Fatal(err)
	}
	app := openClipReview(t, doc, "en")
	const edited = "Edited copy · 明天"
	editCopy(app, edited)
	app.SaveFile = func(nsgotest.FileSave) string { return original }
	app.Key("mod+s")
	if len(app.Alerts()) != 1 {
		t.Fatal("missing overwrite guard", app.Alerts())
	}
	app.Answer(0)
	app.WaitFor("id:clips-text", time.Second)
	out := filepath.Join(dir, "clips.md")
	app.SaveFile = func(nsgotest.FileSave) string { return out }
	app.Key("mod+shift+s")
	if b, err := os.ReadFile(out); err != nil || string(b) != edited {
		t.Fatalf("copy %q %v", b, err)
	}
	if b, err := os.ReadFile(original); err != nil || string(b) != clipExample {
		t.Fatalf("manuscript %q %v", b, err)
	}
	app.WaitForGone("id:clips-text", time.Second)
	app.Press("id:review-clips")
	editCopy(app, "only this")
	app.Key("mod+shift+c")
	if app.Clipboard != "only this" {
		t.Fatalf("clipboard %q", app.Clipboard)
	}
}
