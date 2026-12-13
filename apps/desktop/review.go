package main

import (
	"bytes"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	basediff "github.com/nsgo-dev/nsgo/base/diff"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/nsgo-dev/nsgo/ui/diff"
)

type revisionReview struct {
	before, after, label string
	origin               int
	bound, candidate     document
	conflict, external   bool
	ref                  basediff.Ref
	chosen               map[int]bool
	revision             *core.Signal[int]
	perspective          *core.Signal[int]
}

// Preserve line endings, including a missing last newline. An empty side
// has no reliable start line at EOF, so measure the gap on the other side.
func mergeSelected(before, after string, changes []basediff.Hunk, chosen map[int]bool) (string, error) {
	split := func(s string) []string {
		if s == "" {
			return nil
		}
		parts := strings.SplitAfter(s, "\n")
		if parts[len(parts)-1] == "" {
			parts = parts[:len(parts)-1]
		}
		return parts
	}
	a, b := split(before), split(after)
	i, j := 0, 0
	var out strings.Builder
	for _, h := range changes {
		gap := h.OldStart - 1 - i
		if h.OldLines == 0 {
			gap = h.NewStart - 1 - j
		}
		if gap < 0 || gap > len(a)-i || gap > len(b)-j || h.OldLines < 0 || h.NewLines < 0 || h.OldLines > len(a)-i-gap || h.NewLines > len(b)-j-gap ||
			h.NewLines > 0 && h.NewStart != j+gap+1 || !slices.Equal(a[i:i+gap], b[j:j+gap]) {
			return "", errChanged
		}
		out.WriteString(strings.Join(a[i:i+gap], ""))
		i += gap
		j += gap
		if chosen[h.Index] {
			out.WriteString(strings.Join(b[j:j+h.NewLines], ""))
		} else {
			out.WriteString(strings.Join(a[i:i+h.OldLines], ""))
		}
		i += h.OldLines
		j += h.NewLines
	}
	if !slices.Equal(a[i:], b[j:]) {
		return "", errChanged
	}
	out.WriteString(strings.Join(a[i:], ""))
	return out.String(), nil
}

func (w *workspace) startReview(r *revisionReview) {
	if w.pending || w.comparing.GetUntracked() {
		return
	}
	r.before, r.origin, r.bound = w.value(), w.origin, w.file
	if r.chosen == nil {
		r.chosen = map[int]bool{}
	}
	r.perspective = core.NewSignal(w.cx, 0)
	r.revision = core.NewSignal(w.cx, 0)
	w.review = r
	w.comparing.Set(true)
}

func (w *workspace) compareDisk(c *comparison) {
	r := &revisionReview{candidate: c.incoming, after: c.incoming.original, label: w.msg().DiskVersion(), conflict: c.conflict, external: true}
	if !c.conflict {
		r.after, r.label = c.old, w.msg().PreviousVersion()
	}
	w.startReview(r)
}

func (w *workspace) pickReview() {
	if w.pending {
		return
	}
	w.pending = true
	w.cx.PickFiles(core.PickFilesOptions{Types: []string{".md", ".markdown", ".mdown", ".txt"}, TypesName: "Markdown"}, func(files []core.File, err error) {
		w.pending = false
		if err != nil {
			w.report(err)
			return
		}
		if len(files) == 0 {
			return
		}
		d, err := readDocument(files[0].Path)
		if err != nil {
			w.report(err)
			return
		}
		w.startReview(&revisionReview{candidate: d, after: d.original, label: filepath.Base(d.path), conflict: w.file.path == d.path, external: w.file.path == d.path})
	})
}

func (w *workspace) clipboardReview() {
	if w.pending {
		return
	}
	w.pending = true
	w.cx.ReadClipboard(func(s string) {
		w.pending = false
		d, err := decodeDocument("", []byte(s))
		if err != nil {
			w.report(err)
			return
		}
		w.startReview(&revisionReview{after: d.original, label: w.msg().CompareClipboard()})
	})
}

func unchanged(d document) bool {
	if d.path == "" {
		return true
	}
	actual, err := readDocument(d.path)
	return err == nil && actual.path == d.path && bytes.Equal(actual.disk, d.disk)
}

func (r *revisionReview) valid(w *workspace) bool {
	return r.origin == w.origin && w.value() == r.before && w.file.path == r.bound.path &&
		bytes.Equal(w.file.disk, r.bound.disk) && (r.conflict || unchanged(r.bound)) && unchanged(r.candidate)
}

