package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"jimo/apps/desktop/locales"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/base/editor"
	rich "github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
)

func main() {
	if status := runCLI(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, startEditor); status != 0 {
		os.Exit(status)
	}
}

func startEditor(req launchRequest) {
	opts := []nsgo.Option{nsgo.Appearance(core.AppearanceLight), nsgo.WindowSize(1100, 780), nsgo.WindowConstraints(core.WindowConstraints{MinWidth: 800, MinHeight: 480})}
	if req.separate {
		// A file handoff cannot carry stdin, presentation settings or the requested line.
		opts = append(opts, nsgo.InstanceKey(fmt.Sprintf("cli-%d", os.Getpid())), nsgo.LaunchFiles(nil))
	} else if req.doc != nil {
		path := req.doc.path
		opts = append(opts, nsgo.LaunchFiles(func([]string) []string { return []string{path} }))
		req.doc = nil
	}
	nsgo.Run(func(cx *core.Scope) core.Node { return editorRoot(cx, req) }, opts...)
}

const welcome = "# 写作手记\n\n把想法写下来，再慢慢整理。选中一段文字，试试 **加粗**、*斜体* 或 `行内代码`。\n\n## 从一行开始\n\n在行首输入 `#` 和空格创建标题。左侧大纲会跟着标题更新，点一下就能跳转。\n\n> 好的初稿，给下一次修改留出空间。\n\n## 今天的清单\n\n- [x] 记下第一个想法\n- [ ] 补一段具体的例子\n- [ ] 读一遍，删去多余的词\n\n## 常用操作\n\n| 操作 | macOS | Windows / Linux |\n| --- | --- | --- |\n| 新建文档 | ⌘ N | Ctrl N |\n| 切换源码 | ⌘ / | Ctrl / |\n| 保存 | ⌘ S | Ctrl S |\n"

type workspace struct {
	editorArea                        core.Ref
	linking, inTable                  *core.Signal[bool]
	href                              *core.Signal[string]
	cx                                *core.Scope
	file                              document
	sample                            bool
	rich                              *manuscript
	raw                               string
	code                              editor.Ref
	stop                              func()
	pending                           bool
	mount, revision, content          *core.Signal[int]
	source, sidebar, focus, searching *core.Signal[bool]
	query, replacement                *core.Signal[string]
	result                            *core.Signal[editor.SearchResult]
	notice                            *core.Signal[string]
	stopNotice                        func() bool
}

func root(cx *core.Scope) core.Node {
	return editorRoot(cx, launchRequest{})
}

