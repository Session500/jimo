package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	"jimo/apps/desktop/internal/pages"

	"github.com/nsgo-dev/nsgo/base/editor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// Keep selection painting independent of the lazy list and raster lifetime.
func (p *pageReader) highlight(index int) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		p.marks.Get()
		parts := p.selection
		if g := p.pointer; g != nil {
			parts = g.preview
		}
		for _, s := range parts {
			if s.Page != index || len(s.Boxes) == 0 {
				continue
			}
			return core.Canvas{
				TestID: fmt.Sprintf("page-highlight-%d", index),
				Style: core.Style{
					Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0),
					Width: core.Pct(100), Height: core.Pct(100), PointerEvents: core.PointerEventsNone,
				},
				Draw: func(d *core.Drawing, size core.Size) {
					d.SetFillColor(ui.Alpha(accent, 0.26))
					w, h := float32(size.Width), float32(size.Height)
					for _, b := range s.Boxes {
						d.FillRect(float32(b.X)*w, float32(b.Y)*h, float32(b.Width)*w, float32(b.Height)*h)
					}
				}}
		}
		return nil
	})
}

func (p *pageReader) setSelection(parts []pages.Selection) {
	p.selection = parts
	bump(p.marks)
	bump(p.w.revision)
}

func (p *pageReader) selectedText() string {
	if !p.canCopy() {
		return ""
	}
	if p.textMode {
		return p.code.SelectedText()
	}
	if len(p.selection) == 1 {
		return p.selection[0].Text
	}
	var text []string
	for _, s := range p.selection {
		text = append(text, s.Text)
	}
	return strings.Join(text, "\n")
}

func (p *pageReader) clearSelection() {
	p.cancelDrag()
	p.searchID.Add(1)
	p.reveal = nil
	p.start, p.end, p.query = 0, 0, ""
	p.setSelection(nil)
}

func (p *pageReader) visit(c excerpt) {
	if !p.canCopy() {
		return
	}
	p.cancelDrag()
	seq := p.searchID.Add(1)
	go func() {
		s, err := p.doc.Range(c.line, c.from, c.to)
		p.w.cx.Post(func() {
			if p.ctx.Err() != nil || p.searchID.Load() != seq {
				return
			}
			if err != nil || s.Text == "" || s.Text != c.body {
				p.w.message(p.w.msg().Stale())
				return
			}
			p.present(s, "")
		})
	}()
}

func (p *pageReader) selectPage() {
	if !p.canCopy() {
		return
	}
	index := p.index
	seq := p.searchID.Add(1)
	p.cancelDrag()
	go func() {
		s, err := p.doc.Drag(index, nil, nil)
		p.w.cx.Post(func() {
			if p.ctx.Err() != nil || seq != p.searchID.Load() {
				return
			}
			p.query = ""
			p.finishSelection([]pages.Selection{s}, err)
		})
	}()
}

func (p *pageReader) toggleLayer() {
	p.searchID.Add(1)
	p.cancelDrag()
	if p.textMode {
		// Keep the user's text-view selection when manually returning to the page view.
		c := p.w.capture(currentClip)
		p.textMode = false
		p.setSelection(nil)
		bump(p.revision)
		if c.body != "" {
			p.visit(c)
		}
		p.w.focusEditor()
		return
	}
	p.textMode = true
	p.start, p.end = 0, 0
	for _, s := range p.selection {
		if s.Page == p.index {
			p.start, p.end = s.Start, s.End
			break
		}
	}
	if p.index != p.anchor {
		p.loadPage(p.index)
	} else {
		bump(p.revision)
	}
}

// A search hit or a quote can move the viewport, but only an explicit
// Page Text command can change its representation.
func (p *pageReader) present(s pages.Selection, query string) {
	p.query, p.start, p.end = query, s.Start, s.End
	p.setSelection([]pages.Selection{s})
	if p.textMode {
		if p.anchor == s.Page && p.image != nil {
			bump(p.revision)
		} else {
			p.loadPage(s.Page)
		}
		return
	}
	p.reveal = &s
	if p.rows[s.Page] != nil {
		p.scrollToMark(s.Page)
	} else {
		p.loadPage(s.Page)
	}
	if !p.w.searching.GetUntracked() {
		p.w.focusEditor()
	}
}

