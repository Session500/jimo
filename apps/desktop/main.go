package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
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
		req.fileHandoff = true
		req.doc = nil
	}
	var lookup releaseLookup
	var disks *installerActions
	if runtime.GOOS == "darwin" && !req.separate {
		if exe, err := os.Executable(); err == nil && strings.HasSuffix(filepath.Dir(exe), ".app/Contents/MacOS") {
			lookup = latestRelease
			disks = installedMacActions(exe)
		}
	}
	nsgo.Run(func(cx *core.Scope) core.Node { return editorSession(cx, req, cx.DataDir(), lookup, disks) }, opts...)
}

func welcome(m locales.Messages) string {
	return fmt.Sprintf("# %s\n\n%s\n\n## %s\n\n%s\n\n> %s\n\n## %s\n\n- [x] %s\n- [ ] %s\n- [ ] %s\n\n## %s\n\n| %s | macOS | Windows / Linux |\n| --- | --- | --- |\n| %s | ⌘ N | Ctrl N |\n| %s | ⌘ / | Ctrl / |\n| %s | ⌘ S | Ctrl S |\n| %s | ⌘ P | Ctrl P |\n",
		m.WelcomeTitle(), m.WelcomeBody(), m.WelcomeStart(), m.WelcomeHow(), m.WelcomeClips(), m.WelcomeList(), m.WelcomeRead(), m.WelcomeClip(), m.WelcomePdf(), m.Shortcuts(), m.Action(), m.NewFile(), m.SourceMode(), m.Save(), m.PdfTitle())
}

type workspace struct {
	installers                        *installerPanel
	updates                           *updateChecks
	editing                           *core.Signal[bool]
	inbox                             *core.Signal[[]string]
	unlock                            *core.Signal[*lockedDocument]
	generation                        uint64
	pages                             *pageReader
	thumbnailRevision, mountBinding   *core.Signal[int]
	goLine, wrap                      *core.Signal[bool]
	job                               uint64
	stopProof                         context.CancelFunc
	pageJob                           uint64
	changed                           *core.Signal[bool]
	edits                             editHistory
	missing                           *core.Signal[*missingLink]
	ctx                               context.Context
	recovery                          recoveryStore
	reader                            *core.Signal[string]
	typewriter                        *core.Signal[bool]
	scroll                            *core.Ref
	centerCancel                      func() bool
	review                            *revisionReview
	richRef                           rich.Ref
	clips                             notebook
	origin                            int
	history                           []location
	change                            *core.Signal[*comparison]
	comparing                         *core.Signal[bool]
	language                          *core.Signal[string]
	choosingLanguage                  *core.Signal[bool]
	preview                           *core.Signal[*proof]
	printing                          *core.Signal[bool]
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
	notice, exportPath                *core.Signal[string]
	stopNotice                        func() bool
}

func root(cx *core.Scope) core.Node {
	return editorRoot(cx, launchRequest{})
}

func editorRoot(cx *core.Scope, req launchRequest) core.Node { return editorWithData(cx, req, "") }
func editorWithData(cx *core.Scope, req launchRequest, dir string) core.Node {
	return editorSession(cx, req, dir, nil, nil)
}

