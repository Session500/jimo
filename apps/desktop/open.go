package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	"jimo/apps/desktop/internal/pages"
	"jimo/apps/desktop/locales"
)

// A single window accepts the first request and keeps the remainder
// visible. An incoming event cannot dismiss a modal or discard a draft.
func (w *workspace) receiveFiles(paths []string) {
	queue := slices.Clone(w.inbox.GetUntracked())
	for _, path := range paths {
		if path == "" || slices.Contains(queue, path) {
			continue
		}
		if samePath(w.file.path, path) {
			if win := w.cx.CurrentWindow(); win != nil {
				win.Focus()
			}
			continue
		}
		queue = append(queue, path)
	}
	w.inbox.Set(queue)
	if len(queue) > 0 && !w.pending && w.front() == (foreground{origin: w.origin}) {
		w.nextFile()
	}
}
func (w *workspace) nextFile() {
	queue := w.inbox.GetUntracked()
	if len(queue) == 0 || w.pending {
		return
	}
	path := queue[0]
	w.inbox.Set(queue[1:])
	w.guard(func() { w.open(path) })
}
func (w *workspace) inboxBar(*core.Scope) core.Node {
	q := w.inbox.Get()
	if len(q) == 0 {
		return nil
	}
	return core.View{Style: row.Merge(core.Style{Background: surface, Padding: core.Symmetric(4, 14)}), Children: []core.Node{
		core.Text{Style: fill.Merge(caption), MaxLines: 1, Content: fmt.Sprintf("%s  ·  %d", filepath.Base(q[0]), len(q))},
		ui.Button{TestID: "open-next", Text: w.msg().Open(), OnPress: w.nextFile}, ui.Button{TestID: "skip-next", Variant: ui.ButtonGhost, Text: w.msg().Close(), OnPress: func() { w.inbox.Set(q[1:]) }},
	}}
}

func (w *workspace) open(path string) { w.openPath(path, nil) }
func (w *workspace) openPath(path string, after func()) {
	id, version := w.origin, w.generation
	ready := func(d document, err error) {
		if id != w.origin || version != w.generation {
			return
		}
		if err != nil {
			w.report(err)
			return
		}
		if d.format == pdfFormat {
			w.preparePDF(d, "", after)
			return
		}
		w.acceptDocument(d, nil, after)
	}
	if provider := formatFor(path); provider != nil && provider.encode != nil {
		if info, e := os.Stat(path); e == nil && info.Size() < 256<<10 {
			ready(readDocument(path))
			return
		}
	}
	w.pending = true
	go func() {
		d, err := readDocument(path)
		w.cx.Post(func() { w.pending = false; ready(d, err) })
	}()
}
func (w *workspace) acceptDocument(d document, p *pageReader, after func()) {
	w.history = nil
	w.install(d, false, p)
	id := w.origin
	if after != nil {
		w.cx.Post(func() {
			if w.origin == id {
				after()
			}
		})
	}
}

type lockedDocument struct {
	file  document
	after func()
}

func (w *workspace) preparePDF(d document, password string, after func()) {
	id, version := w.origin, w.generation
	ctx, cancel := context.WithCancel(w.ctx)
	w.pending = true
	go func() {
		doc, err := pages.Open(d.disk, password)
		var toc []pages.Bookmark
		if doc != nil {
			context.AfterFunc(ctx, doc.Close)
			toc = doc.Outline()
		}
		w.cx.Post(func() {
			w.pending = false
			if id != w.origin || version != w.generation || ctx.Err() != nil {
				cancel()
				return
			}
			if err != nil {
				cancel()
				if errors.Is(err, pages.ErrLocked) {
					w.unlock.Set(&lockedDocument{d, after})
				} else {
					w.report(issue(locales.Messages.UnsupportedFile))
				}
				return
			}
			p := &pageReader{
				ctx: ctx, cancel: cancel, doc: doc, w: w, bookmarks: toc, scale: 100, unlocked: password != "",
				rows: make(map[int]*core.Ref), marks: core.NewSignal(w.cx, 0),
				nav: core.NewSignal(w.cx, 0), revision: core.NewSignal(w.cx, 0),
			}
			w.acceptDocument(d, p, after)
		})
	}()
}
func (w *workspace) passwordDialog() core.Node {
	m := w.msg()
	var password string
	close := func() { password = ""; w.unlock.Set(nil) }
	submit := func() {
		request := w.unlock.GetUntracked()
		if request == nil || w.pending {
			return
		}
		w.preparePDF(request.file, password, request.after)
		close()
	}
	return ui.Dialog{TestID: "unlock-pdf", Title: m.Unlock(), Open: func() bool { return w.unlock.Get() != nil },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				close()
			}
		},
		Children: []core.Node{core.Text{Content: m.Locked(), Style: caption}, ui.Input{TestID: "password", Label: m.Password(), Placeholder: m.Password(), Masked: true, AutoFocus: true, OnChange: func(s string) { password = s }, OnSubmit: func(string) { submit() }}},
		Footer:   []core.Node{ui.Button{Text: m.Cancel(), Variant: ui.ButtonGhost, OnPress: close}, ui.Button{TestID: "unlock", Text: m.Unlock(), OnPress: submit}}}
}
