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
	p.resize()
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
	list := core.List{Ref: &p.list, TestID: "page-list", Count: p.doc.Count, InitialScrollIndex: p.index, MaxCells: 1, Gap: 12,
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
			if len(p.selection) != 1 || p.selection[0].Page != n {
				p.query = ""
			}
			bump(p.nav)
			p.updateNavigation(n)
		},
		Row: func(cx *core.Scope, row core.ListRow) core.Node {
			return core.Dynamic(func(cx *core.Scope) core.Node {
				index := row.Index()
				if index == p.anchor {
					return p.pageView(cx, index, raster{p.image, p.aspect}, width, true)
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
				return core.Dynamic(func(cx *core.Scope) core.Node {
					img := result.Get()
					if img != nil && len(img.data) > 0 {
						return p.pageView(cx, index, *img, width, false)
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
		// Reserve the same line when leaving an image-only page mid-gesture.
		hint = core.Dynamic(func(*core.Scope) core.Node {
			p.nav.Get()
			label := " "
			if p.index == p.anchor {
				label = m.NoText()
			}
			return core.Text{Content: label, Style: caption}
		})
	}
	cx.Cleanup(p.cancelDrag)
	return core.View{Style: frame,
		OnMouseDown: p.mouseDown, OnMouseMove: p.mouseMove, OnMouseUp: p.mouseUp, OnContextMenu: p.contextMenu,
		Children: []core.Node{hint, core.Scroll{Ref: &p.horizontal, Horizontal: true, Style: core.Style{Width: core.Pct(100), FlexGrow: 1, MinHeight: core.Pt(0), JustifyContent: core.JustifyCenter, LayoutDirection: core.DirectionLTR}, Children: []core.Node{list}}}}
}

func (p *pageReader) pageView(cx *core.Scope, index int, img raster, width core.Points, anchor bool) core.Node {
	ref := &core.Ref{}
	p.rows[index] = ref
	cx.Cleanup(func() {
		if p.rows[index] == ref {
			delete(p.rows, index)
		}
	})
	id := fmt.Sprintf("page-image-%d", index)
	if anchor {
		id = "page-image"
	}
	if p.reveal != nil && p.reveal.Page == index {
		cx.Post(func() { p.scrollToMark(index) })
	}
	return core.View{Ref: ref, TestID: id, Style: core.Style{Width: core.Pt(width), AspectRatio: img.aspect, FlexShrink: core.NoShrink, LayoutDirection: core.DirectionLTR, Background: paper},
		Children: []core.Node{
			core.Image{Label: fmt.Sprintf("%s %d", p.w.msg().PdfPage(), index+1), Source: core.ImageSource{Data: img.data}, ResizeMode: core.Contain, Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)}},
			p.highlight(index),
		}}
}
