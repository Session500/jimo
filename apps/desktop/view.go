package main

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/editor"
	rich "github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	codeview "github.com/nsgo-dev/nsgo/ui/editor"
	richview "github.com/nsgo-dev/nsgo/ui/richeditor"
)

var (
	paper    = core.RGB(0xffffff)
	surface  = core.RGB(0xf6f5f4)
	line     = core.RGB(0xe5e3df)
	ink      = core.RGB(0x1a1a1a)
	body     = core.RGB(0x37352f)
	muted    = core.RGB(0x787671)
	accent   = core.RGB(0x5645d4)
	lavender = core.RGB(0xe6e0f5)
	linkBlue = core.RGB(0x0075de)
	caption  = core.Style{FontSize: 12, LineHeight: 18, Color: muted}
	row      = core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4}
	fill     = core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0), MinHeight: core.Pt(0)}
)

func icon(id, title, key string, glyph func() *core.SVG, action func()) ui.IconButton {
	return ui.IconButton{Label: title, TestID: id, Shortcut: key, Icon: glyph, Size: 32, IconSize: 17, OnPress: action, Tint: func() core.Color { return body }}
}

func (w *workspace) focusButton() ui.IconButton {
	return icon("focus", w.msg().FocusMode(), "mod+shift+f", lucide.Focus, w.action("view.focus"))
}

func (w *workspace) focusMenuItem() ui.MenuItem {
	return ui.MenuItem{TestID: "focus-from-menu", Text: w.msg().FocusMode(), Icon: lucide.Focus, Shortcut: "mod+shift+f", OnSelect: w.action("view.focus")}
}

func divider() core.Node {
	return core.View{Style: core.Style{Height: core.Pt(16), Width: core.Pt(1), Background: line, Margin: core.Symmetric(0, 6)}}
}
func space() core.Node { return core.View{Style: fill} }

// A pointer-opened menu can leave keyboard focus in the rich editor, which
// binds Escape itself. Give the open menu the first chance to dismiss.
func (w *workspace) toolbarMenu(cx *core.Scope, menu ui.Menu) ui.Menu {
	open := core.NewSignal(cx, false)
	menu.Open = open.Get
	menu.OnOpenChange = func(value bool, _ base.Reason) { open.Set(value) }
	cx.Effect(func() {
		if open.Get() {
			w.bindShortcut(cx, "escape", func() { open.Set(false) })
		}
	})
	return menu
}

func phoneLayout(cx *core.Scope) bool {
	env := cx.Env()
	return env.Idiom() == core.IdiomPhone && (env.OS() == core.OSIOS || env.OS() == core.OSAndroid)
}

func phoneBar(cx *core.Scope, height core.Points, content core.Node) core.Node {
	if !phoneLayout(cx) {
		return content
	}
	return core.Scroll{Horizontal: true, HideIndicator: true, Style: core.Style{Height: core.Pt(height), FlexShrink: core.NoShrink}, Children: []core.Node{content}}
}

