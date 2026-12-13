package main

import (
	"fmt"
	"maps"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	"jimo/apps/desktop/locales"
)

type missingLink struct {
	*problem
	source, target   string
	line, start, pos int
	policy           linkOptions
	options          []ui.Option[string]
}

func (l *missingLink) Unwrap() error { return l.problem }

// Use the parser's exact byte offset. Only simple inline destinations are
// editable here. Complex labels and shared references go to the source line.
func locateMissingLink(src string, pos int, target string, ids, titles []string) *missingLink {
	pos = max(0, min(len(src), pos))
	line := strings.Count(src[:pos], "\n")
	problem := &problem{message: locales.Messages.TargetMissing, detail: fmt.Sprintf("L%d · %s", line+1, target)}
	l := &missingLink{problem: problem, source: src, target: target, line: line, start: -1, pos: pos}
	l.start = inlineDestination(src, pos, target)
	if l.start < 0 {
		return l
	}
	for i, id := range ids {
		l.options = append(l.options, ui.Option[string]{Value: id, Label: titles[i] + "   ·   #" + id})
	}
	return l
}

func inlineDestination(src string, pos int, target string) int {
	tail, _, _ := strings.Cut(src[pos:], "\n")
	if !strings.HasPrefix(tail, "[") {
		return -1
	}
	end := strings.IndexByte(tail, ']')
	if end < 1 || strings.ContainsAny(tail[1:end], "[\\") || !strings.HasPrefix(tail[end:], "]("+target+")") {
		return -1
	}
	return pos + end + 2
}

func (l *missingLink) replace(id string) (string, error) {
	for _, option := range l.options {
		if option.Value == id && l.start >= 0 {
			return l.source[:l.start] + "#" + id + l.source[l.start+len(l.target):], nil
		}
	}
	return "", errChanged
}

func (w *workspace) linkRepairDialog() core.Node {
	m := w.msg()
	close := func() { w.missing.Set(nil) }
	return ui.Dialog{TestID: "repair-anchor", Title: m.TargetMissing(), Open: func() bool { return w.missing.Get() != nil },
		OnClose: w.focusAfterProof,
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				close()
			}
		},
		Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			l := w.missing.Get()
			if l == nil {
				return nil
			}
			nodes := []core.Node{core.Text{Content: l.detail, Style: caption, MaxLines: 2}}
			if len(l.options) > 0 {
				pick := core.NewSignal(cx, "")
				nodes = append(nodes, ui.Select[string]{TestID: "anchor-target", Label: m.LinkAddress(), Placeholder: m.Outline(), Options: l.options, Value: pick.Get, OnChange: pick.Set, Searchable: len(l.options) > 8, SearchPlaceholder: m.Find()})
				nodes = append(nodes, ui.Button{Text: m.Compare(), TestID: "review-link", Disabled: func() bool { return pick.Get() == "" }, OnPress: func() {
					src, err := l.replace(pick.GetUntracked())
					if err != nil || w.value() != l.source {
						close()
						w.message(m.PreviewAgain())
						return
					}
					close()
					w.startReview(&revisionReview{label: m.EditLink(), after: src, chosen: map[int]bool{0: true}})
				}})
			}
			nodes = append(nodes, ui.Button{Text: m.PdfLinkText(), Variant: ui.ButtonSecondary, TestID: "pdf-link-text", OnPress: func() {
				if w.missing.GetUntracked() != l || w.pending || w.printing.GetUntracked() {
					return
				}
				close()
				if w.value() != l.source {
					w.message(m.PreviewAgain())
					return
				}
				allowed := maps.Clone(l.policy.asText)
				if allowed == nil {
					allowed = map[int]bool{}
				}
				allowed[l.pos] = true
				w.prepareProof(savedLayout(w.cx), linkOptions{asText: allowed})
			}})
			return core.View{Style: core.Style{Gap: 12}, Children: nodes}
		})}, Footer: []core.Node{
			ui.Button{Text: m.Cancel(), Variant: ui.ButtonSecondary, OnPress: close},
			ui.Button{Text: m.ReturnSource(), TestID: "jump-missing-link", OnPress: func() {
				l := w.missing.GetUntracked()
				close()
				if l == nil || w.value() != l.source {
					return
				}
				w.returnToSource(l.line)
			}},
		}}
}
