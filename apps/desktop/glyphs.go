package main

import (
	"bytes"
	"fmt"
	"unicode/utf8"

	"jimo/apps/desktop/locales"
	"rsc.io/pdf"
)

// Only inspect PDFs just printed by local Chromium. Glyph zero is .notdef,
// but a zero byte in a PDF text string need not select that glyph.
type missingCodes struct {
	single   [256]bool
	identity bool
}

func printedFont(font pdf.Value) (codes missingCodes) {
	switch font.Key("Subtype").Name() {
	case "Type3":
		// Skia names glyphs g0, g1, etc. The encoding chooses their bytes.
		d := font.Key("Encoding").Key("Differences")
		var code int64
		for i := 0; i < d.Len(); i++ {
			v := d.Index(i)
			if v.Kind() == pdf.Integer {
				code = v.Int64()
				continue
			}
			if code >= 0 && code < 256 {
				codes.single[code] = v.Name() == "g0" || v.Name() == ".notdef"
			}
			code++
		}
	case "Type0":
		switch font.Key("Encoding").Name() {
		case "Identity-H", "Identity-V":
			child := font.Key("DescendantFonts").Index(0)
			codes.identity = child.Key("Subtype").Name() == "CIDFontType0" || child.Key("CIDToGIDMap").Name() == "Identity"
		}
	}
	return codes
}

func (c *missingCodes) missing(raw string) bool {
	if c == nil {
		return false
	}
	if c.identity {
		for i := 0; i+1 < len(raw); i += 2 {
			if raw[i] == 0 && raw[i+1] == 0 {
				return true
			}
		}
		return false
	}
	for i := 0; i < len(raw); i++ {
		if c.single[raw[i]] {
			return true
		}
	}
	return false
}

type printState struct {
	font      *missingCodes
	invisible bool
}

// Page content streams share a graphics state. A form gets a private copy
// and may bind the same font name to a different font.
func checkPrintedText(page, depth int, content, resources pdf.Value, state printState) error {
	if depth > 32 {
		return issue(locales.Messages.PdfInvalid)
	}
	fonts := make(map[string]*missingCodes)
	var stack []printState
	var spans []string
	var err error
	show := func(text pdf.Value) {
		if err != nil || state.invisible || !state.font.missing(text.RawString()) {
			return
		}
		p := &problem{message: func(m locales.Messages) string {
			return fmt.Sprintf("%s · %s %d", m.MissingGlyph(), m.PdfPage(), page)
		}}
		// Only name the character when Chromium marks a single code point.
		if len(spans) > 0 {
			if s := spans[len(spans)-1]; utf8.RuneCountInString(s) == 1 {
				r, _ := utf8.DecodeRuneInString(s)
				p.detail = fmt.Sprintf("%U", r)
			}
		}
		err = p
	}
	operator := func(args *pdf.Stack, op string) {
		if err == nil {
			switch op {
			case "q":
				stack = append(stack, state)
			case "Q":
				if n := len(stack); n > 0 {
					state, stack = stack[n-1], stack[:n-1]
				}
			case "Tf":
				args.Pop() // size
				name := args.Pop().Name()
				if fonts[name] == nil {
					codes := printedFont(resources.Key("Font").Key(name))
					fonts[name] = &codes
				}
				state.font = fonts[name]
			case "Tr":
				mode := args.Pop().Int64()
				state.invisible = mode == 3 || mode == 7
			case "BDC", "BMC":
				spans = append(spans, args.Pop().Key("ActualText").Text())
			case "EMC":
				if len(spans) > 0 {
					spans = spans[:len(spans)-1]
				}
			case "Tj", "'", "\"":
				show(args.Pop())
			case "TJ":
				items := args.Pop()
				for i := 0; i < items.Len(); i++ {
					show(items.Index(i))
				}
			case "Do":
				obj := resources.Key("XObject").Key(args.Pop().Name())
				if obj.Key("Subtype").Name() == "Form" {
					local := obj.Key("Resources")
					if local.IsNull() {
						local = resources
					}
					err = checkPrintedText(page, depth+1, obj, local, state)
				}
			}
		}
		for args.Len() > 0 {
			args.Pop()
		}
	}
	if content.Kind() == pdf.Array {
		for i := 0; i < content.Len() && err == nil; i++ {
			pdf.Interpret(content.Index(i), operator)
		}
	} else if !content.IsNull() {
		pdf.Interpret(content, operator)
	}
	return err
}

func validatePrintedGlyphs(data []byte) (err error) {
	// The PDF reader signals some malformed streams with a panic.
	defer func() {
		if recover() != nil {
			err = issue(locales.Messages.PdfInvalid)
		}
	}()
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || r.NumPage() < 1 {
		return issue(locales.Messages.PdfInvalid)
	}
	for i := 1; i <= r.NumPage(); i++ {
		p := r.Page(i)
		if p.V.IsNull() {
			return issue(locales.Messages.PdfInvalid)
		}
		if err := checkPrintedText(i, 0, p.V.Key("Contents"), p.Resources(), printState{}); err != nil {
			return err
		}
	}
	return nil
}
