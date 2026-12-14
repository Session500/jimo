package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"jimo/apps/desktop/locales"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func compareSelectionMenu(app *nsgotest.App) {
	app.Press("id:file-menu")
	app.Hover("id:compare-menu")
	app.Advance(450 * time.Millisecond)
	app.Press("id:compare-selection")
}

func TestHandoffSelection(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses mock clipboard")
	}
	const src = "private\n\n[repeat](https://example.org/repeat) 中😀 **repeat** end\n"
	app, check := openSelectionFile(t, src, false)
	app.Clipboard = "替换"
	compareSelectionMenu(app)
	if app.Exists("id:comparison") {
		t.Fatal("empty selection fell back to whole draft")
	}
	app.Find("text:" + locales.In("en").SelectRange())
	app.Press("id:search")
	app.Type("id:query", "repeat")
	app.Press("id:next")
	app.Press("id:next")
	app.Press("id:close-search")
	compareSelectionMenu(app)
	app.WaitFor("id:use-0", time.Second)
	if !strings.Contains(app.Find("id:review-range").Text, "**⟦…⟧**") {
		t.Fatal("missing delimiter context")
	}
	app.Press("id:use-0")
	app.Press("id:apply-review")
	app.WaitFor("id:writing", time.Second)
	app.Advance(300 * time.Millisecond)
	want := strings.Replace(src, "**repeat**", "**替换**", 1)
	check(want)
	app.Key("mod+z")
	check(src)
	app.Key("mod+shift+z")
	check(want)
}

func TestHandoffRange(t *testing.T) {
	a := &reviewRange{Start: 1, End: 4}
	const src = "a甲a"
	for _, tc := range []struct {
		a     *reviewRange
		after string
	}{
		{&reviewRange{-1, 4}, src}, {&reviewRange{1, 2}, src}, {&reviewRange{3, 4}, src},
		{&reviewRange{0, 10}, src}, {a, "a"}, {a, "a乙b"}, {a, "b乙a"},
	} {
		if _, _, ok := tc.a.split(src, tc.after); ok {
			t.Fatal("invalid review", tc)
		}
	}
	if x, y, ok := a.split(src, "a乙a"); !ok || x != "甲" || y != "乙" {
		t.Fatal(x, y, ok)
	}
}

func TestHandoffRecovery(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses mock clipboard and recovery picker")
	}
	const src = "秘密😀first\n\nkeep old tail\n\nlast\n"
	dir := t.TempDir()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return editorWithData(cx, launchRequest{doc: &document{original: src}, source: true}, dir)
	}, nsgotest.Locale("en"), nsgotest.Size(1050, 770))
	app.Press("id:search")
	app.Type("id:query", "old")
	app.Press("id:next")
	app.Press("id:close-search")
	app.Key("right")
	for range len("rst\n\nkeep old") {
		app.Key("shift+left")
	}
	app.Clipboard = "新版\r\n\r\n修改"
	compareSelectionMenu(app)
	app.WaitFor("id:use-1", time.Second)
	app.Press("id:use-0")
	app.Advance(time.Second)
	paths, _ := filepath.Glob(filepath.Join(dir, "Drafts", "draft-*.json"))
	if len(paths) != 1 {
		t.Fatal(paths)
	}
	b, err := os.ReadFile(paths[0])
	var d draft
	const want = "秘密😀fi新版\n\n修改 tail\n\nlast\n"
	if err != nil || json.Unmarshal(b, &d) != nil || d.Span == nil || d.Schema != 2 || d.Source != src || d.Proposal == nil || *d.Proposal != want || !d.Chosen[0] || d.Chosen[1] {
		t.Fatal(string(b), err)
	}
	app.Key("escape")
	app.Advance(time.Second)
	p := filepath.Join(dir, "Drafts", "kept-ranged.json")
	if err := writeDraft(p, d); err != nil {
		t.Fatal(err)
	}
	app.Press("id:file-menu")
	app.Hover("id:recent-menu")
	app.Advance(550 * time.Millisecond)
	app.Press("id:recover-draft")
	app.Answer(0)
	app.Answer(1)
	app.WaitFor("id:apply-review", time.Second)
	app.Press("id:apply-review")
	app.WaitFor("id:writing", time.Second)
	app.Advance(300 * time.Millisecond)
	app.Key("mod+shift+c")
	// Both hunks were preserved, but only the first was selected.
	if app.Clipboard != "秘密😀fi新版\n\nkeep old tail\n\nlast\n" {
		t.Fatalf("recovered result %q", app.Clipboard)
	}
}

