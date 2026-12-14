package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"jimo/apps/desktop/internal/pages"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

type notebook struct {
	items             []excerpt
	visible, headings *core.Signal[bool]
	reviewing         *core.Signal[*clipDraft]
	updating          *core.Signal[*clipUpdate]
	revision          *core.Signal[int]
	unsaved           bool
	stale             map[int]bool
}

func (n *notebook) included() int {
	count := 0
	for _, item := range n.items {
		if !item.excluded {
			count++
		}
	}
	return count
}

func newNotebook(cx *core.Scope) notebook {
	return notebook{updating: core.NewSignal[*clipUpdate](cx, nil), visible: core.NewSignal(cx, false), headings: core.NewSignal(cx, true), reviewing: core.NewSignal[*clipDraft](cx, nil), revision: core.NewSignal(cx, 0)}
}

func (w *workspace) line() int {
	if w.pages != nil {
		return w.pages.index
	}
	if !w.source.GetUntracked() {
		return w.rich.sourceLine()
	}
	s := w.code.Selections()
	if len(s) > 0 {
		return s[len(s)-1].Head.Line
	}
	return 0
}

type clipScope int

const (
	currentClip clipScope = iota
	wholeSection
	wholeRow
)

func (w *workspace) clipOrigin(src string) excerpt {
	return excerpt{format: w.file.format, line: w.line(), name: w.name(), path: w.file.path, origin: w.origin, version: w.file.version(src), disk: w.file.version(w.file.original)}
}

func (c excerpt) withPage(s pages.Selection) excerpt {
	c.line, c.from, c.to, c.body = s.Page, s.Start, s.End, s.Text
	return c
}

func (w *workspace) capture(scope clipScope) excerpt {
	src := w.value()
	c := w.clipOrigin(src)
	line := c.line
	if c.format != mdFormat {
		if scope != currentClip {
			return excerpt{}
		}
		if p := w.pages; p != nil && !p.textMode {
			if !p.canCopy() || len(p.selection) != 1 {
				return excerpt{}
			}
			return c.withPage(p.selection[0])
		}
		c.body = w.selectionText()
		ref := &w.code
		if w.pages != nil {
			ref = &w.pages.code
			src = w.pages.text
		}
		sels := ref.Selections()
		if len(sels) != 1 {
			return excerpt{}
		}
		a, b := sels[0].Anchor, sels[0].Head
		if w.pages == nil {
			c.line = min(a.Line, b.Line)
		}
		i, j := sourceByte(src, a), sourceByte(src, b)
		c.from, c.to = min(i, j), max(i, j)
		if src[c.from:c.to] != c.body {
			return excerpt{}
		}
		return c
	}
	headings := sectionIndex(src)
	if scope == wholeSection {
		h, body := sectionFrom(src, headings, line)
		c.body, c.line, c.sectionKey = body, h.line, h.key
		if h.level == 0 {
			c.line = len(src) - len(strings.TrimLeft(src, "\n"))
		} else {
			c.title = headingTrail(headings, h.line, h.line, true)
		}
		return c
	}
	first, last := line, line
	includesHeading := false
	if w.source.GetUntracked() {
		if scope == wholeRow {
			return excerpt{}
		}
		c.body = w.code.SelectedText()
		sel := w.code.Selections()
		if len(sel) != 1 {
			return c
		}
		a, b := sel[0].Anchor, sel[0].Head
		first, last = min(a.Line, b.Line), max(a.Line, b.Line)
		includesHeading = (a.Line == first && a.Column == 0 || b.Line == first && b.Column == 0)
	} else {
		m := w.rich
		sel := m.State().Selection
		c.from, c.to = sel.From(), sel.To()
		if scope == wholeRow || sel.Empty() {
			if row, ok := m.dataRow(); ok {
				for _, r := range tableRows(src, headings) {
					if r.line == row {
						c.line, c.body, c.rowKey = r.line, r.markdown(), r.key
						c.title = headingTrail(headings, row, row, false)
						return c
					}
				}
			}
			if scope == wholeRow {
				return excerpt{}
			}
			c.body, _ = m.currentBlock()
			includesHeading = sel.HeadPos().Parent().Type.Name == "heading"
		} else {
			c.body = m.selectionMarkdown()
			lines := m.lines()
			a, b := sel.FromPos().Index(0), sel.ToPos().Index(0)
			if a >= len(lines) || b >= len(lines) {
				return c
			}
			first, last = lines[a], lines[b]
			if row, ok := m.dataRow(); ok {
				first, last = row, row
			}
		}
	}
	c.line = first
	c.title = headingTrail(headings, first, last, includesHeading)
	return c
}

