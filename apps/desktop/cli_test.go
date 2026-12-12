package main

import (
	"bytes"
	_ "embed"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func cli(t *testing.T, status int, input string, args ...string) string {
	t.Helper()
	var out, errs bytes.Buffer
	got := runCLI(args, strings.NewReader(input), &out, &errs, func(launchRequest) { t.Fatalf("%v launched a window", args) })
	if got != status || status == 0 && errs.Len() > 0 || status != 0 && (out.Len() > 0 || errs.Len() == 0) {
		t.Fatalf("%v status %d stdout %q stderr %q", args, got, out.String(), errs.String())
	}
	return out.String()
}

//go:embed nsgo.yaml
var packageConfig string

func TestCLIUsage(t *testing.T) {
	if !strings.Contains(cli(t, 0, "", "--help"), "jimo export") {
		t.Fatal("missing export help")
	}
	if !strings.Contains(packageConfig, "\nversion: "+version+"\n") || cli(t, 0, "", "--version") != "Jimo "+version+"\n" {
		t.Fatal("version differs from package")
	}
	for _, args := range [][]string{{"export"}, {"new", "--stdin"}, {"append", "-"}, {"open", "--line", "0", "-"}, {"--unknown"}, {"stats", "one", "two"}, {"export", "-", "--force"}} {
		cli(t, 2, "", args...)
	}
	cli(t, 1, "", "open", filepath.Join(t.TempDir(), "missing.md"))
	cli(t, 1, "\x00", "stats", "-")
}

func TestCLIReports(t *testing.T) {
	t.Setenv("LC_ALL", "zh_CN.UTF-8")
	src := "# 中文\n\n## **次级** 标题\n\n```\n# 代码\n```\n"
	if got := cli(t, 0, src, "outline", "-", "--json"); got != "[{\"line\":1,\"level\":1,\"title\":\"中文\"},{\"line\":3,\"level\":2,\"title\":\"次级 标题\"}]\n" {
		t.Fatal(got)
	}
	if got := cli(t, 0, "<!-- keep -->\n\nHeading\n=======\n", "outline", "-"); got != "3\tHeading\n" {
		t.Fatal(got)
	}
	if got := cli(t, 0, "# 中文\n\n**abc**\n", "stats", "--json", "-"); got != "{\"characters\":5,\"headings\":1,\"lines\":3}\n" {
		t.Fatal(got)
	}
	if got := cli(t, 0, "", "stats", "-"); got != "0 行 · 0 字 · 0 个标题\n" {
		t.Fatal(got)
	}
}

func TestCLIWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "新 文件.md")
	read := func(p string) string {
		t.Helper()
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	cli(t, 0, "\ufeff# 文稿\r\n", "new", path, "--stdin")
	cli(t, 1, "", "new", path)
	cli(t, 1, "\xff", "append", path)
	cli(t, 0, "\n第二段\n", "append", path)
	want := "\ufeff# 文稿\r\n\r\n第二段\r\n"
	if read(path) != want {
		t.Fatal(read(path))
	}
	html := filepath.Join(dir, "page.html")
	cli(t, 0, "", "export", path, "-o", html)
	if !strings.Contains(read(html), "<h1>文稿</h1>") {
		t.Fatal("missing heading")
	}
	cli(t, 1, "content", "export", "-", "-o", html)
	cli(t, 0, " # 新页", "export", "--force", "-o", html, "-")
	if read(html) != cli(t, 0, " # 新页", "export", "-") {
		t.Fatal("file and stdout do not agree")
	}
	alias := filepath.Join(dir, "alias")
	if err := os.Link(path, alias); err != nil {
		t.Fatal(err)
	}
	for _, dest := range []string{path, alias} {
		cli(t, 1, "", "export", path, "--force", "-o", dest)
	}
	if read(path) != want {
		t.Fatal("input overwritten")
	}
	mixed := filepath.Join(dir, "mixed.md")
	cli(t, 0, "a\nb\r\n", "new", mixed, "--stdin")
	cli(t, 0, "c\n", "append", mixed)
	if got := read(mixed); got != "a\nb\r\nc\r\n" {
		t.Fatalf("changed existing bytes: %q", got)
	}
}

func TestCLIStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "中文 笔记.md")
	cli(t, 0, "# 一\n\n## 二\n", "new", "--stdin", path)
	for _, tc := range []struct {
		args     []string
		separate bool
	}{
		{[]string{path}, false},
		{[]string{"open", path}, false},
		{[]string{"open", "--source", "--line", "3", path}, true},
		{[]string{"--wait", path}, true},
		{[]string{"--focus", path}, true},
	} {
		args := tc.args
		var launch *launchRequest
		var errs bytes.Buffer
		code := runCLI(args, strings.NewReader(""), &bytes.Buffer{}, &errs, func(req launchRequest) { launch = &req })
		if code != 0 || launch == nil || launch.doc == nil || launch.doc.original != "# 一\n\n## 二\n" || launch.separate != tc.separate {
			t.Fatalf("%v %v %s", args, launch, errs.String())
		}
	}
}

func TestCLIWindow(t *testing.T) {
	var req launchRequest
	var errs bytes.Buffer
	if runCLI([]string{"open", "--source", "--line", "3", "--focus", "-"}, strings.NewReader("# 标题\n\n内容"), &bytes.Buffer{}, &errs, func(r launchRequest) { req = r }) != 0 {
		t.Fatal(errs.String())
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return editorRoot(cx, req) }, nsgotest.Locale("zh-Hans"), nsgotest.Size(900, 600))
	app.Find("id:source")
	app.Find("id:exit-focus")
	if !strings.Contains(app.Title, "未保存") {
		t.Fatal(app.Title)
	}
	app.Type("role:textbox", "新")
	app.Press("id:mode")
	app.Find("id:rich-editor-content >> text:新内容")
	app.Key("mod+n")
	if len(app.Alerts()) == 0 {
		t.Fatal("piped text could be discarded silently")
	}
	app.Answer(2)
}
