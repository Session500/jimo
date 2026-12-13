package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/editor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	codeview "github.com/nsgo-dev/nsgo/ui/editor"
)

func (w *workspace) formatName() string {
	switch w.file.format {
	case plain:
		return w.msg().PlainText()
	case latex:
		return "LaTeX"
	case docx:
		return "DOCX · " + w.msg().ReadOnly()
	case legacyWord:
		return "DOC"
	case pdfFormat:
		return "PDF"
	}
	return "Markdown"
}

func (w *workspace) toggleWrap() {
	sels := w.code.Selections()
	w.wrap.Set(!w.wrap.GetUntracked())
	bump(w.mount)
	id := w.origin
	w.cx.Post(func() {
		if id == w.origin {
			w.code.SetSelections(sels)
			w.code.Focus()
		}
	})
}
func (w *workspace) lineDialog() core.Node {
	m := w.msg()
	var input string
	goTo := func() {
		n, err := strconv.Atoi(strings.TrimSpace(input))
		if err != nil || n < 1 || n > w.code.LineCount() {
			return
		}
		w.goLine.Set(false)
		w.jump(n - 1)
	}
	return ui.Dialog{Title: m.GoLine(), TestID: "line-dialog", Open: w.goLine.Get, OnOpenChange: func(open bool, _ base.Reason) { w.goLine.Set(open) },
		Children: []core.Node{ui.Input{Label: m.LineNumber(), TestID: "go-line-input", Placeholder: m.LineNumber(), AutoFocus: true, OnChange: func(s string) { input = s }, OnSubmit: func(string) { goTo() }}},
		Footer:   []core.Node{ui.Button{Text: m.Cancel(), Variant: ui.ButtonGhost, OnPress: func() { w.goLine.Set(false) }}, ui.Button{Text: m.GoLine(), OnPress: goTo}}}
}
func (w *workspace) literalEditor(panel core.Style) core.Node {
	m := w.msg()
	panel.LayoutDirection = core.DirectionLTR
	panel.WritingDirection = core.WritingAuto
	if w.file.format == latex {
		panel.WritingDirection = core.WritingLTR
	}
	readOnly := !w.file.format.writable()
	field := codeview.Editor{OnContextMenu: w.editorContext, Ref: &w.code, TestID: "source", Label: w.formatName(), DefaultValue: w.raw,
		Language: w.file.format.language(), SoftWrap: w.wrap.GetUntracked() || readOnly, ReadOnly: readOnly, NoFolding: true, NoLineNumbers: readOnly,
		FontSize: 15, LineHeight: 24, Style: panel, OnSelectionChange: func([]editor.Selection) { bump(w.revision) }, OnChange: w.sourceChanged,
		Search: func() editor.Search { return editor.Search{Query: w.query.Get()} }, OnSearchChange: w.result.Set, OnFindWithSelection: w.query.Set}
	if w.file.word == nil {
		return field
	}
	note := m.WordContent()
	if lost := w.file.word.Losses; len(lost) > 0 {
		note += " · " + m.Omitted() + " · " + w.lossSummary(lost)
	}
	field.Style = panel.Merge(fill)
	return core.View{Style: panel, Children: []core.Node{
		core.Text{TestID: "word-coverage", Content: note, MaxLines: 3, Style: caption.Merge(core.Style{Padding: core.Symmetric(8, 16), Background: surface})}, field}}
}

