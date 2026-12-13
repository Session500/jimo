package main

import (
	"bytes"
	"context"

	"fmt"
	"image/png"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"

	"jimo/apps/desktop/internal/pages"

	"github.com/nsgo-dev/nsgo/base/editor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	codeview "github.com/nsgo-dev/nsgo/ui/editor"
)

// A reader owns a frozen version, one visible raster and at most three
// thumbnails. It never enters the Markdown publication/repair pipeline.
type pageReader struct {
	nav              *core.Signal[int]
	focusID          atomic.Uint64
	anchor           int
	fitted           bool
	pending          *excerpt
	w                *workspace
	ctx              context.Context
	cancel           context.CancelFunc
	doc              *pages.Document
	revision         *core.Signal[int]
	index, scale     int
	requestID        atomic.Uint64
	searchID         atomic.Uint64
	bookmarks        []pages.Bookmark
	failed, textMode bool
	image            []byte
	aspect           float32
	thumbs           []thumbnail
	text, query      string
	start, end       int
	code             editor.Ref
}
type thumbnail struct {
	page int
	data []byte
}

func (p *pageReader) close()        { p.cancel() }
func (p *pageReader) canCopy() bool { return p.doc != nil && p.doc.CanCopy() }
func (p *pageReader) enabled(id commandID) bool {
	if p.doc == nil {
		return false
	}
	switch id {
	case cmdPageBack:
		return p.index > 0
	case cmdPageNext:
		return p.index+1 < p.doc.Count()
	case cmdFit:
		return true
	case cmdZoomIn:
		return p.scale < 200
	case cmdZoomOut:
		return p.scale > 50
	}
	return false
}
func (p *pageReader) turn(delta int) { p.request(p.index + delta) }
func (p *pageReader) zoom(delta int) {
	p.fitted = false
	p.scale = min(200, max(50, p.scale+25))
	p.textMode = false
	p.request(p.index)
}

func (p *pageReader) request(index int) {
	if p.doc == nil {
		p.index = max(index, 0)
		return
	}
	if index < 0 || index >= p.doc.Count() {
		return
	}
	p.searchID.Add(1)
	p.start, p.end, p.query = 0, 0, ""
	p.loadPage(index)
}
func (p *pageReader) loadPage(index int) {
	seq := p.requestID.Add(1)
	width := p.scale * 14
	p.index = index
	p.anchor = index
	p.focusID.Add(1)
	p.failed = false
	p.image, p.text, p.thumbs = nil, "", nil
	bump(p.revision)
	valid := func() bool { return p.ctx.Err() == nil && p.requestID.Load() == seq }
	go func() {
		if !valid() {
			return
		}
		img, err := p.doc.Render(index, width)
		var aspect float32
		if err == nil {
			config, e := png.DecodeConfig(bytes.NewReader(img))
			err = e
			if e == nil {
				aspect = float32(config.Width) / float32(config.Height)
			}
		}
		if !valid() {
			return
		}
		var text string
		if p.canCopy() {
			text, _ = p.doc.Text(index)
		}
		p.w.cx.Post(func() {
			if !valid() {
				return
			}
			p.image, p.text, p.failed, p.aspect = img, text, err != nil, aspect
			if c := p.pending; c != nil {
				p.pending = nil
				if c.line == index && c.validIn(text) && p.canCopy() {
					p.textMode, p.start, p.end = true, c.from, c.to
				} else {
					p.w.message(p.w.msg().Stale())
				}
			}
			bump(p.revision)
		})
		p.w.cx.Post(func() {
			if valid() && p.index == index {
				p.updateNavigation(index)
			}
		})
	}()
}

func (p *pageReader) updateNavigation(index int) {
	id := p.focusID.Add(1)
	valid := func() bool { return p.ctx.Err() == nil && id == p.focusID.Load() }
	go func() {
		var thumbs []thumbnail
		for i := max(0, index-1); i < min(index+2, p.doc.Count()); i++ {
			if !valid() {
				return
			}
			if thumb, e := p.doc.Render(i, 200); e == nil {
				thumbs = append(thumbs, thumbnail{i, thumb})
			}
		}
		p.w.cx.Post(func() {
			if valid() {
				p.thumbs = thumbs
				bump(p.previewRevision())
			}
		})
	}()
}

// Thumbnails must not remount the focused text view.
func (p *pageReader) previewRevision() *core.Signal[int] { return p.w.thumbnailRevision }

