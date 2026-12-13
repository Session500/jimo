package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"jimo/apps/desktop/locales"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// The dialog owns the copy. Neither the clips nor the manuscript are modified.
type clipDraft struct {
	base string
	text *core.Signal[string]
}

func (n *notebook) editingCopy() bool {
	d := n.reviewing.GetUntracked()
	return d != nil && d.text.GetUntracked() != d.base
}

func (n *notebook) markdown() string {
	return combine(n.items, n.headings.GetUntracked())
}

func (w *workspace) reviewClips() {
	if w.clips.included() == 0 || w.clips.reviewing.GetUntracked() != nil || !w.checkClips() {
		return
	}
	w.message("")
	out := w.clips.markdown()
	w.clips.reviewing.Set(&clipDraft{base: out, text: core.NewSignal(w.cx, out)})
}

func (w *workspace) dismissClipReview(next func()) {
	if w.pending {
		return
	}
	close := func() {
		w.clips.reviewing.Set(nil)
		if next != nil {
			next()
		}
	}
	if !w.clips.editingCopy() {
		close()
		return
	}
	m := w.msg()
	w.pending = true
	w.cx.ShowAlert(core.AlertConfig{Title: m.Preview(), Message: m.LostChanges(), Actions: []core.AlertAction{
		{Label: m.Discard(), Role: core.AlertDestructive}, {Label: m.Cancel(), Role: core.AlertCancel},
	}}, func(choice int) {
		w.pending = false
		if choice == 0 {
			close()
		}
	})
}

// A disk change during editing must not discard the user's copy. Keeping a
// snapshot is explicit and still requires a fresh Copy or Save As action.
func (w *workspace) reviewStaleCopy(d *clipDraft) {
	if !w.clips.editingCopy() {
		w.clips.reviewing.Set(nil)
		return
	}
	var names []string
	for i, c := range w.clips.items {
		if w.clips.stale[i] {
			names = append(names, fmt.Sprintf("%s · L%d", c.name, c.line+1))
		}
	}
	m := w.msg()
	w.pending = true
	w.cx.ShowAlert(core.AlertConfig{Title: m.Stale(), Message: strings.Join(names, "\n"), Actions: []core.AlertAction{
		{Label: m.KeepOld()}, {Label: m.Cancel(), Role: core.AlertCancel},
	}}, func(choice int) {
		w.pending = false
		if choice == 0 && w.clips.reviewing.GetUntracked() == d && d.base == w.clips.markdown() {
			for i := range w.clips.stale {
				w.clips.items[i].archived = true
			}
			w.clipsChanged()
		}
	})
}

func (w *workspace) sendClips(save bool) {
	d := w.clips.reviewing.GetUntracked()
	if w.pending || d == nil || len(w.clips.items) == 0 {
		return
	}
	out := d.text.GetUntracked()
	if strings.TrimSpace(out) == "" {
		return
	}
	if w.clips.markdown() != d.base {
		w.report(issue(locales.Messages.CheckAgain))
		return
	}
	if !w.checkClips() {
		w.reviewStaleCopy(d)
		return
	}
	done := func() {
		if w.clips.reviewing.GetUntracked() != d || out != d.text.GetUntracked() {
			return
		}
		if out == d.base && w.clips.included() == len(w.clips.items) {
			w.clips.unsaved = false
			w.noteEdited()
		}
		w.clips.reviewing.Set(nil)
	}
	if !save {
		w.copyText(out)
		done()
		return
	}
	w.pending = true
	w.cx.SaveFile(core.SaveOptions{Name: w.msg().ClipFile(), Data: []byte(out), Accept: func(path string) error {
		if w.sameFile(path) || !strings.EqualFold(filepath.Ext(path), ".md") {
			return issue(locales.Messages.ChooseName)
		}
		for _, c := range w.clips.items {
			if c.path != "" && samePath(c.path, path) {
				return issue(locales.Messages.NoOverwrite)
			}
		}
		// A native picker can call Accept repeatedly before closing.
		if w.clips.reviewing.GetUntracked() != d || d.text.GetUntracked() != out || w.clips.markdown() != d.base || len(w.staleClips()) > 0 {
			return issue(locales.Messages.CheckAgain)
		}
		return nil
	}}, func(saved bool, path string, err error) {
		w.pending = false
		if err != nil {
			w.report(err)
		} else if saved {
			done()
			w.exported(w.msg().ClipDone(), path)
		}
	})
}

func (p clipProblem) label(m locales.Messages) string {
	label := m.Dependency()
	switch p.kind {
	case clipDefinition:
		label = m.MissingDefinition()
	case clipDuplicate:
		label = m.DuplicateDefinition()
	case clipAnchor:
		label = m.TargetMissing()
	}
	return fmt.Sprintf("L%d  ·  %s  ·  %s", p.line+1, label, p.target)
}