func (w *workspace) view() core.Node {
	return core.View{OnFileDrop: w.dropFiles, TestID: "workspace", Style: core.Style{Width: core.Pct(100), Height: core.Pct(100), Background: paper}, StyleFunc: func() core.Style {
		env := w.cx.Env()
		if env.OS() != core.OSIOS && env.OS() != core.OSAndroid {
			return core.Style{}
		}
		insets := env.SafeArea()
		insets.Bottom = max(insets.Bottom, env.KeyboardHeight())
		return core.Style{Padding: insets}
	}, Children: []core.Node{
		core.Show{When: func() bool { return !w.focus.Get() }, Then: func(*core.Scope) core.Node {
			return core.Dynamic(func(cx *core.Scope) core.Node {
				w.mountBinding.Get()
				if w.file.format != mdFormat {
					return phoneBar(cx, 50, w.documentToolbar(cx))
				}
				return w.toolbar(cx)
			})
		}},
		core.Show{When: func() bool { return w.change.Get() != nil }, Then: w.changeBar},
		core.Show{When: w.searching.Get, Then: w.searchBar},
		core.Dynamic(w.inboxBar),
		core.Show{When: w.changed.Get, Then: w.reloadBar},
		core.View{Style: fill.Merge(core.Style{Direction: core.Row}), Children: []core.Node{
			core.Show{When: func() bool { return w.sidebar.Get() && !w.clips.visible.Get() && !w.focus.Get() && !w.source.Get() }, Then: w.outlinePane},
			core.Show{When: func() bool {
				w.mountBinding.Get()
				return !w.clips.visible.Get() && w.sidebar.Get() && !w.focus.Get() && (w.file.format == docx || w.file.format == pdfFormat)
			}, Then: func(*core.Scope) core.Node { return core.Dynamic(w.documentOutline) }},
			core.Show{When: func() bool { return w.clips.visible.Get() && !w.focus.Get() }, Then: w.clipsPane},
			core.View{Ref: &w.editorArea, OnFocusIn: func() { w.editing.Set(true) }, OnFocusOut: func() { w.editing.Set(false) }, Style: fill.Merge(core.Style{AlignItems: core.AlignCenter}), Children: []core.Node{core.Dynamic(w.canvas)}},
		}},
		phoneBar(w.cx, 34, w.status()),
		w.passwordDialog(), w.lineDialog(), w.linkDialog(),
		w.linkRepairDialog(), w.readerDialog(), w.pdfDialog(), w.clipsDialog(), w.sectionDialog(), w.compareDialog(), w.languageDialog(),
	}}
}

