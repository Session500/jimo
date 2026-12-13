package main

import (
	"jimo/apps/desktop/locales"

	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"fmt"
	"html"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
	"golang.org/x/text/unicode/norm"
)

//go:embed assets/fonts/OpenSans.ttf
var openSans []byte

//go:embed print.css
var printCSS string

var printer = goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote), goldmark.WithParserOptions(parser.WithInlineParsers(util.Prioritized(mathParser{}, 150))),
	goldmark.WithRendererOptions(gmhtml.WithHardWraps(), renderer.WithNodeRenderers(util.Prioritized(printCode{}, 100))))

type printCode struct{}

func (printCode) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(formulaKind, renderFormula)
	reg.Register(ast.KindFencedCodeBlock, func(w util.BufWriter, src []byte, n ast.Node, enter bool) (ast.WalkStatus, error) {
		if !enter {
			return ast.WalkContinue, nil
		}
		block := n.(*ast.FencedCodeBlock)
		code := strings.TrimSuffix(string(block.Lines().Value(src)), "\n")
		switch strings.ToLower(string(block.Language(src))) {
		case "mermaid":
			renderJob(w, "mermaid", code)
			return ast.WalkSkipChildren, nil
		case "math", "latex", "tex":
			renderJob(w, "display", code)
			return ast.WalkSkipChildren, nil
		}
		if strings.Count(code, "\n") < 16 {
			w.WriteString("<pre class=compact><code>")
		} else {
			w.WriteString("<pre><code>")
		}
		lexer := lexers.Get(string(block.Language(src)))
		if lexer != nil && len(code) < 256<<10 {
			tokens, err := lexer.Tokenise(&chroma.TokeniseOptions{State: "root"}, code)
			if err == nil {
				for tok := tokens(); tok != chroma.EOF; tok = tokens() {
					color := ""
					switch {
					case tok.Type.InCategory(chroma.Comment):
						color = "#a50"
					case tok.Type.InCategory(chroma.Keyword):
						color = "#708"
					case tok.Type.InSubCategory(chroma.LiteralString):
						color = "#a11"
					case tok.Type.InSubCategory(chroma.LiteralNumber):
						color = "#164"
					case tok.Type == chroma.NameFunction || tok.Type == chroma.NameVariable:
						color = "#00f"
					}
					part := html.EscapeString(tok.Value)
					if color != "" {
						part = "<span style=\"color:" + color + "\">" + part + "</span>"
					}
					w.WriteString(part)
				}
				code = ""
			}
		}
		w.WriteString(html.EscapeString(code))
		w.WriteString("</code></pre>\n")
		return ast.WalkSkipChildren, nil
	})
}

// The same anchor rules apply to printed links and in-app navigation.
func slug(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(norm.NFC.String(title)) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || r == '_' {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		} else if unicode.IsSpace(r) || r == '-' {
			dash = true
		}
	}
	return b.String()
}

func headingIDs(titles []string) []string {
	used := map[string]bool{}
	var ids []string
	for _, title := range titles {
		base := slug(title)
		if base == "" {
			base = "section"
		}
		id := base
		for i := 1; used[id]; i++ {
			id = fmt.Sprintf("%s-%d", base, i)
		}
		used[id] = true
		ids = append(ids, id)
	}
	return ids
}

func resolveID(ids []string, target string) int {
	match, normalized := -1, slug(target)
	for i, id := range ids {
		if id == target {
			return i
		}
		if normalized == id {
			match = i
		}
	}
	if match >= 0 {
		return match
	}
	// Older versions omitted combining marks from anchors.
	for i, id := range ids {
		if strings.Map(func(r rune) rune {
			if unicode.IsMark(r) {
				return -1
			}
			return r
		}, id) == normalized {
			return i
		}
	}
	return -1
}

// Only embed raster images below the document directory. Never expose a file URL to the printer.
func printImage(file, src string) ([]byte, error) {
	data, err := readImage(file, src)
	if err != nil {
		return nil, err
	}
	_, kind, _ := image.DecodeConfig(bytes.NewReader(data))
	return []byte("data:image/" + kind + ";base64," + base64.StdEncoding.EncodeToString(data)), nil
}

