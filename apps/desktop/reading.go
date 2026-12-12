package main

import (
	"bytes"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/nsgo-dev/nsgo/ui/diff"
)

type location struct {
	path         string
	line, origin int
}

func (w *workspace) jump(line int) {
	w.cx.Post(func() {
		if w.source.GetUntracked() {
			w.code.GoToLine(line)
			w.code.Focus()
		} else {
			w.rich.moveToLine(line)
			w.rich.Focus()
		}
	})
}

func (w *workspace) goBack() {
	if len(w.history) == 0 {
		return
	}
	i := len(w.history) - 1
	loc := w.history[i]
	run := func() {
		if loc.path != w.file.path {
			if loc.path == "" {
				return
			}
			d, err := readDocument(loc.path)
			if err != nil {
				w.report(err)
				return
			}
			w.load(d, false)
		}
		w.history = w.history[:i]
		w.jump(loc.line)
	}
	if loc.path == w.file.path {
		run()
	} else {
		w.guard(run)
	}
}

func markdownLink(u *url.URL) bool {
	if u.Scheme != "" || u.Host != "" || u.RawQuery != "" {
		return false
	}
	if u.Path == "" {
		return u.Fragment != ""
	}
	switch strings.ToLower(filepath.Ext(u.Path)) {
	case ".md", ".markdown", ".mdown":
		return !filepath.IsAbs(u.Path)
	}
	return false
}

func (w *workspace) follow(u *url.URL) {
	path := w.file.path
	if u.Path != "" {
		if path == "" {
			w.message(w.msg().InvalidLink())
			return
		}
		path = filepath.Join(filepath.Dir(path), u.Path)
	}
	loc := location{w.file.path, w.line(), w.origin}
	run := func() {
		src := w.value()
		var d document
		if path != w.file.path {
			var err error
			d, err = readDocument(path)
			if err != nil {
				w.report(err)
				return
			}
			src = d.original
		}
		line := 0
		if u.Fragment != "" {
			entries := sections(src)
			var titles []string
			for _, h := range entries {
				titles = append(titles, h.title)
			}
			index := resolveID(headingIDs(titles), u.Fragment)
			if index < 0 {
				w.message(w.msg().TargetMissing())
				return
			}
			line = entries[index].line
		}
		w.history = append(w.history, loc)
		if path != w.file.path {
			w.load(d, false)
		}
		w.jump(line)
	}
	if path != w.file.path {
		w.guard(run)
	} else {
		run()
	}
}

func (w *workspace) visitClip(c excerpt) {
	show := func() {
		if textHash(w.value()) != c.version {
			w.message(w.msg().Stale())
			w.jump(c.line)
			return
		}
		if !w.source.GetUntracked() && c.from > 0 && c.to <= w.rich.State().Doc.Content.Size {
			w.rich.selectRange(c.from, c.to)
			w.rich.Focus()
		} else {
			w.jump(c.line)
		}
	}
	if w.origin == c.origin || c.path != "" && w.file.path == c.path {
		show()
		return
	}
	if c.path == "" {
		w.message(w.msg().SourceGone())
		return
	}
	w.guard(func() {
		d, err := readDocument(c.path)
		if err != nil {
			w.report(err)
			return
		}
		w.load(d, false)
		w.cx.Post(show)
	})
}

func (w *workspace) pasteDocument() {
	w.cx.ReadClipboard(func(s string) {
		if s == "" {
			return
		}
		d, err := decodeDocument("", []byte(s))
		if err != nil {
			w.report(err)
			return
		}
		w.guard(func() {
			w.load(d, false)
			w.file.original = ""
			w.file.disk = nil
			bump(w.content)
		})
	})
}

// Prefer a unique line, then its nearest unique heading. Never auto-select changed text.
func relocated(before, after string, line int) int {
	old := strings.Split(before, "\n")
	fresh := strings.Split(after, "\n")
	line = min(max(line, 0), len(old)-1)
	if key := old[line]; key != "" {
		match := -1
		for i, s := range fresh {
			if s == key {
				if match != -1 {
					match = -1
					break
				}
				match = i
			}
		}
		if match >= 0 {
			return match
		}
	}
	h, _ := sectionAt(before, line)
	if h.title != "" {
		match := -1
		for _, cur := range sections(after) {
			if cur.title == h.title && cur.level == h.level {
				if match != -1 {
					return min(line, len(fresh)-1)
				}
				match = cur.line
			}
		}
		if match >= 0 {
			return match
		}
	}
	return min(line, len(fresh)-1)
}

type comparison struct {
	old, new string
	conflict bool
}

func (w *workspace) refresh(d document) {
	if w.dirty() || w.source.GetUntracked() || !w.rich.State().Selection.Empty() {
		w.change.Set(&comparison{w.value(), d.original, true})
		return
	}
	line := relocated(w.file.original, d.original, w.readingLine())
	old := w.file.original
	w.load(d, false)
	w.change.Set(&comparison{old, d.original, false})
	w.jump(line)
	w.message(w.msg().Updated())
}