func (w *workspace) toolbar(cx *core.Scope) core.Node {
	side := icon("outline", w.msg().DocumentOutline(), "mod+shift+o", lucide.PanelLeft, w.action("view.outline"))
	side.Selected = func() bool { return !w.clips.visible.Get() && w.sidebar.Get() }
	side.Disabled = w.source.Get
	m := w.msg()
	menu := ui.Menu{Align: core.AlignEnd, Label: w.msg().File(), TestID: "file-menu", Trigger: ui.Button{Variant: ui.ButtonGhost, Icon: lucide.Ellipsis, Label: w.msg().File()}, Children: []core.Node{
		ui.MenuItem{Text: m.ReadingView(), Icon: lucide.BookOpen, TestID: "reader-menu", Shortcut: "mod+shift+r", OnSelect: w.action("markdown.read")},
		w.recentMenu(), ui.MenuItem{Text: m.NewFile() + " · " + m.PlainText(), TestID: "new-text", OnSelect: w.action(cmdNewText)},
		ui.MenuItem{Text: m.PasteDocument(), Icon: lucide.Clipboard, OnSelect: w.action("document.paste")},
		ui.MenuItem{Text: w.msg().SaveAs(), Icon: lucide.SaveAll, Shortcut: "mod+shift+s", OnSelect: w.saveAs},
		ui.MenuItem{Text: w.msg().ExportPdf(), Icon: lucide.FileDown, Shortcut: "mod+p", OnSelect: w.action(cmdPDF)},
		ui.MenuItem{Text: w.msg().ExportHtml(), Icon: lucide.FileDown, OnSelect: w.action("markdown.html")},
		ui.MenuSeparator{},
		ui.Submenu{Text: m.Compare(), TestID: "compare-menu", Icon: lucide.GitCompare, Children: []core.Node{
			ui.MenuItem{Text: m.CompareFile(), TestID: "compare-file", OnSelect: w.action("markdown.compare")},
			ui.MenuItem{Text: m.CompareClipboard(), TestID: "compare-clipboard", OnSelect: func() { w.clipboardReview(false) }},
			ui.MenuItem{Text: m.CompareSelection(), TestID: "compare-selection", OnSelect: func() { w.clipboardReview(true) }},
		}},
		ui.Submenu{Text: m.CopyMarkdown(), Icon: lucide.Copy, Children: []core.Node{
			ui.MenuItem{Text: m.CopyMarkdown(), Icon: lucide.Copy, Shortcut: "mod+shift+c", OnSelect: w.action(cmdCopy)},
			ui.MenuItem{Text: m.CopySection(), Icon: lucide.BookCopy, TestID: "copy-section", OnSelect: w.action("markdown.section")},
			ui.MenuItem{Text: m.CopyCode(), Icon: lucide.SquareCode, OnSelect: w.action("markdown.code")}}},
		ui.Submenu{Text: m.Clips(), Icon: lucide.BookmarkPlus, Children: []core.Node{
			ui.MenuItem{Text: m.AddClip(), Icon: lucide.BookmarkPlus, Shortcut: "mod+shift+e", OnSelect: w.action(cmdClip)},
			ui.MenuItem{Text: m.SectionClip(), Icon: lucide.ListPlus, OnSelect: w.action("markdown.clipSection")}}},
		ui.MenuSeparator{},
		ui.MenuItem{Text: m.ReturnBack(), Icon: lucide.CornerUpLeft, Shortcut: "mod+[", OnSelect: w.action("view.back")},
		ui.MenuItem{Text: m.Typewriter(), TestID: "typewriter", Checked: w.typewriter.Get, OnSelect: w.toggleTypewriter, Shortcut: "mod+alt+t"},
		w.focusMenuItem(),
	}}
	phone := phoneLayout(cx)
	bar := core.View{Style: row.Merge(core.Style{Height: core.Pt(50), Padding: core.Symmetric(0, 14), Borders: core.Edges{Bottom: 1}, BorderColor: line, FlexShrink: core.NoShrink}), Children: []core.Node{
		side, divider(), icon("new", w.msg().NewFile(), "mod+n", lucide.FilePlus, w.action("document.new")), icon("open", w.msg().Open(), "mod+o", lucide.FolderOpen, w.action("document.open")), icon("save", w.msg().Save(), "mod+s", lucide.Save, w.save),
		space(), core.Show{When: func() bool { return !phone && !w.source.Get() }, Then: w.formatBar}, space(),
		core.Show{When: func() bool { return cx.Env().Window().Width >= 925 }, Then: func(*core.Scope) core.Node {
			return icon("pdf", m.ExportPdf(), "mod+p", lucide.FileDown, w.action(cmdPDF))
		}},
		icon("search", w.msg().Find(), "mod+f", lucide.Search, w.action(cmdFind)),
		w.focusButton(), w.toolbarMenu(cx, menu),
	}}
	if !phone {
		return bar
	}
	return core.View{Style: core.Style{FlexShrink: core.NoShrink}, Children: []core.Node{
		bar,
		core.Show{When: func() bool { return !w.source.Get() }, Then: func(cx *core.Scope) core.Node {
			return phoneBar(cx, 42, w.formatBar(cx))
		}},
	}}
}

