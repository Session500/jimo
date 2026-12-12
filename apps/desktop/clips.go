package main

import (
	"bytes"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	codeview "github.com/nsgo-dev/nsgo/ui/editor"
	"jimo/apps/desktop/locales"
)

type notebook struct {
	items                        []excerpt
	visible, headings, reviewing *core.Signal[bool]
	revision                     *core.Signal[int]
	unsaved                      bool
	stale                        map[int]bool
}

func newNotebook(cx *core.Scope) notebook {
	return notebook{visible: core.NewSignal(cx, false), headings: core.NewSignal(cx, true), reviewing: core.NewSignal(cx, false), revision: core.NewSignal(cx, 0)}
}

func (w *workspace) line() int {
	if !w.source.GetUntracked() {
		return w.rich.sourceLine()
	}
	s := w.code.Selections()
	if len(s) > 0 {
		return s[len(s)-1].Head.Line
	}
	return 0
}

func (w *workspace) capture(whole bool) excerpt {
	src := w.value()
	line := w.line()
	h, body := sectionAt(src, line)
	c := excerpt{line: line, name: w.name(), path: w.file.path, origin: w.origin, version: textHash(src), disk: textHash(w.file.original)}
	if whole {
		c.body = body
		c.line = h.line
	} else {
		c.title = h.title
		if w.source.GetUntracked() {
			c.body = w.code.SelectedText()
		} else {
			s := w.rich.State().Selection
			c.from, c.to = s.From(), s.To()
			if !s.Empty() {
				c.body = w.rich.selectionMarkdown()
			} else {
				c.body, _ = w.rich.currentBlock()
				if s.HeadPos().Parent().Type.Name == "heading" {
					c.title = ""
				}
			}
		}
	}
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
		if s := w.code.SelectedText(); s != "" {
			w.copyText(s)
			return
		}
	} else if !w.rich.State().Selection.Empty() {
		w.copyText(w.rich.selectionMarkdown())
		return
	}
	w.copyText(w.value())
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

func (w *workspace) addClip(whole bool) {
	c := w.capture(whole)
	if strings.TrimSpace(c.body) == "" {
		w.message(w.msg().ClipEmpty())
		return
	}
	w.showClips()
	for _, old := range w.clips.items {
		if c.origin == old.origin && c.line == old.line && c.body == old.body && c.title == old.title {
			w.message(w.msg().AlreadyAdded())
			return
		}
	}
	w.clips.items = append(w.clips.items, c)
	w.clipsChanged()
}

// All open and closed sources are checked again just before handing off Markdown.
func (w *workspace) checkClips() bool {
	stale := map[int]bool{}
	disks := map[string][32]byte{}
	current := textHash(w.value())
	for i, c := range w.clips.items {
		if c.archived {
			continue
		}
		open := c.origin == w.origin || c.path != "" && c.path == w.file.path
		if open && current != c.version || !open && c.path == "" {
			stale[i] = true
			continue
		}
		if c.path != "" {
			hash, ok := disks[c.path]
			if !ok {
				d, err := readDocument(c.path)
				if err != nil || d.path != c.path {
					stale[i] = true
					continue
				}
				hash = textHash(d.original)
				disks[c.path] = hash
			}
			if hash != c.version && !(open && hash == c.disk && hash == textHash(w.file.original) && c.path == w.file.path) {
				stale[i] = true
			}
		}
	}
	w.clips.stale = stale
	bump(w.clips.revision)
	if len(stale) > 0 {
		w.clips.reviewing.Set(false)
		w.showClips()
		w.message(w.msg().Stale())
		return false
	}
	return true
}

func (w *workspace) reviewClips() {
	if len(w.clips.items) > 0 && w.checkClips() {
		w.message("")
		w.clips.reviewing.Set(true)
	}
}

func (w *workspace) sendClips(save bool) {
	if w.pending || len(w.clips.items) == 0 || !w.checkClips() {
		return
	}
	data := []byte(combine(w.clips.items, w.clips.headings.GetUntracked()))
	if !save {
		w.copyText(string(data))
		w.clips.unsaved = false
		w.noteEdited()
		w.clips.reviewing.Set(false)
		return
	}
	w.pending = true
	w.cx.SaveFile(core.SaveOptions{Name: w.msg().ClipFile(), Data: data, Accept: func(path string) error {
		if w.sameFile(path) || !strings.EqualFold(filepath.Ext(path), ".md") {
			return issue(locales.Messages.ChooseName)
		}
		for _, c := range w.clips.items {
			if c.path != "" && samePath(c.path, path) {
				return issue(locales.Messages.NoOverwrite)
			}
		}
		if !w.checkClips() || !bytes.Equal(data, []byte(combine(w.clips.items, w.clips.headings.GetUntracked()))) {
			return issue(locales.Messages.CheckAgain)
		}
		return nil
	}}, func(saved bool, _ string, err error) {
		w.pending = false
		if err != nil {
			w.report(err)
		} else if saved {
			w.clips.unsaved = false
			w.noteEdited()
			w.clips.reviewing.Set(false)
			w.message(w.msg().ClipDone())
		}
	})
}

