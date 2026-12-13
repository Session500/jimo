package main

import (
	"fmt"

	"jimo/apps/desktop/locales"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/nsgo-dev/nsgo/ui/diff"
)

type clipUpdate struct {
	index         int
	before, after excerpt
}

func (c excerpt) latestLabel(m locales.Messages) string {
	if c.rowKey != [32]byte{} {
		return m.LatestRow()
	}
	return m.LatestSection()
}

func (c excerpt) refreshed(src string) (excerpt, bool) {
	if c.rowKey != [32]byte{} {
		for _, r := range tableRows(src, sectionIndex(src)) {
			if r.key == c.rowKey {
				c.body, c.line, c.version = r.markdown(), r.line, textHash(src)
				c.from, c.to = 0, 0
				return c, true
			}
		}
		return excerpt{}, false
	}
	if c.sectionKey == [32]byte{} {
		return excerpt{}, false
	}
	items := sectionIndex(src)
	for _, h := range items {
		if h.key == c.sectionKey {
			_, c.body = sectionFrom(src, items, h.line)
			c.line = h.line
			c.version = textHash(src)
			c.from, c.to = 0, 0
			return c, true
		}
	}
	return excerpt{}, false
}

func (w *workspace) latestClip(c excerpt) (excerpt, bool) {
	open := c.origin == w.origin || c.path != "" && c.path == w.file.path
	if open {
		// Let the watcher reconcile an incoming disk version first. Using
		// it here would immediately conflict with the still-open draft.
		if c.path != w.file.path || !unchanged(w.file) {
			return excerpt{}, false
		}
		c.disk = textHash(w.file.original)
		c.origin = w.origin
		return c.refreshed(w.value())
	}
	if c.path == "" {
		return excerpt{}, false
	}
	d, err := readDocument(c.path)
	if err != nil || d.path != c.path {
		return excerpt{}, false
	}
	c.disk = textHash(d.original)
	return c.refreshed(d.original)
}

func (w *workspace) compareSection(i int, c excerpt) {
	fresh, ok := w.latestClip(c)
	if !ok {
		w.visitClip(c)
		return
	}
	w.clips.updating.Set(&clipUpdate{i, c, fresh})
}

func (w *workspace) sectionDialog() core.Node {
	m := w.msg()
	close := func() { w.clips.updating.Set(nil) }
	return ui.Dialog{Title: m.Compare() + " · " + m.Clips(), TestID: "section-update", Open: func() bool { return w.clips.updating.Get() != nil },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				close()
			}
		}, Style: core.Style{Width: core.Pt(920)},
		Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			u := w.clips.updating.Get()
			if u == nil {
				return nil
			}
			return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
				core.Text{Style: caption, MaxLines: 1, Content: fmt.Sprintf("%s   ·   %s  L%d   →   %s  L%d", u.before.name, m.PreviousVersion(), u.before.line+1, u.before.latestLabel(m), u.after.line+1)},
				diff.View{TestID: "section-diff", OldValue: func() string { return u.before.body }, NewValue: func() string { return u.after.body }, Language: "markdown", SoftWrap: true, Style: diffStyle(cx, u.before.body, u.after.body)},
			}}
		})}, Footer: []core.Node{
			ui.Button{Text: m.Cancel(), Variant: ui.ButtonSecondary, OnPress: close}, space(),
			ui.Button{Text: m.UseChange(), TestID: "apply-section", OnPress: func() {
				u := w.clips.updating.GetUntracked()
				if u == nil {
					return
				}
				close()
				fresh, ok := w.latestClip(u.before)
				if !ok || u.index >= len(w.clips.items) || w.clips.items[u.index] != u.before || fresh != u.after {
					w.message(m.CheckAgain())
					return
				}
				w.clips.items[u.index] = fresh
				w.clipsChanged()
				w.checkClips()
			}},
		}}
}