func (w *workspace) documentToolbar(cx *core.Scope) core.Node {
	m := w.msg()
	f := w.file.format
	nodes := []core.Node{}
	if f == docx || f == pdfFormat {
		side := icon("outline", m.DocumentOutline(), "mod+shift+o", lucide.PanelLeft, w.action("view.outline"))
		side.Selected = func() bool { return w.sidebar.Get() && !w.clips.visible.Get() }
		nodes = append(nodes, side, divider())
	}
	nodes = append(nodes, icon("new", m.NewFile()+" · Markdown", "mod+n", lucide.FilePlus, w.action("document.new")), icon("open", m.Open(), "mod+o", lucide.FolderOpen, w.action("document.open")))
	menu := []core.Node{ui.MenuItem{Text: m.NewFile() + " · " + m.PlainText(), TestID: "new-text", OnSelect: w.action(cmdNewText)}, w.recentMenu(), ui.MenuItem{Text: m.PasteDocument(), OnSelect: w.action("document.paste")}}
	if f.writable() {
		nodes = append(nodes, icon("save", m.Save(), "mod+s", lucide.Save, w.save))
		menu = append(menu, ui.MenuItem{Text: m.SaveAs(), Shortcut: "mod+shift+s", OnSelect: w.saveAs})
	}
	nodes = append(nodes, space())
	switch f {
	case plain, latex:
		wrap := icon("wrap", m.WrapLines(), "", lucide.TextWrap, w.action(cmdWrap))
		wrap.Selected = w.wrap.Get
		nodes = append(nodes, wrap, icon("go-line", m.GoLine(), "mod+l", lucide.ListOrdered, w.action(cmdLine)))
	case docx, legacyWord:
		if f == docx {
			nodes = append(nodes, ui.Button{Text: m.ImportMarkdown(), TestID: "import-word", Variant: ui.ButtonSecondary, OnPress: w.action(cmdImport)})
		}
		nodes = append(nodes, icon("system-preview", m.SystemPreview(), "", lucide.Eye, w.action(cmdPreview)))
	case pdfFormat:
		nodes = append(nodes, w.pages.controls())
	}
	nodes = append(nodes, space())
	if f != legacyWord {
		search := icon("search", m.Find(), "mod+f", lucide.Search, w.action(cmdFind))
		p := w.pages
		search.Disabled = func() bool {
			if p == nil {
				return false
			}
			p.revision.Get()
			return !p.canCopy()
		}
		nodes = append(nodes, search)
	}
	menu = append(menu, ui.MenuItem{Text: m.ReturnBack(), Shortcut: "mod+[", OnSelect: w.action("view.back")}, ui.MenuItem{Text: m.FocusMode(), Shortcut: "mod+shift+f", OnSelect: w.action("view.focus")})
	nodes = append(nodes, icon("focus", m.FocusMode(), "mod+shift+f", lucide.Maximize2, w.action("view.focus")), w.toolbarMenu(cx, ui.Menu{Align: core.AlignEnd, TestID: "file-menu", Label: m.File(), Trigger: ui.Button{Variant: ui.ButtonGhost, Icon: lucide.Ellipsis, Label: m.File()}, Children: menu}))
	return core.View{Style: row.Merge(core.Style{Height: core.Pt(50), Padding: core.Symmetric(0, 14), Borders: core.Edges{Bottom: 1}, BorderColor: line, FlexShrink: core.NoShrink}), Children: nodes}
}
func (w *workspace) documentOutline(cx *core.Scope) core.Node {
	w.mountBinding.Get()
	m := w.msg()
	var items []core.Node
	add := func(title string, level int, jump func()) {
		items = append(items, core.View{Role: core.RoleButton, Label: title, TestID: fmt.Sprintf("section-%d", len(items)), OnPress: func(core.PressEvent) { jump() },
			Style: core.Style{Padding: core.Symmetric(7, 6), Margin: core.Edges{Left: core.Points(min(5, level) * 10)}, Cursor: core.CursorPointer, Hover: &core.Style{Background: lavender}}, Children: []core.Node{core.Text{Content: title, MaxLines: 2, Style: core.Style{FontSize: 13, LineHeight: 19, Color: body, WritingDirection: core.WritingAuto}}}})
	}
	if d := w.file.word; d != nil {
		for _, h := range d.Headings {
			add(h.Title, h.Level-1, func() { w.jump(h.Line) })
		}
	}
	if p := w.pages; p != nil {
		p.revision.Get()
		for _, b := range p.bookmarks {
			add(b.Title, b.Level, func() { p.request(b.Page) })
		}
		if p.doc != nil {
			items = append(items, p.thumbnails())
		}
	}
	if len(items) == 0 {
		items = append(items, core.Text{Content: m.NoHeadings(), Style: caption})
	}
	return core.View{Style: core.Style{Width: core.Pt(204), Background: surface, Padding: core.All(12), Gap: 8}, Children: []core.Node{core.Text{Content: m.Outline(), Style: caption}, core.Scroll{Style: fill, Children: items}}}
}

func (w *workspace) systemPreview() {
	if w.file.path == "" || !desktop.QuickLook(w.cx, []string{w.file.path}, 0) {
		w.message(w.msg().SystemPreview() + " · " + w.msg().Failed())
	}
}
func (w *workspace) wordPreview() core.Node {
	return core.View{Style: core.Style{Padding: core.All(40), Gap: 16}, Children: []core.Node{core.Text{Content: w.name(), Style: caption}, ui.Button{Text: w.msg().SystemPreview(), OnPress: w.action(cmdPreview)}}}
}
func (w *workspace) importWord() {
	d := w.file
	if d.word == nil || w.pending {
		return
	}
	id := w.origin
	m := w.msg()
	message := m.ImportNotice()
	if len(d.word.Losses) > 0 {
		message += "\n\n" + m.Omitted() + " · " + w.lossSummary(d.word.Losses)
	}
	w.pending = true
	w.cx.ShowAlert(core.AlertConfig{Title: m.ImportMarkdown(), Message: message, Actions: []core.AlertAction{{Label: m.ImportMarkdown()}, {Label: m.Cancel(), Role: core.AlertCancel}}}, func(choice int) {
		w.pending = false
		if choice != 0 || id != w.origin {
			return
		}
		if digest, err := fileDigest(d.path, d.format.provider().limit); err != nil || digest != d.digest {
			w.changed.Set(true)
			return
		}
		w.history = nil
		w.load(document{original: d.word.Markdown(), importedFrom: d.path}, false)
		w.file.original = ""
		bump(w.content)
	})
}
func (w *workspace) reloadBar(*core.Scope) core.Node {
	return core.View{Style: row.Merge(core.Style{Padding: core.Symmetric(4, 16), Background: lavender}), Children: []core.Node{
		core.Text{Content: w.msg().ExternalChange(), Style: caption}, space(), ui.Button{TestID: "reload-document", Text: w.msg().Reload(), OnPress: func() { w.guard(func() { w.open(w.file.path) }) }}, ui.Button{Text: w.msg().Close(), Variant: ui.ButtonGhost, OnPress: func() { w.changed.Set(false) }}}}
}

func (w *workspace) lossSummary(keys []string) string {
	m := w.msg()
	seen := map[string]bool{}
	var labels []string
	for _, key := range keys {
		var label string
		switch key {
		case "comments", "ins", "del", "moveFrom", "moveTo", "cellDel", "cellIns", "rPrChange", "pPrChange":
			label = m.ReviewMarks()
		case "header", "footer", "tbl", "tc", "outlineLvl":
			label = m.PageLayoutLost()
		case "vanish", "webHidden":
			label = m.HiddenContent()
		case "hyperlink", "external", "drawing", "object", "pict", "fldChar", "oleObject", "image":
			label = m.ObjectsLinks()
		default:
			label = m.OtherContent()
		}
		if !seen[label] {
			labels = append(labels, label)
			seen[label] = true
		}
	}
	return strings.Join(labels, ", ")
}