func readImage(file, src string) ([]byte, error) {
	u, err := url.Parse(src)
	if err != nil || u.Scheme != "" || u.Host != "" || file == "" || !filepath.IsLocal(u.Path) {
		return nil, issue(locales.Messages.LocalImage)
	}
	root, err := os.OpenRoot(filepath.Dir(file))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Stat(u.Path)
	if os.IsNotExist(err) {
		return nil, os.ErrNotExist
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil, issue(locales.Messages.ImageSize)
	}
	f, err := root.Open(u.Path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const maxSize = 16 << 20
	info, err = f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSize {
		return nil, issue(locales.Messages.ImageSize)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return nil, err
	}
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || len(data) > maxSize || int64(cfg.Width)*int64(cfg.Height) > 40000000 || (kind != "png" && kind != "jpeg" && kind != "gif") {
		return nil, issue(locales.Messages.ImageFormat)
	}
	if _, _, err = image.Decode(bytes.NewReader(data)); err != nil {
		return nil, err
	}
	return data, nil
}

func printDocument(title, file, source string) ([]byte, error) {
	return printLayout(title, file, source, pageLayout{})
}

func printLayout(title, file, source string, layout pageLayout) ([]byte, error) {
	return renderDocument(title, file, source, layout, linkOptions{})
}

type linkOptions struct {
	reading bool
	asText  map[int]bool
}

func renderDocument(title, file, source string, layout pageLayout, policy linkOptions) ([]byte, error) {
	if !layout.valid() {
		return nil, issue(locales.Messages.PageInvalid)
	}
	data := []byte(source)
	root := printer.Parser().Parse(text.NewReader(data))
	var titles []string
	var headings []*ast.Heading
	var links []*ast.Link
	err := ast.Walk(root, func(node ast.Node, enter bool) (ast.WalkStatus, error) {
		if !enter {
			return ast.WalkContinue, nil
		}
		switch n := node.(type) {
		case *east.Table:
			// A path or token wider than a page must not force other cells beyond the trim.
			for row := n.FirstChild(); row != nil; row = row.NextSibling() {
				for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
					for _, word := range strings.Fields(string(cell.Text(data))) {
						if len(word) > 60 {
							n.SetAttributeString("class", []byte("wide"))
						}
					}
				}
			}
		case *ast.Heading:
			titles = append(titles, html.UnescapeString(string(n.Text(data))))
			headings = append(headings, n)
		case *ast.Link:
			links = append(links, n)
		case *ast.HTMLBlock, *ast.RawHTML:
			return ast.WalkStop, printLocation(source, node.Pos(), issue(locales.Messages.RawHtml))
		case *ast.Image:
			src, err := printImage(file, string(n.Destination))
			if err != nil {
				return ast.WalkStop, imageProblem(source, n.Pos(), string(n.Text(data)), string(n.Destination), err)
			}
			n.Destination = src
		}
		return ast.WalkContinue, nil
	})
	if err != nil {
		return nil, err
	}
	ids := headingIDs(titles)
	for i, h := range headings {
		h.SetAttributeString("id", []byte(ids[i]))
	}
	for _, l := range links {
		if policy.reading && !bytes.HasPrefix(l.Destination, []byte("#")) {
			l.Destination = nil
			continue
		}
		u, err := url.Parse(string(l.Destination))
		if err != nil {
			return nil, printLocation(source, l.Pos(), &problem{message: locales.Messages.LinkInvalid, detail: string(l.Text(data))})
		}
		if bytes.HasPrefix(l.Destination, []byte("#")) {
			i := resolveID(ids, u.Fragment)
			if i < 0 {
				if policy.reading || policy.asText[l.Pos()] {
					// Unwrap only this link. Preserve nested marks, images and labels.
					parent := l.Parent()
					for l.FirstChild() != nil {
						parent.InsertBefore(parent, l, l.FirstChild())
					}
					parent.RemoveChild(parent, l)
					continue
				}
				missing := locateMissingLink(source, l.Pos(), string(l.Destination), ids, titles)
				missing.policy = policy
				return nil, missing
			}
			l.Destination = []byte("#" + ids[i])
		} else if u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto" {
			return nil, printLocation(source, l.Pos(), &problem{message: locales.Messages.LinkUnsupported, detail: string(l.Text(data))})
		}
	}
	var b bytes.Buffer
	b.WriteString(`<!doctype html><html lang="` + prepareTypography(root, data) + `"><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; font-src data:; style-src 'unsafe-inline'; base-uri 'none'"><title>`)
	b.WriteString(html.EscapeString(title))
	b.WriteString(`</title><style>@font-face{font-family:"Open Sans";font-weight:300 800;src:url(data:font/ttf;base64,`)
	b.WriteString(base64.StdEncoding.EncodeToString(openSans))
	b.WriteString(")}\n" + layout.css() + printCSS + typesetStyles + "</style><body>")
	if err := printer.Renderer().Render(&b, data, root); err != nil {
		return nil, err
	}
	b.WriteString("</body></html>")
	return b.Bytes(), nil
}

func browserPath() (string, error) {
	if path := os.Getenv("JIMO_CHROME"); path != "" {
		return exec.LookPath(path)
	}
	for _, name := range []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "/Applications/Chromium.app/Contents/MacOS/Chromium", "chromium", "google-chrome", "chromium-browser", "chrome", "chrome-headless-shell"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", issue(locales.Messages.NeedChrome)
}

func localChrome(ctx context.Context, dir string, content []byte, options ...string) (*exec.Cmd, error) {
	browser, err := browserPath()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "print.html")
	if err = os.WriteFile(path, content, 0600); err != nil {
		return nil, err
	}
	args := []string{"--headless", "--no-first-run", "--no-default-browser-check",
		"--disable-background-networking", "--disable-extensions", "--disable-sync", "--disable-component-update",
		"--host-resolver-rules=MAP * ~NOTFOUND", "--user-data-dir=" + filepath.Join(dir, "profile")}
	args = append(args, options...)
	return exec.CommandContext(ctx, browser, append(args, (&url.URL{Scheme: "file", Path: filepath.ToSlash(path)}).String())...), nil
}

func printPDF(ctx context.Context, content []byte) ([]byte, error) {
	content, err := typeset(ctx, content)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "jimo-print-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	if err := checkPrintWidth(ctx, dir, content); err != nil {
		return nil, err
	}
	out := filepath.Join(dir, "print.pdf")
	cmd, err := localChrome(ctx, dir, content, "--generate-pdf-document-outline", "--export-tagged-pdf", "--no-pdf-header-footer", "--print-to-pdf="+out)
	if err != nil {
		return nil, err
	}
	if err = cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &problem{message: locales.Messages.ChromeFailed, cause: err}
	}
	pdf, err := os.ReadFile(out)
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) || !bytes.HasSuffix(bytes.TrimSpace(pdf), []byte("%%EOF")) {
		return nil, issue(locales.Messages.PdfInvalid)
	}
	if err := validatePrintedGlyphs(pdf); err != nil {
		return nil, err
	}
	return pdf, nil
}