func (w *workspace) copyText(s string) {
	if strings.TrimSpace(s) == "" {
		w.message(w.msg().ClipEmpty())
		return
	}
	w.cx.SetClipboard(s)
	w.message(w.msg().Copied())
}

func (w *workspace) copyMarkdown() {
	if w.source.GetUntracked() {
		for _, sel := range w.code.Selections() {
			if sel.Anchor != sel.Head {
				w.copyText(w.code.SelectedText())
				return
			}
		}
	} else if !w.rich.State().Selection.Empty() {
		w.copyText(w.rich.selectionMarkdown())
		return
	}
	w.copyText(w.value())
}

func (w *workspace) copySection() {
	c := w.capture(wholeSection)
	if strings.TrimSpace(c.body) == "" {
		w.message(w.msg().ClipEmpty())
		return
	}
	w.cx.SetClipboard(c.body)
	w.message(fmt.Sprintf("%s  ·  L%d–L%d", w.msg().Copied(), c.line+1, c.line+1+strings.Count(c.body, "\n")))
}

func (w *workspace) copyCode() {
	if w.source.GetUntracked() {
		w.copyText(w.code.SelectedText())
		return
	}
	_, code := w.rich.currentBlock()
	w.copyText(code)
}

func (w *workspace) clipsChanged() {
	w.clips.unsaved = len(w.clips.items) > 0
	w.clips.stale = nil
	bump(w.clips.revision)
}

func (w *workspace) showClips() {
	w.focus.Set(false)
	w.clips.visible.Set(true)
}

func (w *workspace) addClip(scope clipScope) {
	// Keep one source per page for multi-page clips. Replacing a single clip must not silently truncate to the first page.
	var items []excerpt
	if p := w.pages; p != nil && !p.textMode && p.canCopy() && scope == currentClip {
		c := w.clipOrigin(w.value())
		for _, s := range p.selection {
			items = append(items, c.withPage(s))
		}
	} else {
		items = []excerpt{w.capture(scope)}
	}
	before := len(w.clips.items)
	duplicate := false
	for _, c := range items {
		if strings.TrimSpace(c.body) == "" {
			continue
		}
		if slices.ContainsFunc(w.clips.items, func(old excerpt) bool {
			return w.ownsClip(old) && (c.format == mdFormat || c.from == old.from) && c.line == old.line && c.body == old.body && c.title == old.title
		}) {
			duplicate = true
			continue
		}
		w.clips.items = append(w.clips.items, c)
	}
	if len(w.clips.items) == before {
		if duplicate {
			w.message(w.msg().AlreadyAdded())
		} else {
			w.message(w.msg().ClipEmpty())
		}
		return
	}
	w.clipsChanged()
	w.message("✓  " + w.msg().Clips())
}

// All open and closed sources are checked again just before handing off Markdown.
func (w *workspace) staleClips() map[int]bool {
	stale := map[int]bool{}
	disks := map[string][32]byte{}
	current := w.file.version(w.value())
	for i, c := range w.clips.items {
		if c.excluded || c.archived {
			continue
		}
		open := w.ownsClip(c)
		if open && current != c.version || !open && c.path == "" {
			stale[i] = true
			continue
		}
		if c.path != "" {
			hash, ok := disks[c.path]
			if !ok {
				var err error
				hash, err = c.diskVersion()
				if err != nil {
					stale[i] = true
					continue
				}
				disks[c.path] = hash
			}
			if hash != c.version && !(open && hash == c.disk && hash == w.file.version(w.file.original) && c.path == w.file.path) {
				stale[i] = true
			}
		}
	}
	return stale
}

func (w *workspace) checkClips() bool {
	stale := w.staleClips()
	w.clips.stale = stale
	bump(w.clips.revision)
	if len(stale) > 0 {
		w.showClips()
		w.message(w.msg().Stale())
		return false
	}
	return true
}

