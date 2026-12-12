package main

import (
	"jimo/apps/desktop/locales"

	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

type proof struct {
	title, path string
	digest      [32]byte
	data, image []byte
	page, count int
}

func (w *workspace) previewPDF() {
	if w.pending || w.printing.GetUntracked() || w.preview.GetUntracked() != nil {
		return
	}
	title := strings.TrimSuffix(w.name(), filepath.Ext(w.name()))
	path, source, ctx := w.file.path, w.value(), w.cx.Context()
	w.printing.Set(true)
	go func() {
		content, err := printDocument(title, path, source)
		p := &proof{title: title, path: path, digest: sha256.Sum256(content)}
		if err == nil {
			p.data, err = printPDF(ctx, content)
		}
		if err == nil {
			p.image, p.count, err = pdfPage(p.data, 0)
		}
		w.cx.Post(func() {
			w.printing.Set(false)
			if err != nil {
				w.report(err)
				return
			}
			if path != w.file.path || source != w.value() {
				w.message(w.msg().PreviewAgain())
				return
			}
			w.preview.Set(p)
		})
	}()
}

func (w *workspace) turnPage(delta int) {
	p := w.preview.GetUntracked()
	if p == nil || p.page+delta < 0 || p.page+delta >= p.count {
		return
	}
	next := *p
	next.page += delta
	go func() {
		img, _, err := pdfPage(p.data, next.page)
		w.cx.Post(func() {
			if w.preview.GetUntracked() != p {
				return
			}
			if err != nil {
				w.report(err)
				return
			}
			next.image = img
			w.preview.Set(&next)
		})
	}()
}

func (p *proof) check(file document, source string) error {
	if file.path != "" {
		b, err := os.ReadFile(file.path)
		if err != nil || sha256.Sum256(b) != sha256.Sum256(file.disk) {
			return errChanged
		}
	}
	content, err := printDocument(p.title, file.path, source)
	if err != nil {
		return err
	}
	if p.path != file.path || sha256.Sum256(content) != p.digest {
		return issue(locales.Messages.ProofOutdated)
	}
	return nil
}

func (w *workspace) savePDF() {
	p := w.preview.GetUntracked()
	if p == nil || w.pending {
		return
	}
	w.pending = true
	w.cx.SaveFile(core.SaveOptions{Name: p.title + ".pdf", Data: p.data, Accept: func(path string) error {
		if w.sameFile(path) || !strings.EqualFold(filepath.Ext(path), ".pdf") {
			return issue(locales.Messages.PdfName)
		}
		return p.check(w.file, w.value())
	}}, func(saved bool, _ string, err error) {
		w.pending = false
		if err != nil {
			w.report(err)
			return
		}
		if saved {
			w.preview.Set(nil)
			w.message(w.msg().PdfDone())
		}
	})
}

func (w *workspace) pdfDialog() core.Node {
	zoom := core.NewSignal(w.cx, false)
	closePreview := func() { w.preview.Set(nil) }
	return ui.Dialog{TestID: "pdf-preview", Title: w.msg().PdfTitle(), Open: func() bool { return w.preview.Get() != nil },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				closePreview()
			}
		},
		Style: core.Style{Width: core.Pt(766)},
		Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			p := w.preview.Get()
			if p == nil {
				return nil
			}
			area := core.Style{Height: core.Pt(min(850, cx.Env().Window().Height-200)), Background: surface, Padding: core.All(8)}
			img := core.Image{Label: w.msg().PdfPage(), Source: core.ImageSource{Data: p.image}, ResizeMode: core.Contain, Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)}}
			if zoom.Get() {
				img.Style = core.Style{Width: core.Pct(100), AspectRatio: 595.0 / 842, FlexShrink: core.NoShrink}
				return core.Scroll{Style: area, Children: []core.Node{img}}
			}
			return core.View{Style: area, Children: []core.Node{img}}
		})},
		Footer: []core.Node{
			icon("pdf-prev", w.msg().PreviousPage(), "", lucide.ChevronLeft, func() { w.turnPage(-1) }),
			core.Text{Style: caption, ContentFunc: func() string {
				if p := w.preview.Get(); p != nil {
					return fmt.Sprintf("%d / %d   ·   A4", p.page+1, p.count)
				}
				return ""
			}},
			icon("pdf-next", w.msg().NextPage(), "", lucide.ChevronRight, func() { w.turnPage(1) }), divider(),
			core.Dynamic(func(*core.Scope) core.Node {
				if zoom.Get() {
					return icon("pdf-fit", w.msg().ZoomOut(), "", lucide.ZoomOut, func() { zoom.Set(false) })
				}
				return icon("pdf-zoom", w.msg().ZoomIn(), "", lucide.ZoomIn, func() { zoom.Set(true) })
			}), space(),
			ui.Button{Text: w.msg().Cancel(), Variant: ui.ButtonSecondary, OnPress: closePreview},
			ui.Button{Text: w.msg().SavePdf(), TestID: "pdf-save", OnPress: w.savePDF},
		}}
}
