package word

import (
	"strconv"
	"strings"
)

type style struct {
	base   string
	level  int
	hidden bool
}

type styleSheet struct {
	byID                        map[string]style
	paragraph, character, table string
	hidden                      bool
}

func enabled(v string) bool {
	switch strings.ToLower(v) {
	case "false", "off", "0":
		return false
	}
	return true
}

func vanished(pr *element) bool {
	if pr != nil {
		for _, c := range pr.children {
			switch c.word() {
			case "vanish", "webHidden", "specVanish":
				if enabled(c.attr("val")) {
					return true
				}
			}
		}
	}
	return false
}

// A Word outline level is zero-based. 9 explicitly means body text,
// overriding a heading inherited through basedOn.
func outline(pr *element) int {
	n, err := strconv.Atoi(pr.child("outlineLvl").attr("val"))
	if err == nil && n >= 0 && n <= 9 {
		return n + 1
	}
	return 0
}

func headingLevel(name string) int {
	name = strings.ToLower(strings.ReplaceAll(name, " ", ""))
	for _, prefix := range []string{"heading", "标题", "標題"} {
		if level, ok := strings.CutPrefix(name, prefix); ok && len(level) == 1 && level[0] >= '1' && level[0] <= '9' {
			return int(level[0] - '0')
		}
	}
	return 0
}

func readStyles(root *element) (styleSheet, error) {
	ss := styleSheet{byID: map[string]style{}}
	if root.word() != "styles" {
		return ss, ErrInvalid
	}
	ss.hidden = vanished(root.child("docDefaults").child("rPrDefault").child("rPr"))
	for _, e := range root.children {
		if e.word() != "style" {
			continue
		}
		id := e.attr("styleId")
		if _, duplicate := ss.byID[id]; id == "" || duplicate {
			return ss, ErrInvalid
		}
		if v := e.attr("default"); v != "" && enabled(v) {
			switch e.attr("type") {
			case "paragraph":
				ss.paragraph = id
			case "character":
				ss.character = id
			case "table":
				ss.table = id
			}
		}
		s := style{
			base:   e.child("basedOn").attr("val"),
			level:  outline(e.child("pPr")),
			hidden: vanished(e.child("rPr")),
		}
		if s.level == 0 {
			s.level = headingLevel(e.child("name").attr("val"))
		}
		if s.level == 0 {
			s.level = headingLevel(id)
		}
		// A conditional hidden style may apply to only some cells.
		// Suppress the whole affected table rather than expose those cells.
		for _, c := range e.children {
			if c.word() == "tblStylePr" && vanished(c.child("rPr")) {
				s.hidden = true
			}
		}
		ss.byID[id] = s
	}
	// Resolve once, not for every run. Conservative redaction deliberately
	// does not try to reverse Word's style toggle semantics.
	resolved := make(map[string]style, len(ss.byID))
	for id, s := range ss.byID {
		for depth := 0; s.base != ""; depth++ {
			if depth >= maxDepth || s.base == id {
				return ss, ErrInvalid
			}
			parent := ss.byID[s.base]
			if s.level == 0 {
				s.level = parent.level
			}
			s.hidden = s.hidden || parent.hidden
			s.base = parent.base
		}
		resolved[id] = s
	}
	ss.byID = resolved
	return ss, nil
}

func (ss styleSheet) lookup(ref *element, fallback string) style {
	id := ref.attr("val")
	if id == "" {
		id = fallback
	}
	if s, ok := ss.byID[id]; ok {
		return s
	}
	return style{level: headingLevel(id)}
}
