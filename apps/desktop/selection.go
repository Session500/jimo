package main

import (
	"strings"

	"github.com/nsgo-dev/nsgo/base/editor"
	rich "github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// Both editors use UTF-16 positions. Goldmark's source segments are bytes.
func sourcePosition(src string, at int) editor.Position {
	before := src[:at]
	return editor.Position{Line: strings.Count(before, "\n"), Column: units(before[strings.LastIndexByte(before, '\n')+1:])}
}

func sourceByte(src string, p editor.Position) int {
	start := 0
	for range p.Line {
		i := strings.IndexByte(src[start:], '\n')
		if i < 0 {
			return len(src)
		}
		start += i + 1
	}
	line, _, _ := strings.Cut(src[start:], "\n")
	return start + core.UTF16Offset(line, p.Column)
}

// A span maps consecutive visible text. Delimiters, destinations, image alt
// text and rich node boundaries occupy gaps, never searchable placeholders.
type textSpan struct{ source, body, size int }

func selectionSpans(src string, doc *rich.Node) []textSpan {
	type leaf struct {
		pos   int
		value string
	}
	var leaves []leaf
	doc.Descendants(func(n *rich.Node, pos int, _ *rich.Node, _ int) bool {
		if n.IsText() {
			leaves = append(leaves, leaf{pos, n.Text})
		}
		return true
	})
	var spans []textSpan
	offset, sourceUnits := 0, 0
	valid := true
	// Marks may split one text node in either representation. Consume both
	// streams in order and require equality, even for repeated link labels.
	add := func(start int, value string) {
		if !valid || start < offset || start+len(value) > len(src) {
			valid = false
			return
		}
		sourceUnits += units(src[offset:start])
		if src[start:start+len(value)] != value && !(value == " " && src[start] == '\n') {
			valid = false
			return
		}
		offset = start + len(value)
		for value != "" {
			if len(leaves) == 0 {
				valid = false
				return
			}
			l := &leaves[0]
			n := min(len(value), len(l.value))
			if l.value[:n] != value[:n] {
				valid = false
				return
			}
			width := units(value[:n])
			spans = append(spans, textSpan{sourceUnits, l.pos, width})
			sourceUnits += width
			l.pos += width
			l.value = l.value[n:]
			value = value[n:]
			if l.value == "" {
				leaves = leaves[1:]
			}
		}
	}
	data := []byte(src)
	root := markdown.Parser().Parse(text.NewReader(data))
	ast.Walk(root, func(node ast.Node, enter bool) (ast.WalkStatus, error) {
		if !valid {
			return ast.WalkStop, nil
		}
		if !enter {
			return ast.WalkContinue, nil
		}
		switch n := node.(type) {
		case *ast.Image:
			return ast.WalkSkipChildren, nil
		case *ast.Text:
			add(n.Segment.Start, string(n.Value(data)))
			if n.SoftLineBreak() && n.Parent().Kind() != ast.KindCodeSpan && valid {
				if i := strings.IndexByte(src[offset:], '\n'); i >= 0 {
					add(offset+i, " ")
				} else {
					valid = false
				}
			}
		case *ast.AutoLink:
			at, label := n.Pos(), string(n.Label(data))
			if at < 0 || at >= len(src) {
				valid = false
				break
			}
			if !strings.HasPrefix(src[at:], label) {
				at++
			}
			if strings.HasPrefix(src[at:], label) {
				add(at, label)
			} else {
				valid = false
			}
		case *ast.CodeBlock, *ast.FencedCodeBlock:
			lines := n.Lines()
			for i := range lines.Len() {
				line := lines.At(i)
				value := string(line.Value(data))
				if i == lines.Len()-1 {
					value = strings.TrimSuffix(value, "\n")
				}
				add(line.Start, value)
			}
		}
		return ast.WalkContinue, nil
	})
	if !valid || len(leaves) > 0 {
		return nil
	}
	return spans
}

// Intersect both endpoints with visible text, taking the inside edge of
// adjacent spans. Never turn a syntax-only range into a collapsed caret.
func translateSelection(spans []textSpan, anchor, head int, fromSource bool) (int, int, bool) {
	lo, hi := min(anchor, head), max(anchor, head)
	first, last := -1, -1
	for _, s := range spans {
		a, b := s.body, s.source
		if fromSource {
			a, b = b, a
		}
		if lo == hi && a <= lo && lo <= a+s.size {
			p := b + lo - a
			return p, p, true
		}
		if a >= hi {
			break
		}
		if a+s.size <= lo {
			continue
		}
		if first < 0 {
			first = b + max(0, lo-a)
		}
		last = b + min(hi-a, s.size)
	}
	if first < 0 || first >= last {
		return 0, 0, false
	}
	if anchor > head {
		return last, first, true
	}
	return first, last, true
}

// Keep the original boundaries only while this manuscript, its document
// and the selected text are unchanged. A source edit detaches the manuscript.
type modeSelection struct {
	body       rich.Selection
	source     editor.Selection
	fromSource bool
}

func (p *modeSelection) matches(st *rich.State) bool {
	return st.Doc == p.body.HeadPos().Doc() && p.body.Eq(st.Selection)
}

func (m *manuscript) sourceSelection() (editor.Selection, bool) {
	st := m.State()
	sel := st.Selection
	if m.pair != nil && m.pair.matches(st) {
		return m.pair.source, true
	}
	src := m.value()
	at := func(i int) editor.Position { return sourcePosition(src, core.UTF16Offset(src, i)) }
	switch sel.(type) {
	case *rich.AllSelection:
		return editor.Selection{Head: sourcePosition(src, len(src))}, true
	case *rich.NodeSelection:
		// An image or rule may be the only selectable object in the file.
		lines := m.lines()
		i := sel.FromPos().Index(0)
		if sel.FromPos().Depth == 0 && i < len(lines) {
			start := sourceByte(src, editor.Position{Line: lines[i]})
			end := len(src)
			if i+1 < len(lines) {
				end = sourceByte(src, editor.Position{Line: lines[i+1]})
			}
			if start < end {
				end = start + len(strings.TrimRight(src[start:end], "\n"))
				return editor.Selection{Anchor: sourcePosition(src, start), Head: sourcePosition(src, end)}, end > start
			}
		}
	case *rich.TextSelection:
		if !sel.Empty() {
			// Crossing just one edge of a link or a mark would leave a
			// dangling delimiter if the user typed over the source range.
			left, right := sel.FromPos().NodeAfter(), sel.ToPos().NodeBefore()
			if left != nil && right != nil && !left.SameMarkup(right) {
				return editor.Selection{}, false
			}
		}
		a, b, ok := translateSelection(selectionSpans(src, st.Doc), sel.Anchor(), sel.Head(), false)
		if ok {
			return editor.Selection{Anchor: at(a), Head: at(b)}, true
		}
	}
	p := editor.Position{Line: m.sourceLine()}
	return editor.Selection{Anchor: p, Head: p}, sel.Empty()
}

func (m *manuscript) restoreSelection(sel editor.Selection) bool {
	st := m.State()
	if m.pair != nil && m.pair.source == sel && m.pair.matches(st) {
		return true
	}
	src := m.value()
	a, b := sourceByte(src, sel.Anchor), sourceByte(src, sel.Head)
	var target rich.Selection
	if a == 0 && b == len(src) && a != b {
		target = rich.NewAllSelection(st.Doc)
	} else {
		anchor, head, ok := translateSelection(selectionSpans(src, st.Doc), units(src[:a]), units(src[:b]), true)
		if ok {
			target = rich.TextSelectionAt(st.Doc, anchor, head)
			if target.Anchor() != anchor || target.Head() != head {
				return false
			}
		} else if a == b {
			target = m.selectionAtLine(sel.Head.Line)
		}
	}
	if target == nil || a != b && target.Empty() {
		return false
	}
	if !target.Eq(st.Selection) {
		m.Dispatch(st.Tr().SetSelection(target).ScrollIntoView())
	}
	m.pair = nil
	// An image-only document has no valid text caret. Keep the node
	// selection usable instead of caching a collapsed source range for it.
	if target.Empty() == (a == b) {
		m.pair = &modeSelection{body: target, source: sel, fromSource: true}
	}
	return true
}
