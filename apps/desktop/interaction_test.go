package main

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

func TestHeldSelection(t *testing.T) {
	for _, source := range []bool{false, true} {
		name := "writing"
		if source {
			name = "source"
		}
		t.Run(name, func(t *testing.T) {
			d := fixture(t, "hold.md", []byte("# Title\n\n"+strings.Repeat("Short paragraph for testing.\n\n", 60)))
			a := openFixture(t, d, "en")
			a.WaitFor("id:writing", time.Second)
			content := "id:rich-editor-content"
			if source {
				a.Key("mod+/")
				a.WaitFor("id:source", time.Second)
				content = "id:editor-text"
			}
			a.Key("mod+alt+t")
			a.Advance(400 * time.Millisecond)
			before := a.Find(content).Bounds().Origin
			a.MouseDownAt("id:"+name, core.Point{X: 80, Y: 545}, core.MouseButtonLeft)
			a.Advance(350 * time.Millisecond)
			held := a.Find(content).Bounds().Origin
			a.MouseUpAt("id:"+name, core.Point{X: 215, Y: 545}, core.MouseButtonLeft)
			if held != before {
				t.Fatalf("moved while held: %v -> %v", before, held)
			}
		})
	}
}

func TestHeldFileChange(t *testing.T) {
	for _, name := range []string{"note.md", "note.txt", "read.pdf"} {
		t.Run(name, func(t *testing.T) {
			original, next := []byte("# Title\n\nTarget line\n"), []byte("# Title\n\nTarget line\n\n<div>Added</div>\n")
			view, notice := "id:writing", "id:compare"
			if name == "note.txt" {
				view = "id:source"
			}
			if name == "read.pdf" {
				original, next = readerPDF(1), readerPDF(2)
				view, notice = "id:page-image", "id:reload-document"
			}
			d := fixture(t, name, original)
			a := openFixture(t, d, "en")
			v := a.WaitFor(view, 4*time.Second)
			before := v.Bounds()
			a.MouseDownAt("id:workspace", core.Point{X: 384, Y: 170}, core.MouseButtonLeft)
			if err := os.WriteFile(d.path, next, 0600); err != nil {
				t.Fatal(err)
			}
			advance := func() {
				for range 4 {
					a.Advance(1300 * time.Millisecond)
					time.Sleep(30 * time.Millisecond)
				}
			}
			advance()
			if a.Exists(notice) || !a.Exists(view) || a.Find(view).Bounds() != before {
				t.Fatal("file change moved or replaced a held view")
			}
			a.MouseUpAt("id:workspace", core.Point{X: 384, Y: 170}, core.MouseButtonLeft)
			advance()
			a.WaitFor(notice, 2*time.Second)
			a.Find(view)
			verifyFile(t, d.path, next)
		})
	}
}

func TestClipPreservesFocus(t *testing.T) {
	d := fixture(t, "note.md", []byte("# Day\n\nSample selection in a paragraph.\n"))
	a := openFixture(t, d, "en")
	a.Press("id:focus")
	a.WaitFor("id:exit-focus", time.Second)
	a.Key("mod+a")
	before := a.Find("id:writing").Bounds()
	for range 2 {
		a.Key("mod+shift+e")
		a.Advance(200 * time.Millisecond)
		if !a.Exists("id:exit-focus") || a.Exists("id:clip-0-source") || a.Find("id:writing").Bounds() != before {
			t.Fatal("clip changed the reading layout")
		}
	}
	a.Press("id:clips")
	a.WaitFor("id:clip-0-source", time.Second)
	if a.Exists("id:clip-1-source") {
		t.Fatal("duplicate")
	}
}
