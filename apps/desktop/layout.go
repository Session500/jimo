package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type pageLayout struct {
	Paper   string
	Margin  int
	Numbers bool
}

const layoutKey = "pdf.layout.v1"

func (l pageLayout) valid() bool {
	switch l.Paper {
	case "", "A4", "A5", "Letter":
		return l.Margin == 0 || l.Margin >= 8 && l.Margin <= 40
	}
	return false
}
func (l pageLayout) size() string {
	if l.Paper == "" {
		return "A4"
	}
	return l.Paper
}
func (l pageLayout) aspect() float32 {
	switch l.Paper {
	case "Letter":
		return 8.5 / 11
	case "A5":
		return 148.0 / 210
	}
	return 210.0 / 297
}
func (l pageLayout) printableWidth() string {
	width := map[string]string{"A4": "210mm", "A5": "148mm", "Letter": "8.5in"}[l.size()]
	inset := "74.8pt"
	if l.Margin != 0 {
		inset = fmt.Sprintf("%dmm", 2*l.Margin)
	}
	return "calc(" + width + " - " + inset + ")"
}

func (l pageLayout) css() string {
	margin := "57.7pt 37.4pt 45.3pt"
	if l.Margin != 0 {
		margin = fmt.Sprintf("%dmm", l.Margin)
	}
	footer := ""
	if l.Numbers {
		footer = `@bottom-center{content:counter(page) " / " counter(pages);font:9pt "Open Sans",sans-serif;color:#777;direction:ltr}`
	}
	return "html{--print-width:" + l.printableWidth() + "}@page{size:" + l.size() + ";margin:" + margin + ";" + footer + "}"
}

func savedLayout(cx *core.Scope) pageLayout {
	var l pageLayout
	if raw, ok := cx.Storage().GetItem(layoutKey); ok && json.Unmarshal([]byte(raw), &l) == nil && l.valid() {
		return l
	}
	return pageLayout{}
}

func (w *workspace) layoutControls() core.Node {
	m := w.msg()
	current := func() pageLayout {
		if p := w.preview.Get(); p != nil {
			return p.layout
		}
		return pageLayout{}
	}
	field := func(label string) core.Node { return core.Text{Content: label, Style: caption} }
	var papers []ui.Option[string]
	for _, name := range []string{"A4", "A5", "Letter"} {
		papers = append(papers, ui.Option[string]{Value: name, Label: name})
	}
	margins := []ui.Option[int]{{Value: 0, Label: "Jimo"}}
	for _, mm := range []int{8, 10, 12, 15, 20, 25, 30, 35, 40} {
		margins = append(margins, ui.Option[int]{Value: mm, Label: fmt.Sprintf("%d mm", mm)})
	}
	return core.View{Style: row.Merge(core.Style{Gap: 10}), Children: []core.Node{
		field(m.PaperSize()),
		ui.Select[string]{Label: m.PaperSize(), TestID: "paper-size", Style: core.Style{Width: core.Pt(95)}, Options: papers, Value: func() string { return current().size() }, Disabled: w.printing.Get, OnChange: func(v string) { l := current(); l.Paper = v; w.renderProof(l) }},
		field(m.Margins()),
		ui.Select[int]{Label: m.Margins(), TestID: "page-margin", Style: core.Style{Width: core.Pt(112)}, Options: margins, Value: func() int { return current().Margin }, Disabled: w.printing.Get, OnChange: func(v int) { l := current(); l.Margin = v; w.renderProof(l) }},
		ui.Checkbox{TestID: "page-numbers", Text: m.PageNumbers(), Checked: func() bool { return current().Numbers }, Disabled: w.printing.Get, OnChange: func(v bool) { l := current(); l.Numbers = v; w.renderProof(l) }},
	}}
}

func optionPaper(s string) string {
	if strings.EqualFold(s, "letter") {
		return "Letter"
	}
	return strings.ToUpper(s)
}