func editorSession(cx *core.Scope, req launchRequest, dir string, lookup releaseLookup, disks *installerActions) core.Node {
	w := &workspace{cx: cx, ctx: cx.Context(), clips: newNotebook(cx), change: core.NewSignal[*comparison](cx, nil), comparing: core.NewSignal(cx, false), mount: core.NewSignal(cx, 0), revision: core.NewSignal(cx, 0), content: core.NewSignal(cx, 0),
		preview: core.NewSignal[*proof](cx, nil), printing: core.NewSignal(cx, false),
		linking: core.NewSignal(cx, false), inTable: core.NewSignal(cx, false), href: core.NewSignal(cx, ""),
		replacement: core.NewSignal(cx, ""),
		source:      core.NewSignal(cx, false), sidebar: core.NewSignal(cx, !phoneLayout(cx)), focus: core.NewSignal(cx, false),
		searching: core.NewSignal(cx, false), query: core.NewSignal(cx, ""), result: core.NewSignal(cx, editor.SearchResult{}), notice: core.NewSignal(cx, "")}
	w.editing = core.NewSignal(cx, false)
	w.inbox = core.NewSignalFunc[[]string](cx, nil, slices.Equal[[]string])
	w.unlock = core.NewSignal[*lockedDocument](cx, nil)
	w.mountBinding = core.NewSignal(cx, 0)
	w.thumbnailRevision = core.NewSignal(cx, 0)
	w.goLine = core.NewSignal(cx, false)
	w.wrap = core.NewSignal(cx, true)
	w.changed = core.NewSignal(cx, false)
	w.missing = core.NewSignal[*missingLink](cx, nil)
	w.reader = core.NewSignal(cx, "")
	w.exportPath = core.NewSignal(cx, "")
	w.typewriter = core.NewSignal(cx, false)
	cx.SetScrollbars(w)
	lang, _ := cx.Storage().GetItem(languageKey)
	lang = savedLanguage(lang)
	w.choosingLanguage = core.NewSignal(cx, false)
	w.language = core.NewSignal(cx, lang)
	if lang != "" {
		cx.SetLocale(lang)
	}
	if req.doc == nil || req.doc.format == pdfFormat {
		w.load(document{original: welcome(w.msg())}, true)
		if req.doc != nil {
			w.focus.Set(req.focus)
			w.preparePDF(*req.doc, "", nil)
		}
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
		w.stopTasks()
		if w.stop != nil {
			w.stop()
		}
	})
	cx.Effect(func() {
		w.content.Get()
		name := w.name()
		if w.dirty() {
			name += " · " + w.msg().Unsaved()
		}
		cx.SetTitle(name + " — " + locales.AppName(cx))
	})
	w.initRecovery(dir)
	w.updates = newUpdateChecks(cx, lookup)
	w.watchInstallers(disks)
	w.rememberFile()
	// Subscribe before the first press, including presses on native text fields.
	core.MouseButtonHeld(cx, core.MouseButtonLeft)
	w.watchFile()
	cx.OnOpenFiles(w.receiveFiles)
	if w.updates != nil {
		w.resumeAfterUpgrade(req.fileHandoff || req.doc != nil)
	}
	if win := cx.CurrentWindow(); win != nil {
		win.OnClosing(cx, func(e *core.WindowClosing) {
			if !w.recovery.closed && (w.pending || w.needsDraft() || w.clips.editingCopy()) {
				e.Cancel()
				w.closeWindow(win.Close)
			}
		})
	}
	cx.OnQuitRequest(func(q *core.QuitRequest) {
		if !q.Forced() && !w.recovery.closed && (w.pending || w.needsDraft() || w.clips.editingCopy()) {
			q.Cancel()
			w.closeWindow(func() { w.rememberForUpgrade(); cx.Quit() })
			return
		}
		if q.Forced() && w.updates != nil && w.needsDraft() {
			// Flush the edit that may still be inside the recovery debounce.
			_ = w.checkpoint()
		}
		w.rememberForUpgrade()
	})
	w.bindHistory()
	w.bindMenu()
	for key, action := range w.shortcuts() {
		w.bindShortcut(cx, key, action)
	}
	// Leave Escape to the active popup when there is no workspace mode to exit.
	cx.Effect(func() {
		if w.searching.Get() {
			w.bindShortcut(cx, "escape", w.closeSearch)
		} else if w.focus.Get() {
			w.bindShortcut(cx, "escape", w.toggleFocus)
		}
	})
	return core.Dynamic(func(cx *core.Scope) core.Node {
		cx.Env().Language()
		return core.Func(func(*core.Scope) core.Node { return w.view() })
	})
}

