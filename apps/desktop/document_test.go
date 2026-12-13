package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func openText(t *testing.T, v string) *manuscript {
	t.Helper()
	m, err := parse(v, nil)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestRichRoundTrip(t *testing.T) {
	const src = "题目\n====\n\n* [x] first\n* [ ] second\n\n| A | B |\n|:---|---:|\n| x | y |\n\n正文"
	m := openText(t, src)
	if m.value() != src {
		t.Fatal("opening normalized source")
	}
	if len(outline(m.base)) != 1 || m.base.Child(2).Type.Name != "table" {
		t.Fatal(m.JSON())
	}
	end := m.base.Content.Size - 1
	m.selectRange(end, end)
	m.TypeText("新增", nil)
	if got := m.value(); got != src+"新增" {
		t.Fatalf("edited %q, kept %d blocks", got, len(m.blocks))
	}
	if !m.RunNamed("undo", nil) || m.value() != src {
		t.Fatalf("undo %q", m.value())
	}
	if !m.RunNamed("redo", nil) || m.value() != src+"新增" {
		t.Fatal("redo")
	}
}

func TestTyping(t *testing.T) {
	m := openText(t, "")
	for _, r := range "## 记录" {
		m.TypeText(string(r), nil)
	}
	if m.value() != "## 记录\n" {
		t.Fatalf("heading %q", m.value())
	}
	m.HandleKey("Enter")
	for _, r := range "**重点**" {
		m.TypeText(string(r), nil)
	}
	if !strings.Contains(m.value(), "**重点**") {
		t.Fatal(m.value())
	}
	m.Paste("\n\n- [ ] task\n- [x] done", "")
	if !strings.Contains(m.value(), "[x] done") {
		t.Fatal(m.value())
	}
}

func TestSearchAcrossMarks(t *testing.T) {
	m := openText(t, "𠀀中文**Ab**c\n\nabc")
	hits := matches(m.base, "abc")
	if len(hits) != 2 || hits[0] != (match{5, 8}) {
		t.Fatal(hits)
	}
	m.selectRange(hits[0].start, hits[0].end)
	if text, _ := m.Copy(); text != "Abc" {
		t.Fatalf("%q", text)
	}
}

func TestInlineInput(t *testing.T) {
	for _, text := range []string{"正文**加粗**继续", "正文*斜体*继续", "正文~~删除~~继续", "看`代码`示例", "看[原文](https://example.org)继续"} {
		m := openText(t, "")
		for _, r := range text {
			m.TypeText(string(r), nil)
		}
		if got := m.value(); got != text+"\n" || strings.ContainsAny(m.Text(), "*~[`") {
			t.Errorf("typing %q produced %q (%s)", text, got, m.Text())
		}
	}
}

func TestMixedContent(t *testing.T) {
	m := openText(t, "段落 ![图](img.png) 文字\n\n```go\nfunc foo() {}\n```")
	if m.base.Child(0).Child(1).Type.Name != "inlineImage" {
		t.Fatal("inline image lost")
	}
	m.selectRange(1, 1)
	m.TypeText("前", nil)
	if !strings.Contains(m.value(), "![图](img.png)") {
		t.Fatal(m.value())
	}
	if imageURI("/work/test.md", "images/pic%201.png") != "file:///work/images/pic%201.png" {
		t.Fatal("relative URI")
	}
}

func TestSourceSafety(t *testing.T) {
	openText(t, "```markdown\n[n]: https://example.org\n```")
	for _, src := range []string{"<div>保留</div>", "x <!--comment--> y", "---\ntitle: a\n---\nHello", "[n]: /page\n\n[n]"} {
		if _, err := parse(src, nil); !errors.Is(err, sourceOnly) {
			t.Fatalf("%q: %v", src, err)
		}
	}
	result, err := exportHTML("<x>", "# 标题\n\n<script>alert(1)</script>")
	if err != nil || strings.Contains(string(result), "<script>") || !strings.Contains(string(result), "<h1>标题</h1>") {
		t.Fatalf("%s %v", result, err)
	}
}

func TestModeNavigation(t *testing.T) {
	m := openText(t, "# 文稿\n\n甲\n\n## 下一段\n\n乙")
	m.moveToLine(4)
	if m.sourceLine() != 4 || m.State().Selection.Head() != outline(m.base)[1].pos {
		t.Fatal("wrong section after returning to writing")
	}
	m.TypeText("新", nil)
	m.moveToLine(6)
	if m.sourceLine() != 6 || !strings.Contains(m.value(), "## 新下一段") {
		t.Fatal(m.value())
	}
}

func TestFile(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "note.md")
	link := filepath.Join(dir, "link.md")
	write := func(v string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(v), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func() string {
		t.Helper()
		b, e := os.ReadFile(name)
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	write("\ufeff原文\r\n")
	if err := os.Symlink(name, link); err != nil {
		t.Fatal(err)
	}
	d, err := readDocument(link)
	if err != nil || d.original != "原文\n" {
		t.Fatal(err, d.original)
	}
	if err = d.save("新文\n"); err != nil || read() != "\ufeff新文\r\n" {
		t.Fatal(err, read())
	}
	write("其他修改")
	if err = d.save("覆盖"); !errors.Is(err, errChanged) || read() != "其他修改" {
		t.Fatal(err, read())
	}
	if files, _ := os.ReadDir(dir); len(files) != 2 {
		t.Fatal(files)
	}
	write("\x00\xff")
	if _, err = readDocument(name); err == nil {
		t.Fatal("accepted binary")
	}
}

func TestCaretPreservesSource(t *testing.T) {
	for _, src := range []string{
		"intro\n" + shiftTable,
		"intro\n\n\n# Title",
		"\nintro\n\n* one\n* two\n\n\n",
		"intro\n\n\n~~~md\ncode\n~~~\n",
	} {
		m := openText(t, src)
		m.selectRange(1, 1)
		if got := m.value(); got != src {
			t.Errorf("selection rewrote %q as %q", src, got)
		}
		m.TypeText("!", nil)
		if got := m.value(); got != strings.Replace(src, "intro", "!intro", 1) {
			t.Errorf("unrelated changes in %q", got)
		}
		m = openText(t, src)
		m.selectRange(1, 1)
		end := m.State().Doc.Content.Size - 1
		m.selectRange(end, end)
		m.TypeText("more", nil)
		body := strings.TrimRight(src, "\n")
		want := body + strings.Repeat("\n", max(2, len(src)-len(body))) + "more"
		if strings.HasSuffix(src, "\n") {
			want += "\n"
		}
		if got := m.value(); got != want {
			t.Errorf("appending to %q gave %q, want %q", src, got, want)
		}
		if !m.RunNamed("undo", nil) || m.value() != src {
			t.Errorf("undo failed %q", m.value())
		}
	}
}
