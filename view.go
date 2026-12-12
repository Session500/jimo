package main

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/editor"
	rich "github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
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

func divider() core.Node {
	return core.View{Style: core.Style{Height: core.Pt(16), Width: core.Pt(1), Background: line, Margin: core.Symmetric(0, 6)}}
}
func space() core.Node { return core.View{Style: fill} }

func (w *workspace) view() core.Node {
	return core.View{Style: core.Style{Width: core.Pct(100), Height: core.Pct(100), Background: paper}, Children: []core.Node{
		core.Show{When: func() bool { return !w.focus.Get() }, Then: w.toolbar},
		core.Show{When: w.searching.Get, Then: w.searchBar},
		core.View{Style: fill.Merge(core.Style{Direction: core.Row}), Children: []core.Node{
			core.Show{When: func() bool { return w.sidebar.Get() && !w.focus.Get() && !w.source.Get() }, Then: w.outlinePane},
			core.View{Ref: &w.editorArea, Style: fill.Merge(core.Style{AlignItems: core.AlignCenter}), Children: []core.Node{core.Dynamic(w.canvas)}},
		}},
		w.status(),
		w.linkDialog(),
	}}
}

func (w *workspace) toolbar(cx *core.Scope) core.Node {
	side := icon("outline", "文档大纲", "mod+shift+o", lucide.PanelLeft, w.toggleOutline)
	side.Selected = w.sidebar.Get
	side.Disabled = w.source.Get
	menu := ui.Menu{Label: "文件", TestID: "file-menu", Trigger: ui.Button{Variant: ui.ButtonGhost, Icon: lucide.Ellipsis, Label: "文件"}, Children: []core.Node{
		ui.MenuItem{Text: "另存为…", Icon: lucide.SaveAll, Shortcut: "mod+shift+s", OnSelect: w.saveAs},
		ui.MenuItem{Text: "导出 HTML…", Icon: lucide.FileDown, OnSelect: w.export},
		ui.MenuItem{Text: "复制 Markdown", Icon: lucide.Copy, OnSelect: func() { w.cx.SetClipboard(w.value()); w.message("已复制 Markdown") }},
		ui.MenuItem{Text: "专注模式", Icon: lucide.Maximize2, Shortcut: "mod+shift+f", OnSelect: w.toggleFocus},
	}}
	return core.View{Style: row.Merge(core.Style{Height: core.Pt(50), Padding: core.Symmetric(0, 14), Borders: core.Edges{Bottom: 1}, BorderColor: line, FlexShrink: core.NoShrink}), Children: []core.Node{
		side, divider(), icon("new", "新建", "mod+n", lucide.FilePlus, w.newFile), icon("open", "打开…", "mod+o", lucide.FolderOpen, w.pick), icon("save", "保存", "mod+s", lucide.Save, w.save),
		space(), core.Show{When: func() bool { return !w.source.Get() }, Then: w.formatBar}, space(),
		icon("search", "查找", "mod+f", lucide.Search, w.showSearch),
		icon("focus", "专注模式", "mod+shift+f", lucide.Maximize2, w.toggleFocus), menu,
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
		command("toggleHeading", "一级标题", "heading", lucide.Heading1, rich.Attrs{"level": 1}),
		command("toggleHeading", "二级标题", "heading", lucide.Heading2, rich.Attrs{"level": 2}),
		divider(),
		command("toggleBold", "粗体", "bold", lucide.Bold, nil),
		command("toggleItalic", "斜体", "italic", lucide.Italic, nil),
		command("toggleStrike", "删除线", "strike", lucide.Strikethrough, nil),
		command("toggleCode", "行内代码", "code", lucide.Code, nil),
		icon("link", "编辑链接", "mod+k", lucide.Link, w.editLink),
		divider(),
		command("toggleBulletList", "无序列表", "bulletList", lucide.List, nil),
		command("toggleOrderedList", "有序列表", "orderedList", lucide.ListOrdered, nil),
		command("toggleTaskList", "任务列表", "taskList", lucide.ListChecks, nil),
		command("toggleBlockquote", "引用", "blockquote", lucide.TextQuote, nil),
		command("toggleCodeBlock", "代码块", "codeBlock", lucide.SquareCode, nil),
		core.Dynamic(func(cx *core.Scope) core.Node {
			if w.inTable.Get() {
				return w.tableMenu()
			}
			return command("insertTable", "插入表格", "table", lucide.Table, rich.Attrs{"rows": 3, "cols": 3, "withHeaderRow": true})
		}),
		icon("image", "插入图片…", "", lucide.ImagePlus, w.pickImage),
	}}
}

