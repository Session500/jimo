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

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestPhoneWorkspace(t *testing.T) {
	for _, platform := range []core.OS{core.OSIOS, core.OSAndroid} {
		t.Run(string(platform), func(t *testing.T) {
			app := nsgotest.Start(t, root, nsgotest.Size(390, 844), nsgotest.Environment(core.Environment{
				OS: platform, Idiom: core.IdiomPhone, SafeArea: core.Edges{Top: 59, Bottom: 34}, KeyboardHeight: 300,
			}))
			if app.Exists("id:section-0") {
				t.Error("outline is open on launch")
			}
			if bounds := app.Find("id:open").Bounds(); bounds.Origin.Y < 59 {
				t.Errorf("open button under status bar: %v", bounds)
			}
			if bounds := app.Find("id:writing").Bounds(); bounds.Size.Width < 370 || bounds.Origin.Y+bounds.Size.Height > 544 {
				t.Errorf("editor is obscured: %v", bounds)
			}
			if bounds := app.Find("id:search").Bounds(); bounds.Origin.X+bounds.Size.Width > 390 {
				t.Errorf("search is off screen: %v", bounds)
			}
		})
	}
}

func TestWorkspace(t *testing.T) {
	app := nsgotest.Start(t, root, nsgotest.Locale("zh-Hans"), nsgotest.Size(1100, 780))
	app.WaitFor("id:section-2", 2*time.Second)
	capture := func(name string) {
		if dir := os.Getenv("JIMO_CAPTURE"); dir != "" && nsgotest.Target() == "macos" {
			app.Advance(500 * time.Millisecond)
			if err := os.WriteFile(filepath.Join(dir, name+".png"), app.CapturePNG(), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	capture("writing")
	app.Press("id:section-1")
	app.Key("mod+/")
	app.WaitFor("id:source", 2*time.Second)
	capture("source")
	app.Press("id:mode")
	app.Press("id:focus")
	app.WaitFor("id:exit-focus", time.Second)
	capture("focus")
	app.Press("id:exit-focus")
	app.Key("mod+n")
	app.WaitFor("role:textbox", time.Second)
	app.Type("role:textbox", "#")
	app.Type("role:textbox", " ")
	app.Compose("role:textbox", "zhong")
	app.Commit("role:textbox", "中文")
	app.WaitFor("id:section-0", time.Second)
	app.Find("id:section-0 >> text:中文")
	app.Press("id:search")
	app.Type("id:query", "中文")
	app.Find("text:1 处")
	app.Press("id:next")
	app.Press("id:close-search")
	for _, key := range []string{"mod+w", "mod+q"} {
		app.Press("id:section-0")
		before := len(app.Alerts())
		app.Key(key)
		if len(app.Alerts()) <= before {
			t.Fatalf("no confirmation for %s", key)
		}
		app.Answer(2)
		app.Find("id:section-0")
	}
	app.Press("id:new")
	if len(app.Alerts()) == 0 {
		t.Fatal("missing unsaved changes warning")
	}
	app.Answer(2)
	app.Find("id:section-0")
	app.Press("id:new")
	app.Answer(1)
	app.Find("text:暂无标题")
}

func scratch(t *testing.T, app *nsgotest.App) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "草稿.md")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	app.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{{Path: path}} }
	app.Key("mod+o")
	app.WaitFor("text:暂无标题", 2*time.Second)
	return path
}

func TestFileWorkflow(t *testing.T) {
	app := nsgotest.Start(t, root, nsgotest.Locale("zh-Hans"), nsgotest.Size(800, 540))
	path := filepath.Join(t.TempDir(), "草稿.md")
	// Native targets cannot answer Save As yet. Exercise the same write and reopen cycle on an existing empty file there. https://github.com/nsgo-dev/nsgo/issues/4249
	if nsgotest.Target() == "" {
		app.Press("id:new")
		app.SaveFile = func(nsgotest.FileSave) string { return path }
	} else {
		path = scratch(t, app)
	}
	app.Press("id:mode")
	app.Type("role:textbox", "## 草稿")
	app.Press("id:mode")
	app.Find("id:section-0 >> text:草稿")
	app.Key("mod+s")
	if nsgotest.Target() == "" && (len(app.Saves) != 1 || string(app.Saves[0].Data) != "## 草稿") {
		t.Fatal("source was lost", app.Saves)
	}
	if saved, err := os.ReadFile(path); err != nil || string(saved) != "## 草稿" {
		t.Fatalf("save as %q %v", saved, err)
	}
	app.Press("id:new")
	app.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{{Path: path}} }
	app.Key("mod+o")
	app.Find("id:section-0 >> text:草稿")
	app.Press("id:section-0")
	app.Type("role:textbox", "新")
	app.Key("mod+s")
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "新草稿") {
		t.Fatalf("save %q %v", data, err)
	}
}

func TestEditingControls(t *testing.T) {
	app := nsgotest.Start(t, root, nsgotest.Locale("zh-Hans"), nsgotest.Size(800, 540))
	path := scratch(t, app)
	app.Type("role:textbox", "春天和春天")
	app.Press("id:search")
	app.Type("id:query", "春天")
	app.Type("id:replacement", "夏日")
	app.Press("id:replace-all")
	app.Find("text:夏日和夏日")
	app.Press("id:close-search")
	app.Key("mod+z")
	if !strings.Contains(strings.Join(app.Texts(), "|"), "春天和春天") {
		t.Fatal("undo did not restore the original")
	}
	app.Key("mod+a")
	app.Press("id:link")
	app.Type("id:url", "https://example.org")
	app.Press("id:apply-link")
	app.Advance(400 * time.Millisecond)
	app.Press("id:save")
	if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), "[春天和春天](https://example.org)") {
		t.Fatalf("link %q %v", data, err)
	}
	path = scratch(t, app)
	app.Press("id:insertTable")
	app.Press("id:table-menu")
	app.Press("id:addColumnAfter")
	app.Press("id:save")
	if data, err := os.ReadFile(path); err != nil || strings.Count(string(data), "---") != 4 {
		t.Fatalf("table %q %v", data, err)
	}
}

func TestProtectedSource(t *testing.T) {
	app := nsgotest.Start(t, root, nsgotest.Locale("zh-Hans"), nsgotest.Size(900, 600))
	path := filepath.Join(t.TempDir(), "raw.md")
	const src = "<!-- keep -->\n\n## 内容"
	if err := os.WriteFile(path, []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	app.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{{Path: path}} }
	app.Press("id:open")
	app.Find("id:source")
	app.Press("id:mode")
	if len(app.Alerts()) == 0 {
		t.Fatal("missing protection notice")
	}
	app.Answer(0)
	app.Press("id:save")
	if got, err := os.ReadFile(path); err != nil || string(got) != src {
		t.Fatal("source changed", err)
	}
}

func TestWindowName(t *testing.T) {
	for _, tc := range []struct{ lang, name string }{{"en", "Jimo"}, {"zh-Hans", "即墨"}, {"zh-Hant", "即墨"}} {
		t.Run(tc.lang, func(t *testing.T) {
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				cx.SetLocale(tc.lang)
				return root(cx)
			}, nsgotest.Size(900, 600))
			if !strings.HasSuffix(app.Title, " — "+tc.name) {
				t.Fatalf("window title in %s: %q", tc.lang, app.Title)
			}
		})
	}
}