func (p *pageReader) scrollToMark(page int) {
	s, ref := p.reveal, p.rows[page]
	if s == nil || s.Page != page || ref == nil || len(s.Boxes) == 0 {
		return
	}
	ref.Measure(func(_, r core.Bounds, ok bool) {
		if !ok || p.ctx.Err() != nil || p.reveal != s || ref != p.rows[page] {
			return
		}
		view, ok := p.horizontal.Bounds()
		if !ok {
			return
		}
		p.reveal = nil
		box := s.Boxes[0]
		shift := func(pos, length, low, extent core.Points) core.Points {
			if pos >= low && pos+length <= low+extent {
				return 0
			}
			return pos - low - min(36, extent/4)
		}
		dx := shift(r.Origin.X+core.Points(box.X)*r.Size.Width, core.Points(box.Width)*r.Size.Width, view.Origin.X, view.Size.Width)
		dy := shift(r.Origin.Y+core.Points(box.Y)*r.Size.Height, core.Points(box.Height)*r.Size.Height, view.Origin.Y, view.Size.Height)
		p.list.ScrollBy(core.Point{Y: dy})
		p.horizontal.ScrollBy(core.Point{X: dx})
	})
}

type pagePoint struct {
	page int
	xy   pages.Point
}
type pageDrag struct {
	origin, last pagePoint
	preview      []pages.Selection
	err          error
	down, at     core.Point
	moved        bool
	stop         func() bool
}
type dragRequest struct {
	from, to pagePoint
	id       uint64
}

func (p *pageReader) cancelDrag() {
	if g := p.pointer; g != nil {
		if g.stop != nil {
			g.stop()
		}
		p.pointer = nil
		bump(p.marks)
	}
	p.queued = nil
	p.pickID.Add(1)
}

// Rows are recycled while dragging. Only store page coordinates past a
// single hit test, never the row that happened to receive mouse down.
func (p *pageReader) hit(at core.Point, nearest bool) (pagePoint, bool) {
	var result pagePoint
	distance := math.Inf(1)
	for i, ref := range p.rows {
		b, ok := ref.Bounds()
		if !ok || b.Size.Width <= 0 || b.Size.Height <= 0 {
			continue
		}
		x, y := at.X-b.Origin.X, at.Y-b.Origin.Y
		u, v := min(b.Size.Width, max(0, x)), min(b.Size.Height, max(0, y))
		delta := math.Hypot(float64(x-u), float64(y-v))
		if delta < distance || delta == distance && i < result.page {
			distance = delta
			result = pagePoint{i, pages.Point{X: float64(u / b.Size.Width), Y: float64(v / b.Size.Height)}}
		}
	}
	return result, distance == 0 || nearest && !math.IsInf(distance, 1)
}

func (p *pageReader) mouseDown(e core.MouseButtonEvent) {
	if e.Button != core.MouseButtonLeft {
		return
	}
	p.surface.Focus()
	p.clearSelection()
	if start, ok := p.hit(e.PagePosition, false); ok {
		p.pointer = &pageDrag{origin: start, last: start, down: e.PagePosition, at: e.PagePosition}
	}
}

func (p *pageReader) mouseMove(e core.MouseEvent) {
	g := p.pointer
	if g == nil || !p.canCopy() {
		return
	}
	g.at = e.PagePosition
	if !g.moved && smallMotion(g.down, g.at) {
		return
	}
	g.moved = true
	p.extend(g)
}

func smallMotion(a, b core.Point) bool {
	return math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y)) < 3
}