func (w *workspace) closeWindow(close func()) {
	if w.pending {
		return
	}
	if w.clips.editingCopy() {
		w.dismissClipReview(func() { w.closeWindow(close) })
		return
	}
	discard := func() { w.finishDraft(false, close) }
	if !w.clips.unsaved && !w.hasNotes() && w.proposal() == nil {
		w.guard(discard)
		return
	}
	m := w.msg()
	title := m.CloseClips()
	if w.proposal() != nil {
		title = m.Compare()
	}
	actions := []core.AlertAction{{Label: m.KeepOld()}, {Label: m.Discard(), Role: core.AlertDestructive}, {Label: m.Cancel(), Role: core.AlertCancel}}
	if w.recovery.path == "" {
		actions[0].Label = m.ReviewClips()
	}
	w.pending = true
	w.cx.ShowAlert(core.AlertConfig{Title: title, Message: w.name(), Actions: actions}, func(choice int) {
		w.pending = false
		switch choice {
		case 0:
			if w.recovery.path != "" {
				w.finishDraft(true, close)
			} else {
				w.showClips()
				w.reviewClips()
			}
		case 1:
			w.guard(discard)
		}
	})
}

func (w *workspace) clipCard(i int, c excerpt) core.Node {
	m := w.msg()
	move := func(offset int) {
		j := i + offset
		if j >= 0 && j < len(w.clips.items) {
			a := w.clips.items
			a[i], a[j] = a[j], a[i]
			w.clipsChanged()
		}
	}
	id := fmt.Sprintf("clip-%d-", i)
	var title core.Node
	if c.title != "" {
		title = core.Text{Content: c.title, MaxLines: 3, Style: caption.Merge(core.Style{Color: accent, FontWeight: core.FontWeightSemibold})}
	}
	parts := []core.Node{
		title,
		core.Text{Content: c.body, MaxLines: 4, Style: core.Style{FontSize: 13, LineHeight: 20, Color: body}},
		core.View{Style: row, Children: []core.Node{
			core.Text{Content: w.clipLocation(c), MaxLines: 1, Style: fill.Merge(caption)},
			icon(id+"source", m.ReturnSource(), "", lucide.CornerUpLeft, func() { w.visitClip(c) }),
			icon(id+"up", m.MoveUp(), "", lucide.ArrowUp, func() { move(-1) }),
			icon(id+"down", m.MoveDown(), "", lucide.ArrowDown, func() { move(1) }),
			icon(id+"remove", m.Remove(), "", lucide.X, func() { w.clips.items = slices.Delete(w.clips.items, i, i+1); w.clipsChanged() }),
		}},
		ui.Input{Label: m.Note(), TestID: id + "note", Placeholder: m.Note(), Value: func() string { return c.note }, OnChange: func(s string) { c.note = s; w.clips.items[i].note = s; w.clips.unsaved = true; w.noteEdited() }},
		ui.Checkbox{Text: m.IncludeClip(), TestID: id + "include", Checked: func() bool { return !c.excluded }, OnChange: func(v bool) {
			w.clips.items[i].excluded = !v
			w.clipsChanged()
		}},
		ui.Checkbox{Text: m.Resolved(), TestID: id + "resolved", Checked: func() bool { return c.resolved }, OnChange: func(v bool) { w.clips.items[i].resolved = v; w.clipsChanged() }},
	}
	if w.clips.stale[i] {
		parts = append(parts, core.Text{Content: m.Stale(), Style: caption.Merge(core.Style{Color: core.RGB(0x994516)})})
		if c.sectionKey != [32]byte{} || c.rowKey != [32]byte{} {
			parts = append(parts, ui.Button{TestID: id + "update", Text: c.latestLabel(m) + "…", Variant: ui.ButtonSecondary, OnPress: func() { w.compareSection(i, c) }})
		}
		parts = append(parts,
			ui.Button{Text: m.KeepOld(), TestID: id + "keep", Variant: ui.ButtonSecondary, OnPress: func() { w.clips.items[i].archived = true; w.clipsChanged(); w.checkClips() }},
			ui.Button{Text: m.ReplaceClip(), TestID: id + "replace", OnPress: func() {
				replacement := w.capture(currentClip)
				if strings.TrimSpace(replacement.body) == "" {
					w.message(m.ClipEmpty())
					return
				}
				replacement.note, replacement.resolved, replacement.excluded = c.note, c.resolved, c.excluded
				w.clips.items[i] = replacement
				w.clipsChanged()
				w.checkClips()
			}})
	} else if c.archived {
		parts = append(parts, core.Text{Content: m.Snapshot(), Style: caption},
			ui.Button{TestID: id + "recheck", Text: m.RecheckClip(), Variant: ui.ButtonSecondary, OnPress: func() {
				w.clips.items[i].archived = false
				w.clipsChanged()
				w.checkClips()
			}})
	}
	return core.View{Style: core.Style{Background: paper, CornerRadius: 9, BorderColor: line, BorderWidth: 1, Padding: core.All(12), Gap: 7}, Children: parts}
}

