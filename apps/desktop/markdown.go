package main

import (
	"jimo/apps/desktop/locales"

	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"

	rich "github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithParserOptions(parser.WithInlineParsers(util.Prioritized(mathParser{}, 150))))

type manuscript struct {
	*rich.Session
	pair                   *modeSelection
	base                   *rich.Node
	source                 string
	blocks                 map[*rich.Node]string
	gaps                   []string
	cached                 *rich.Node
	serialized             string
	baseLines, editedLines []int
}

var sourceOnly = issue(locales.Messages.SourceOnly)

func parse(source string, open func(string), extra ...rich.Extension) (*manuscript, error) {
	data := []byte(source)
	ctx := parser.NewContext()
	root := markdown.Parser().Parse(text.NewReader(data), parser.WithContext(ctx))
	var starts []int
	// Keep raw HTML and reference definitions in the source editor.
	if strings.HasPrefix(source, "---\n") && strings.Contains(source[4:], "\n---") {
		return nil, sourceOnly
	}
	err := ast.Walk(root, func(n ast.Node, enter bool) (ast.WalkStatus, error) {
		if !enter {
			return ast.WalkContinue, nil
		}
		if n.Kind() == formulaKind || n.Kind() == ast.KindHTMLBlock || n.Kind() == ast.KindRawHTML {
			return ast.WalkStop, sourceOnly
		}
		if n.Parent() == root {
			pos := n.Pos()
			// A GFM table can share its paragraph's start. The header owns the first table line.
			if _, ok := n.(*east.Table); ok && n.FirstChild() != nil {
				pos = n.FirstChild().Pos()
			}
			if pos < 0 || pos > len(data) {
				return ast.WalkContinue, nil
			}
			starts = append(starts, strings.LastIndexByte(source[:pos], '\n')+1)
		}
		return ast.WalkContinue, nil
	})
	if err != nil {
		return nil, err
	}
	if len(ctx.References()) != 0 {
		return nil, sourceOnly
	}
	exts := rich.StarterKit(rich.StarterOptions{NoTypography: true, Link: rich.LinkOptions{Open: open}})
	exts = append(exts, rich.Extension{Name: "inlineMarkdown", Rules: inlineRules}, rich.Extension{Name: "codeHighlight", Plugins: codeHighlight})
	for i, e := range exts {
		// Reserve Mod-Shift-S for Save As.
		if e.Name == "strike" {
			exts[i].Keys = nil
		}
	}
	// Exclude commands whose formatting Markdown cannot store.
	exts = slices.DeleteFunc(exts, func(e rich.Extension) bool {
		switch e.Name {
		case "underline", "highlight", "subscript", "superscript", "textAlign":
			return true
		}
		return false
	})
	exts = append(exts, rich.TableKit(rich.TableOptions{}), rich.Extension{Name: "inlineImage", Nodes: []rich.NodeSpec{{Name: "inlineImage", Inline: true, Group: "inline", Atom: true, Attrs: []rich.AttrSpec{{Name: "src"}, {Name: "alt", HasDefault: true}, {Name: "title", HasDefault: true}}}}})
	s, err := rich.NewSession(rich.SessionConfig{Extensions: append(exts, extra...), Markdown: source})
	if err != nil {
		return nil, err
	}
	m := &manuscript{Session: s, base: s.State().Doc, source: source, blocks: map[*rich.Node]string{}}
	// Only pair blocks when source positions and the editor's top-level nodes agree.
	if len(starts) == m.base.ChildCount() {
		starts = append(starts, len(source))
		m.gaps = []string{source[:starts[0]]}
		line := 0
		for i, n := range m.base.Content.Content {
			if starts[i] >= starts[i+1] {
				clear(m.blocks)
				m.baseLines = nil
				m.gaps = nil
				break
			}
			if i == 0 {
				line = strings.Count(source[:starts[i]], "\n")
			}
			m.baseLines = append(m.baseLines, line)
			line += strings.Count(source[starts[i]:starts[i+1]], "\n")
			block := source[starts[i]:starts[i+1]]
			m.blocks[n] = strings.TrimRight(block, "\n")
			m.gaps = append(m.gaps, block[len(m.blocks[n]):])
		}
	}
	return m, nil
}

func (m *manuscript) value() string {
	doc := m.State().Doc
	if doc.Eq(m.base) {
		return m.source
	}
	if m.cached == doc {
		return m.serialized
	}
	var b strings.Builder
	m.editedLines = m.editedLines[:0]
	line := 0
	// StarterKit adds an empty paragraph for the caret on the first
	// transaction, including selection changes. Keep the original gaps
	// until new text actually occupies that trailing paragraph.
	count := m.base.ChildCount()
	nodes := doc.Content.Content
	extra := count > 0 && len(nodes) == count+1 && m.base.LastChild().Type.Name != "paragraph" && doc.LastChild().Type.Name == "paragraph"
	if extra && doc.LastChild().Content.Size == 0 {
		nodes = nodes[:count]
		if slices.EqualFunc(nodes, m.base.Content.Content, (*rich.Node).Eq) {
			m.editedLines = append(m.editedLines, m.baseLines...)
			m.cached, m.serialized = doc, m.source
			return m.source
		}
	}
	keepGaps := len(m.gaps) == count+1 && (len(nodes) == count || extra)
	if keepGaps {
		for i, n := range nodes[:count] {
			if n.Type != m.base.Child(i).Type {
				keepGaps = false
				break
			}
		}
	}
	for i, n := range nodes {
		if keepGaps {
			gap := m.gaps[i]
			if i == count && len(gap) < 2 {
				gap = "\n\n"
			}
			b.WriteString(gap)
			line += strings.Count(gap, "\n")
		} else if i > 0 {
			b.WriteString("\n\n")
			line += 2
		}
		m.editedLines = append(m.editedLines, line)
		raw, ok := m.blocks[n]
		if !ok && i < m.base.ChildCount() && n.Eq(m.base.Child(i)) {
			raw, ok = m.blocks[m.base.Child(i)]
		}
		if !ok {
			raw = writeBlock(doc, n)
		}
		b.WriteString(raw)
		line += strings.Count(raw, "\n")
	}
	result := strings.TrimRight(b.String(), "\n")
	if keepGaps && len(nodes) == count {
		result += m.gaps[count]
	} else if result != "" && (m.source == "" || strings.HasSuffix(m.source, "\n")) {
		result += "\n"
	}
	m.cached, m.serialized = doc, result
	return result
}

func (m *manuscript) lines() []int {
	if m.State().Doc.Eq(m.base) {
		return m.baseLines
	}
	m.value()
	return m.editedLines
}

func (m *manuscript) sourceLine() int {
	lines := m.lines()
	i := m.State().Selection.HeadPos().Index(0)
	if i >= len(lines) {
		if len(lines) > 0 {
			return strings.Count(m.value(), "\n")
		}
		return 0
	}
	return lines[i]
}

func (m *manuscript) selectionAtLine(line int) rich.Selection {
	doc := m.State().Doc
	lines := m.lines()
	i, _ := slices.BinarySearch(lines, line+1)
	pos := 0
	for _, n := range doc.Content.Content[:max(0, i-1)] {
		pos += n.NodeSize()
	}
	if i > 0 {
		table := doc.Child(i - 1)
		// The source has one more line than the table has rows (the delimiter).
		if row := line - lines[i-1] - 1; table.Type.Name == "table" && row > 0 && row < table.ChildCount() {
			pos++
			for _, n := range table.Content.Content[:row] {
				pos += n.NodeSize()
			}
		}
	}
	return rich.SelectionFindFrom(doc.Resolve(pos), 1, false)
}

func (m *manuscript) moveToLine(line int) {
	st := m.State()
	sel := m.selectionAtLine(line)
	if sel != nil && !sel.Eq(st.Selection) {
		m.Dispatch(st.Tr().SetSelection(sel).ScrollIntoView())
	}
}

// CJK text has no space before an inline delimiter. Keep the existing input-rule undo behavior.
func inlineRules(s *rich.Schema) []rich.InputRule {
	const prefix = `([\p{Han}\p{Hiragana}\p{Katakana}\p{Hangul}，。！？：；、（「『])`
	return []rich.InputRule{
		rich.MarkInputRule(regexp.MustCompile(prefix+`\*\*([^*\n]+)\*\*$`), s.Marks["bold"], nil),
		rich.MarkInputRule(regexp.MustCompile(prefix+`\*([^*\n]+)\*$`), s.Marks["italic"], nil),
		rich.MarkInputRule(regexp.MustCompile(prefix+`~~([^~\n]+)~~$`), s.Marks["strike"], nil),
		rich.MarkInputRule(regexp.MustCompile(prefix+"`([^`\\n]+)`$"), s.Marks["code"], nil),
		{Match: regexp.MustCompile(`!?\[[^\[\]\n]*\]\([^\s()]+\)$`), Handler: func(st *rich.State, match []string, start, end int) *rich.Transaction {
			doc, err := rich.ParseMarkdown(st.Schema, match[0])
			if err != nil || doc.ChildCount() != 1 {
				return nil
			}
			block := doc.FirstChild()
			if block.Type.Name == "image" {
				return st.Tr().ReplaceRangeWith(start, end, block)
			}
			if !block.RangeHasMark(0, block.Content.Size, s.Marks["link"]) {
				return nil
			}
			return st.Tr().ReplaceWith(start, end, block.Content.Content...).RemoveStoredMark(s.Marks["link"])
		}},
	}
}

type heading struct {
	title      string
	level, pos int
}

func outline(doc *rich.Node) []heading {
	var items []heading
	doc.Descendants(func(n *rich.Node, pos int, _ *rich.Node, _ int) bool {
		if n.Type.Name == "heading" {
			label := strings.TrimSpace(n.TextContent())
			if label == "" {
				label = "—"
			}
			items = append(items, heading{label, int(n.AttrNum("level")), pos + 1})
		}
		return !n.IsTextblock()
	})
	return items
}

func (m *manuscript) selectRange(from, to int) {
	st := m.State()
	m.Dispatch(st.Tr().SetSelection(rich.TextSelectionAt(st.Doc, from, to)).ScrollIntoView())
}

type match struct{ start, end int }

func units(s string) int {
	size := 0
	for _, r := range s {
		size += utf16.RuneLen(r)
	}
	return size
}

// Search contiguous text across marks without crossing an image or block boundary.
func matches(doc *rich.Node, query string) []match {
	if query == "" {
		return nil
	}
	re, err := regexp.Compile("(?i)" + regexp.QuoteMeta(query))
	if err != nil {
		return nil
	}
	var hits []match
	var run strings.Builder
	start := 0
	flush := func() {
		v := run.String()
		prev, offset := 0, start
		for _, pair := range re.FindAllStringIndex(v, -1) {
			offset += units(v[prev:pair[0]])
			end := offset + units(v[pair[0]:pair[1]])
			hits = append(hits, match{offset, end})
			prev, offset = pair[1], end
		}
		run.Reset()
	}
	doc.Descendants(func(n *rich.Node, pos int, _ *rich.Node, _ int) bool {
		if !n.IsText() {
			flush()
			return true
		}
		if run.Len() == 0 {
			start = pos
		}
		run.WriteString(n.Text)
		return false
	})
	flush()
	return hits
}

func characterCount(s string) int {
	n := 0
	for _, r := range s {
		if !unicode.IsSpace(r) {
			n++
		}
	}
	return n
}