func (w *workspace) formatBar(cx *core.Scope) core.Node {
	command := func(name, label, active string, glyph func() *core.SVG, args rich.Attrs) core.Node {
		b := icon(name, label, "", glyph, func() { w.rich.RunNamed(name, args); w.rich.Focus() })
		b.Selected = func() bool {
			w.revision.Get()
			w.content.Get()
			return w.rich != nil && active != "" && w.rich.IsActive(active, args)
		}
		return b
	}
	return core.View{Style: row.Merge(core.Style{Gap: 1}), Children: []core.Node{
		command("toggleHeading", w.msg().HeadingOne(), "heading", lucide.Heading1, rich.Attrs{"level": 1}),
		command("toggleHeading", w.msg().HeadingTwo(), "heading", lucide.Heading2, rich.Attrs{"level": 2}),
		divider(),
		command("toggleBold", w.msg().Bold(), "bold", lucide.Bold, nil),
		command("toggleItalic", w.msg().Italic(), "italic", lucide.Italic, nil),
		command("toggleStrike", w.msg().Strike(), "strike", lucide.Strikethrough, nil),
		command("toggleCode", w.msg().InlineCode(), "code", lucide.Code, nil),
		icon("link", w.msg().EditLink(), "mod+k", lucide.Link, w.action("markdown.link")),
		divider(),
		command("toggleBulletList", w.msg().BulletList(), "bulletList", lucide.List, nil),
		command("toggleOrderedList", w.msg().OrderedList(), "orderedList", lucide.ListOrdered, nil),
		command("toggleTaskList", w.msg().Tasks(), "taskList", lucide.ListChecks, nil),
		command("toggleBlockquote", w.msg().Quote(), "blockquote", lucide.TextQuote, nil),
		command("toggleCodeBlock", w.msg().CodeBlock(), "codeBlock", lucide.SquareCode, nil),
		core.Dynamic(func(cx *core.Scope) core.Node {
			if w.inTable.Get() {
				return w.toolbarMenu(cx, w.tableMenu())
			}
			return command("insertTable", w.msg().InsertTable(), "table", lucide.Table, rich.Attrs{"rows": 3, "cols": 3, "withHeaderRow": true})
		}),
		icon("image", w.msg().InsertImage(), "", lucide.ImagePlus, w.pickImage),
	}}
}

func (w *workspace) tableMenu() ui.Menu {
	item := func(text, name string) core.Node {
		return ui.MenuItem{Text: text, TestID: name, OnSelect: func() { w.rich.RunNamed(name, nil); w.rich.Focus() }}
	}
	return ui.Menu{TestID: "table-menu", Label: w.msg().EditTable(), Trigger: ui.Button{Variant: ui.ButtonGhost, Icon: lucide.Table, Label: w.msg().EditTable()}, Children: []core.Node{
		ui.MenuItem{Text: w.msg().ClipRow(), TestID: "clip-row", Icon: lucide.BookmarkPlus, OnSelect: func() { w.addClip(wholeRow) }}, ui.MenuSeparator{},
		item(w.msg().RowAfter(), "addRowAfter"), item(w.msg().ColumnAfter(), "addColumnAfter"),
		item(w.msg().DeleteRow(), "deleteRow"), item(w.msg().DeleteColumn(), "deleteColumn"), item(w.msg().DeleteTable(), "deleteTable"),
	}}
}

func (w *workspace) linkDialog() core.Node {
	save := func() {
		w.setLink()
		w.linking.Set(false)
		w.focusEditor()
	}
	return ui.Dialog{Title: w.msg().EditLink(), Open: w.linking.Get, OnOpenChange: func(open bool, _ base.Reason) { w.linking.Set(open) },
		Children: []core.Node{ui.Input{Label: w.msg().LinkAddress(), TestID: "url", AutoFocus: true, Placeholder: "https://", Value: w.href.Get, OnChange: w.href.Set, OnSubmit: func(string) { save() }}},
		Footer: []core.Node{ui.Button{Variant: ui.ButtonGhost, Text: w.msg().RemoveLink(), OnPress: func() { w.rich.RunNamed("unsetLink", nil); w.linking.Set(false); w.focusEditor() }},
			ui.Button{Variant: ui.ButtonSecondary, Text: w.msg().Cancel(), OnPress: func() { w.linking.Set(false) }},
			ui.Button{Text: w.msg().Apply(), TestID: "apply-link", OnPress: save}},
	}
}