func (w *workspace) applyReview() {
	r := w.review
	if w.pending || r == nil || len(r.chosen) == 0 {
		return
	}
	result, err := mergeSelected(r.before, r.after, r.ref.Hunks(), r.chosen)
	if err != nil || !r.valid(w) {
		w.report(errChanged)
		return
	}
	w.comparing.Set(false)
	w.pending = true
	if !w.source.GetUntracked() {
		w.showSourceLine(w.rich.sourceLine())
	}
	w.cx.Post(func() {
		w.pending = false
		if !w.source.GetUntracked() || !r.valid(w) || w.code.Value() != r.before {
			w.report(errChanged)
			return
		}
		w.edits.typing = time.Time{}
		w.code.SetValue(result)
		w.edits.typing = time.Time{}
		if r.conflict {
			w.file = r.candidate
		}
		if r.external {
			w.change.Set(nil)
		}
		w.code.Focus()
		bump(w.content)
	})
}

func (w *workspace) compareDialog() core.Node {
	m := w.msg()
	close := func() { w.comparing.Set(false) }
	return ui.Dialog{TestID: "comparison", OnClose: func() {
		if !w.comparing.GetUntracked() {
			w.review = nil
			w.focusEditor()
		}
	}, Title: m.Compare(), Open: w.comparing.Get, OnOpenChange: func(open bool, _ base.Reason) {
		if !open {
			close()
		}
	}, Style: core.Style{Width: core.Pt(960)},
		Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			if !w.comparing.Get() {
				return nil
			}
			r := w.review
			if v := r.perspective.Get(); v != 0 {
				other, label := r.before, m.HereVersion()
				if v == 2 {
					other, label = r.after, r.label
				}
				return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
					core.Text{Style: caption, Content: m.PreviousVersion() + "   →   " + label},
					diff.View{TestID: "base-diff", OldValue: func() string { return r.bound.original }, NewValue: func() string { return other }, Language: "markdown", SoftWrap: true, Style: core.Style{Height: core.Pt(min(570, cx.Env().Window().Height-230))}},
				}}
			}
			return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
				core.Text{Style: caption, Content: m.HereVersion() + "   →   " + r.label + "    ·    ✓  " + m.UseChange()},
				diff.View{Ref: &r.ref, TestID: "disk-diff", OldValue: func() string { return r.before }, NewValue: func() string { return r.after }, Language: "markdown", SoftWrap: true, Style: core.Style{Height: core.Pt(min(570, cx.Env().Window().Height-230))},
					RenderHunkActions: func(cx *core.Scope, h basediff.Hunk) core.Node {
						return ui.Checkbox{TestID: fmt.Sprintf("use-%d", h.Index), Label: m.UseChange(), Checked: func() bool { r.revision.Get(); return r.chosen[h.Index] }, OnChange: func(v bool) {
							if v {
								r.chosen[h.Index] = true
							} else {
								delete(r.chosen, h.Index)
							}
							bump(r.revision)
							w.noteEdited()
						}}
					}},
			}}
		})},
		Footer: []core.Node{ui.Button{Text: m.Cancel(), Variant: ui.ButtonSecondary, OnPress: close}, space(),
			core.Show{When: func() bool { return w.comparing.Get() && w.review.conflict }, Then: func(*core.Scope) core.Node {
				return core.View{Style: row, Children: []core.Node{
					ui.Select[int]{TestID: "review-perspective", Label: m.Compare(), Style: core.Style{Width: core.Pt(220)}, Options: []ui.Option[int]{
						{Value: 0, Label: m.HereVersion() + " → " + m.DiskVersion()},
						{Value: 1, Label: m.PreviousVersion() + " → " + m.HereVersion()},
						{Value: 2, Label: m.PreviousVersion() + " → " + m.DiskVersion()},
					}, Value: w.review.perspective.Get, OnChange: w.review.perspective.Set},
					ui.Button{Text: m.SaveAs(), Variant: ui.ButtonSecondary, OnPress: func() { close(); w.saveAs() }},
					ui.Button{Text: m.Reload(), Variant: ui.ButtonSecondary, OnPress: func() { close(); w.guard(func() { w.open(w.file.path) }) }},
				}}
			}},
			ui.Button{TestID: "apply-review", Text: m.Apply(), Disabled: func() bool {
				if !w.comparing.Get() {
					return true
				}
				w.review.revision.Get()
				return w.review.perspective.Get() != 0 || len(w.review.chosen) == 0
			}, OnPress: w.applyReview},
		}}
}