func (w *workspace) closeWindow(close func()) {
	if w.pending {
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
	label := c.title
	if label == "" {
		label = c.name
	}
	parts := []core.Node{
		core.View{Style: row, Children: []core.Node{
			core.Text{Content: label, MaxLines: 1, Style: fill.Merge(caption).Merge(core.Style{Color: accent, FontWeight: core.FontWeightSemibold})},
			icon(id+"source", m.ReturnSource(), "", lucide.CornerUpLeft, func() { w.visitClip(c) }),
			icon(id+"up", m.MoveUp(), "", lucide.ArrowUp, func() { move(-1) }),
			icon(id+"down", m.MoveDown(), "", lucide.ArrowDown, func() { move(1) }),
			icon(id+"remove", m.Remove(), "", lucide.X, func() { w.clips.items = slices.Delete(w.clips.items, i, i+1); w.clipsChanged() }),
		}},
		core.Text{Content: c.body, MaxLines: 4, Style: core.Style{FontSize: 13, LineHeight: 20, Color: body}},
		core.Text{Content: fmt.Sprintf("%s   ·   L%d", c.name, c.line+1), MaxLines: 1, Style: caption},
		ui.Input{Label: m.Note(), TestID: id + "note", Placeholder: m.Note(), Value: func() string { return c.note }, OnChange: func(s string) { c.note = s; w.clips.items[i].note = s; w.clips.unsaved = true; w.noteEdited() }},
		ui.Checkbox{Text: m.Resolved(), TestID: id + "resolved", Checked: func() bool { return c.resolved }, OnChange: func(v bool) { w.clips.items[i].resolved = v; w.clipsChanged() }},
	}
	if w.clips.stale[i] {
		parts = append(parts, core.Text{Content: m.Stale(), Style: caption.Merge(core.Style{Color: core.RGB(0x994516)})},
			ui.Button{Text: m.KeepOld(), TestID: id + "keep", Variant: ui.ButtonSecondary, OnPress: func() { w.clips.items[i].archived = true; w.clipsChanged(); w.checkClips() }},
			ui.Button{Text: m.ReplaceClip(), TestID: id + "replace", OnPress: func() {
				replacement := w.capture(false)
				if strings.TrimSpace(replacement.body) == "" {
					w.message(m.ClipEmpty())
					return
				}
				replacement.note, replacement.resolved = c.note, c.resolved
				w.clips.items[i] = replacement
				w.clipsChanged()
				w.checkClips()
			}})
	} else if c.archived {
		parts = append(parts, core.Text{Content: m.Snapshot(), Style: caption})
	}
	return core.View{Style: core.Style{Background: paper, CornerRadius: 9, BorderColor: line, BorderWidth: 1, Padding: core.All(12), Gap: 7}, Children: parts}
}

func (w *workspace) clipsPane(cx *core.Scope) core.Node {
	m := w.msg()
	return core.View{Style: core.Style{Width: core.Pt(304), Background: surface, Borders: core.Edges{Right: 1}, BorderColor: line, Padding: core.All(12), Gap: 10}, Children: []core.Node{
		core.View{Style: row, Children: []core.Node{
			core.Text{Content: m.Clips(), Style: core.Style{FontSize: 16, Color: ink, FontWeight: core.FontWeightSemibold}}, space(),
			icon("add-clip", m.AddClip(), "mod+shift+e", lucide.SquarePlus, func() { w.addClip(false) }),
			icon("clip-section", m.SectionClip(), "", lucide.ListPlus, func() { w.addClip(true) }),
			icon("close-clips", m.Close(), "", lucide.X, func() { w.clips.visible.Set(false) }),
		}},
		core.Scroll{Style: fill, Children: []core.Node{core.Dynamic(func(*core.Scope) core.Node {
			w.clips.revision.Get()
			if len(w.clips.items) == 0 {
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
		ui.Button{TestID: "review-clips", Text: m.Preview(), OnPress: w.reviewClips, Disabled: func() bool { w.clips.revision.Get(); return len(w.clips.items) == 0 }},
	}}
}

func (w *workspace) clipsDialog() core.Node {
	m := w.msg()
	close := func() { w.clips.reviewing.Set(false) }
	return ui.Dialog{Title: m.Preview(), TestID: "clips-preview", Open: w.clips.reviewing.Get, OnOpenChange: func(open bool, _ base.Reason) {
		if !open {
			close()
		}
	},
		Style: core.Style{Width: core.Pt(710)}, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			out := combine(w.clips.items, w.clips.headings.Get())
			return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
				codeview.Editor{Label: m.Clips(), TestID: "clips-text", DefaultValue: out, ReadOnly: true, Language: "markdown", SoftWrap: true, Style: core.Style{Height: core.Pt(min(500, cx.Env().Window().Height-240))}},
				core.Show{When: func() bool { return strings.Contains(out, "](") || strings.Contains(out, "[^") }, Then: func(*core.Scope) core.Node { return core.Text{Content: m.Dependency(), Style: caption} }},
			}}
		})}, Footer: []core.Node{ui.Button{Text: m.Cancel(), Variant: ui.ButtonGhost, OnPress: close}, space(), ui.Button{TestID: "clips-save", Text: m.SaveAs(), Variant: ui.ButtonSecondary, OnPress: func() { w.sendClips(true) }}, ui.Button{TestID: "clips-copy", Text: m.Copy(), OnPress: func() { w.sendClips(false) }}}}
}