func editorRoot(cx *core.Scope, req launchRequest) core.Node {
	w := &workspace{cx: cx, mount: core.NewSignal(cx, 0), revision: core.NewSignal(cx, 0), content: core.NewSignal(cx, 0),
		linking: core.NewSignal(cx, false), inTable: core.NewSignal(cx, false), href: core.NewSignal(cx, ""),
		replacement: core.NewSignal(cx, ""),
		source:      core.NewSignal(cx, false), sidebar: core.NewSignal(cx, true), focus: core.NewSignal(cx, false),
		searching: core.NewSignal(cx, false), query: core.NewSignal(cx, ""), result: core.NewSignal(cx, editor.SearchResult{}), notice: core.NewSignal(cx, "")}
	if req.doc == nil {
		w.load(document{original: welcome}, true)
	} else {
		w.load(*req.doc, false)
		if req.doc.path == "" {
			// Piped text has not been saved anywhere yet.
			w.file.original = ""
			w.file.disk = nil
		}
		if req.source {
			w.source.Set(true)
		}
		w.focus.Set(req.focus)
		if req.line > 0 {
			cx.Post(func() {
				if w.source.GetUntracked() {
					w.code.GoToLine(req.line - 1)
				} else {
					w.rich.moveToLine(req.line - 1)
				}
			})
		}
	}
	cx.Cleanup(func() {
		if w.stop != nil {
			w.stop()
		}
	})
	cx.Effect(func() {
		w.content.Get()
		name := w.name()
		if w.dirty() {
			name += " · 未保存"
		}
		cx.SetTitle(name + " — " + locales.AppName(cx))
	})
	cx.OnOpenFiles(func(paths []string) {
		if len(paths) > 0 {
			w.guard(func() { w.open(paths[0]) })
		}
	})
	if win := cx.CurrentWindow(); win != nil {
		win.OnClosing(cx, func(e *core.WindowClosing) {
			if w.pending || w.dirty() {
				e.Cancel()
				w.guard(win.Close)
			}
		})
	}
	cx.OnQuitRequest(func(q *core.QuitRequest) {
		if !q.Forced() && (w.pending || w.dirty()) {
			q.Cancel()
			w.guard(cx.Quit)
		}
	})
	for key, action := range map[string]func(){
		"mod+k": w.editLink, "mod+q": cx.RequestQuit,
		"mod+w": func() {
			if win := cx.CurrentWindow(); win != nil {
				w.guard(win.Close)
			} else {
				cx.RequestQuit()
			}
		},
		"mod+n": w.newFile, "mod+o": w.pick, "mod+s": w.save, "mod+shift+s": w.saveAs,
		"mod+/": w.toggleSource, "mod+f": w.showSearch, "mod+g": func() { w.find(false) }, "mod+shift+g": func() { w.find(true) },
		"mod+shift+f": w.toggleFocus, "mod+shift+o": w.toggleOutline,
	} {
		cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways}, action)
		// Focus-local shortcuts take precedence over the editor's own keymap.
		cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways, FocusWithin: &w.editorArea}, action)
	}
	cx.OnKey("escape", func() {
		if w.searching.GetUntracked() {
			w.closeSearch()
		} else if w.focus.GetUntracked() {
			w.toggleFocus()
		}
	})
	return w.view()
}

func (w *workspace) name() string {
	if w.file.path != "" {
		return filepath.Base(w.file.path)
	}
	if w.sample {
		return "写作手记.md"
	}
	return "未命名.md"
}

func (w *workspace) value() string {
	if w.source.GetUntracked() {
		return w.raw
	}
	return w.rich.value()
}
func (w *workspace) dirty() bool { return w.value() != w.file.original }
func bump(s *core.Signal[int])   { s.Update(func(v int) int { return v + 1 }) }
func (w *workspace) message(s string) {
	if w.stopNotice != nil {
		w.stopNotice()
	}
	w.notice.Set(s)
	w.stopNotice = w.cx.AfterFunc(6*time.Second, func() { w.notice.Set("") })
}
func (w *workspace) report(err error) {
	w.cx.ShowAlert(core.AlertConfig{Title: "操作未完成", Message: err.Error()}, func(int) {})
}
func (w *workspace) focusEditor() {
	w.cx.Post(func() {
		if w.source.GetUntracked() {
			w.code.Focus()
		} else {
			w.rich.Focus()
		}
	})
}

func (w *workspace) attach(m *manuscript) {
	if w.stop != nil {
		w.stop()
		w.stop = nil
	}
	w.rich = m
	w.inTable.Set(m != nil && m.IsActive("table", nil))
	if m == nil {
		return
	}
	prev := m.State().Doc
	w.stop = m.Subscribe(func(st *rich.State, _ []*rich.Transaction) {
		w.inTable.Set(m.IsActive("table", nil))
		bump(w.revision)
		if prev != st.Doc {
			prev = st.Doc
			bump(w.content)
		}
	})
}

func (w *workspace) load(d document, sample bool) {
	w.file, w.raw, w.sample = d, d.original, sample
	w.message("")
	w.searching.Set(false)
	w.query.Set("")
	m, err := parse(w.raw, w.openURL)
	w.attach(m)
	if err != nil {
		w.message(err.Error())
	}
	w.source.Set(err != nil)
	bump(w.content)
	bump(w.mount)
	w.focusEditor()
}

