package main

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"jimo/apps/desktop/locales"

	rich "github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const readerSample = "# 手册\n\n## 志愿者\n地点\n| 日期 | 时间 |\n| :--- | ---: |\n| 周六 | 08:30 |\n| 周日 | 09:15 |\n\n### 雨天\n\n去[大厅](https://example.org/room)。\n\n## 内部记录\n\n人员安排\n"

func TestSelectionSectionAndTable(t *testing.T) {
	m := openText(t, readerSample)
	h := matches(m.base, "08:30")[0]
	m.selectRange(h.start, h.start)
	row, _ := m.currentBlock()
	if row != "| 日期 | 时间 |\n| :--- | ---: |\n| 周六 | 08:30 |" {
		t.Fatalf("row %q", row)
	}
	section, body := sectionAt(m.value(), m.sourceLine())
	if section.title != "志愿者" || !strings.Contains(body, "### 雨天") || strings.Contains(body, "内部") {
		t.Fatalf("section %q", body)
	}
	m.selectRange(h.start, h.end)
	if got := m.selectionMarkdown(); got != "08:30" {
		t.Fatal(got)
	}
	h = matches(m.base, "大厅")[0]
	m.selectRange(h.end, h.start)
	if got := m.selectionMarkdown(); got != "[大厅](https://example.org/room)" {
		t.Fatal(got)
	}
	out := combine([]excerpt{{body: row, title: "志愿者"}, {body: m.selectionMarkdown(), note: "核对"}}, true)
	if strings.Contains(out, "周日") || !strings.Contains(out, "## 志愿者") || !strings.Contains(out, "> 核对") {
		t.Fatal(out)
	}
	m.selectRange(h.end, h.end)
	end := m.base.Content.Size - 1
	m.selectRange(end, end)
	m.TypeText("!", nil)
	if got := m.value(); got != strings.TrimSuffix(readerSample, "\n")+"!\n" {
		t.Fatalf("source changed %q", got)
	}
}

func TestPasteTildeFence(t *testing.T) {
	m := openText(t, "")
	m.Paste("~~~go\nfunc main() {}\n~~~\n", "")
	for _, doc := range []*manuscript{m, openText(t, m.value())} {
		block := doc.State().Doc.FirstChild()
		if block.Type.Name != "codeBlock" || block.AttrStr("language") != "go" || block.TextContent() != "func main() {}" {
			t.Fatalf("lost pasted code block: %s", doc.JSON())
		}
	}
}

func TestEditedCodeFences(t *testing.T) {
	for _, src := range []string{"````md\n```go\nhello\n```\nend\n````\n", "Type ``a`b`` now.\n"} {
		m := openText(t, src)
		end := m.base.Content.Size - 1
		m.selectRange(end, end)
		m.TypeText("!", nil)
		if parsed, err := rich.ParseMarkdown(m.State().Schema, m.value()); err != nil || parsed.ChildCount() != 1 || !parsed.FirstChild().Eq(m.State().Doc.FirstChild()) {
			t.Fatalf("code no longer round trips %q %s %s", m.value(), m.JSON(), openText(t, m.value()).JSON())
		}
	}
}

func TestMarkdownLinkPaths(t *testing.T) {
	for target, want := range map[string]bool{"../other.md": true, "notes.md#title": true, "/root/other.md": false, "file:///C:/notes.md": false} {
		u, err := url.Parse(target)
		if err != nil || markdownLink(u) != want {
			t.Errorf("markdownLink(%q) should return %v", target, want)
		}
	}
}

func TestHeadingLinksAndRelocation(t *testing.T) {
	ids := headingIDs([]string{"Security & Compliance", "说明", "说明", "说明-1"})
	if resolveID(ids, "security-compliance") != 0 || resolveID(ids, "说明-1") != 2 || resolveID(ids, "说明-1-1") != 3 {
		t.Fatal(ids)
	}
	if relocated("# A\n1\n2", "# A\n0\n1\n2", 2) != 3 {
		t.Fatal("lost anchor")
	}
	if relocated("# A\n1\n2", "# A\n0\n1\n1", 1) != 0 {
		t.Fatal("ambiguous anchor")
	}
}