func (w *workspace) tableMenu() core.Node {
	item := func(text, name string) core.Node {
		return ui.MenuItem{Text: text, TestID: name, OnSelect: func() { w.rich.RunNamed(name, nil); w.rich.Focus() }}
	}
	return ui.Menu{TestID: "table-menu", Label: "编辑表格", Trigger: ui.Button{Variant: ui.ButtonGhost, Icon: lucide.Table, Label: "编辑表格"}, Children: []core.Node{
		item("在下方插入行", "addRowAfter"), item("在右侧插入列", "addColumnAfter"),
		item("删除当前行", "deleteRow"), item("删除当前列", "deleteColumn"), item("删除表格", "deleteTable"),
	}}
}

func (w *workspace) linkDialog() core.Node {
	save := func() {
		w.setLink()
		w.linking.Set(false)
		w.focusEditor()
	}
	return ui.Dialog{Title: "编辑链接", Open: w.linking.Get, OnOpenChange: func(open bool, _ base.Reason) { w.linking.Set(open) },
		Children: []core.Node{ui.Input{Label: "链接地址", TestID: "url", AutoFocus: true, Placeholder: "https://", Value: w.href.Get, OnChange: w.href.Set, OnSubmit: func(string) { save() }}},
		Footer: []core.Node{ui.Button{Variant: ui.ButtonGhost, Text: "移除链接", OnPress: func() { w.rich.RunNamed("unsetLink", nil); w.linking.Set(false); w.focusEditor() }},
			ui.Button{Variant: ui.ButtonSecondary, Text: "取消", OnPress: func() { w.linking.Set(false) }},
			ui.Button{Text: "确定", TestID: "apply-link", OnPress: save}},
	}
}