func TestHandoffClips(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("checks mock clipboard and recovery files")
	}
	const src = "# Visible\n\npublic\n\n# Internal\n\nsecret\n"
	dir := t.TempDir()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return editorWithData(cx, launchRequest{doc: &document{original: src}}, dir)
	}, nsgotest.Locale("en"), nsgotest.Size(1100, 900))
	app.Press("id:section-0")
	app.Press("id:clips")
	app.Press("id:clip-section")
	app.Type("id:clip-0-note", "check this")
	app.Press("id:close-clips")
	app.Press("id:section-1")
	app.Press("id:clips")
	app.Press("id:clip-section")
	app.Type("id:clip-1-note", "private")
	app.Press("id:clip-1-include")
	app.Press("id:clip-1-up")
	app.Press("id:clip-1-include")
	if !app.Find("id:review-clips").Props.Disabled {
		t.Fatal("empty delivery enabled")
	}
	app.Press("id:clip-1-include")
	app.Press("id:review-clips")
	app.WaitFor("id:clips-copy", time.Second)
	app.Press("id:clips-copy")
	if app.Clipboard != "# Visible\n\npublic\n\n> check this\n" {
		t.Fatalf("unexpected copy %q", app.Clipboard)
	}
	app.Advance(time.Second)
	paths, _ := filepath.Glob(filepath.Join(dir, "Drafts", "draft-*.json"))
	if len(paths) != 1 {
		t.Fatal(paths)
	}
	data, _ := os.ReadFile(paths[0])
	var d draft
	if json.Unmarshal(data, &d) != nil || d.Schema != 2 || len(d.Clips) != 2 || !d.Clips[0].Excluded || d.Clips[1].Excluded || d.Clips[0].Note != "private" {
		t.Fatal(string(data))
	}
}

func TestHandoffSectionPath(t *testing.T) {
	const src = "# A\n\n## Time\n\nold\n\n# B\n\n## Time\n\nold\n"
	idx := sectionIndex(src)
	c := excerpt{sectionKey: idx[1].key, note: "check"}
	got, ok := c.refreshed("# B\n\n## Time\n\nprivate\n\n# A\n\n## Time\n\nnew\n\n### More\n\npublic\n\n## Hidden\n\nsecret")
	if !ok || got.body != "## Time\n\nnew\n\n### More\n\npublic" || got.note != "check" || got.line != 8 {
		t.Fatal(got, ok)
	}
	for _, s := range []string{"# A\n\n## Time\n\nold\n\n## Time\n\nnew", src + src, "# B\n\n## Time\n\nnew"} {
		if _, ok := c.refreshed(s); ok {
			t.Fatal("ambiguous or missing path", s)
		}
	}
}

func TestHandoffSection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "schedule.md")
	write := func(v string) {
		t.Helper()
		if err := os.WriteFile(path, []byte("# Schedule\n\n"+v+"\n\n# Other\n\nsecret"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("08:30")
	doc, err := readDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return editorRoot(cx, launchRequest{doc: &doc}) }, nsgotest.Locale("zh-Hans"), nsgotest.Size(1100, 850))
	app.Press("id:section-0")
	app.Press("id:clips")
	app.Press("id:clip-section")
	app.Type("id:clip-0-note", "verify")
	app.Press("id:new")
	write("09:15")
	app.Press("id:review-clips")
	app.Press("id:clip-0-update")
	app.WaitFor("id:section-diff", time.Second)
	captureTest(t, app, "section-check")
	write("11:30")
	app.Press("id:apply-section")
	app.Advance(450 * time.Millisecond)
	app.WaitFor("text:# Schedule\n\n08:30", time.Second)
	app.Press("id:clip-0-update")
	app.WaitFor("id:section-diff", time.Second)
	app.Press("id:apply-section")
	app.Advance(450 * time.Millisecond)
	app.WaitFor("text:# Schedule\n\n11:30", time.Second)
	app.Press("id:review-clips")
	app.WaitFor("id:clips-copy", time.Second)
	if nsgotest.Target() == "" {
		app.Press("id:clips-copy")
		if app.Clipboard != "# Schedule\n\n11:30\n\n> verify\n" {
			t.Fatal(app.Clipboard)
		}
	}
}

