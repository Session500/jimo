package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"jimo/apps/desktop/locales"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// A source location comes from the parser, never a search for a label
// or a guess from the page number in a renderer error.
type printProblem struct {
	*problem
	line  int
	image *reviewRange
}

func (p *printProblem) Unwrap() error { return p.problem }

func printLocation(src string, pos int, failure *problem) *printProblem {
	line := strings.Count(src[:max(0, min(pos, len(src)))], "\n")
	detail := fmt.Sprintf("L%d", line+1)
	if failure.detail != "" {
		detail += " · " + failure.detail
	}
	return &printProblem{problem: &problem{failure.message, detail, failure.cause}, line: line}
}

func imageProblem(src string, pos int, label, target string, cause error) *printProblem {
	p := printLocation(src, pos, &problem{locales.Messages.ImageFailed, label, cause})
	if cause == os.ErrNotExist {
		p.cause = nil
		p.detail += " · " + target
		if pos >= 0 && pos < len(src) && src[pos] == '!' && target != "" {
			if start := inlineDestination(src, pos+1, target); start >= 0 {
				p.image = &reviewRange{start, start + len(target)}
			}
		}
	}
	return p
}

type imageCheck struct {
	target string
	hash   [32]byte
}

func (i *imageCheck) valid(file string) bool {
	if i == nil {
		return true
	}
	data, err := readImage(file, i.target)
	return err == nil && sha256.Sum256(data) == i.hash
}

func (p *printProblem) replacement(file, src, path string) (*revisionReview, error) {
	if !p.image.valid(src) || file == "" {
		return nil, errChanged
	}
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(filepath.Dir(file), path)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, issue(locales.Messages.LocalImage)
	}
	target := imageLink(rel)
	data, err := readImage(file, target)
	if err != nil {
		return nil, err
	}
	after := src[:p.image.Start] + target + src[p.image.End:]
	if after == src {
		return nil, issue(locales.Messages.PreviewAgain)
	}
	return &revisionReview{after: after, span: p.image, chosen: map[int]bool{0: true}, image: &imageCheck{target, sha256.Sum256(data)}}, nil
}

func (w *workspace) currentProblem(p *proof) bool {
	if w.preview.GetUntracked() != p || w.pending || w.printing.GetUntracked() {
		return false
	}
	if p.path != w.file.path || p.sourceHash != textHash(w.value()) {
		w.preview.Set(nil)
		w.message(w.msg().PreviewAgain())
		return false
	}
	return true
}

func (w *workspace) replaceProofImage(p *proof) {
	if !w.currentProblem(p) {
		return
	}
	w.pending = true
	w.cx.PickFiles(core.PickFilesOptions{Types: []string{"image/*"}}, func(files []core.File, err error) {
		w.pending = false
		if !w.currentProblem(p) {
			return
		}
		if err != nil {
			w.report(err)
			return
		}
		if len(files) == 0 {
			return
		}
		if !unchanged(w.file) {
			w.report(errChanged)
			return
		}
		r, err := p.location.replacement(p.path, w.value(), files[0].Path)
		if err != nil {
			w.report(err)
			return
		}
		r.label = w.msg().ReplaceImage()
		w.preview.Set(nil)
		w.startReview(r)
	})
}

func (w *workspace) printFailure(p *proof, area core.Style) core.Node {
	nodes := []core.Node{core.Text{TestID: "print-error", Content: p.invalid, Style: caption.Merge(core.Style{Color: body})}}
	if loc := p.location; loc != nil {
		nodes = append(nodes, ui.Button{TestID: "print-source", Text: w.msg().ReturnSource(), Variant: ui.ButtonSecondary, OnPress: func() {
			if !w.currentProblem(p) {
				return
			}
			w.preview.Set(nil)
			w.returnToSource(loc.line)
		}})
		if loc.image != nil {
			nodes = append(nodes, ui.Button{TestID: "print-image", Text: w.msg().ReplaceImage(), OnPress: func() { w.replaceProofImage(p) }})
		}
	}
	return core.View{Style: area.Merge(core.Style{Gap: 12, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Padding: core.All(24)}), Children: nodes}
}

// The modal keeps keyboard focus until its closing animation finishes.
func (w *workspace) focusAfterProof() {
	if w.source.GetUntracked() && !w.comparing.GetUntracked() && w.preview.GetUntracked() == nil && w.missing.GetUntracked() == nil {
		w.focusEditor()
	}
}

func (w *workspace) returnToSource(line int) {
	if !w.source.GetUntracked() {
		w.showSourceLine(line)
	}
	w.jump(line)
}
