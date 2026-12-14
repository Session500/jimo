package pages

import (
	"errors"
	"strings"
	"testing"
)

func TestSelectionOffsets(t *testing.T) {
	s, err := fragment("中🖋字中", 3, 5)
	if err != nil || s.Start != 7 || s.Text != "字中" {
		t.Fatal(s, err)
	}
	if _, err := fragment("中🖋字中", 2, 4); !errors.Is(err, ErrPage) {
		t.Fatal("split surrogate", err)
	}
}

func TestSelectionGeometry(t *testing.T) {
	d := openSample(t)
	for i, pair := range [][2]Point{{{.09, .21}, {.39, .21}}, {{.79, .09}, {.79, .39}}, {{.91, .79}, {.61, .79}}, {{.21, .91}, {.21, .61}}} {
		text, _ := d.Text(i)
		for _, reverse := range []bool{true, false} {
			a, b := pair[0], pair[1]
			if reverse {
				a, b = b, a
			}
			s, err := d.Drag(i, &a, &b)
			if err != nil || strings.TrimSpace(s.Text) != "Alpha" || text[s.Start:s.End] != s.Text || len(s.Boxes) != 1 {
				t.Fatalf("page %d reverse %t %+v %v", i, reverse, s, err)
			}
			box := s.Boxes[0]
			x, y := (a.X+b.X)/2, (a.Y+b.Y)/2
			if x < box.X || x > box.X+box.Width || y < box.Y || y > box.Y+box.Height {
				t.Fatalf("page %d missed %v %v %+v", i, x, y, box)
			}
			again, err := d.Range(i, s.Start, s.End)
			if err != nil || len(again.Boxes) != 1 || again.Boxes[0] != box {
				t.Fatalf("range %d %+v %v", i, again, err)
			}
		}
		s, err := d.Range(i, 0, len(text))
		if err != nil || s.Text != text || len(s.Boxes) < 2 {
			t.Errorf("multiline %q %+v %v", text, s, err)
		}
	}
	a, b := Point{.09, .21}, Point{.39, .21}
	for _, ends := range [][2]*Point{{&a, nil}, {nil, &b}, {nil, nil}} {
		s, err := d.Drag(0, ends[0], ends[1])
		if err != nil || !strings.Contains(s.Text, "Alpha") {
			t.Errorf("partial page %+v %v", s, err)
		}
	}
	if _, err := d.Range(0, 0, 1<<24); !errors.Is(err, ErrPage) {
		t.Fatal(err)
	}
}

func TestSameTextAtDifferentPositions(t *testing.T) {
	// Preserve stream lengths and xref offsets.
	data := strings.Replace(string(sample()), "(Bravo)", "(Alpha)", 1)
	d, err := Open([]byte(data), "")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	text, err := d.Text(0)
	if err != nil || strings.Count(text, "Alpha") != 2 {
		t.Fatalf("text %q: %v", text, err)
	}
	for _, y := range []float64{.21, .58} {
		part, err := d.Drag(0, &Point{.09, y}, &Point{.39, y})
		if err != nil || strings.TrimSpace(part.Text) != "Alpha" || len(part.Boxes) != 1 {
			t.Fatalf("y=%f %+v %v", y, part, err)
		}
		want := strings.Index(text, "Alpha")
		if y > .5 {
			want = strings.LastIndex(text, "Alpha")
		}
		found, err := d.Range(0, want, want+5)
		if part.Start != want || err != nil || len(found.Boxes) != 1 || found.Boxes[0] != part.Boxes[0] {
			t.Fatalf("want offset %d, got %+v, range %+v %v", want, part, found, err)
		}
	}
	d.canCopy = false
	if _, err := d.Drag(0, nil, nil); !errors.Is(err, ErrCopyDenied) {
		t.Fatal(err)
	}
	if _, err := d.Range(0, 0, 5); !errors.Is(err, ErrCopyDenied) {
		t.Fatal(err)
	}
}
