package main

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPDFDragWindow(t *testing.T) {
	d := fixture(t, "drag.pdf", readerPDF(3))
	a := openFixture(t, d, "en")
	page := a.WaitFor("id:page-image", 5*time.Second)
	before, id := page.Bounds(), page.ID
	a.MouseDownAt("id:page-image", core.Point{X: 72, Y: 118}, core.MouseButtonLeft)
	a.HoverAt("id:page-image", core.Point{X: 197, Y: 118})
	a.WaitFor("id:page-highlight-0", 2*time.Second)
	captureFormat(t, a, "held")
	a.MouseUpAt("id:page-image", core.Point{X: 207, Y: 118}, core.MouseButtonLeft)
	a.Advance(300 * time.Millisecond)
	a.WaitFor("id:page-highlight-0", time.Second)
	if v := a.Find("id:page-image"); v.ID != id || v.Bounds() != before || a.Exists("id:page-source") {
		t.Fatal("drag replaced or moved the page")
	}
	captureFormat(t, a, "selected")
	if nsgotest.Target() == "" {
		a.Key("mod+c")
		if !strings.HasPrefix(a.Clipboard, "Read") {
			t.Fatalf("copy %q", a.Clipboard)
		}
	}
	a.Key("mod+shift+e")
	if a.Exists("id:clip-0-source") {
		t.Fatal("clip opened sidebar")
	}
	a.Press("id:clips")
	a.WaitFor("id:clip-0-source", time.Second)
	a.Press("id:page-next")
	a.WaitFor("id:page-image", 5*time.Second)
	a.Press("id:clip-0-source")
	a.WaitFor("id:page-highlight-0", 5*time.Second)
	if a.Exists("id:page-source") {
		t.Fatal("clip left page")
	}
	verifyFile(t, d.path, d.disk)
}

func TestPDFDuplicate(t *testing.T) {
	d := fixture(t, "repeat.pdf", []byte(strings.Replace(string(readerPDF(1)), "Reading page 1.", "Read Read end..", 1)))
	a := openFixture(t, d, "zh-Hans")
	a.WaitFor("id:page-image", 5*time.Second)
	for _, x := range []core.Points{70, 177} {
		a.MouseDownAt("id:page-image", core.Point{X: x, Y: 118}, core.MouseButtonLeft)
		a.MouseUpAt("id:page-image", core.Point{X: x + 91, Y: 118}, core.MouseButtonLeft)
		a.WaitFor("id:page-highlight-0", 2*time.Second)
		a.Key("mod+shift+e")
	}
	a.Press("id:clips")
	a.WaitFor("id:clip-1-source", 2*time.Second)
	a.WaitFor("text:Read >> nth=1", time.Second)
	captureFormat(t, a, "duplicate")
}

func TestPDFZoomDirection(t *testing.T) {
	d := fixture(t, "zoom.pdf", readerPDF(1))
	a := openFixture(t, d, "en")
	initial := a.WaitFor("id:page-image", 5*time.Second).Bounds()
	a.MouseDownAt("id:page-image", core.Point{X: 72, Y: 118}, core.MouseButtonLeft)
	a.MouseUpAt("id:page-image", core.Point{X: 207, Y: 118}, core.MouseButtonLeft)
	a.WaitFor("id:page-highlight-0", 2*time.Second)
	a.Press("id:page-zoom-out")
	smaller := a.WaitFor("id:page-image", 5*time.Second).Bounds()
	if smaller.Size.Width != initial.Size.Width*3/4 {
		t.Fatal(initial, smaller)
	}
	a.Press("id:page-zoom-in")
	if a.WaitFor("id:page-image", 5*time.Second).Bounds().Size.Width != initial.Size.Width {
		t.Fatal("zoom round trip")
	}
	a.WaitFor("id:page-highlight-0", 2*time.Second)
	a.Press("id:page-fit")
	a.WaitFor("id:page-highlight-0", 5*time.Second)
	if nsgotest.Target() == "" {
		a.Key("mod+c")
		if !strings.HasPrefix(a.Clipboard, "Read") {
			t.Fatalf("copy after zoom %q", a.Clipboard)
		}
	}
	a.Press("id:page-text")
	a.WaitFor("id:page-source", time.Second)
	a.Advance(150 * time.Millisecond)
	a.Press("id:page-text")
	a.WaitFor("id:page-highlight-0", 5*time.Second)
}

func TestPDFCrossPage(t *testing.T) {
	pdf := strings.NewReplacer("420 590", "420 180", "42 510", "42 100").Replace(string(readerPDF(3)))
	d := fixture(t, "short.pdf", []byte(pdf))
	a := openFixture(t, d, "en")
	first := a.WaitFor("id:page-image", 4*time.Second).Bounds()
	second := a.WaitFor("id:page-image-1", 4*time.Second).Bounds()
	start := core.Point{X: first.Origin.X + 72, Y: first.Origin.Y + 118}
	end := core.Point{X: second.Origin.X + 206, Y: second.Origin.Y + 118}
	a.MouseDownAt("id:workspace", end, core.MouseButtonLeft)
	a.HoverAt("id:workspace", start)
	a.MouseUpAt("id:workspace", start, core.MouseButtonLeft)
	a.WaitFor("id:page-highlight-0", 2*time.Second)
	a.WaitFor("id:page-highlight-1", 2*time.Second)
	captureFormat(t, a, "cross-page")
	if nsgotest.Target() == "" {
		a.Key("mod+c")
		if !strings.Contains(a.Clipboard, "page 1.") || !strings.Contains(a.Clipboard, "\nRead") {
			t.Fatal(a.Clipboard)
		}
	}
	a.Key("mod+shift+e")
	a.Press("id:clips")
	a.WaitFor("id:clip-1-source", time.Second)
	a.Press("id:clip-0-source")
	a.WaitForGone("id:page-highlight-1", 2*time.Second)
	a.Find("id:page-highlight-0")
}