func captureTest(t *testing.T, app *nsgotest.App, name string) {
	t.Helper()
	if dir := os.Getenv("JIMO_CAPTURE"); dir != "" && nsgotest.Target() == "macos" {
		app.Advance(450 * time.Millisecond)
		if err := os.WriteFile(filepath.Join(dir, name+".png"), app.CapturePNG(), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLanguageSwitch(t *testing.T) {
	app := nsgotest.Start(t, root, nsgotest.Size(800, 480), nsgotest.Locale("en-US"))
	app.Press("id:new")
	app.Type("role:textbox", "draft")
	for _, tag := range append(locales.Catalog.Languages(), "") {
		app.Press("id:language")
		app.WaitFor("id:language-results", time.Second)
		if tag != "" {
			app.Type("id:language-results >> role:textbox", tag)
			app.WaitFor("id:lang-"+tag, time.Second)
			app.Key("enter")
		} else {
			app.Press("id:lang-system")
		}
		app.WaitForGone("id:language-results", time.Second)
		// OnClose applies the choice after the popup disappears. Wait for the new UI.
		app.WaitFor("text:"+locales.In(tag).NoHeadings(), 2*time.Second)
		app.WaitFor("id:rich-editor-content >> text:draft", 2*time.Second)
		app.Hover("id:file-menu")
		app.Press("id:file-menu")
		app.WaitFor("text:"+locales.In(tag).ExportPdf(), time.Second)
		if lang, ok := app.Storage().GetItem(languageKey); lang != tag || ok != (tag != "") {
			t.Fatalf("selected %q, storage = %q, present = %t", tag, lang, ok)
		}
		if tag == "ar" || tag == "de" || tag == "hi" || tag == "th" || tag == "ja" {
			captureTest(t, app, "language-"+tag)
		}
		app.Key("escape")
		app.WaitForGone("id:focus-from-menu", time.Second)
	}
}

func TestClipWorkflow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "handbook.md")
	if err := os.WriteFile(path, []byte(readerSample), 0600); err != nil {
		t.Fatal(err)
	}
	app := nsgotest.Start(t, root, nsgotest.Size(1100, 780), nsgotest.Locale("zh-Hans"))
	app.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{{Path: path}} }
	app.Press("id:open")
	app.WaitFor("id:section-2", time.Second)
	app.Press("id:section-1")
	app.Press("id:clips")
	app.Press("id:clip-section")
	app.Find("id:clip-0-source")
	app.Type("id:clip-0-note", "Meet early")
	captureTest(t, app, "clips")
	app.Press("id:new")
	if err := os.WriteFile(path, []byte(strings.Replace(readerSample, "08:30", "11:00", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	app.Press("id:review-clips")
	app.WaitFor("id:clip-0-keep", time.Second)
	app.Press("id:clip-0-keep")
	app.Press("id:review-clips")
	app.WaitFor("id:clips-text", time.Second)
	captureTest(t, app, "review")
	if nsgotest.Target() != "" {
		return
	}
	out := filepath.Join(t.TempDir(), "clips.md")
	app.SaveFile = func(nsgotest.FileSave) string { return out }
	app.Press("id:clips-save")
	data, err := os.ReadFile(out)
	if err != nil || !strings.HasPrefix(string(data), "## 手册\n\n## 志愿者") || !strings.Contains(string(data), "08:30") || strings.Contains(string(data), "内部记录") || !strings.Contains(string(data), "> Meet early") {
		t.Fatalf("saved %q %v", data, err)
	}
}

func TestExternalChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "doc.md")
	update := func(v string) {
		if err := os.WriteFile(path, []byte(v), 0600); err != nil {
			t.Fatal(err)
		}
	}
	update("# Test\n\nfirst")
	doc, err := readDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return editorRoot(cx, launchRequest{doc: &doc}) }, nsgotest.Size(1000, 700), nsgotest.Locale("en"))
	run := func() {
		for range 4 {
			app.Advance(1300 * time.Millisecond)
			time.Sleep(20 * time.Millisecond)
		}
		app.WaitFor("id:compare", 2*time.Second)
	}
	update("# New\n\nsecond")
	run()
	app.Find("id:section-0 >> text:New")
	app.Press("id:compare")
	app.WaitFor("id:disk-diff", time.Second)
	captureTest(t, app, "diff")
	app.Key("escape")
	app.Advance(300 * time.Millisecond)
	app.Press("id:section-0")
	app.Type("role:textbox", "Local ")
	update("# Third")
	run()
	app.Find("id:section-0 >> text:Local New")
	app.Press("id:compare")
	app.Press("id:review-perspective")
	app.Press("text:Previous version → Current draft")
	app.WaitFor("id:base-diff", time.Second)
	captureTest(t, app, "conflict")
	app.Key("escape")
	app.Advance(350 * time.Millisecond)
	app.Key("mod+s")
	if len(app.Alerts()) == 0 {
		t.Fatal("must guard against overwriting disk")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "# Third" {
		t.Fatal(string(b), err)
	}
}
