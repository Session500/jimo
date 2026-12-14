package main

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type location struct {
	path         string
	line, origin int
}

func (w *workspace) jump(line int) {
	id := w.origin
	w.cx.Post(func() {
		if id != w.origin {
			return
		}
		if w.pages != nil {
			w.pages.request(line)
			return
		}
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
		return !rootedLink(u.Path)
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
			if d.format != mdFormat {
				w.message(w.msg().UnsupportedFile())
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
		if w.file.format != c.format {
			w.message(w.msg().Stale())
			return
		}
		if c.format != mdFormat {
			w.visitLiteral(c)
			return
		}
		if src := w.value(); textHash(src) != c.version {
			w.message(w.msg().Stale())
			if moved, ok := c.refreshed(src); ok {
				c.line = moved.line
			}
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
	if w.ownsClip(c) {
		show()
		return
	}
	if c.path == "" {
		w.message(w.msg().SourceGone())
		return
	}
	w.guard(func() { w.openPath(c.path, show) })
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

// A line that used to occur twice may now be unique only because the
// copy we were reading disappeared. Resolve the heading path in that case.
func relocated(before, after string, line int) int {
	old, fresh := strings.Split(before, "\n"), strings.Split(after, "\n")
	line = min(max(line, 0), len(old)-1)
	key := old[line]
	if strings.TrimSpace(key) != "" {
		count := 0
		for _, s := range old {
			if s == key {
				count++
			}
		}
		if count == 1 {
			found := -1
			for i, s := range fresh {
				if s == key {
					if found >= 0 {
						found = -1
						break
					}
					found = i
				}
			}
			if found >= 0 {
				return found
			}
		}
	}
	byKey := map[[32]byte]int{}
	for _, h := range sectionIndex(after) {
		if h.key != [32]byte{} {
			byKey[h.key] = h.line
		}
	}
	// Prefer the enclosing heading. If it disappeared, resume at the
	// nearest surviving heading from the original outline.
	headings := sectionIndex(before)
	active, _ := sectionFrom(before, headings, line)
	if target, ok := byKey[active.key]; ok {
		return target
	}
	best, distance := -1, len(old)
	for _, h := range headings {
		if target, ok := byKey[h.key]; ok {
			delta := max(line-h.line, h.line-line)
			if delta < distance {
				best, distance = target, delta
			}
		}
	}
	if best >= 0 {
		return best
	}
	return min(line, len(fresh)-1)
}

type comparison struct {
	old      string
	incoming document
	conflict bool
}

func (w *workspace) refresh(d document) {
	if w.dirty() || w.source.GetUntracked() || !w.rich.State().Selection.Empty() {
		w.change.Set(&comparison{w.value(), d, true})
		return
	}
	// Automatic reload must not switch the reader from writing view to source. Keep the current draft for comparison.
	m, err := parse(d.original, w.openURL, w.editorShortcuts())
	if err != nil {
		w.change.Set(&comparison{w.value(), d, true})
		return
	}
	line := relocated(w.file.original, d.original, w.readingLine())
	old := w.file.original
	w.installView(d, false, nil, m, nil)
	w.change.Set(&comparison{old, d, false})
	w.jump(line)
	w.message(fmt.Sprintf("%s  ·  L%d", w.msg().Updated(), line+1))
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
	// Recheck on the UI thread before consuming a file version. A gesture
	// or modal may start while a read or digest is in flight.
	busy := func() bool {
		return core.MouseButtonHeld(w.cx, core.MouseButtonLeft) || w.pending || w.searching.GetUntracked() ||
			w.front() != (foreground{origin: w.origin})
	}
	var tick func()
	tick = func() {
		if origin != w.origin {
			origin = w.origin
			candidate = nil
			seen = nil
		}
		again := func() { w.cx.AfterFunc(1200*time.Millisecond, tick) }
		path, id := w.file.path, w.origin
		format, digest := w.file.format, w.file.digest
		if path == "" || busy() {
			again()
			return
		}
		go func() {
			info, err := os.Stat(path)
			if err != nil || seen != nil && os.SameFile(seen, info) && info.Size() == seen.Size() && info.ModTime().Equal(seen.ModTime()) {
				w.cx.Post(again)
				return
			}
			if !format.writable() {
				h, e := fileDigest(path, format.provider().limit)
				w.cx.Post(func() {
					defer again()
					if id != w.origin || busy() {
						return
					}
					seen = info
					w.changed.Set(e != nil || h != digest)
				})
				return
			}
			d, err := readDocument(path)
			w.cx.Post(func() {
				defer again()
				if err != nil || path != w.file.path || d.path != path || id != w.origin || d.format != format || busy() {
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
			ui.Button{TestID: "compare", Text: m.Compare(), Variant: ui.ButtonGhost, OnPress: func() { w.compareDisk(c) }},
			ui.Button{Text: m.Close(), Variant: ui.ButtonGhost, OnPress: func() { w.change.Set(nil) }},
		}}
	})
}