func (w *workspace) bindShortcut(cx *core.Scope, key string, action func()) {
	cx.OnKeyWith(key, core.KeyOptions{YieldsToMenu: true, When: core.KeyAlways}, action)
	// Focus-local shortcuts take precedence over the editor's own keymap.
	cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways, FocusWithin: &w.editorArea}, action)
}

// The rich editor can receive a shortcut directly when focus returns
// from a native dialog. Use the same actions as the window bindings.
func (w *workspace) editorShortcuts() rich.Extension {
	return rich.Extension{Name: "workspaceShortcuts", Priority: rich.DefaultPriority + 1,
		Keys: func(*rich.Schema) map[string]rich.Command {
			keys := make(map[string]rich.Command)
			for key, action := range w.shortcuts() {
				keys[strings.ReplaceAll(key, "+", "-")] = func(_ *rich.State, dispatch func(*rich.Transaction)) bool {
					if dispatch != nil {
						action()
					}
					return true
				}
			}
			return keys
		},
	}
}

func (w *workspace) name() string {
	if w.file.path != "" {
		return filepath.Base(w.file.path)
	}
	if w.sample {
		return w.msg().WelcomeFile()
	}
	return w.msg().Untitled() + w.file.format.provider().extensions[0]
}

func (w *workspace) value() string {
	if w.source.GetUntracked() {
		return w.raw
	}
	return w.rich.value()
}
func (w *workspace) dirty() bool { return w.file.format.writable() && w.value() != w.file.original }
func bump(s *core.Signal[int])   { s.Update(func(v int) int { return v + 1 }) }
func (w *workspace) message(s string) {
	if w.stopNotice != nil {
		w.stopNotice()
	}
	w.notice.Set(s)
	w.exportPath.Set("")
	// An export can close the dialog that initiated the save. Its
	// completion message and reveal action belong to the workspace.
	w.cx.Run(func() {
		w.stopNotice = w.cx.AfterFunc(6*time.Second, func() { w.notice.Set(""); w.exportPath.Set("") })
	})
}
func (w *workspace) report(err error) {
	w.cx.ShowAlert(core.AlertConfig{Title: w.msg().Failed(), Message: describeError(w.msg(), err)}, func(int) {})
}
func (w *workspace) focusEditor() {
	id := w.origin
	w.cx.Post(func() {
		if w.origin != id {
			return
		}
		if w.pages != nil {
			if w.pages.textMode && w.pages.text != "" {
				w.pages.code.Focus()
			} else {
				w.pages.surface.Focus()
			}
			return
		}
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
	depth := rich.UndoDepth(m.State())
	w.stop = m.Subscribe(func(st *rich.State, _ []*rich.Transaction) {
		w.inTable.Set(m.IsActive("table", nil))
		bump(w.revision)
		w.centerCaret()
		if m.pair != nil && !m.pair.matches(st) {
			m.pair = nil
		}
		if prev != st.Doc {
			prev = st.Doc
			w.generation++
			nextDepth := rich.UndoDepth(st)
			w.edits.record(m.value(), nextDepth > 0 && nextDepth == depth)
			depth = nextDepth
			bump(w.content)
		}
	})
}

func (w *workspace) load(d document, sample bool) {
	w.install(d, sample, nil)
}
func (w *workspace) install(d document, sample bool, p *pageReader) {
	var m *manuscript
	var err error
	if d.format == mdFormat {
		m, err = parse(d.original, w.openURL, w.editorShortcuts())
	}
	w.installView(d, sample, p, m, err)
}

func (w *workspace) installView(d document, sample bool, p *pageReader, m *manuscript, err error) {
	w.stopTasks()
	w.origin++
	w.generation++
	bump(w.mountBinding)
	w.changed.Set(false)
	w.edits = editHistory{text: d.original}
	w.review = nil
	w.change.Set(nil)
	w.missing.Set(nil)
	w.reader.Set("")
	w.comparing.Set(false)
	w.preview.Set(nil)
	w.file, w.raw, w.sample = d, d.original, sample
	w.rememberFile()
	w.message("")
	w.searching.Set(false)
	w.query.Set("")
	w.attach(m)
	if err != nil {
		w.message(describeError(w.msg(), err))
	}
	w.source.Set(d.format != mdFormat || err != nil)
	w.pages = p
	if p != nil {
		p.request(0)
	}
	if d.format == legacyWord {
		w.systemPreview()
	}
	bump(w.content)
	bump(w.mount)
	if !sample || !phoneLayout(w.cx) {
		w.focusEditor()
	}
}

func (w *workspace) toggleSource() {
	if w.file.format != mdFormat {
		return
	}
	if !w.source.GetUntracked() {
		sel, ok := w.rich.sourceSelection()
		if !ok {
			w.message(w.msg().ClearSelection())
			return
		}
		if w.rich.pair == nil {
			w.rich.pair = &modeSelection{body: w.rich.State().Selection, source: sel}
		}
		w.showSource(sel)
		return
	}
	sels := w.code.Selections()
	if len(sels) != 1 {
		w.message(w.msg().ClearSelection())
		return
	}
	if w.rich == nil || w.rich.value() != w.raw {
		m, err := parse(w.raw, w.openURL, w.editorShortcuts())
		if err != nil {
			w.report(err)
			return
		}
		w.attach(m)
	}
	if !w.rich.restoreSelection(sels[0]) {
		w.message(w.msg().ClearSelection())
		return
	}
	w.edits.typing = time.Time{}
	w.source.Set(false)
	bump(w.mount)
	bump(w.content)
	w.focusEditor()
}

// Switch only on an explicit mode request.
func (w *workspace) showSource(sel editor.Selection) {
	w.edits.typing = time.Time{}
	w.rich.Dispatch(rich.CloseHistory(w.rich.State().Tr()))
	w.raw = w.rich.value()
	w.source.Set(true)
	bump(w.mount)
	bump(w.content)
	mount := w.mount.GetUntracked()
	w.cx.Post(func() {
		if w.mount.GetUntracked() == mount && w.source.GetUntracked() {
			w.code.SetSelections([]editor.Selection{sel})
		}
	})
	w.focusEditor()
}

func (w *workspace) toggleFocus() { w.focus.Set(!w.focus.GetUntracked()); w.focusEditor() }
func (w *workspace) toggleOutline() {
	if w.clips.visible.GetUntracked() {
		w.clips.visible.Set(false)
		w.sidebar.Set(true)
		return
	}
	w.sidebar.Set(!w.sidebar.GetUntracked())
}

func (w *workspace) openURL(href string) {
	u, err := url.Parse(href)
	if err == nil && markdownLink(u) {
		w.follow(u)
		return
	}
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
	if err != nil || !markdownLink(u) && (u.Host == "" || (u.Scheme != "https" && u.Scheme != "http")) {
		w.message(w.msg().InvalidLink())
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
	w.cx.ShowAlert(core.AlertConfig{Title: w.msg().SaveChanges(w.name()), Message: w.msg().LostChanges(), Actions: []core.AlertAction{{Label: w.msg().Save()}, {Label: w.msg().Discard(), Role: core.AlertDestructive}, {Label: w.msg().Cancel(), Role: core.AlertCancel}}}, func(choice int) {
		w.pending = false
		switch choice {
		case 0:
			w.write(false, next)
		case 1:
			next()
		}
	})
}

func (w *workspace) newFile() { w.newDraft(mdFormat) }
func (w *workspace) newDraft(f formatID) {
	w.guard(func() { w.history = nil; w.load(document{format: f}, false) })
}
func (w *workspace) pick() {
	if w.pending {
		return
	}
	w.pending = true
	w.cx.PickFiles(core.PickFilesOptions{Multiple: true, Types: openTypes(), TypesName: w.msg().File()}, func(files []core.File, err error) {
		w.pending = false
		if err != nil {
			w.report(err)
			return
		}
		var paths []string
		for _, f := range files {
			paths = append(paths, f.Path)
		}
		w.receiveFiles(paths)
	})
}
func (w *workspace) save()   { w.run(cmdSave) }
func (w *workspace) saveAs() { w.run(cmdSaveAs) }
func (w *workspace) write(as bool, next func()) {
	if !w.file.format.writable() || w.pending {
		return
	}
	src := w.value()
	done := func(err error) {
		if err != nil {
			w.report(err)
			return
		}
		bump(w.content)
		w.change.Set(nil)
		w.rememberFile()
		w.message(w.msg().Saved())
		if next != nil && !w.dirty() {
			next()
		}
	}
	if !as && w.file.path != "" {
		done(w.file.save(src))
		return
	}
	w.pending = true
	data := w.file.format.provider().encode(w.file, src)
	start := ""
	if w.file.path != "" {
		start = filepath.Dir(w.file.path)
	}
	origin, version := w.origin, w.generation
	check := &saveCheck{source: w.file.path}
	if w.file.format == mdFormat {
		check = newSaveCheck(w.file.path, src, w.msg())
	}
	w.cx.SaveFile(core.SaveOptions{Name: w.name(), Start: start, Data: data, Accept: func(path string) error {
		if version != w.generation || origin != w.origin || src != w.value() {
			return issue(locales.Messages.PreviewAgain)
		}
		if err := check.accept(path); err != nil {
			return err
		}
		if w.sameFile(path) {
			return issue(locales.Messages.NoOverwrite)
		}
		return w.file.acceptCopy(path)
	}}, func(saved bool, path string, err error) {
		w.pending = false
		// AppKit already presented this warning before the user cancelled.
		if !saved && err != nil && err == check.warning {
			return
		}
		if err != nil {
			w.report(err)
			return
		}
		if !saved || w.origin != origin {
			return
		}
		w.cancelProof()
		w.bindClips(path, src)
		w.origin++
		bump(w.mountBinding)
		w.file.path, w.file.original, w.file.disk = path, src, data
		w.sample = false
		done(nil)
	})
}
func (w *workspace) sameFile(path string) bool {
	if w.file.protects(path) {
		return true
	}
	for _, c := range w.clips.items {
		if samePath(c.path, path) {
			return true
		}
	}
	return false
}
func samePath(file, path string) bool {
	if file == "" {
		return false
	}
	a, e := os.Stat(path)
	b, f := os.Stat(file)
	return path == file || e == nil && f == nil && os.SameFile(a, b)
}
func (w *workspace) exported(msg, path string) {
	w.message(msg)
	w.exportPath.Set(path)
}

func (w *workspace) saveHTML(name string, data []byte) {
	w.pending = true
	w.cx.SaveFile(core.SaveOptions{Name: name + ".html", Data: data, Accept: func(path string) error {
		if w.sameFile(path) || !htmlName(path) {
			return issue(locales.Messages.NoOverwrite)
		}
		return nil
	}}, func(saved bool, path string, err error) {
		w.pending = false
		if err != nil {
			w.report(err)
		} else if saved {
			w.exported(w.msg().HtmlDone(), path)
		}
	})
}

func (w *workspace) showSearch() {
	if w.canFind() {
		w.searching.Set(true)
	}
}
func (w *workspace) closeSearch() { w.searching.Set(false); w.query.Set(""); w.focusEditor() }
func (w *workspace) find(back bool) {
	if !w.canFind() {
		return
	}
	if w.query.GetUntracked() == "" {
		w.showSearch()
		return
	}
	if w.pages != nil {
		w.pages.find(w.query.GetUntracked(), back)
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
	if w.pages != nil {
		return ""
	}
	if w.source.Get() {
		return w.msg().Hits(w.result.Get().Count)
	}
	w.content.Get()
	return w.msg().Hits(len(matches(w.rich.State().Doc, q)))
}

func (w *workspace) replace(all bool) {
	if !w.file.format.writable() {
		return
	}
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