func (w *workspace) outlinePane(cx *core.Scope) core.Node {
	return core.View{Style: core.Style{Width: core.Pt(212), Background: surface, Borders: core.Edges{Right: 1}, BorderColor: line, Padding: core.Edges{Top: 26, Right: 10, Left: 10}, Gap: 14},
		Children: []core.Node{
			core.Text{Content: w.msg().Outline(), Style: caption.Merge(core.Style{FontWeight: core.FontWeightSemibold, Margin: core.Edges{Left: 12}})},
			core.Scroll{Style: fill, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
				w.content.Get()
				if w.rich == nil {
					return nil
				}
				items := outline(w.rich.State().Doc)
				if len(items) == 0 {
					return core.Text{Content: w.msg().NoHeadings(), Style: caption.Merge(core.Style{Margin: core.Edges{Left: 12}})}
				}
				var rows []core.Node
				for i, h := range items {
					current := func() bool {
						w.revision.Get()
						if w.rich == nil {
							return false
						}
						pos := w.rich.State().Selection.Head()
						return pos >= h.pos && (i+1 == len(items) || pos < items[i+1].pos)
					}
					rows = append(rows, core.View{Role: core.RoleButton, Label: h.title, TestID: fmt.Sprintf("section-%d", i),
						OnPress: func(core.PressEvent) { w.rich.selectRange(h.pos, h.pos); w.rich.Focus() },
						StyleFunc: func() core.Style {
							st := core.Style{CornerRadius: 6, Cursor: core.CursorPointer, Padding: core.Edges{Left: core.Points(12 + (h.level-1)*12), Top: 7, Bottom: 7, Right: 8}}
							if current() {
								st.Background = lavender
							}
							return st
						}, Children: []core.Node{core.Text{Content: h.title, MaxLines: 1, StyleFunc: func() core.Style {
							st := core.Style{FontSize: 13, LineHeight: 19, Color: body}
							if h.level == 1 {
								st.FontWeight = core.FontWeightSemibold
							}
							if current() {
								st.Color = accent
							}
							return st
						}}}})
				}
				return core.View{Style: core.Style{Gap: 3}, Children: rows}
			})}},
		}}
}

func (w *workspace) canvas(cx *core.Scope) core.Node {
	w.mount.Get()
	panel := core.Style{Width: core.Pct(100), Height: core.Pct(100)}
	if p := w.pages; p != nil {
		// Keep keyboard focus mounted while a PDF page renders or changes scale.
		return core.View{Ref: &p.surface, Style: panel, Focusable: func() bool {
			p.revision.Get()
			return !p.textMode
		}, Children: []core.Node{core.Dynamic(p.view)}}
	}
	if w.file.format == legacyWord {
		return w.wordPreview()
	}
	if w.source.GetUntracked() {
		if w.file.format != mdFormat {
			return w.literalEditor(panel)
		}
		return codeview.Editor{OnContextMenu: w.editorContext, Ref: &w.code, TestID: "source", Label: w.msg().SourceLabel(), DefaultValue: w.raw, OnSelectionChange: func([]editor.Selection) { w.centerCaret() }, Language: "markdown", SoftWrap: true, Style: panel.Merge(core.Style{LayoutDirection: core.DirectionLTR, WritingDirection: core.WritingLTR}),
			OnChange: w.sourceChanged,
			Search:   func() editor.Search { return editor.Search{Query: w.query.Get()} }, OnSearchChange: w.result.Set, OnFindWithSelection: w.query.Set}
	}
	writingScroll.Provide(cx, true)
	panel.MaxWidth = core.Pt(840)
	panel.WritingDirection = core.WritingAuto
	panel.LayoutDirection = core.DirectionLTR
	return richview.View{Editor: w.rich.Session, Ref: &w.richRef, BubbleMenu: w.selectionActions, BubbleMenuOffset: 6, Label: w.msg().Body(), TestID: "writing", Placeholder: w.msg().Placeholder(), Style: panel, StylesFunc: func() rich.Styles {
		style := writingStyles()
		if phoneLayout(cx) {
			style.Content.Padding = core.Edges{Top: 20, Left: 20, Right: 20, Bottom: 64}
		}
		if w.typewriter.Get() {
			pad := cx.Env().Window().Height/2 - 36
			style.Content.Padding.Top, style.Content.Padding.Bottom = pad, pad
		}
		return style
	},
		NodeViews: map[string]rich.NodeView{"image": w.image, "inlineImage": w.image,
			"blockquote": directedBlock, "bulletList": directedBlock, "orderedList": directedBlock, "taskList": directedBlock, "table": directedBlock},
		OnPasteFiles: w.addImages,
	}
}