func (w *workspace) clipsPane(cx *core.Scope) core.Node {
	m := w.msg()
	return core.View{Style: core.Style{Width: core.Pt(304), Background: surface, Borders: core.Edges{Right: 1}, BorderColor: line, Padding: core.All(12), Gap: 10}, Children: []core.Node{
		core.View{Style: row, Children: []core.Node{
			core.Text{Content: m.Clips(), Style: core.Style{FontSize: 16, Color: ink, FontWeight: core.FontWeightSemibold}}, space(),
			w.clipButton(),
			core.Show{When: func() bool { w.mountBinding.Get(); return w.file.format == mdFormat }, Then: func(*core.Scope) core.Node {
				return icon("clip-section", m.SectionClip(), "", lucide.ListPlus, w.action("markdown.clipSection"))
			}},
			icon("close-clips", m.Close(), "", lucide.X, func() { w.clips.visible.Set(false) }),
		}},
		core.Scroll{Style: fill, Children: []core.Node{core.Dynamic(func(*core.Scope) core.Node {
			w.clips.revision.Get()
			if len(w.clips.items) == 0 {
				w.mountBinding.Get()
				if w.file.format != mdFormat {
					return core.Text{Content: m.SelectText(), Style: caption}
				}
				return core.Text{Content: m.ClipHint(), Style: caption}
			}
			var cards []core.Node
			for i, c := range w.clips.items {
				cards = append(cards, w.clipCard(i, c))
			}
			return core.View{Style: core.Style{Gap: 10}, Children: cards}
		})}},
		ui.Button{TestID: "clip-headings", TextFunc: func() string {
			if w.clips.headings.Get() {
				return "✓  " + m.IncludeTitles()
			}
			return m.IncludeTitles()
		}, Variant: ui.ButtonGhost, OnPress: func() {
			w.clips.headings.Set(!w.clips.headings.GetUntracked())
			w.clips.unsaved = len(w.clips.items) > 0
		}},
		ui.Button{TestID: "review-clips", TextFunc: func() string {
			w.clips.revision.Get()
			if count := w.clips.included(); count != len(w.clips.items) {
				return fmt.Sprintf("%s  %d / %d", m.Preview(), count, len(w.clips.items))
			}
			return m.Preview()
		}, OnPress: w.reviewClips, Disabled: func() bool { w.clips.revision.Get(); return w.clips.included() == 0 }},
	}}
}

// A named source keeps its identity across Save As and draft recovery.
func (w *workspace) ownsClip(c excerpt) bool {
	return c.format == w.file.format && c.path == w.file.path && (c.path != "" || c.origin == w.origin)
}

func (w *workspace) bindClips(path, src string) {
	if w.file.path != "" {
		return
	}
	changed := false
	hash := textHash(src)
	for i := range w.clips.items {
		c := &w.clips.items[i]
		if w.ownsClip(*c) {
			c.path, c.name, c.disk = path, filepath.Base(path), hash
			changed = true
		}
	}
	if changed {
		bump(w.clips.revision)
	}
}

func (w *workspace) selectionText() string {
	if p := w.pages; p != nil {
		return p.selectedText()
	}
	if w.file.format == legacyWord || !w.source.GetUntracked() {
		return ""
	}
	return w.code.SelectedText()
}