func (p *pageReader) extend(g *pageDrag) {
	if end, ok := p.hit(g.at, true); ok && end != g.last {
		g.last = end
		p.dragTo(g.origin, end)
	}
	if g.stop != nil {
		return
	}
	view, ok := p.horizontal.Bounds()
	if !ok {
		return
	}
	scroll := func(x, start, length core.Points) core.Points {
		if x < start+16 {
			return -16
		}
		if x > start+length-16 {
			return 16
		}
		return 0
	}
	dx, dy := scroll(g.at.X, view.Origin.X, view.Size.Width), scroll(g.at.Y, view.Origin.Y, view.Size.Height)
	if dx == 0 && dy == 0 {
		return
	}
	g.stop = p.w.cx.AfterFunc(32*time.Millisecond, func() {
		g.stop = nil
		if p.pointer != g || p.ctx.Err() != nil || !core.MouseButtonHeld(p.w.cx, core.MouseButtonLeft) {
			return
		}
		p.list.ScrollBy(core.Point{Y: dy})
		p.horizontal.ScrollBy(core.Point{X: dx})
		p.extend(g)
	})
}

func (p *pageReader) mouseUp(e core.MouseButtonEvent) {
	g := p.pointer
	if g == nil || e.Button != core.MouseButtonLeft {
		return
	}
	if e.Clicks == 0 {
		p.cancelDrag()
		return
	}
	if !g.moved && smallMotion(g.down, e.PagePosition) {
		p.cancelDrag()
		id := p.pickID.Load()
		start := g.origin
		go func() {
			if page, ok := p.doc.Destination(start.page, start.xy.X, start.xy.Y); ok {
				p.w.cx.Post(func() {
					if p.ctx.Err() == nil && p.pickID.Load() == id {
						p.request(page)
					}
				})
			}
		}()
		return
	}
	end, ok := p.hit(e.PagePosition, true)
	if !ok || !p.canCopy() {
		p.cancelDrag()
		return
	}
	if g.moved && end == g.last {
		if g.stop != nil {
			g.stop()
		}
		p.pointer = nil
		if !p.picking {
			p.finishSelection(g.preview, g.err)
		}
		return
	}
	p.cancelDrag()
	p.dragTo(g.origin, end)
}

func (p *pageReader) finishSelection(parts []pages.Selection, err error) {
	if err != nil {
		p.w.message(p.w.msg().Failed())
		parts = nil
	}
	p.setSelection(parts)
}

func (p *pageReader) contextMenu(e core.ContextMenuEvent) {
	p.w.editorContext(editor.ContextMenuEvent{At: e.PagePosition})
}

// One running request and one replaceable endpoint bound the work even
// when the PDF engine is busy rendering. Mouse up supersedes any preview.
func (p *pageReader) dragTo(from, to pagePoint) {
	if from.page > to.page {
		from, to = to, from
	}
	p.queued = &dragRequest{from, to, p.pickID.Load()}
	p.runDrag()
}

func (p *pageReader) runDrag() {
	job := p.queued
	if job == nil || p.picking {
		return
	}
	p.picking = true
	p.queued = nil
	go func() {
		valid := func() bool { return p.ctx.Err() == nil && p.pickID.Load() == job.id }
		var selected []pages.Selection
		var err error
		total, boxes := 0, 0
		for i := job.from.page; i <= job.to.page && valid(); i++ {
			var a, b *pages.Point
			if i == job.from.page {
				a = &job.from.xy
			}
			if i == job.to.page {
				b = &job.to.xy
			}
			var part pages.Selection
			part, err = p.doc.Drag(i, a, b)
			if err != nil {
				break
			}
			total += len(part.Text)
			boxes += len(part.Boxes)
			if total > pages.MaxSelectionBytes || boxes > pages.MaxSelectionBoxes {
				err = pages.ErrLimit
				break
			}
			if part.Text != "" && len(part.Boxes) > 0 {
				selected = append(selected, part)
			}
		}
		p.w.cx.Post(func() {
			p.picking = false
			if valid() {
				if g := p.pointer; g != nil {
					// Update only the visual preview while dragging; commit the final selection on release.
					g.preview, g.err = selected, err
					bump(p.marks)
				} else if p.queued == nil {
					p.finishSelection(selected, err)
				}
			}
			p.runDrag()
		})
	}()
}