func (w *workspace) outlinePane(cx *core.Scope) core.Node {
	return core.View{Style: core.Style{Width: core.Pt(212), Background: surface, Borders: core.Edges{Right: 1}, BorderColor: line, Padding: core.Edges{Top: 26, Right: 10, Left: 10}, Gap: 14},
		Children: []core.Node{
			core.Text{Content: "大纲", Style: caption.Merge(core.Style{FontWeight: core.FontWeightSemibold, Margin: core.Edges{Left: 12}})},
			core.Scroll{Style: fill, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
				w.content.Get()
				if w.rich == nil {
					return nil
				}
				items := outline(w.rich.State().Doc)
				if len(items) == 0 {
					return core.Text{Content: "暂无标题", Style: caption.Merge(core.Style{Margin: core.Edges{Left: 12}})}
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
	if w.source.GetUntracked() {
		return codeview.Editor{Ref: &w.code, TestID: "source", Label: "Markdown 源码", DefaultValue: w.raw, Language: "markdown", SoftWrap: true, Style: panel,
			OnChange: func(v string) { w.raw = v; bump(w.content) },
			Search:   func() editor.Search { return editor.Search{Query: w.query.Get()} }, OnSearchChange: w.result.Set, OnFindWithSelection: w.query.Set}
	}
	panel.MaxWidth = core.Pt(840)
	return richview.View{Editor: w.rich.Session, Label: "正文", TestID: "writing", Placeholder: "开始写作…", Style: panel, Styles: writingStyles(),
		NodeViews: map[string]rich.NodeView{"image": w.image, "inlineImage": w.image},
		OnPasteFiles: func(paths []string) {
			for _, p := range paths {
				w.addImage(p)
			}
		},
	}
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
			"codeBlock":   {FontSize: 15, LineHeight: 24, Color: body, Background: surface, CornerRadius: 8, Padding: core.All(16)},
			"tableHeader": {Background: surface, BorderColor: line, Padding: core.Symmetric(7, 12)},
			"tableCell":   {BorderColor: line, Padding: core.Symmetric(7, 12)},
		},
		Marks: map[string]core.Style{"link": {Color: linkBlue}, "code": {FontSize: 15, Background: surface, Color: accent}},
	}
}

func (w *workspace) searchBar(cx *core.Scope) core.Node {
	return core.View{Style: row.Merge(core.Style{Height: core.Pt(44), Padding: core.Symmetric(0, 14), Borders: core.Edges{Bottom: 1}, BorderColor: line}),
		Children: []core.Node{space(), ui.Input{AutoFocus: true, TestID: "query", Label: "查找", Placeholder: "查找", Value: w.query.Get, OnChange: w.query.Set, OnSubmit: func(string) { w.find(false) }, Style: core.Style{Width: core.Pt(240)}},
			core.Text{Style: caption.Merge(core.Style{MinWidth: core.Pt(50), TextAlign: core.TextAlignCenter}), ContentFunc: w.matchCount},
			icon("previous", "上一处", "mod+shift+g", lucide.ChevronUp, func() { w.find(true) }),
			icon("next", "下一处", "mod+g", lucide.ChevronDown, func() { w.find(false) }),
			divider(),
			ui.Input{TestID: "replacement", Label: "替换为", Placeholder: "替换为", Value: w.replacement.Get, OnChange: w.replacement.Set, OnSubmit: func(string) { w.replace(false) }, Style: core.Style{Width: core.Pt(180)}},
			icon("replace", "替换当前", "", lucide.Replace, func() { w.replace(false) }),
			icon("replace-all", "全部替换", "", lucide.ReplaceAll, func() { w.replace(true) }),
			icon("close-search", "关闭查找", "escape", lucide.X, w.closeSearch)}}
}

func (w *workspace) status() core.Node {
	return core.View{Style: row.Merge(core.Style{Height: core.Pt(34), Padding: core.Symmetric(0, 16), Gap: 10, Borders: core.Edges{Top: 1}, BorderColor: line, FlexShrink: core.NoShrink}),
		Children: []core.Node{
			core.Show{When: w.focus.Get, Then: func(*core.Scope) core.Node {
				return icon("exit-focus", "退出专注", "escape", lucide.Minimize2, w.toggleFocus)
			}},
			core.Text{Style: caption.Merge(core.Style{MaxWidth: core.Pt(220)}), MaxLines: 1, ContentFunc: func() string {
				w.content.Get()
				name := w.name()
				if w.dirty() {
					return name + "  ·  未保存"
				}
				return name
			}},
			core.Text{ContentFunc: w.notice.Get, Style: caption.Merge(core.Style{Color: accent}), MaxLines: 1}, space(),
			core.Text{TestID: "count", Style: caption, ContentFunc: func() string {
				w.content.Get()
				var text string
				if w.source.Get() {
					text = w.raw
				} else {
					text = w.rich.Text()
				}
				return fmt.Sprintf("%d 字", characterCount(text))
			}},
			divider(), ui.Button{TestID: "mode", Variant: ui.ButtonGhost, TextFunc: func() string {
				if w.source.Get() {
					return "返回写作"
				}
				return "源码"
			}, Icon: func() *core.SVG {
				if w.source.Get() {
					return lucide.PencilLine()
				}
				return lucide.CodeXml()
			}, OnPress: w.toggleSource},
		}}
}
