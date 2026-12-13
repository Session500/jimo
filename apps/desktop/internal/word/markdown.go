package word

import "strings"

// Markdown builds an unbound copy from the same visible content as Text.
// Only outline levels, paragraph boundaries and table structure contribute
// Markdown syntax. Locations and relationship targets never enter the copy.
func (d *Document) Markdown() string {
	var b strings.Builder
	for i, part := range d.blocks {
		if i != 0 {
			b.WriteString("\n\n")
		}
		if part.width > 0 {
			part.writeTable(&b)
			continue
		}
		if part.level > 0 {
			b.WriteString(strings.Repeat("#", min(6, part.level)))
			b.WriteByte(' ')
			literal(&b, strings.ReplaceAll(part.text, "\n", " "))
			continue
		}
		first := true
		for line := range strings.SplitSeq(part.text, "\n") {
			if !first {
				b.WriteString("  \n")
			}
			literal(&b, line)
			first = false
		}
	}
	if b.Len() > 0 {
		b.WriteByte('\n')
	}
	return b.String()
}

func (part block) writeTable(b *strings.Builder) {
	for i, row := range part.rows {
		if i != 0 {
			b.WriteByte('\n')
		}
		b.WriteByte('|')
		for j := range part.width {
			b.WriteByte(' ')
			if j < len(row) {
				literal(b, row[j])
			}
			b.WriteString(" |")
		}
		if i == 0 {
			b.WriteString("\n|")
			for range part.width {
				b.WriteString(" --- |")
			}
		}
	}
}

// Escape inline constructs and GFM autolinks, plus line-initial markers
// which would turn literal text into lists, quotes or fenced blocks.
func literal(b *strings.Builder, s string) {
	s = strings.Trim(s, " \t")
	digits := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '\\', '*', '_', '[', ']', '!', '$', '#', '~', '`', '|', '<', '>', '&', '@':
			b.WriteByte('\\')
		case '+', '-', '=':
			if i == 0 {
				b.WriteByte('\\')
			}
		case '.', ')':
			if digits && i > 0 || c == '.' && i >= 3 && strings.EqualFold(s[i-3:i], "www") {
				b.WriteByte('\\')
			}
		case ':':
			if strings.HasPrefix(s[i:], "://") {
				b.WriteByte('\\')
			}
		}
		digits = digits && c >= '0' && c <= '9'
		b.WriteByte(c)
	}
}