func TestPDFSearchPosition(t *testing.T) {
	pdf := strings.ReplaceAll(string(readerPDF(1)), "42 510", "42 050")
	d := fixture(t, "low.pdf", []byte(pdf))
	a := openFixture(t, d, "en")
	before := a.WaitFor("id:page-image", 3*time.Second).Bounds()
	a.Press("id:search")
	a.Type("id:query", "page")
	a.Press("id:next")
	a.WaitFor("id:page-highlight-0", 3*time.Second)
	a.Advance(450 * time.Millisecond)
	after := a.Find("id:page-image").Bounds()
	bottom := after.Origin.Y + after.Size.Height*540/590
	if after.Origin.Y >= before.Origin.Y || bottom > 746 || bottom < 94 {
		t.Fatalf("page bottom match not visible: %v -> %v", before, after)
	}
	a.Press("id:close-search")
	captureFormat(t, a, "low")
}

func TestPDFCancel(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("headless focus loss")
	}
	a := openFixture(t, fixture(t, "cancel.pdf", readerPDF(1)), "en")
	a.WaitFor("id:page-image", 5*time.Second)
	a.MouseDownAt("id:page-image", core.Point{X: 72, Y: 118}, core.MouseButtonLeft)
	a.HoverAt("id:page-image", core.Point{X: 197, Y: 118})
	a.WaitFor("id:page-highlight-0", 2*time.Second)
	a.BlurWindow()
	a.WaitForGone("id:page-highlight-0", 2*time.Second)
}

func TestPDFDragRelease(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("headless clipboard")
	}
	a := openFixture(t, fixture(t, "fast.pdf", readerPDF(1)), "en")
	a.WaitFor("id:page-image", 5*time.Second)
	a.MouseDownAt("id:page-image", core.Point{X: 72, Y: 118}, core.MouseButtonLeft)
	a.HoverAt("id:page-image", core.Point{X: 160, Y: 118})
	a.WaitFor("id:page-highlight-0", time.Second)
	a.Key("mod+shift+e")
	for x := 165; x <= 308; x += 11 {
		a.HoverAt("id:page-image", core.Point{X: core.Points(x), Y: 118})
	}
	a.MouseUpAt("id:page-image", core.Point{X: 325, Y: 118}, core.MouseButtonLeft)
	a.WaitFor("id:page-highlight-0", time.Second)
	a.Key("mod+c")
	if a.Clipboard != "Reading page" {
		t.Fatalf("final copy %q", a.Clipboard)
	}
	a.Press("id:clips")
	if a.Exists("id:clip-0-source") {
		t.Fatal("saved a transient selection")
	}
}

// A drag preview also paints highlights. Only a committed PDF selection
// enables Add Clip, so wait for that signal before sending a single Copy.
func waitForPDFSelection(a *nsgotest.App) {
	a.WaitUntil(2*time.Second, func() bool {
		for _, group := range a.Menu {
			for _, item := range group.Items {
				if item.Shortcut == "mod+shift+e" {
					return !item.Disabled
				}
			}
		}
		return false
	})
}

func TestPDFDragAtEdge(t *testing.T) {
	a := openFixture(t, fixture(t, "scroll.pdf", readerPDF(4)), "en")
	first := a.WaitFor("id:page-image", 4*time.Second).Bounds()
	list := a.Find("id:page-list").Bounds()
	bottom := core.Point{X: first.Origin.X + 210, Y: list.Origin.Y + list.Size.Height - 4}
	a.MouseDownAt("id:page-image", core.Point{X: 72, Y: 118}, core.MouseButtonLeft)
	a.HoverAt("id:workspace", bottom)
	for range 22 {
		a.Advance(100 * time.Millisecond)
		if a.Exists("id:page-image-1") && a.Find("id:page-image-1").Bounds().Origin.Y+140 < bottom.Y {
			break
		}
	}
	second := a.WaitFor("id:page-image-1", 3*time.Second).Bounds()
	end := core.Point{X: second.Origin.X + 210, Y: second.Origin.Y + 118}
	if end.Y >= bottom.Y {
		t.Fatalf("no edge scroll: %v %v %v", first, second, list)
	}
	a.HoverAt("id:workspace", end)
	a.MouseUpAt("id:workspace", end, core.MouseButtonLeft)
	a.WaitFor("id:page-highlight-1", 2*time.Second)
	if nsgotest.Target() == "" {
		waitForPDFSelection(a)
		a.Key("mod+c")
		if !strings.HasPrefix(a.Clipboard, "Reading page 1.\nRead") {
			t.Fatalf("lost anchor: %q", a.Clipboard)
		}
	}
	a.Advance(250 * time.Millisecond)
	if a.Find("id:page-image-1").Bounds() != second {
		t.Fatal("kept scrolling after release")
	}
}

func TestPDFPageKeyboard(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("headless clipboard")
	}
	a := openFixture(t, fixture(t, "keyboard.pdf", readerPDF(2)), "en")
	a.WaitFor("id:page-image", 5*time.Second)
	a.Key("mod+a")
	a.WaitFor("id:page-highlight-0", 2*time.Second)
	a.Key("mod+c")
	if a.Clipboard != "Reading page 1." {
		t.Fatalf("copied %q", a.Clipboard)
	}
	a.Press("id:search")
	a.Type("id:query", "page 2")
	a.Press("id:next")
	a.WaitFor("id:page-highlight-1", 5*time.Second)
	a.Press("id:close-search")
	a.Key("mod+c")
	if a.Clipboard != "page 2" {
		t.Fatalf("copied %q", a.Clipboard)
	}
}