func (p *pageReader) find(query string, back bool) {
	if !p.canCopy() || query == "" {
		return
	}
	seq := p.searchID.Add(1)
	valid := func() bool { return p.ctx.Err() == nil && p.searchID.Load() == seq }
	index, count := p.index, p.doc.Count()
	cursor := -1
	if query == p.query {
		cursor = p.end
		if back {
			cursor = p.start
		}
	}
	go func() {
		pattern, err := regexp.Compile("(?i)" + regexp.QuoteMeta(query))
		if err != nil {
			return
		}
		for step := 0; step <= count && valid(); step++ {
			off := step
			if back {
				off = -off
			}
			page := (index + off + count) % count
			text, err := p.doc.Text(page)
			if err != nil {
				continue
			}
			base := 0
			if step == 0 && cursor >= 0 && cursor <= len(text) {
				if back {
					text = text[:cursor]
				} else {
					base = cursor
					text = text[cursor:]
				}
			}
			hit := pattern.FindStringIndex(text)
			if back && hit != nil {
				hits := pattern.FindAllStringIndex(text, -1)
				hit = hits[len(hits)-1]
			}
			if hit == nil {
				continue
			}
			p.w.cx.Post(func() {
				if !valid() || !p.w.searching.GetUntracked() || p.w.query.GetUntracked() != query {
					return
				}
				p.textMode, p.query, p.start, p.end = true, query, base+hit[0], base+hit[1]
				if page == p.anchor && p.image != nil {
					p.index = page
					bump(p.revision)
				} else {
					p.loadPage(page)
				}
			})
			return
		}
		p.w.cx.Post(func() {
			if valid() && p.w.query.GetUntracked() == query {
				p.w.message(p.w.msg().Hits(0))
			}
		})
	}()
}
func (p *pageReader) controls() core.Node {
	w, m := p.w, p.w.msg()
	button := func(id, label string, glyph func() *core.SVG, cmd commandID) core.Node {
		b := icon(id, label, "", glyph, w.action(cmd))
		b.Disabled = func() bool { p.revision.Get(); return !p.enabled(cmd) }
		return b
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		p.revision.Get()
		p.nav.Get()
		if p.doc == nil {
			return nil
		}
		layer := icon("page-text", m.TextLayer(), "", lucide.FileText, func() {
			p.textMode = !p.textMode
			if p.index != p.anchor {
				p.request(p.index)
			} else {
				bump(p.revision)
			}
		})
		layer.Selected = func() bool { return p.textMode }
		layer.Disabled = func() bool { return !p.canCopy() || p.image == nil || p.index == p.anchor && p.text == "" }
		return core.View{Style: row, Children: []core.Node{
			button("page-prev", m.PreviousPage(), lucide.ChevronLeft, cmdPageBack),
			ui.Input{TestID: "page-number", Label: m.PageNumber(), DefaultValue: strconv.Itoa(p.index + 1), Style: core.Style{Width: core.Pt(56)}, OnSubmit: func(s string) {
				if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && n > 0 {
					p.request(n - 1)
				}
			}},
			core.Text{Content: fmt.Sprintf("/ %d", p.doc.Count()), Style: caption.Merge(core.Style{WritingDirection: core.WritingLTR})},
			button("page-next", m.NextPage(), lucide.ChevronRight, cmdPageNext), divider(),
			button("page-zoom-out", m.PageSmaller(), lucide.ZoomOut, cmdZoomOut),
			core.Text{Content: fmt.Sprintf("%d%%", p.scale), Style: caption},
			button("page-zoom-in", m.PageLarger(), lucide.ZoomIn, cmdZoomIn), button("page-fit", m.ZoomIn(), lucide.Maximize2, cmdFit), layer}}
	})
}

func (p *pageReader) thumbnails() core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		p.previewRevision().Get()
		var rows []core.Node
		for _, th := range p.thumbs {
			bg := surface
			if th.page == p.index {
				bg = lavender
			}
			label := fmt.Sprintf("%s %d", p.w.msg().PageNumber(), th.page+1)
			rows = append(rows, core.View{TestID: fmt.Sprintf("thumbnail-%d", th.page), Role: core.RoleButton, Label: label, OnPress: func(core.PressEvent) { p.request(th.page) }, Style: core.Style{Background: bg, Padding: core.All(6), AlignItems: core.AlignCenter, CornerRadius: 6}, Children: []core.Node{
				core.Image{Source: core.ImageSource{Data: th.data}, ResizeMode: core.Contain, Style: core.Style{Width: core.Pt(125), Height: core.Pt(134)}}, core.Text{Content: label, Style: caption}}})
		}
		return core.View{Style: core.Style{Gap: 6}, Children: rows}
	})
}
func (p *pageReader) view(cx *core.Scope) core.Node {
	p.revision.Get()
	m := p.w.msg()
	frame := core.Style{Width: core.Pct(100), Height: core.Pct(100), Background: surface, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 10}
	if p.failed {
		return core.View{Style: frame, Children: []core.Node{core.Text{TestID: "pdf-error", Content: m.UnsupportedFile(), Style: caption}}}
	}
	if p.image == nil {
		return core.View{Style: frame, Children: []core.Node{core.Text{Content: "…", Style: caption}}}
	}
	if p.textMode && p.canCopy() && p.text != "" {
		cx.Post(func() {
			if p.ctx.Err() == nil && !p.w.searching.GetUntracked() {
				p.code.Focus()
			}
		})
		if p.end > p.start && p.end <= len(p.text) {
			a, b := sourcePosition(p.text, p.start), sourcePosition(p.text, p.end)
			seq := p.requestID.Load()
			cx.Post(func() {
				if p.ctx.Err() == nil && seq == p.requestID.Load() {
					p.code.SetSelections([]editor.Selection{{Anchor: a, Head: b}})
					p.code.RevealPosition(a, true)
				}
			})
		}
		return codeview.Editor{OnContextMenu: p.w.editorContext, Ref: &p.code, TestID: "page-source", Label: m.TextLayer(), DefaultValue: p.text, ReadOnly: true, SoftWrap: true, NoFolding: true, NoLineNumbers: true, FontSize: 15, LineHeight: 24, Style: frame.Merge(core.Style{WritingDirection: core.WritingAuto, Background: paper}), OnSelectionChange: func([]editor.Selection) { bump(p.w.revision) }}
	}
	return p.pageList(cx, frame)
}