// Native text ranges are in UTF-16 units. A reference-style destination may
// live in a different paragraph, so fall back to the start of its use line.
func (p clipProblem) selection(src string) (int, int) {
	start := 0
	for i := 0; i < p.line; i++ {
		start += strings.IndexByte(src[start:], '\n') + 1
	}
	line, _, _ := strings.Cut(src[start:], "\n")
	offset := units(src[:start])
	if before, _, found := strings.Cut(line, p.target); found {
		offset += units(before)
		return offset, offset + units(p.target)
	}
	return offset, offset
}

func clipWarnings(cx *core.Scope, d *clipDraft, ref *core.Ref) core.Node {
	m := locales.For(cx)
	problems := clipProblems(d.text.Get())
	if len(problems) == 0 {
		return nil
	}
	index := core.NewSignal(cx, 0)
	jump := func(delta int) {
		i := (index.GetUntracked() + delta + len(problems)) % len(problems)
		index.Set(i)
		start, end := problems[i].selection(d.text.GetUntracked())
		ref.Focus()
		ref.SetSelection(start, end)
	}
	nodes := []core.Node{
		core.Text{TestID: "clip-problem", ContentFunc: func() string { return problems[index.Get()].label(m) }, MaxLines: 2, Style: fill.Merge(caption).Merge(core.Style{Color: core.RGB(0x834313)})},
		ui.IconButton{TestID: "clip-jump", LabelFunc: func() string { return fmt.Sprintf("L%d", problems[index.Get()].line+1) }, Icon: lucide.CornerDownLeft, Size: 32, IconSize: 17, OnPress: func() { jump(0) }},
	}
	if len(problems) > 1 {
		nodes = append(nodes, divider(), core.Text{ContentFunc: func() string { return fmt.Sprintf("%d / %d", index.Get()+1, len(problems)) }, Style: caption.Merge(core.Style{WritingDirection: core.WritingLTR})},
			icon("clip-prev", m.PrevHit(), "", lucide.ChevronUp, func() { jump(-1) }),
			icon("clip-next", m.NextHit(), "", lucide.ChevronDown, func() { jump(1) }))
	}
	return core.View{Style: row.Merge(core.Style{Background: core.RGB(0xfff6e5), CornerRadius: 7, Padding: core.Symmetric(3, 8)}), Children: nodes}
}

func (w *workspace) clipsDialog() core.Node {
	m := w.msg()
	close := func() { w.dismissClipReview(nil) }
	empty := func() bool {
		d := w.clips.reviewing.Get()
		return d == nil || strings.TrimSpace(d.text.Get()) == ""
	}
	return ui.Dialog{Title: m.Preview(), Description: m.EditCopy(), TestID: "clips-preview", NoCloseOnEscape: true, NoCloseOnBackdropPress: true,
		Open: func() bool { return w.clips.reviewing.Get() != nil }, OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				close()
			}
		}, Style: core.Style{Width: core.Pt(710)}, Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				d := w.clips.reviewing.Get()
				if d == nil {
					return nil
				}
				ref := &core.Ref{}
				cx.OnKeyWith("escape", core.KeyOptions{When: core.KeyAlways}, close)
				cx.OnKeyWith("mod+s", core.KeyOptions{When: core.KeyAlways}, func() { w.sendClips(true) })
				cx.OnKeyWith("mod+shift+s", core.KeyOptions{When: core.KeyAlways}, func() { w.sendClips(true) })
				cx.OnKeyWith("mod+shift+c", core.KeyOptions{When: core.KeyAlways}, func() { w.sendClips(false) })
				return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
					ui.Input{Ref: ref, Label: m.Clips(), TestID: "clips-text", Value: d.text.Get, OnChange: d.text.Set,
						Multiline: true, NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone,
						Style: core.Style{Height: core.Pt(min(480, cx.Env().Window().Height-265)), FontSize: 14, LineHeight: 21, LayoutDirection: core.DirectionLTR, WritingDirection: core.WritingLTR}},
					core.Dynamic(func(cx *core.Scope) core.Node { return clipWarnings(cx, d, ref) }),
				}}
			}),
		}, Footer: []core.Node{
			ui.Button{Text: m.Cancel(), TestID: "clips-cancel", Variant: ui.ButtonGhost, OnPress: close}, space(),
			ui.Button{TestID: "clips-save", Text: m.SaveAs(), Variant: ui.ButtonSecondary, Disabled: empty, OnPress: func() { w.sendClips(true) }},
			ui.Button{TestID: "clips-copy", Text: m.Copy(), Disabled: empty, OnPress: func() { w.sendClips(false) }},
		}}
}