func (w *workspace) toggleSource() {
	line := 0
	if w.source.GetUntracked() {
		if sels := w.code.Selections(); len(sels) > 0 {
			line = sels[len(sels)-1].Head.Line
		}
		if w.rich == nil || w.rich.value() != w.raw {
			m, err := parse(w.raw, w.openURL)
			if err != nil {
				w.report(err)
				return
			}
			w.attach(m)
		}
		w.rich.moveToLine(line)
		w.source.Set(false)
	} else {
		w.raw = w.rich.value()
		line = w.rich.sourceLine()
		w.source.Set(true)
		w.cx.Post(func() {
			p := editor.Position{Line: line}
			w.code.SetSelections([]editor.Selection{{Head: p, Anchor: p}})
		})
	}
	bump(w.mount)
	bump(w.content)
	w.focusEditor()
}
func (w *workspace) toggleFocus()   { w.focus.Set(!w.focus.GetUntracked()); w.focusEditor() }
func (w *workspace) toggleOutline() { w.sidebar.Set(!w.sidebar.GetUntracked()) }

func (w *workspace) openURL(href string) {
	u, err := url.Parse(href)
	if err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" {
		w.cx.OpenURL(href, nil)
	}
}

func (w *workspace) editLink() {
	if w.source.GetUntracked() || w.searching.GetUntracked() {
		return
	}
	st := w.rich.State()
	t := st.Schema.Marks["link"]
	w.href.Set("")
	if from, to, ok := rich.MarkRange(st.Selection.FromPos(), t); ok {
		mark := t.IsInSet(st.Doc.Resolve(from).NodeAfter().Marks)
		href, _ := mark.Attrs["href"].(string)
		w.href.Set(href)
		if st.Selection.Empty() {
			w.rich.selectRange(from, to)
		}
	}
	w.linking.Set(true)
}

func (w *workspace) setLink() {
	href := strings.TrimSpace(w.href.GetUntracked())
	u, err := url.Parse(href)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		w.message("请输入完整的 HTTP 或 HTTPS 链接")
		return
	}
	href = strings.NewReplacer("(", "%28", ")", "%29").Replace(u.String())
	st := w.rich.State()
	if !st.Selection.Empty() {
		w.rich.RunNamed("setLink", rich.Attrs{"href": href})
		return
	}
	link := st.Schema.Marks["link"].Create(rich.Attrs{"href": href})
	w.rich.Dispatch(st.Tr().ReplaceSelectionWith(st.Schema.Text(href, link), false).ScrollIntoView())
}

func (w *workspace) guard(next func()) {
	if w.pending {
		return
	}
	if !w.dirty() {
		next()
		return
	}
	w.pending = true
	w.cx.ShowAlert(core.AlertConfig{Title: "保存对“" + w.name() + "”的修改？", Message: "不保存将丢失本次修改。", Actions: []core.AlertAction{{Label: "保存"}, {Label: "不保存", Role: core.AlertDestructive}, {Label: "取消", Role: core.AlertCancel}}}, func(choice int) {
		w.pending = false
		switch choice {
		case 0:
			w.write(false, next)
		case 1:
			next()
		}
	})
}

