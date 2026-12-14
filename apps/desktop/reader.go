package main

import (
	"bytes"
	"context"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// Keep fragment navigation, including both directions of footnote links.
// Auto-links are separate nodes in Goldmark and are also covered here.
var outbound = regexp.MustCompile(`(?i)\shref="(?:[^#"][^"]*)?"`)

func readerHTML(ctx context.Context, title, path, src string) ([]byte, error) {
	doc, err := renderDocument(title, path, src, pageLayout{}, linkOptions{reading: true})
	if err != nil {
		return nil, err
	}
	doc, err = typeset(ctx, doc)
	if err != nil {
		return nil, err
	}
	doc = outbound.ReplaceAll(doc, nil)
	return bytes.Replace(doc, []byte("</style>"), []byte(`html{font-size:16px}body{max-width:49rem;margin:auto;padding:1rem 2rem 6rem;line-height:1.75}pre,.display{overflow:auto}a:not([href]){color:inherit;text-decoration:none}</style>`), 1), nil
}

func (w *workspace) readOnly() { w.publish(true) }
func (w *workspace) export()   { w.publish(false) }

func (w *workspace) publish(reading bool) {
	if w.file.format != mdFormat || w.pending || w.reader.GetUntracked() != "" || w.comparing.GetUntracked() || w.preview.GetUntracked() != nil {
		return
	}
	name := strings.TrimSuffix(w.name(), filepath.Ext(w.name()))
	source, path, id, ctx := w.value(), w.file.path, w.origin, w.ctx
	w.pending = true
	go func() {
		var data []byte
		var err error
		if reading {
			data, err = readerHTML(ctx, name, path, source)
		} else {
			data, err = exportHTML(name, source)
		}
		w.cx.Post(func() {
			w.pending = false
			if id != w.origin {
				return
			}
			if path != w.file.path || source != w.value() {
				w.message(w.msg().PreviewAgain())
				return
			}
			if err != nil {
				w.report(err)
				return
			}
			if reading {
				w.reader.Set(string(data))
				return
			}
			w.saveHTML(name, data)
		})
	}()
}

func (w *workspace) readerDialog() core.Node {
	m := w.msg()
	close := func() { w.reader.Set("") }
	return ui.Dialog{TestID: "reader", Title: m.ReadingView(), Open: func() bool { return w.reader.Get() != "" }, OnOpenChange: func(open bool, _ base.Reason) {
		if !open {
			close()
		}
	}, OnClose: w.focusEditor, Style: core.Style{Width: core.Pt(980)},
		Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			doc := w.reader.Get()
			if doc == "" {
				return nil
			}
			return core.WebView{TestID: "reader-page", Label: m.ReadingView(), Source: core.WebHTML(doc, ""), NoJavaScript: true, Incognito: true, Style: core.Style{Height: core.Pt(cx.Env().Window().Height - 200)}}
		})},
		Footer: []core.Node{ui.Button{TestID: "close-reader", Text: m.BackToEditor(), OnPress: close}},
	}
}

var writingScroll = core.NewKey("jimo.writing", false)

// Only observe the rich editor's outer scroll view. Returning nil keeps
// the platform's own scroll indicator. No access to editor internals.
func (w *workspace) Scrollbar(cx *core.Scope, target *core.Ref, horizontal bool) core.Node {
	if !horizontal && writingScroll.Use(cx) && w.scroll == nil {
		w.scroll = target
		cx.Cleanup(func() {
			if w.scroll == target {
				w.scroll = nil
			}
		})
	}
	return nil
}
func (w *workspace) toggleTypewriter() {
	w.typewriter.Set(!w.typewriter.GetUntracked())
	w.focusEditor()
	w.centerCaret()
}

func (w *workspace) centerCaret() {
	if !w.typewriter.GetUntracked() {
		return
	}
	if w.centerCancel != nil {
		w.centerCancel()
	}
	if core.MouseButtonHeld(w.cx, core.MouseButtonLeft) {
		return
	}
	origin := w.origin
	w.centerCancel = w.cx.AfterFunc(18*time.Millisecond, func() {
		if origin != w.origin || core.MouseButtonHeld(w.cx, core.MouseButtonLeft) || !w.typewriter.GetUntracked() || w.searching.GetUntracked() {
			return
		}
		if w.source.GetUntracked() {
			if s := w.code.Selections(); len(s) == 1 && s[0].Head == s[0].Anchor {
				w.code.RevealPosition(s[0].Head, true)
			}
			return
		}
		if w.scroll == nil || w.rich == nil || !w.rich.State().Selection.Empty() {
			return
		}
		view, ok := w.scroll.Bounds()
		caret := w.richRef.PageBounds(w.rich.State().Selection.Head())
		if !ok || caret.Size.Height <= 0 {
			return
		}
		delta := caret.Origin.Y + caret.Size.Height/2 - view.Origin.Y - view.Size.Height/2
		if delta > 1 || delta < -1 {
			w.scroll.ScrollBy(core.Point{Y: delta})
		}
	})
}
