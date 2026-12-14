package pages

import (
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Selection keeps the exact page occurrence. Boxes are normalized to the
// rendered crop, after rotation, so the same selection works at any zoom.
type Selection struct {
	Page, Start, End int
	Text             string
	Boxes            []Box
}
type Box struct{ X, Y, Width, Height float64 }

type pick struct {
	from, to   *Point
	start, end int
}

// Apply the same resource limits to one page and a multi-page gesture.
const (
	MaxSelectionBoxes = 8192
	MaxSelectionBytes = 8 << 20
)

func (s *Selection) add(a, b Point) {
	x, y := max(0, min(a.X, b.X)), max(0, min(a.Y, b.Y))
	w, h := min(1, max(a.X, b.X))-x, min(1, max(a.Y, b.Y))-y
	if w > 0 && h > 0 {
		s.Boxes = append(s.Boxes, Box{x, y, w, h})
	}
}

func units(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

func (p *pick) offsets(text string) (int, int, error) {
	if p.start < 0 || p.end <= p.start || p.end > len(text) || !utf8.RuneStart(text[p.start]) || p.end < len(text) && !utf8.RuneStart(text[p.end]) {
		return 0, 0, ErrPage
	}
	start := units(text[:p.start])
	return start, start + units(text[p.start:p.end]), nil
}

// Native ranges count UTF-16 units. Reject a split surrogate instead of
// silently attributing a quote to a neighboring character.
func fragment(text string, start, end int) (Selection, error) {
	if start < 0 || end <= start {
		return Selection{}, ErrPage
	}
	first, n := -1, 0
	for offset, r := range text {
		if n == start {
			first = offset
		}
		if n >= end {
			text = text[:offset]
			break
		}
		n += utf16.RuneLen(r)
	}
	if first < 0 || n != end {
		return Selection{}, ErrPage
	}
	return Selection{Start: first, End: len(text), Text: strings.Clone(text[first:])}, nil
}
