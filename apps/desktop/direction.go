package main

import (
	"html"
	"strings"
	"unicode"

	rich "github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"golang.org/x/text/unicode/bidi"
)

// Ignore digits, punctuation and combining marks before the first strong character.
func textDirection(s string) string {
	for _, r := range s {
		p, _ := bidi.LookupRune(r)
		switch p.Class() {
		case bidi.R, bidi.AL:
			return "rtl"
		case bidi.L:
			return "ltr"
		}
	}
	return ""
}

// NSGo mirrors the chrome by locale. Keep markers, quotation rules and
// table columns on the leading edge of their own content instead.
func directedBlock(_ *core.Scope, p rich.NodeProps) core.Node {
	return core.View{Children: []core.Node{p.Content}, StyleFunc: func() core.Style {
		dir := core.DirectionLTR
		if textDirection(p.Node().TextContent()) == "rtl" {
			dir = core.DirectionRTL
		}
		return core.Style{LayoutDirection: dir}
	}}
}

// Let the browser pick language-specific fonts where the script is distinctive.
// This is a typography hint, not language identification. Ignore code and URLs.
func documentLanguage(s string) string {
	var han bool
	for _, r := range s {
		if r < 128 {
			continue
		}
		switch {
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			return "ja"
		case unicode.Is(unicode.Hangul, r):
			return "ko"
		case unicode.Is(unicode.Han, r):
			han = true
		case unicode.Is(unicode.Hebrew, r):
			return "he"
		case unicode.Is(unicode.Arabic, r) && unicode.IsLetter(r):
			switch {
			case strings.ContainsAny(s, "ٹڈڑںھۂے"):
				return "ur"
			case strings.ContainsAny(s, "پچژگکی"):
				return "fa"
			default:
				return "ar"
			}
		case unicode.Is(unicode.Thai, r):
			return "th"
		case unicode.Is(unicode.Bengali, r):
			return "bn"
		case unicode.Is(unicode.Tamil, r):
			return "ta"
		case unicode.Is(unicode.Telugu, r):
			return "te"
		case unicode.Is(unicode.Gujarati, r):
			return "gu"
		case unicode.Is(unicode.Malayalam, r):
			return "ml"
		case unicode.Is(unicode.Devanagari, r):
			return "hi"
		}
	}
	if han {
		return "zh"
	}
	return "en"
}

// Resolve each block independently. Propagate its first strong text to
// enclosing containers once, so nested lists do not rescan their contents.
func prepareTypography(root ast.Node, data []byte) string {
	var prose strings.Builder
	var directions []string
	_ = ast.Walk(root, func(n ast.Node, enter bool) (ast.WalkStatus, error) {
		if enter {
			directions = append(directions, "")
			switch x := n.(type) {
			case *ast.FencedCodeBlock, *ast.CodeBlock, *ast.Image:
				return ast.WalkSkipChildren, nil
			case *ast.CodeSpan:
				n.SetAttributeString("dir", []byte("ltr"))
				return ast.WalkSkipChildren, nil
			case *ast.Text:
				s := html.UnescapeString(string(x.Segment.Value(data)))
				prose.WriteString(s)
				directions[len(directions)-1] = textDirection(s)
			}
			return ast.WalkContinue, nil
		}
		i := len(directions) - 1
		dir := directions[i]
		directions = directions[:i]
		if dir != "" {
			if i > 0 && directions[i-1] == "" {
				directions[i-1] = dir
			}
			switch n.(type) {
			case *ast.Heading, *ast.Paragraph, *ast.Blockquote, *ast.List, *ast.ListItem, *east.Table, *east.TableCell:
				if dir == "rtl" || n.Parent() != root {
					n.SetAttributeString("dir", []byte(dir))
				}
			}
		}
		return ast.WalkContinue, nil
	})
	return documentLanguage(prose.String())
}
