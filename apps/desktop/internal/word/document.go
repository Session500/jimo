package word

import (
	"strconv"
	"strings"
)

// Document contains visible body text. Blank lines separate blocks. Tables
// use one line per row and tabs between cells. Losses are sorted OOXML codes,
// never strings supplied by the file.
type Document struct {
	Text     string
	Headings []Heading
	Losses   []string
	blocks   []block
}

// Heading.Line indexes lines of Document.Text starting at zero. Level is 1–9.
type Heading struct {
	Title       string
	Level, Line int
}

type block struct {
	text  string
	level int
	rows  [][]string
	width int
}

type reader struct {
	doc          Document
	lost         losses
	styles       styleSheet
	moving       int
	fields       []bool
	instructions int
	cells        int
}

func (r *reader) readBody(body *element) error {
	var plain strings.Builder
	line := 0
	var err error
	r.content(body, func(n *element) {
		if err != nil {
			return
		}
		var b block
		switch n.word() {
		case "p":
			b = r.paragraph(n)
		case "tbl":
			b, err = r.table(n)
		default:
			return
		}
		if b.text == "" {
			return
		}
		if plain.Len() != 0 {
			plain.WriteString("\n\n")
			line += 2
		}
		if b.level != 0 {
			r.doc.Headings = append(r.doc.Headings, Heading{Title: strings.TrimSpace(b.text), Level: b.level, Line: line})
		}
		r.doc.blocks = append(r.doc.blocks, b)
		plain.WriteString(b.text)
		line += strings.Count(b.text, "\n")
	})
	r.doc.Text = plain.String()
	return err
}

// Only descend through known visible containers. In particular, never
// harvest all w:t descendants of an object, deleted span or alternate view.
func (r *reader) content(parent *element, visit func(*element)) {
	for _, n := range parent.children {
		name := n.word()
		switch name {
		case "ins", "moveTo", "hyperlink", "fldSimple", "customXml", "smartTag":
			r.lost[name] = true
			r.content(n, visit)
		case "sdt":
			r.lost[name] = true
			if c := n.child("sdtContent"); c != nil {
				r.content(c, visit)
			}
		case "dir", "bdo":
			r.content(n, visit)
		case "moveFromRangeStart":
			r.lost["moveFrom"] = true
			r.moving++
		case "moveFromRangeEnd":
			if r.moving > 0 {
				r.moving--
			}
		case "del", "moveFrom", "delText", "delInstrText", "instrText",
			"drawing", "pict", "object", "txbxContent", "altChunk", "sym", "ruby", "subDoc":
			r.lost[name] = true
		case "commentReference", "commentRangeStart", "commentRangeEnd":
			r.lost["comments"] = true
		case "footnoteReference":
			r.lost["footnotes"] = true
		case "endnoteReference":
			r.lost["endnotes"] = true
		case "pPr", "rPr", "tblPr", "trPr", "tcPr", "sectPr":
			r.noteProperties(n)
		case "bookmarkStart", "bookmarkEnd", "proofErr", "lastRenderedPageBreak", "tblGrid",
			"moveToRangeStart", "moveToRangeEnd", "permStart", "permEnd", "customXmlPr", "smartTagPr":
			// No body text.
		case "p", "tbl", "tr", "tc", "r", "t", "tab", "ptab", "br", "cr", "noBreakHyphen", "softHyphen", "fldChar":
			visit(n)
		default:
			switch n.Local {
			case "AlternateContent", "oMath", "oMathPara":
				r.lost[n.Local] = true
			default:
				r.lost["other"] = true
			}
		}
	}
}

func (r *reader) noteProperties(e *element) {
	for _, c := range e.children {
		switch c.word() {
		case "pPrChange", "rPrChange", "tblPrChange", "tcPrChange", "trPrChange", "sectPrChange",
			"numPr", "gridSpan", "vMerge", "hMerge", "cellIns", "cellDel", "cellMerge", "del", "ins":
			r.lost[c.Local] = true
		case "rPr":
			r.noteProperties(c)
		case "headerReference":
			r.lost["header"] = true
		case "footerReference":
			r.lost["footer"] = true
		}
	}
}