func TestHandoffSaveCheck(t *testing.T) {
	dir, other := t.TempDir(), t.TempDir()
	src := filepath.Join(dir, "a.md")
	if err := os.WriteFile(src, nil, 0600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(other, "alias.md")
	if err := os.Link(src, alias); err != nil {
		t.Fatal(err)
	}
	first, second := filepath.Join(other, "b.md"), filepath.Join(other, "c.md")
	m := locales.In("ar")
	check := newSaveCheck(src, "[maps][ref]\n\n[ref]: maps/map.md#here\n\n![icon](image.png)", m)
	if check.warning == nil || !strings.Contains(check.warning.Error(), "maps/map.md#here") || !strings.Contains(check.warning.Error(), "image.png") || !strings.Contains(check.warning.Error(), m.SaveRelative()) {
		t.Fatal(check.warning)
	}
	if check.accept(filepath.Join(dir, "same.md")) != nil || check.accept(first) == nil || check.accept(second) == nil || check.accept(second) != nil || check.accept(alias) == nil || check.accept(alias) == nil {
		t.Fatal("invalid confirmation boundary")
	}
	check = newSaveCheck(src, "[a](#jump) [b](/root/a.md) [c](https://example.org) \n\n"+"~~~md\n[d](foo.png)\n~~~", m)
	if err := check.accept(first); err != nil {
		t.Fatal(err)
	}
}

func TestHandoffLink(t *testing.T) {
	const src = "# Intro\n\n[**A**](#gone) [B](#lost) [C](#intro) [D](https://example.org/)\n"
	policy := linkOptions{asText: map[int]bool{}}
	for _, target := range []string{"#gone", "#lost"} {
		_, err := renderDocument("intro", "", src, pageLayout{}, policy)
		link, ok := err.(*missingLink)
		if !ok || link.target != target {
			t.Fatal(err)
		}
		policy.asText[link.pos] = true
	}
	out, err := renderDocument("intro", "", src, pageLayout{}, policy)
	if err != nil || !bytes.Contains(out, []byte("<strong>A</strong> B ")) || bytes.Count(out, []byte("href=")) != 2 || !bytes.Contains(out, []byte("href=\"#intro\"")) {
		t.Fatal("missing label, lost valid link or dead link", err)
	}
	p := proof{sourceHash: textHash(src), title: "intro", policy: policy, digest: sha256.Sum256(out)}
	if p.check(document{}, src) != nil || p.check(document{}, strings.Replace(src, "#lost", "#dead", 1)) == nil {
		t.Fatal("proof not bound to original bytes")
	}
	if _, err := printDocument("intro", "", src); err == nil {
		t.Fatal("strict export changed")
	}
	if _, err := renderDocument("intro", "", src+"\n[bad](javascript:bad)", pageLayout{}, policy); err == nil {
		t.Fatal("unsafe target allowed")
	}
}

func TestHandoffLanguages(t *testing.T) {
	for _, tag := range locales.Catalog.Languages() {
		m := locales.In(tag)
		for _, s := range []string{m.CompareSelection(), m.SelectRange(), m.IncludeClip(), m.SaveRelative(), m.PdfLinkText(), m.ShowInFinder(), m.LatestSection(), m.LatestRow(), m.RecheckClip(), m.ReplaceImage()} {
			if strings.TrimSpace(s) == "" {
				t.Fatal(tag)
			}
		}
	}
}
func TestHandoffPDF(t *testing.T) {
	if os.Getenv("JIMO_TEST_PDF") == "" {
		t.Skip("opt-in native PDF test")
	}
	const src = "# مقدمة\n\n[نص](#lost) [**كلمة**](#gone) [OK](#target)\n\n# Target\n\nDone\n"
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return editorRoot(cx, launchRequest{doc: &document{original: src}}) }, nsgotest.Locale("ar"), nsgotest.Size(1000, 720))
	app.Key("mod+p")
	for i := range 2 {
		app.WaitFor("id:pdf-link-text", 2*time.Second)
		if i == 0 {
			captureTest(t, app, "pdf-repair-ar")
		}
		app.Press("id:pdf-link-text")
		app.Advance(450 * time.Millisecond)
	}
	waitForPDF := func() {
		t.Helper()
		for range 140 {
			app.Advance(100 * time.Millisecond)
			if app.Exists("id:pdf-save") && !app.Find("id:pdf-save").Props.Disabled {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("missing PDF preview", app.Alerts())
	}
	waitForPDF()
	app.Press("id:page-numbers")
	waitForPDF()
	captureTest(t, app, "pdf-labels-ar")
	if nsgotest.Target() != "" {
		return
	}
	out := filepath.Join(t.TempDir(), "إخراج.pdf")
	app.SaveFile = func(nsgotest.FileSave) string { return "" }
	app.Press("id:pdf-save")
	if app.Exists("id:show-export") {
		t.Fatal("cancelled save exposed a path")
	}
	app.SaveFile = func(nsgotest.FileSave) string { return out }
	app.Press("id:pdf-save")
	data, err := os.ReadFile(out)
	if err != nil || !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatal(err)
	}
	if len(app.RevealedFiles) != 0 {
		t.Fatal("opened Finder automatically")
	}
	app.Press("id:show-export")
	if len(app.RevealedFiles) != 1 || app.RevealedFiles[0] != out {
		t.Fatal(app.RevealedFiles)
	}
	app.Advance(7 * time.Second)
	if app.Exists("id:show-export") {
		t.Fatal("stale export path")
	}
	app.Key("mod+shift+c")
	if app.Clipboard != src {
		t.Fatal("source changed", app.Clipboard)
	}
	app.Key("mod+p")
	app.WaitFor("id:pdf-link-text", 2*time.Second)
}