func (w *workspace) selectionActions() core.Node {
	w.revision.Get()
	if w.rich == nil || w.searching.Get() || w.linking.Get() || w.focus.Get() {
		return nil
	}
	if sel, ok := w.rich.State().Selection.(*rich.TextSelection); !ok || sel.Empty() {
		return nil
	}
	m := w.msg()
	return core.View{Style: row.Merge(core.Style{Background: paper, BorderWidth: 1, BorderColor: line, CornerRadius: 8, Padding: core.All(3)}), Children: []core.Node{
		ui.Button{TestID: "selection-clip", Variant: ui.ButtonGhost, Icon: lucide.BookmarkPlus, Text: m.AddClip(), OnPress: w.action(cmdClip)},
		divider(), icon("copy-selection", m.CopyMarkdown(), "mod+shift+c", lucide.Copy, w.action(cmdCopy)),
	}}
}

func writingStyles() rich.Styles {
	heading := func(size, leading, top core.Points) core.Style {
		return core.Style{Color: ink, FontSize: size, FontWeight: core.FontWeightSemibold, LineHeight: leading, Margin: core.Edges{Top: top}}
	}
	return rich.Styles{
		Content: core.Style{FontSize: 17, LineHeight: 29, Color: body, Padding: core.Edges{Left: 48, Right: 48, Top: 32, Bottom: 156}, Gap: 14},
		Caret:   core.Style{Background: accent}, Selection: core.Style{Background: ui.Alpha(accent, 0.16)},
		Nodes: map[string]core.Style{
			"heading[level=1]": heading(36, 48, 12), "heading[level=2]": heading(25, 36, 18), "heading[level=3]": heading(21, 32, 14),
			"heading[level=4]": heading(19, 30, 12), "heading[level=5]": heading(17, 27, 10), "heading[level=6]": heading(16, 25, 8),
			"blockquote":  {BorderColor: accent, Color: muted, Padding: core.Edges{Left: 16, Top: 4, Bottom: 4}},
			"codeBlock":   {LayoutDirection: core.DirectionLTR, WritingDirection: core.WritingLTR, FontSize: 15, LineHeight: 24, Color: body, Background: surface, CornerRadius: 8, Padding: core.All(16)},
			"tableHeader": {Background: surface, BorderColor: line, Padding: core.Symmetric(7, 12)},
			"tableCell":   {BorderColor: line, Padding: core.Symmetric(7, 12)},
		},
		Marks: map[string]core.Style{"link": {Color: linkBlue}, "code": {FontSize: 15, Background: surface, Color: accent}},
	}
}

func (w *workspace) searchBar(cx *core.Scope) core.Node {
	bar := core.View{Style: row.Merge(core.Style{Height: core.Pt(44), Padding: core.Symmetric(0, 14), Borders: core.Edges{Bottom: 1}, BorderColor: line}),
		Children: []core.Node{space(), ui.Input{AutoFocus: true, TestID: "query", Label: w.msg().Find(), Placeholder: w.msg().Find(), Value: w.query.Get, OnChange: w.query.Set, OnSubmit: func(string) { w.find(false) }, Style: core.Style{Width: core.Pt(240)}},
			core.Text{Style: caption.Merge(core.Style{MinWidth: core.Pt(50), TextAlign: core.TextAlignCenter}), ContentFunc: w.matchCount},
			icon("previous", w.msg().PrevHit(), "mod+shift+g", lucide.ChevronUp, func() { w.find(true) }),
			icon("next", w.msg().NextHit(), "mod+g", lucide.ChevronDown, func() { w.find(false) }),
			divider(),
			ui.Input{TestID: "replacement", Label: w.msg().ReplaceWith(), Placeholder: w.msg().ReplaceWith(), Value: w.replacement.Get, OnChange: w.replacement.Set, OnSubmit: func(string) { w.replace(false) }, Style: core.Style{Width: core.Pt(180)}},
			icon("replace", w.msg().Replace(), "", lucide.Replace, func() { w.replace(false) }),
			icon("replace-all", w.msg().ReplaceAll(), "", lucide.ReplaceAll, func() { w.replace(true) }),
			icon("close-search", w.msg().CloseFind(), "escape", lucide.X, w.closeSearch)}}
	if !w.file.format.writable() {
		bar.Children = append(bar.Children[:5], bar.Children[len(bar.Children)-1])
	}
	return bar
}

