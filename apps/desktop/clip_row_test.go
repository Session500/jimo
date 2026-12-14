package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const shiftTable = "| Day | Time |\n| --- | --- |\n| Sat | 08:30 |\n| Sun | 09:00 |\n"
const shiftSource = "# Guide\n\n## Delivery\n\n### Drivers\n\nCheck in\n" + shiftTable

func TestRowIdentity(t *testing.T) {
	rows := tableRows(shiftSource, sectionIndex(shiftSource))
	if len(rows) != 2 || rows[0].line != 9 || rows[0].key == [32]byte{} || rows[0].key == rows[1].key {
		t.Fatal(rows)
	}
	c := excerpt{rowKey: rows[0].key, body: rows[0].markdown(), note: "check"}
	newSrc := strings.Replace(shiftSource, "| Sat | 08:30 |\n| Sun | 09:00 |", "| Sun | 09:00 |\n| Sat | 11:15 |", 1) + "\n### Other\n\n" + shiftTable
	got, ok := c.refreshed(newSrc)
	if !ok || got.note != "check" || got.line != 10 || got.body != "| Day | Time |\n| --- | --- |\n| Sat | 11:15 |" {
		t.Fatal(got)
	}
	for _, s := range []string{
		strings.Replace(shiftSource, "Sun", "Sat", 1),
		shiftSource + "\n" + shiftTable,
		shiftSource + "\n### Drivers\n\nnone",
		strings.Replace(shiftSource, "Day", "Driver", 1),
		strings.Replace(shiftSource, "Delivery", "Orders", 1),
		strings.Replace(shiftSource, "Sat", "", 1),
		"~~~md\n" + shiftSource + "~~~",
	} {
		if _, ok := c.refreshed(s); ok {
			t.Fatalf("ambiguous or missing row matched in %q", s)
		}
		for _, r := range tableRows(s, sectionIndex(s)) {
			if r.key == c.rowKey {
				t.Fatalf("ambiguous key reusable in %q", s)
			}
		}
	}
	if got := tableRows(shiftTable, nil); len(got) != 2 || got[1].key == [32]byte{} {
		t.Fatal(got)
	}
}

func TestClipHeadingTrail(t *testing.T) {
	items := sectionIndex("# Guide\n\n## [Orders](private.md)\n\n### Drivers\n\nMeet\n\n## Sales\n\nprice")
	if got := headingTrail(items, 6, 6, false); got != "Guide › Orders › Drivers" {
		t.Fatal(got)
	}
	if got := headingTrail(items, 4, 4, true); got != "Guide › Orders" {
		t.Fatal(got)
	}
	if got := headingTrail(items, 6, 10, false); got != "" {
		t.Fatal(got)
	}
	if got := headingTrail(items, 10, 10, false); got != "Guide › Sales" {
		t.Fatal(got)
	}
}

func TestRowHandoff(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "private-name.md")
	write := func(times string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(strings.Replace(shiftSource, "08:30", times, 1)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("08:30")
	doc, err := readDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return editorWithData(cx, launchRequest{doc: &doc}, dir) }, nsgotest.Locale("zh-Hans"), nsgotest.Size(1120, 920))
	app.Press("id:search")
	app.Type("id:query", "08:30")
	app.Press("id:next")
	app.Press("id:close-search")
	app.Press("id:table-menu")
	app.Press("id:clip-row")
	app.Press("id:clips")
	app.WaitFor("id:clip-0-note", time.Second)
	app.Type("id:clip-0-note", "verify")
	app.Advance(time.Second)
	files, _ := filepath.Glob(filepath.Join(dir, "Drafts", "draft-*.json"))
	if len(files) != 1 {
		t.Fatal(files)
	}
	data, _ := os.ReadFile(files[0])
	var d draft
	if json.Unmarshal(data, &d) != nil || len(d.Clips) != 1 || d.Clips[0].RowKey == [32]byte{} || d.Clips[0].Line != 9 || d.Clips[0].SectionKey != [32]byte{} {
		t.Fatal(string(data))
	}
	app.Press("id:new")
	write("09:15")
	app.Press("id:review-clips")
	app.Press("id:clip-0-keep")
	app.Press("id:clip-0-recheck")
	app.Press("id:clip-0-update")
	app.WaitFor("id:section-diff", time.Second)
	captureTest(t, app, "row-review")
	write("11:30")
	app.Press("id:apply-section")
	app.Advance(500 * time.Millisecond)
	app.Press("id:clip-0-update")
	app.WaitFor("id:section-diff", time.Second)
	app.Press("id:apply-section")
	app.Advance(500 * time.Millisecond)
	app.Press("id:review-clips")
	app.WaitFor("id:clips-copy", time.Second)
	if nsgotest.Target() != "" {
		return
	}
	app.Press("id:clips-copy")
	const body = "| Day | Time |\n| --- | --- |\n| Sat | 11:30 |\n\n> verify\n"
	if app.Clipboard != "## Guide › Delivery › Drivers\n\n"+body {
		t.Fatalf("outgoing %q", app.Clipboard)
	}
	app.Advance(400 * time.Millisecond)
	app.Press("id:clip-headings")
	app.Press("id:review-clips")
	app.Press("id:clips-copy")
	if app.Clipboard != body {
		t.Fatal(app.Clipboard)
	}
}

func TestRowNavigation(t *testing.T) {
	for _, src := range []string{shiftSource, strings.TrimSuffix(shiftSource, "\n")} {
		m := openText(t, src)
		for _, want := range []int{10, 9, 10} {
			m.moveToLine(want)
			if got, ok := m.dataRow(); !ok || got != want {
				t.Fatalf("wanted row at %d got %d, %v", want, got, ok)
			}
		}
	}
}

func TestHeadingTrailStaysText(t *testing.T) {
	for _, s := range []string{"# Title <!--private-->", "## `![x](private.png)`", "## `[secret](file.md)`"} {
		body := combine([]excerpt{{title: headingTrail(sectionIndex(s), 1, 1, false), body: "selected"}}, true)
		if strings.Contains(body, "<!--") || len(clipProblems(body)) != 0 {
			t.Errorf("heading introduced markup %q", body)
		}
	}
}
