package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
	"jimo/apps/desktop/locales"
)

// Use a separate parser for publication. The editor's source offsets must never
// depend on footnote reordering or on the output of a typesetter.
func publication() goldmark.Markdown {
	return goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote),
		goldmark.WithParserOptions(parser.WithInlineParsers(util.Prioritized(mathParser{}, 150))),
		goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(printCode{}, 100))))
}

var formulaKind = ast.NewNodeKind("Formula")

type formula struct {
	ast.BaseInline
	source, mode string
}

func (*formula) Kind() ast.NodeKind { return formulaKind }
func (n *formula) Dump(_ []byte, level int) {
	ast.DumpHelper(n, nil, level, map[string]string{"mode": n.mode}, nil)
}
func (n *formula) Text([]byte) []byte { return []byte(n.source) }

type mathParser struct{}

func (mathParser) Trigger() []byte { return []byte{'$'} }
func (mathParser) Parse(parent ast.Node, r text.Reader, _ parser.Context) ast.Node {
	line, _ := r.PeekLine()
	mode, size := "inline", 1
	if bytes.HasPrefix(line, []byte("$$")) {
		mode, size = "display", 2
	} else if len(line) < 2 || line[1] <= ' ' {
		return nil
	}
	start, pos := r.Position()
	r.Advance(size)
	var src strings.Builder
	for src.Len() < 50000 {
		b, _ := r.PeekLine()
		if len(b) == 0 {
			break
		}
		for i := 0; i < len(b); i++ {
			if b[i] == '\\' {
				i++
				continue
			}
			if size == 1 && b[i] == '`' {
				r.SetPosition(start, pos)
				return nil
			}
			if b[i] != '$' || size == 2 && (i+1 >= len(b) || b[i+1] != '$') {
				continue
			}
			// Two prices, e.g. "$5 and $10", do not delimit TeX.
			if size == 1 && (i == 0 || b[i-1] <= ' ' || i+1 < len(b) && b[i+1] >= '0' && b[i+1] <= '9') {
				r.SetPosition(start, pos)
				return nil
			}
			src.Write(b[:i])
			s := strings.TrimSpace(src.String())
			if s == "" {
				r.SetPosition(start, pos)
				return nil
			}
			r.Advance(i + size)
			return &formula{source: s, mode: mode}
		}
		if size == 1 {
			break
		}
		src.Write(b)
		r.AdvanceLine()
	}
	r.SetPosition(start, pos)
	return nil
}

func renderFormula(w util.BufWriter, _ []byte, n ast.Node, enter bool) (ast.WalkStatus, error) {
	if enter {
		x := n.(*formula)
		renderJob(w, x.mode, x.source)
	}
	return ast.WalkSkipChildren, nil
}

func renderJob(w util.BufWriter, mode, source string) {
	w.WriteString(`<span data-jimo="` + mode + `">` + base64.StdEncoding.EncodeToString([]byte(source)) + "</span>")
}

//go:generate sh assets/renderer/update.sh
//go:embed assets/renderer/*.gz assets/renderer/render.js assets/renderer/*.LICENSE assets/renderer/*.NOTICES
var typesetFiles embed.FS

type typesetJob struct {
	Type   string `json:"type"`
	Source string `json:"source"`
}

var slots = regexp.MustCompile(`<span data-jimo="(inline|display|mermaid)">([A-Za-z0-9+/=]*)</span>`)

const typesetStyles = `.diagram,.display{display:block;max-width:100%;margin:1em auto;text-align:center;break-inside:avoid}.diagram{width:auto;height:auto;max-height:75vh}.display math{margin:auto}math{font-family:"STIX Two Math","Cambria Math",math}.footnotes{font-size:.9em}.footnote-ref{vertical-align:super}`

func typeset(ctx context.Context, document []byte) ([]byte, error) {
	locations := slots.FindAllSubmatchIndex(document, -1)
	if len(locations) == 0 {
		return document, nil
	}
	jobs := make([]typesetJob, 0, len(locations))
	needed := map[string]bool{}
	for _, m := range locations {
		src, err := base64.StdEncoding.DecodeString(string(document[m[4]:m[5]]))
		if err != nil {
			return nil, err
		}
		kind := string(document[m[2]:m[3]])
		if len(src) > 50000 || len(jobs) >= 1024 {
			return nil, fmt.Errorf("%s: %d", kind, len(src))
		}
		jobs = append(jobs, typesetJob{kind, string(src)})
		if kind == "mermaid" {
			needed["mermaid"] = true
		} else {
			needed["katex"] = true
		}
	}
	dir, err := os.MkdirTemp("", "jimo-typeset-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	nonce := rand.Text()
	// Only trusted script files have this nonce. JSON encoding escapes '<' even
	// inside a diagram label. No network, user scripts or original file URLs.
	var page strings.Builder
	page.WriteString(`<!doctype html><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'nonce-` + nonce + `'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'"><body>`)
	data, _ := json.Marshal(jobs)
	page.WriteString(`<script type="application/json" id="jobs">` + string(data) + "</script>")
	for _, name := range []string{"katex", "mermaid", "render"} {
		if name != "render" && !needed[name] {
			continue
		}
		asset := "assets/renderer/" + name + ".js"
		if name != "render" {
			asset += ".gz"
		}
		b, err := typesetFiles.ReadFile(asset)
		if err != nil {
			return nil, err
		}
		if name != "render" {
			stream, err := gzip.NewReader(bytes.NewReader(b))
			if err != nil {
				return nil, err
			}
			b, err = io.ReadAll(stream)
			stream.Close()
			if err != nil {
				return nil, err
			}
		}
		if err = os.WriteFile(filepath.Join(dir, name+".js"), b, 0600); err != nil {
			return nil, err
		}
		page.WriteString(`<script nonce="` + nonce + `" src="` + name + `.js"></script>`)
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	cmd, err := localChrome(ctx, dir, []byte(page.String()), "--dump-dom", "--virtual-time-budget=15000")
	if err != nil {
		return nil, err
	}
	out, err := cmd.Output()
	if err != nil {
		return nil, &problem{message: locales.Messages.ChromeFailed, cause: err}
	}
	_, payload, ok := bytes.Cut(out, []byte("<body>JIMO:"))
	if !ok {
		return nil, issue(locales.Messages.PreviewFailed)
	}
	payload, _, _ = bytes.Cut(payload, []byte("<"))
	decoded, err := base64.StdEncoding.DecodeString(string(payload))
	if err != nil {
		return nil, err
	}
	var results struct {
		Items []string
		Error string
	}
	if err = json.Unmarshal(decoded, &results); err != nil {
		return nil, err
	}
	if len(results.Items) != len(jobs) || results.Error != "" {
		i := min(len(results.Items), len(jobs)-1)
		return nil, &problem{message: locales.Messages.Failed, detail: fmt.Sprintf("%s #%d · %s", jobs[i].Type, i+1, results.Error)}
	}
	var outDoc bytes.Buffer
	cursor := 0
	for i, m := range locations {
		outDoc.Write(document[cursor:m[0]])
		outDoc.WriteString(results.Items[i])
		cursor = m[1]
	}
	outDoc.Write(document[cursor:])
	return outDoc.Bytes(), nil
}
