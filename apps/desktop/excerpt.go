package main

import (
	"crypto/sha256"
	"fmt"
	"strings"

	rich "github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

func ticks(s string, minLength int) string {
	run := 0
	for _, r := range s {
		if r == '`' {
			run++
			minLength = max(minLength, run+1)
		} else {
			run = 0
		}
	}
	return strings.Repeat("`", minLength)
}

// Work around nsgo-dev/nsgo#4251 until the pinned writer supports variable delimiters.
func writeBlock(doc, n *rich.Node) string {
	if n.Type.Name == "codeBlock" {
		body := n.TextContent()
		delim := ticks(body, 3)
		return delim + n.AttrStr("language") + "\n" + body + "\n" + delim
	}
	return strings.TrimSuffix(rich.WriteMarkdown(doc.Copy(rich.FragmentFrom(protectInline(n)))), "\n")
}

func protectInline(n *rich.Node) *rich.Node {
	if n.IsText() {
		mark := n.Type.Schema.Marks["code"]
		if mark != nil && mark.IsInSet(n.Marks) != nil && strings.Contains(n.Text, "`") {
			fence := ticks(n.Text, 1)[1:]
			pad := ""
			if strings.HasPrefix(n.Text, "`") || strings.HasSuffix(n.Text, "`") {
				pad = " "
			}
			return n.WithText(fence + pad + n.Text + pad + fence)
		}
		return n
	}
	if n.ChildCount() == 0 {
		return n
	}
	var children []*rich.Node
	for _, child := range n.Content.Content {
		children = append(children, protectInline(child))
	}
	return n.Copy(rich.FragmentFrom(children...))
}

type excerpt struct {
	title, body, path, name, note     string
	line, from, to                    int
	version, disk, sectionKey, rowKey [32]byte
	origin                            int
	archived, resolved, excluded      bool
}

func textHash(s string) [32]byte { return sha256.Sum256([]byte(s)) }

type section struct {
	title              string
	level, start, line int
	key                [32]byte
}

func sections(src string) []section {
	data := []byte(src)
	root := markdown.Parser().Parse(text.NewReader(data))
	var items []section
	offset, line := 0, 0
	for n := root.FirstChild(); n != nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok && h.Pos() >= 0 {
			start := strings.LastIndexByte(src[:h.Pos()], '\n') + 1
			line += strings.Count(src[offset:start], "\n")
			items = append(items, section{title: string(h.Text(data)), level: h.Level, start: start, line: line})
			offset = start
		}
	}
	return items
}

// A section can be offered for review only when its full heading path
// is unique in both versions. Never use a line number as an identity.
func sectionIndex(src string) []section {
	items := sections(src)
	var parents [7][32]byte
	seen := map[[32]byte]int{}
	for i, h := range items {
		clear(parents[h.level:])
		level := h.level - 1
		for level > 0 && parents[level] == [32]byte{} {
			level--
		}
		key := textHash(fmt.Sprintf("%x:%d:%s", parents[level], h.level, h.title))
		parents[h.level] = key
		if j, ok := seen[key]; ok {
			items[j].key = [32]byte{}
		} else if strings.TrimSpace(h.title) != "" {
			items[i].key = key
			seen[key] = i
		}
	}
	return items
}

// A section includes descendants up to the next heading of equal or higher rank.
func sectionAt(src string, line int) (current section, body string) {
	return sectionFrom(src, sections(src), line)
}

func sectionFrom(src string, items []section, line int) (current section, body string) {
	end := len(src)
	for _, h := range items {
		if h.line <= line {
			current = h
		} else if current.level == 0 || h.level <= current.level {
			end = h.start
			break
		}
	}
	return current, strings.Trim(src[current.start:end], "\n")
}

// Only add context present in Markdown headings. Never derive it from a
// filename or pick a side of a selection spanning different sections.
func headingTrail(items []section, first, last int, includesHeading bool) string {
	var parents [7]string
	for _, h := range items {
		if h.line > last {
			break
		}
		if h.line > first {
			return ""
		}
		clear(parents[h.level:])
		// A raw HTML node can contain comments invisible to the reader.
		if (!includesHeading || h.line != first) && !strings.Contains(h.title, "<") {
			parents[h.level] = strings.Join(strings.Fields(h.title), " ")
		}
	}
	var trail []string
	for _, title := range parents {
		if title != "" {
			trail = append(trail, title)
		}
	}
	return strings.Join(trail, " › ")
}

func (m *manuscript) selectionMarkdown() string {
	st := m.State()
	sel := st.Selection
	p := sel.FromPos()
	if sel.Empty() {
		return ""
	}
	if pair := m.pair; pair != nil && pair.fromSource && pair.matches(st) {
		src := m.value()
		a, b := sourceByte(src, pair.source.Anchor), sourceByte(src, pair.source.Head)
		return src[min(a, b):max(a, b)]
	}
	if _, all := sel.(*rich.AllSelection); all {
		return m.value()
	}
	if p.Parent().IsTextblock() && p.SameParent(sel.ToPos()) {
		n := p.Parent().Cut(sel.From()-p.Start(p.Depth), sel.To()-p.Start(p.Depth))
		if n.Type.Name == "heading" {
			n = st.Schema.Node("paragraph", nil, n.Content.Content...)
		}
		return writeBlock(st.Doc, n)
	}
	var blocks []string
	for _, n := range sel.Content().Content.Content {
		// A partial table can silently turn data into headers. Require a row or an exact text selection.
		if n.Type.Name == "table" {
			return ""
		}
		blocks = append(blocks, writeBlock(st.Doc, n))
	}
	return strings.Join(blocks, "\n\n")
}

func (m *manuscript) currentBlock() (body, code string) {
	st := m.State()
	p := st.Selection.HeadPos()
	if p.Depth == 0 {
		return "", ""
	}
	for d := p.Depth; d >= 1; d-- {
		n := p.Node(d)
		switch n.Type.Name {
		case "table":
			i := p.Index(d)
			if i < 1 || i >= n.ChildCount() {
				return "", ""
			}
			if raw, ok := m.blocks[n]; ok {
				lines := strings.Split(raw, "\n")
				if len(lines) == n.ChildCount()+1 {
					return strings.Join([]string{lines[0], lines[1], lines[i+1]}, "\n"), ""
				}
			}
			t := n.Copy(rich.FragmentFrom(n.Child(0), n.Child(i)))
			return writeBlock(st.Doc, t), ""
		case "codeBlock":
			return writeBlock(st.Doc, n), n.TextContent()
		}
	}
	if p.Parent().IsTextblock() {
		return writeBlock(st.Doc, p.Parent()), ""
	}
	return "", ""
}

// Heading labels come from parsed text. A literal example in inline
// code must not turn into a live link or image in the outgoing copy.
var escapeTrail = strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]", "*", "\\*", "`", "\\`", "~", "\\~")

func combine(items []excerpt, headings bool) string {
	var parts []string
	for _, c := range items {
		if c.excluded {
			continue
		}
		if headings && c.title != "" {
			parts = append(parts, "## "+escapeTrail.Replace(c.title))
		}
		parts = append(parts, c.body)
		if note := strings.TrimSpace(c.note); note != "" && !c.resolved {
			parts = append(parts, "> "+strings.ReplaceAll(note, "\n", "\n> "))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "\n\n") + "\n"
}
