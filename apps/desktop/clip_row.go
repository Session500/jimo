package main

import (
	"fmt"
	"strings"

	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// Only top-level GFM rows have a one-to-one correspondence between an
// editor row and a source line. Never use visual order to match revisions.
type clipRow struct {
	line         int
	header, data string
	table, key   [32]byte
}

// Share the header until the user chooses a row.
func (r clipRow) markdown() string { return r.header + "\n" + r.data }

func tableRows(src string, headings []section) []clipRow {
	data := []byte(src)
	root := markdown.Parser().Parse(text.NewReader(data))
	lines := strings.Split(src, "\n")
	var rows []clipRow
	count := make(map[[32]byte]int)
	var parent section
	offset, line, next := 0, 0, 0
	for n := root.FirstChild(); n != nil; n = n.NextSibling() {
		t, ok := n.(*east.Table)
		if !ok || t.FirstChild() == nil {
			continue
		}
		pos := t.FirstChild().Pos()
		if pos < offset || pos > len(src) {
			continue
		}
		line += strings.Count(src[offset:pos], "\n")
		offset = pos
		if line+t.ChildCount() >= len(lines) {
			continue
		}
		for next < len(headings) && headings[next].line <= line {
			parent = headings[next]
			next++
		}
		header := lines[line] + "\n" + lines[line+1]
		table := textHash(fmt.Sprintf("table:%x:%s", parent.key, header))
		count[table]++
		i := line + 2
		for r := t.FirstChild().NextSibling(); r != nil; r = r.NextSibling() {
			item := clipRow{line: i, header: header, data: lines[i], table: table}
			if cell := r.FirstChild(); cell != nil && (parent.level == 0 || parent.key != [32]byte{}) {
				label := strings.TrimSpace(string(cell.Text(data)))
				if label != "" {
					item.key = textHash(fmt.Sprintf("row:%x:%s", table, label))
					count[item.key]++
				}
			}
			rows = append(rows, item)
			i++
		}
	}
	for i, r := range rows {
		if count[r.table] != 1 || count[r.key] != 1 {
			rows[i].key = [32]byte{}
		}
	}
	return rows
}

// The table menu chooses a whole row even when the caret has selected a
// single cell's text. The generic Add Clip action keeps that selection.
func (m *manuscript) dataRow() (int, bool) {
	s := m.State().Selection
	a, b := s.FromPos(), s.ToPos()
	if a.Depth < 2 || b.Depth < 2 || a.Node(1).Type.Name != "table" || a.Node(1) != b.Node(1) || a.Index(1) != b.Index(1) || a.Index(1) == 0 {
		return 0, false
	}
	lines := m.lines()
	if a.Index(0) >= len(lines) {
		return 0, false
	}
	return lines[a.Index(0)] + 1 + a.Index(1), true
}