func (w *workspace) status() core.Node {
	return core.View{Style: row.Merge(core.Style{Height: core.Pt(34), Padding: core.Symmetric(0, 16), Gap: 10, Borders: core.Edges{Top: 1}, BorderColor: line, FlexShrink: core.NoShrink}),
		Children: []core.Node{
			core.Show{When: w.focus.Get, Then: func(*core.Scope) core.Node {
				button := icon("exit-focus", w.msg().ExitFocus(), "escape", lucide.Focus, w.action("view.focus"))
				button.Selected = w.focus.Get
				return button
			}},
			core.Text{Style: caption.Merge(core.Style{MaxWidth: core.Pt(220)}), MaxLines: 1, ContentFunc: func() string {
				w.content.Get()
				name := w.name()
				if w.dirty() {
					return name + "  ·  " + w.msg().Unsaved()
				}
				return name
			}},
			core.Text{ContentFunc: func() string {
				if w.printing.Get() {
					return w.msg().Printing()
				}
				return w.notice.Get()
			}, Style: fill.Merge(caption).Merge(core.Style{Color: accent}), MaxLines: 1},
			core.Show{When: func() bool { return w.exportPath.Get() != "" && !w.printing.Get() }, Then: func(*core.Scope) core.Node {
				return icon("show-export", w.msg().ShowInFinder(), "", lucide.FolderOpen, func() {
					if path := w.exportPath.GetUntracked(); path != "" {
						desktop.RevealFile(w.cx, path, func(err error) {
							if err != nil {
								w.report(err)
							}
						})
					}
				})
			}},
			w.updateNotice(),
			core.Text{TestID: "count", Style: caption, ContentFunc: func() string {
				w.content.Get()
				var text string
				if w.file.format == pdfFormat || w.file.format == legacyWord {
					return w.msg().ReadOnly()
				}
				if w.source.Get() {
					text = w.raw
				} else {
					text = w.rich.Text()
				}
				return w.msg().Characters(characterCount(text))
			}},
			ui.Button{TestID: "clips", Variant: ui.ButtonGhost, Icon: lucide.ClipboardList, TextFunc: func() string {
				w.clips.revision.Get()
				if len(w.clips.items) > 0 {
					return fmt.Sprintf("%s  %d", w.msg().Clips(), len(w.clips.items))
				}
				return w.msg().Clips()
			}, OnPress: func() {
				if w.clips.visible.GetUntracked() && !w.focus.GetUntracked() {
					w.clips.visible.Set(false)
				} else {
					w.showClips()
				}
			}},
			ui.Button{Variant: ui.ButtonGhost, TestID: "language", Label: w.msg().Language(), Icon: lucide.Languages,
				OnPress: func() { w.choosingLanguage.Set(true) }}, divider(), core.Dynamic(func(*core.Scope) core.Node {
				w.mountBinding.Get()
				if w.file.format != mdFormat {
					return core.Text{Style: caption, Content: w.formatName()}
				}
				return ui.Button{TestID: "mode", Variant: ui.ButtonGhost, TextFunc: func() string {
					if w.source.Get() {
						return w.msg().BackToEditor()
					}
					return w.msg().SourceMode()
				}, Icon: func() *core.SVG {
					if w.source.Get() {
						return lucide.PencilLine()
					}
					return lucide.CodeXml()
				}, OnPress: w.action("markdown.source")}
			}),
		}}
}
