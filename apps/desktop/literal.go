package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/base/editor"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// Use a fence longer than any run in the selection, even when a later
// Markdown clip supplies a matching link definition.
func literalBlock(body string) string {
	longest, n := 2, 0
	for _, r := range body {
		if r == '~' {
			n++
			longest = max(longest, n)
		} else {
			n = 0
		}
	}
	fence := strings.Repeat("~", longest+1)
	return fence + "\n" + body + "\n" + fence
}

func (c excerpt) diskVersion() ([32]byte, error) {
	p := c.format.provider()
	path, err := filepath.EvalSymlinks(c.path)
	if p == nil || err != nil || path != c.path {
		return [32]byte{}, os.ErrInvalid
	}
	if p.encode == nil {
		return fileDigest(path, p.limit)
	}
	d, err := readDocument(path)
	if err != nil || d.format != c.format {
		return [32]byte{}, os.ErrInvalid
	}
	return textHash(d.original), nil
}
func (w *workspace) clipButton() ui.IconButton {
	b := icon("add-clip", w.msg().AddClip(), "mod+shift+e", lucide.SquarePlus, w.action(cmdClip))
	b.Disabled = func() bool {
		w.mountBinding.Get()
		if w.file.format == mdFormat {
			return false
		}
		w.revision.Get()
		if w.pages != nil {
			w.pages.revision.Get()
		}
		return w.selectionText() == ""
	}
	return b
}
func (w *workspace) clipLocation(c excerpt) string {
	label := "L"
	switch c.format {
	case pdfFormat:
		label = w.msg().PageNumber() + " "
	case docx, plain, latex:
		label = w.msg().LineNumber() + " "
	}
	return fmt.Sprintf("%s%d  ·  %s", label, c.line+1, c.name)
}

func (c excerpt) validIn(src string) bool {
	return c.from >= 0 && c.from < c.to && c.to <= len(src) && utf8.ValidString(src[c.from:c.to]) && src[c.from:c.to] == c.body
}
func (w *workspace) visitLiteral(c excerpt) {
	if c.version != w.file.version(w.value()) {
		w.message(w.msg().Stale())
		return
	}
	if p := w.pages; p != nil {
		p.pending = &c
		p.request(c.line)
		return
	}
	src := w.value()
	if !c.validIn(src) {
		w.message(w.msg().Stale())
		return
	}
	from, to := sourcePosition(src, c.from), sourcePosition(src, c.to)
	w.code.SetSelections([]editor.Selection{{Anchor: from, Head: to}})
	w.code.RevealPosition(from, true)
	w.code.Focus()
}
