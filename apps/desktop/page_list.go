package main

import (
	"bytes"
	"fmt"
	"image/png"
	"strings"
	"sync/atomic"

	"github.com/nsgo-dev/nsgo/core"
)

type raster struct {
	data   []byte
	aspect float32
}

func (p *pageReader) fit() {
	p.fitted = true
	p.textMode = false
	p.request(p.index)
}

// Keep one anchor raster and let NSGo retire the other rows as they
// scroll out of view. No allocation proportional to page count.
func (p *pageReader) pageList(cx *core.Scope, frame core.Style) core.Node {
	m := p.w.msg()
	width := core.Points(p.scale * 7)
	if p.fitted {
		width = cx.Env().Window().Width - 24
		if !p.w.focus.Get() {
			if p.w.clips.visible.Get() {
				width -= 304
			} else if p.w.sidebar.Get() {
				width -= 204
			}
		}
	}
	width = max(160, width)
	seq := p.requestID.Load()
	list := core.List{TestID: "page-list", Count: p.doc.Count, InitialScrollIndex: p.index, MaxCells: 1, Gap: 12,
		EstimatedSize: width / core.Points(p.aspect), Style: core.Style{Width: core.Pt(width + 24), Padding: core.All(12), Height: core.Pct(100), FlexShrink: core.NoShrink, LayoutDirection: core.DirectionLTR},
		ViewabilityConfig: core.ViewabilityConfig{ViewAreaCoveragePercentThreshold: 50},
		OnViewableItemsChange: func(event core.ViewableItems) {
			if p.requestID.Load() != seq || len(event.Viewable) == 0 || p.ctx.Err() != nil {
				return
			}
			n := event.Viewable[0].Index
			if n == p.index {
				return
			}
			p.index = n
			p.searchID.Add(1)
			p.query = ""
			bump(p.nav)
			p.updateNavigation(n)
		},
		Row: func(cx *core.Scope, row core.ListRow) core.Node {
			return core.Dynamic(func(cx *core.Scope) core.Node {
				index := row.Index()
				if index == p.anchor {
					return p.pageView(index, raster{p.image, p.aspect}, width, true)
				}
				result := core.NewSignal[*raster](cx, nil)
				var disposed atomic.Bool
				cx.Cleanup(func() { disposed.Store(true) })
				valid := func() bool { return p.ctx.Err() == nil && !disposed.Load() && seq == p.requestID.Load() }
				go func() {
					if !valid() {
						return
					}
					data, err := p.doc.Render(index, min(2048, int(width*2)))
					if !valid() {
						return
					}
					var image raster
					if err == nil {
						if cfg, e := png.DecodeConfig(bytes.NewReader(data)); e == nil {
							image = raster{data, float32(cfg.Width) / float32(cfg.Height)}
						}
					}
					p.w.cx.Post(func() {
						if valid() {
							result.Set(&image)
						}
					})
				}()
				return core.Dynamic(func(*core.Scope) core.Node {
					img := result.Get()
					if img != nil && len(img.data) > 0 {
						return p.pageView(index, *img, width, false)
					}
					label := "…"
					if img != nil {
						label = m.PreviewFailed()
					}
					return core.View{Style: core.Style{Width: core.Pt(width), AspectRatio: p.aspect, Background: paper}, Children: []core.Node{core.Text{Content: label, Style: caption}}}
				})
			})
		}}
	var hint core.Node
	if !p.canCopy() {
		hint = core.Text{Content: m.CopyRestricted(), Style: caption}
	} else if strings.TrimSpace(p.text) == "" {
		hint = core.Show{When: func() bool { p.nav.Get(); return p.index == p.anchor }, Then: func(*core.Scope) core.Node { return core.Text{Content: m.NoText(), Style: caption} }}
	}
	return core.View{Style: frame, Children: []core.Node{hint, core.Scroll{Horizontal: true, Style: core.Style{Width: core.Pct(100), FlexGrow: 1, MinHeight: core.Pt(0), JustifyContent: core.JustifyCenter, LayoutDirection: core.DirectionLTR}, Children: []core.Node{list}}}}
}

func (p *pageReader) pageView(index int, img raster, width core.Points, anchor bool) core.Node {
	ref := &core.Ref{}
	var start core.Point
	var down bool
	id := fmt.Sprintf("page-image-%d", index)
	if anchor {
		id = "page-image"
	}
	page := core.View{Ref: ref, TestID: id, Style: core.Style{Width: core.Pt(width), AspectRatio: img.aspect, FlexShrink: core.NoShrink, LayoutDirection: core.DirectionLTR, Background: paper},
		Children: []core.Node{core.Image{Label: fmt.Sprintf("%s %d", p.w.msg().PdfPage(), index+1), Source: core.ImageSource{Data: img.data}, ResizeMode: core.Contain, Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)}}}}
	page.OnMouseDown = func(e core.MouseButtonEvent) { start = e.Position; down = e.Button == core.MouseButtonLeft }
	page.OnMouseUp = func(e core.MouseButtonEvent) {
		if !down || e.Clicks == 0 {
			return
		}
		down = false
		if rect, ok := ref.Bounds(); ok && rect.Size.Width > 0 && rect.Size.Height > 0 {
			p.pageGesture(index, start, e.Position, rect.Size)
		}
	}
	return page
}

func (p *pageReader) pageGesture(index int, a, b core.Point, size core.Size) {
	seq := p.searchID.Add(1)
	norm := func(v, extent core.Points) float64 { return min(1, max(0, float64(v)/float64(extent))) }
	valid := func() bool { return p.ctx.Err() == nil && seq == p.searchID.Load() }
	go func() {
		x, y := norm(a.X, size.Width), norm(a.Y, size.Height)
		if a == b {
			if dest, ok := p.doc.Destination(index, x, y); ok {
				p.w.cx.Post(func() {
					if valid() {
						p.request(dest)
					}
				})
			}
			return
		}
		if !p.canCopy() {
			return
		}
		s, err := p.doc.Select(index, x, y, norm(b.X, size.Width), norm(b.Y, size.Height))
		if !valid() || err != nil || strings.TrimSpace(s) == "" {
			return
		}
		text, err := p.doc.Text(index)
		p.w.cx.Post(func() {
			if !valid() || err != nil {
				return
			}
			start := strings.Index(text, s)
			p.start, p.end = 0, 0
			if start < 0 || strings.Count(text, s) != 1 {
				p.w.message(p.w.msg().SelectText())
			} else {
				p.start, p.end = start, start+len(s)
			}
			p.textMode = true
			p.loadPage(index)
		})
	}()
}