func (r *reader) paragraph(p *element) block {
	pr := p.child("pPr")
	s := r.styles.lookup(pr.child("pStyle"), r.styles.paragraph)
	if s.hidden || r.styles.hidden {
		r.lost["vanish"] = true
		return block{}
	}
	var text strings.Builder
	r.content(p, func(run *element) {
		if run.word() != "r" {
			return
		}
		pr := run.child("rPr")
		if vanished(pr) || r.styles.lookup(pr.child("rStyle"), r.styles.character).hidden {
			r.lost["vanish"] = true
			return
		}
		r.content(run, func(n *element) {
			if n.word() == "fldChar" {
				r.field(n.attr("fldCharType"))
				return
			}
			if r.moving != 0 || r.instructions != 0 {
				return
			}
			switch n.word() {
			case "t":
				text.Write(n.text)
			case "br", "cr":
				text.WriteByte('\n')
			case "tab", "ptab":
				text.WriteByte('\t')
			case "noBreakHyphen":
				text.WriteRune('\u2011')
			case "softHyphen":
				text.WriteRune('\u00ad')
			}
		})
	})
	value := strings.ReplaceAll(strings.ReplaceAll(text.String(), "\r\n", "\n"), "\r", "\n")
	level := outline(pr)
	if level == 0 {
		level = s.level
	}
	if level == 10 || strings.TrimSpace(value) == "" {
		level = 0
	}
	if level > 6 {
		r.lost["outlineLvl"] = true
	}
	return block{text: value, level: level}
}

// Only field results are visible. Never execute instructions or emit their
// text, including nested fields and fields spanning several paragraphs.
func (r *reader) field(kind string) {
	r.lost["fldChar"] = true
	if kind == "begin" {
		r.fields = append(r.fields, true)
		r.instructions++
		return
	}
	if last := len(r.fields) - 1; last >= 0 && (kind == "end" || kind == "separate") {
		if r.fields[last] {
			r.fields[last] = false
			r.instructions--
		}
		if kind == "end" {
			r.fields = r.fields[:last]
		}
	}
}

const maxCells = 100000

func (r *reader) table(tbl *element) (block, error) {
	if r.styles.lookup(tbl.child("tblPr").child("tblStyle"), r.styles.table).hidden {
		r.lost["vanish"] = true
		return block{}, nil
	}
	var b block
	before := r.cells
	var err error
	var lines []string
	r.content(tbl, func(tr *element) {
		if err != nil || tr.word() != "tr" {
			return
		}
		if tr.child("trPr").child("del") != nil {
			r.lost["del"] = true
			return
		}
		var row []string
		r.content(tr, func(tc *element) {
			if err != nil || tc.word() != "tc" {
				return
			}
			pr := tc.child("tcPr")
			if pr.child("cellDel") != nil {
				r.lost["cellDel"] = true
				return
			}
			span := 1
			if grid := pr.child("gridSpan"); grid != nil {
				span, err = strconv.Atoi(grid.attr("val"))
				if err != nil || span < 1 {
					err = ErrInvalid
					return
				}
			}
			// Limit both explicit cells and the rectangular GFM expansion.
			if span > 256-len(row) || span > maxCells-r.cells {
				err = ErrLimit
				return
			}
			r.cells += span
			row = append(row, r.cell(tc))
			for range span - 1 {
				row = append(row, "")
			}
		})
		if len(row) > 0 {
			b.width = max(b.width, len(row))
			b.rows = append(b.rows, row)
			lines = append(lines, strings.Join(row, "\t"))
		}
	})
	if err != nil {
		return block{}, err
	}
	r.cells = before + len(b.rows)*b.width
	if r.cells > maxCells {
		return block{}, ErrLimit
	}
	b.text = strings.Join(lines, "\n")
	return b, nil
}

func (r *reader) cell(tc *element) string {
	var parts []string
	r.content(tc, func(n *element) {
		switch n.word() {
		case "p":
			t := r.paragraph(n).text
			if t != "" {
				if len(parts) != 0 || strings.ContainsAny(t, "\n\t") {
					r.lost["tc"] = true
				}
				parts = append(parts, strings.ReplaceAll(strings.ReplaceAll(t, "\n", " "), "\t", " "))
			}
		case "tbl":
			r.lost["tbl"] = true // Nested tables have no GFM equivalent.
		}
	})
	return strings.Join(parts, " ")
}
