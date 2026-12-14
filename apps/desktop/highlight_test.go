package main

import (
	"strings"
	"testing"
	"time"

	rich "github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func codeRanges(t *testing.T, m *manuscript) []rich.Decoration {
	t.Helper()
	for _, plugin := range m.State().Plugins {
		if plugin.Key == "codeHighlight" {
			return plugin.Decorations(m.State())
		}
	}
	t.Fatal("missing code highlight plugin")
	return nil
}

func TestCodeHighlightRanges(t *testing.T) {
	const source = "开头\n\n```go\n// 文𠮷\nvar text = \"你好\"\nvar answer = 42\n```\n"
	m := openText(t, source)
	check := func(token string) string {
		t.Helper()
		hits := matches(m.State().Doc, token)
		if len(hits) == 0 {
			t.Fatalf("missing text %q", token)
		}
		for _, d := range codeRanges(t, m) {
			if d.From == hits[0].start && d.To == hits[0].end && d.Class != "" {
				return d.Class
			}
		}
		t.Fatalf("missing color for %q", token)
		return ""
	}
	if check("// 文𠮷") == check("var") || check("\"你好\"") == check("42") {
		t.Fatal("missing syntax color distinction")
	}
	if m.value() != source {
		t.Fatal("decorations changed the source")
	}
	hit := matches(m.State().Doc, "42")[0]
	m.selectRange(hit.start, hit.end)
	m.TypeText("100", nil)
	check("100")
	if !m.RunNamed("undo", nil) || m.value() != source {
		t.Fatal("undo did not restore the fence")
	}
	check("42")
	m.selectRange(1, 1)
	m.TypeText("更多", nil)
	check("42")
}

func TestCodeHighlightFallback(t *testing.T) {
	for _, src := range []string{"`42`", "```\n42\n```", "```unrecognized-lang\n42\n```", "```go\n" + strings.Repeat("42 ", 90000) + "\n```"} {
		m := openText(t, src)
		if len(codeRanges(t, m)) != 0 || m.value() != src {
			t.Fatal("expected untouched plain text")
		}
	}
}

func TestCodeHighlightWindow(t *testing.T) {
	const sample = "# 代码示例\n\n## Go\n\n```go\n// 为每位读者生成问候语\nfunc greet(name string) string {\n    return \"你好，\" + name\n}\n```\n\n## Python\n\n```python\ndef total(items):\n    return sum(item.price for item in items) * 1.08\n```\n"
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return editorRoot(cx, launchRequest{doc: &document{original: sample}})
	}, nsgotest.Locale("zh-Hans"), nsgotest.Size(1100, 780))
	app.WaitFor("id:writing", 2*time.Second)
	captureTest(t, app, "code")
}
