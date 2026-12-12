package main

import (
	"html"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Keep footnote definitions in the source tree, including duplicate definitions
// that the publication transform would discard before rendering.
var clipMarkdown = goldmark.New(goldmark.WithExtensions(extension.GFM),
	goldmark.WithParserOptions(
		parser.WithBlockParsers(util.Prioritized(extension.NewFootnoteBlockParser(), 999)),
		parser.WithInlineParsers(util.Prioritized(extension.NewFootnoteParser(), 101), util.Prioritized(mathParser{}, 150)),
	))

type clipProblemKind int

const (
	clipAttachment clipProblemKind = iota
	clipAnchor
	clipDefinition
	clipDuplicate
)

type clipProblem struct {
	kind   clipProblemKind
	line   int
	target string
}

// Goldmark leaves unresolved references as plain text. Look for explicit
// references only. A lone [word] is indistinguishable from ordinary prose.
var explicitReference = regexp.MustCompile(`\[\^[^\[\]\n]+\]|\[[^\[\]\n]*\]\[[^\[\]\n]*\]`)

func clipProblems(src string) []clipProblem {
	if !strings.Contains(src, "[") && !strings.Contains(src, "<") {
		return nil
	}
	data := []byte(src)
	doc := clipMarkdown.Parser().Parse(text.NewReader(data))
	var titles []string
	var issues []clipProblem
	definitions := map[string]bool{}
	add := func(kind clipProblemKind, pos int, target string) {
		// Footnotes may occur out of order in the AST. Convert offsets to
		// line numbers in one forward pass after sorting.
		issues = append(issues, clipProblem{kind, max(0, min(len(src), pos)), target})
	}
	define := func(pos int, key, label string) {
		if definitions[key] {
			add(clipDuplicate, pos, label)
		}
		definitions[key] = true
	}
	destination := func(pos int, value []byte) {
		raw := html.UnescapeString(string(value))
		u, err := url.Parse(raw)
		// An embedded data URL or a remote URL has no local file to attach.
		if err == nil && ((u.Scheme != "" && u.Scheme != "file" && len(u.Scheme) > 1) || (u.Scheme == "" && u.Host != "")) {
			return
		}
		kind := clipAttachment
		if strings.HasPrefix(raw, "#") {
			kind = clipAnchor
		}
		add(kind, pos, raw)
	}
	_ = ast.Walk(doc, func(node ast.Node, enter bool) (ast.WalkStatus, error) {
		if !enter {
			return ast.WalkContinue, nil
		}
		switch n := node.(type) {
		case *ast.Heading:
			titles = append(titles, html.UnescapeString(string(n.Text(data))))
		case *ast.Link:
			destination(n.Pos(), n.Destination)
		case *ast.Image:
			destination(n.Pos(), n.Destination)
		case *ast.AutoLink:
			if n.AutoLinkType != ast.AutoLinkEmail {
				destination(n.Pos(), n.URL(data))
			}
		case *east.Footnote:
			label := "[^" + string(n.Ref) + "]"
			define(n.Pos(), label, label)
		case *ast.LinkReferenceDefinition:
			define(n.Pos(), util.ToLinkReference(n.Label), "["+string(n.Label)+"]")
		case *ast.CodeSpan, *ast.CodeBlock, *ast.FencedCodeBlock:
			return ast.WalkSkipChildren, nil
		case *ast.Text:
			// Adjacent Text nodes can split the brackets of one token.
			if prev, ok := n.PreviousSibling().(*ast.Text); ok && prev.Segment.Stop == n.Segment.Start {
				break
			}
			start, end := n.Segment.Start, n.Segment.Stop
			for next, ok := n.NextSibling().(*ast.Text); ok && next.Segment.Start == end; next, ok = next.NextSibling().(*ast.Text) {
				end = next.Segment.Stop
			}
			for _, pair := range explicitReference.FindAllStringIndex(src[start:end], -1) {
				at := start + pair[0]
				i := at
				for i > 0 && src[i-1] == '\\' {
					i--
				}
				if (at-i)%2 == 0 {
					add(clipDefinition, at, src[at:start+pair[1]])
				}
			}
		}
		return ast.WalkContinue, nil
	})
	ids := headingIDs(titles)
	issues = slices.DeleteFunc(issues, func(p clipProblem) bool {
		if p.kind != clipAnchor {
			return false
		}
		u, err := url.Parse(p.target)
		return err == nil && resolveID(ids, u.Fragment) >= 0
	})
	slices.SortStableFunc(issues, func(a, b clipProblem) int { return a.line - b.line })
	offset, line := 0, 0
	for i, p := range issues {
		line += strings.Count(src[offset:p.line], "\n")
		offset, issues[i].line = p.line, line
	}
	return slices.Compact(issues)
}
