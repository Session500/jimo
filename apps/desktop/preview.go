package main

import (
	"jimo/apps/desktop/internal/pages"
	"jimo/apps/desktop/locales"

	"context"
	"crypto/sha256"
	"encoding/json"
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
	location                       *printProblem
	invalid                        string
	layout                         pageLayout
	title, path                    string
	digest, sourceHash, outputHash [32]byte
	generation                     uint64
	policy                         linkOptions
	data, image                    []byte
	page, count                    int
}

func (w *workspace) previewPDF() {
	if w.file.format != mdFormat || w.pending || w.printing.GetUntracked() || w.preview.GetUntracked() != nil {
		return
	}
	w.renderProof(savedLayout(w.cx))
}
func (w *workspace) renderProof(layout pageLayout) {
	var policy linkOptions
	if p := w.preview.GetUntracked(); p != nil {
		if p.path != w.file.path || p.sourceHash != textHash(w.value()) {
			w.message(w.msg().PreviewAgain())
			w.preview.Set(nil)
			return
		}
		policy = p.policy
	}
	w.prepareProof(layout, policy)
}

func (w *workspace) prepareProof(layout pageLayout, policy linkOptions) {
	if w.printing.GetUntracked() || w.pending {
		return
	}
	prev := w.preview.GetUntracked()
	title := strings.TrimSuffix(w.name(), filepath.Ext(w.name()))
	path, source := w.file.path, w.value()
	ctx, cancel := context.WithCancel(w.ctx)
	w.stopProof = cancel
	w.job++
	id := w.job
	origin, version := w.origin, w.generation
	w.printing.Set(true)
	go func() {
		defer cancel()
		content, err := renderDocument(title, path, source, layout, policy)
		p := &proof{generation: version, layout: layout, sourceHash: textHash(source), policy: policy, title: title, path: path, digest: sha256.Sum256(content)}
		if err == nil {
			p.data, err = printPDF(ctx, content)
		}
		if err == nil {
			p.outputHash = sha256.Sum256(p.data)
			p.image, p.count, err = pdfPage(p.data, 0)
		}
		w.cx.Post(func() {
			if w.job != id {
				return
			}
			w.stopProof = nil
			w.printing.Set(false)
			if w.origin != origin {
				return
			}
			if w.preview.GetUntracked() != prev {
				return
			}
			if version != w.generation || path != w.file.path || source != w.value() {
				w.message(w.msg().PreviewAgain())
				return
			}
			if err != nil {
				if link, ok := err.(*missingLink); ok && prev == nil {
					w.missing.Set(link)
				} else if loc, ok := err.(*printProblem); ok {
					p.invalid = describeError(w.msg(), err)
					p.location = loc
					w.preview.Set(p)
				} else if prev == nil {
					// Keep the layout controls accessible even when a saved
					// paper size is too narrow for a different document.
					p.invalid = describeError(w.msg(), err)
					w.preview.Set(p)
				} else {
					w.report(err)
				}
				return
			}
			w.preview.Set(p)
			if prev != nil {
				b, _ := json.Marshal(layout)
				if err := w.cx.Storage().SetItem(layoutKey, string(b)); err != nil {
					w.report(err)
				}
			}
		})
	}()
}