func (w *workspace) newFile() { w.guard(func() { w.load(document{}, false) }) }
func (w *workspace) open(path string) {
	d, err := readDocument(path)
	if err != nil {
		w.report(err)
		return
	}
	w.load(d, false)
}
func (w *workspace) pick() {
	if w.pending {
		return
	}
	w.pending = true
	w.cx.PickFiles(core.PickFilesOptions{Types: []string{".md", ".markdown", ".mdown", ".txt"}, TypesName: "Markdown"}, func(files []core.File, err error) {
		w.pending = false
		if err != nil {
			w.report(err)
			return
		}
		if len(files) > 0 {
			w.guard(func() { w.open(files[0].Path) })
		}
	})
}
func (w *workspace) save()   { w.write(false, nil) }
func (w *workspace) saveAs() { w.write(true, nil) }
func (w *workspace) write(as bool, next func()) {
	if w.pending {
		return
	}
	src := w.value()
	done := func(err error) {
		if err != nil {
			w.report(err)
			return
		}
		bump(w.content)
		w.message("已保存")
		if next != nil && !w.dirty() {
			next()
		}
	}
	if !as && w.file.path != "" {
		done(w.file.save(src))
		return
	}
	w.pending = true
	data := w.file.encode(src)
	w.cx.SaveFile(core.SaveOptions{Name: w.name(), Data: data, Accept: func(path string) error {
		if w.sameFile(path) {
			return errors.New("请选用其他文件名，或使用保存。")
		}
		return nil
	}}, func(saved bool, path string, err error) {
		w.pending = false
		if err != nil {
			w.report(err)
			return
		}
		if !saved {
			return
		}
		w.file.path, w.file.original, w.file.disk = path, src, data
		w.sample = false
		done(nil)
	})
}
func (w *workspace) sameFile(path string) bool {
	if w.file.path == "" {
		return false
	}
	a, e := os.Stat(path)
	b, f := os.Stat(w.file.path)
	return path == w.file.path || e == nil && f == nil && os.SameFile(a, b)
}
func (w *workspace) export() {
	name := strings.TrimSuffix(w.name(), filepath.Ext(w.name()))
	data, err := exportHTML(name, w.value())
	if err != nil {
		w.report(err)
		return
	}
	w.cx.SaveFile(core.SaveOptions{Name: name + ".html", Data: data, Accept: func(path string) error {
		if w.sameFile(path) {
			return errors.New("不能覆盖当前文档")
		}
		return nil
	}}, func(saved bool, _ string, err error) {
		if err != nil {
			w.report(err)
		} else if saved {
			w.message("已导出 HTML")
		}
	})
}

func (w *workspace) showSearch()  { w.searching.Set(true) }
func (w *workspace) closeSearch() { w.searching.Set(false); w.query.Set(""); w.focusEditor() }
func (w *workspace) find(back bool) {
	if w.query.GetUntracked() == "" {
		w.showSearch()
		return
	}
	if w.source.GetUntracked() {
		if back {
			w.code.Run(editor.FindPrevious)
		} else {
			w.code.Run(editor.FindNext)
		}
		return
	}
	st := w.rich.State()
	hits := matches(st.Doc, w.query.GetUntracked())
	if len(hits) == 0 {
		return
	}
	i := 0
	if back {
		i = len(hits) - 1
		for j, h := range hits {
			if h.start >= st.Selection.From() {
				break
			}
			i = j
		}
	} else {
		for j, h := range hits {
			if h.start >= st.Selection.To() {
				i = j
				break
			}
		}
	}
	w.rich.selectRange(hits[i].start, hits[i].end)
}
func (w *workspace) matchCount() string {
	q := w.query.Get()
	if q == "" {
		return ""
	}
	if w.source.Get() {
		return fmt.Sprintf("%d 处", w.result.Get().Count)
	}
	w.content.Get()
	return fmt.Sprintf("%d 处", len(matches(w.rich.State().Doc, q)))
}

func (w *workspace) replace(all bool) {
	q, repl := w.query.GetUntracked(), w.replacement.GetUntracked()
	if q == "" {
		return
	}
	if w.source.GetUntracked() {
		if all {
			w.code.ReplaceAll(repl)
		} else {
			w.code.Replace(repl)
		}
		return
	}
	st := w.rich.State()
	hits := matches(st.Doc, q)
	if len(hits) == 0 {
		return
	}
	if !all {
		for _, h := range hits {
			if h.start == st.Selection.From() && h.end == st.Selection.To() {
				w.rich.Dispatch(rich.CloseHistory(st.Tr().InsertText(repl, h.start, h.end)))
				break
			}
		}
		w.find(false)
		return
	}
	tr := st.Tr()
	for i := len(hits) - 1; i >= 0; i-- {
		tr.InsertText(repl, hits[i].start, hits[i].end)
	}
	w.rich.Dispatch(rich.CloseHistory(tr.ScrollIntoView()))
}