// Scrolling does not necessarily move the caret. Use a visible block when the caret is offscreen.
func (w *workspace) readingLine() int {
	area, ok := w.editorArea.Bounds()
	if !ok {
		return w.line()
	}
	visible := func(pos int) bool {
		b := w.richRef.PageBounds(pos)
		return b.Size.Height > 0 && b.Origin.Y >= area.Origin.Y && b.Origin.Y < area.Origin.Y+area.Size.Height
	}
	st := w.rich.State()
	if visible(st.Selection.Head()) {
		return w.line()
	}
	lines := w.rich.lines()
	pos := 0
	for i, n := range st.Doc.Content.Content {
		if i < len(lines) && n.IsTextblock() && visible(pos+1) {
			return lines[i]
		}
		pos += n.NodeSize()
	}
	return w.line()
}

func (w *workspace) watchFile() {
	// Two identical reads avoid reloading a file being replaced or streamed.
	var candidate []byte
	var seen os.FileInfo
	var origin int
	var tick func()
	tick = func() {
		if origin != w.origin {
			origin = w.origin
			candidate = nil
			seen = nil
		}
		again := func() { w.cx.AfterFunc(1200*time.Millisecond, tick) }
		path, id := w.file.path, w.origin
		if path == "" || w.pending || w.comparing.GetUntracked() || w.searching.GetUntracked() || w.linking.GetUntracked() || w.preview.GetUntracked() != nil || w.clips.reviewing.GetUntracked() {
			again()
			return
		}
		go func() {
			info, err := os.Stat(path)
			if err != nil || seen != nil && os.SameFile(seen, info) && info.Size() == seen.Size() && info.ModTime().Equal(seen.ModTime()) {
				w.cx.Post(again)
				return
			}
			d, err := readDocument(path)
			w.cx.Post(func() {
				defer again()
				if err != nil || path != w.file.path || d.path != path || id != w.origin || w.pending {
					candidate = nil
					return
				}
				if bytes.Equal(d.disk, w.file.disk) {
					candidate, seen = nil, info
					if c := w.change.GetUntracked(); c != nil && c.conflict {
						w.change.Set(nil)
					}
					return
				}
				if candidate == nil || !bytes.Equal(candidate, d.disk) {
					candidate = d.disk
					return
				}
				seen, candidate = info, nil
				w.refresh(d)
			})
		}()
	}
	w.cx.AfterFunc(1200*time.Millisecond, tick)
}

func (w *workspace) changeBar(cx *core.Scope) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		c := w.change.Get()
		if c == nil {
			return nil
		}
		m := w.msg()
		label := m.Updated()
		if c.conflict {
			label = m.ExternalChange()
		}
		return core.View{Style: row.Merge(core.Style{Padding: core.Symmetric(4, 16), Background: lavender}), Children: []core.Node{
			core.Text{Content: label, Style: caption.Merge(core.Style{Color: body})}, space(),
			ui.Button{TestID: "compare", Text: m.Compare(), Variant: ui.ButtonGhost, OnPress: func() { w.comparing.Set(true) }},
			ui.Button{Text: m.Close(), Variant: ui.ButtonGhost, OnPress: func() { w.change.Set(nil) }},
		}}
	})
}

func (w *workspace) compareDialog() core.Node {
	m := w.msg()
	close := func() { w.comparing.Set(false) }
	return ui.Dialog{TestID: "comparison", Title: m.Compare(), Open: w.comparing.Get, OnOpenChange: func(open bool, _ base.Reason) {
		if !open {
			close()
		}
	}, Style: core.Style{Width: core.Pt(960)},
		Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			c := w.change.Get()
			if c == nil {
				return nil
			}
			before, label := c.old, m.PreviousVersion()
			if c.conflict {
				before, label = w.value(), m.HereVersion()
			}
			return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
				core.Text{Style: caption, Content: label + "   →   " + m.DiskVersion()},
				diff.View{TestID: "disk-diff", OldValue: func() string { return before }, NewValue: func() string { return c.new }, Language: "markdown", SoftWrap: true, Style: core.Style{Height: core.Pt(min(570, cx.Env().Window().Height-230))}},
			}}
		})},
		Footer: []core.Node{ui.Button{Text: m.Close(), Variant: ui.ButtonSecondary, OnPress: close}, space(),
			core.Show{When: func() bool { c := w.change.Get(); return c != nil && c.conflict }, Then: func(*core.Scope) core.Node {
				return core.View{Style: row, Children: []core.Node{
					ui.Button{Text: m.SaveAs(), OnPress: func() { close(); w.saveAs() }},
					ui.Button{Text: m.Reload(), Variant: ui.ButtonSecondary, OnPress: func() {
						close()
						w.guard(func() { w.open(w.file.path) })
					}},
				}}
			}},
		}}
}