func (w *workspace) turnPage(delta int) {
	p := w.preview.GetUntracked()
	if p == nil || w.printing.GetUntracked() || p.page+delta < 0 || p.page+delta >= p.count {
		return
	}
	w.pageJob++
	id := w.pageJob
	next := *p
	next.page += delta
	go func() {
		img, _, err := pdfPage(p.data, next.page)
		w.cx.Post(func() {
			if id != w.pageJob || w.preview.GetUntracked() != p || w.printing.GetUntracked() {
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
	if p.path != file.path || p.sourceHash != textHash(source) {
		return issue(locales.Messages.ProofOutdated)
	}
	content, err := renderDocument(p.title, file.path, source, p.layout, p.policy)
	if err != nil {
		return err
	}
	if sha256.Sum256(content) != p.digest {
		return issue(locales.Messages.ProofOutdated)
	}
	return nil
}

func (w *workspace) savePDF() {
	p := w.preview.GetUntracked()
	if p == nil || p.invalid != "" || w.pending || w.printing.GetUntracked() {
		return
	}
	w.pending = true
	w.cx.SaveFile(core.SaveOptions{Name: p.title + ".pdf", Data: p.data, Accept: func(path string) error {
		if w.preview.GetUntracked() != p || p.generation != w.generation || w.printing.GetUntracked() || sha256.Sum256(p.data) != p.outputHash {
			return issue(locales.Messages.PreviewAgain)
		}
		if w.sameFile(path) || !strings.EqualFold(filepath.Ext(path), ".pdf") {
			return issue(locales.Messages.PdfName)
		}
		return p.check(w.file, w.value())
	}}, func(saved bool, path string, err error) {
		w.pending = false
		if err != nil {
			w.report(err)
			return
		}
		if saved && w.preview.GetUntracked() == p {
			w.preview.Set(nil)
			w.exported(w.msg().PdfDone(), path)
		}
	})
}

func (w *workspace) pdfDialog() core.Node {
	zoom := core.NewSignal(w.cx, false)
	closePreview := func() { w.cancelProof(); w.preview.Set(nil) }
	return ui.Dialog{TestID: "pdf-preview", Title: w.msg().PdfTitle(), Open: func() bool { return w.preview.Get() != nil },
		OnClose: w.focusAfterProof,
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				closePreview()
			}
		},
		Style: core.Style{Width: core.Pt(766)},
		Children: []core.Node{w.layoutControls(), core.Dynamic(func(cx *core.Scope) core.Node {
			p := w.preview.Get()
			if p == nil {
				return nil
			}
			cx.OnKeyWith("mod+s", core.KeyOptions{When: core.KeyAlways, YieldsToMenu: true}, w.save)
			area := core.Style{Height: core.Pt(min(850, cx.Env().Window().Height-244)), Background: surface, Padding: core.All(8)}
			if p.invalid != "" {
				return w.printFailure(p, area)
			}
			img := core.Image{Label: w.msg().PdfPage(), Source: core.ImageSource{Data: p.image}, ResizeMode: core.Contain, Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)}}
			if zoom.Get() {
				img.Style = core.Style{Width: core.Pct(100), AspectRatio: p.layout.aspect(), FlexShrink: core.NoShrink}
				return core.Scroll{Style: area, Children: []core.Node{img}}
			}
			return core.View{Style: area, Children: []core.Node{img}}
		})},
		Footer: []core.Node{
			core.Dynamic(func(*core.Scope) core.Node {
				p := w.preview.Get()
				if p == nil || p.invalid != "" {
					return nil
				}
				return core.View{Style: row, Children: []core.Node{
					icon("pdf-prev", w.msg().PreviousPage(), "", lucide.ChevronLeft, func() { w.turnPage(-1) }),
					core.Text{Style: caption, ContentFunc: func() string {
						if w.printing.Get() {
							return w.msg().Printing()
						}
						return fmt.Sprintf("%d / %d   ·   %s", p.page+1, p.count, p.layout.size())
					}},
					icon("pdf-next", w.msg().NextPage(), "", lucide.ChevronRight, func() { w.turnPage(1) }), divider(),
					core.Dynamic(func(*core.Scope) core.Node {
						if zoom.Get() {
							return icon("pdf-fit", w.msg().ZoomOut(), "", lucide.ZoomOut, func() { zoom.Set(false) })
						}
						return icon("pdf-zoom", w.msg().ZoomIn(), "", lucide.ZoomIn, func() { zoom.Set(true) })
					}),
				}}
			}), space(),
			ui.Button{Text: w.msg().Cancel(), Variant: ui.ButtonSecondary, OnPress: closePreview},
			ui.Button{Text: w.msg().SavePdf(), TestID: "pdf-save", Disabled: func() bool { p := w.preview.Get(); return w.printing.Get() || p == nil || p.invalid != "" }, OnPress: w.save},
		}}
}

func (w *workspace) cancelProof() {
	w.job++
	w.pageJob++
	if w.stopProof != nil {
		w.stopProof()
		w.stopProof = nil
	}
	w.printing.Set(false)
}

func (w *workspace) stopTasks() {
	w.cancelProof()
	if w.pages != nil {
		w.pages.close()
		w.pages = nil
	}
}

func pdfPage(data []byte, index int) ([]byte, int, error) {
	doc, err := pages.Open(data, "")
	if err != nil {
		return nil, 0, issue(locales.Messages.PreviewFailed)
	}
	defer doc.Close()
	if index < 0 || index >= doc.Count() {
		return nil, 0, issue(locales.Messages.PageInvalid)
	}
	img, err := doc.Render(index, 1190)
	if err != nil {
		return nil, 0, issue(locales.Messages.PreviewFailed)
	}
	return img, doc.Count(), nil
}