func TestHandoffOmittedSource(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("mock file picker and alerts")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "secret.md")
	if err := os.WriteFile(src, []byte("new secret"), 0600); err != nil {
		t.Fatal(err)
	}
	d := draft{Schema: 2, Source: "Plan", Clips: []savedClip{
		{Body: "old secret", Path: src, Excluded: true},
		{Body: "public", Current: true, Version: textHash("Plan")},
	}}
	if err := writeDraft(filepath.Join(dir, "Drafts", "kept-test.json"), d); err != nil {
		t.Fatal(err)
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return editorWithData(cx, launchRequest{}, dir) }, nsgotest.Locale("en"), nsgotest.Size(1100, 800))
	app.Press("id:file-menu")
	app.Hover("id:recent-menu")
	app.Advance(550 * time.Millisecond)
	app.Press("id:recover-draft")
	app.Answer(0)
	app.Press("id:review-clips")
	app.WaitFor("id:clips-save", time.Second)
	app.SaveFile = func(nsgotest.FileSave) string { return src }
	app.Press("id:clips-save")
	app.Answer(0)
	if data, err := os.ReadFile(src); err != nil || string(data) != "new secret" {
		t.Fatal("overwrote hidden source", err)
	}
	app.Press("id:clips-copy")
	if app.Clipboard != "public\n" {
		t.Fatal(app.Clipboard)
	}
	app.Advance(time.Second)
	paths, _ := filepath.Glob(filepath.Join(dir, "Drafts", "draft-*.json"))
	if len(paths) != 1 {
		t.Fatal("lost pending clips")
	}
}

func TestHandoffReadingPosition(t *testing.T) {
	const before = "# Plan\n\n## North\n\n08:00\n\n## South\n\n08:00\n\n## End\n\nNotes\n"
	for _, tc := range []struct {
		src        string
		line, want int
	}{
		{"# Plan\n\n## South\n\n08:00\n\n## North\n\n09:00\n", 4, 6},
		{"# Plan\n\n## South\n\n08:00\n\n## End\n", 4, 2},
		{"# Plan\n\n## North\n\n08:00\n\n## End\n\nNotes", 8, 6},
	} {
		if got := relocated(before, tc.src, tc.line); got != tc.want {
			t.Errorf("position %d, want %d", got, tc.want)
		}
	}
}

func TestHandoffPartialDeliveryStaysPending(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("mock clipboard and close alerts")
	}
	app, _ := openSelectionFile(t, "# One\n\npublic\n\n# Two\n\nprivate\n", false)
	for i := range 2 {
		if i == 1 {
			app.Press("id:close-clips")
		}
		app.Press([]string{"id:section-0", "id:section-1"}[i])
		app.Press("id:clips")
		app.Press("id:clip-section")
	}
	app.Press("id:clip-1-include")
	app.Press("id:review-clips")
	app.Press("id:clips-copy")
	app.Advance(time.Second)
	if app.Clipboard != "# One\n\npublic\n" {
		t.Fatal(app.Clipboard)
	}
	app.Key("mod+w")
	if len(app.Alerts()) == 0 {
		t.Fatal("closing silently dropped an excluded clip")
	}
	app.Answer(2)
}
