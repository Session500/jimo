package main

import (
	"io"
	"jimo/apps/desktop/internal/word"
	"jimo/apps/desktop/locales"

	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/text"
)

type document struct {
	format       formatID
	importedFrom string
	digest       [32]byte
	word         *word.Document
	path         string
	original     string
	disk         []byte
	bom, crlf    bool
}

func readDocument(path string) (document, error) {
	name, err := filepath.Abs(path)
	if err != nil {
		return document{}, err
	}
	name, err = filepath.EvalSymlinks(name)
	if err != nil {
		return document{}, err
	}
	p := formatFor(name)
	if p == nil {
		return document{}, issue(locales.Messages.UnsupportedFile)
	}
	info, err := os.Stat(name)
	if err != nil {
		return document{}, err
	}
	if !info.Mode().IsRegular() || info.Size() > p.limit {
		return document{}, issue(locales.Messages.UnsupportedFile)
	}
	f, err := os.Open(name)
	if err != nil {
		return document{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, p.limit+1))
	if err != nil {
		return document{}, err
	}
	return decodeDocument(name, data)
}

func decodeText(d *document, data []byte) error {
	if bytes.HasPrefix(data, []byte("%PDF-")) {
		return issue(locales.Messages.UnsupportedFile)
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return issue(locales.Messages.UtfOnly)
	}
	raw := string(data)
	d.bom, d.crlf = strings.HasPrefix(raw, "\ufeff"), strings.Contains(raw, "\r\n")
	d.original = strings.ReplaceAll(strings.TrimPrefix(raw, "\ufeff"), "\r\n", "\n")
	return nil
}

func (d document) encode(source string) []byte {
	if d.disk != nil && source == d.original && (d.path != "" || d.original != "") {
		return d.disk
	}
	if d.crlf && bytes.Count(d.disk, []byte("\r\n")) != bytes.Count(d.disk, []byte("\n")) {
		source = mixedEndings(d.disk, source)
	} else if d.crlf {
		source = strings.ReplaceAll(source, "\n", "\r\n")
	}
	if d.bom {
		source = "\ufeff" + source
	}
	return []byte(source)
}

var errChanged = issue(locales.Messages.Changed)

func (d *document) save(source string) error {
	if !d.format.writable() || samePath(d.importedFrom, d.path) {
		return issue(locales.Messages.NoOverwrite)
	}
	data := d.format.provider().encode(*d, source)
	if err := d.replace(data); err != nil {
		return err
	}
	d.disk, d.original = data, source
	return nil
}

// Write beside the target so a failed write cannot truncate the original.
func (d document) replace(data []byte) error {
	info, err := os.Stat(d.path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(d.path), ".jimo-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Chmod(info.Mode().Perm())
	}
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	current, err := os.ReadFile(d.path)
	if err != nil {
		return err
	}
	if !bytes.Equal(current, d.disk) {
		return errChanged
	}
	if err = os.Rename(tmp.Name(), d.path); err != nil {
		return err
	}
	return nil
}

// URL paths rooted at "/" stay absolute even on Windows, where filepath.IsAbs also requires a volume.
func rootedLink(p string) bool {
	return strings.HasPrefix(filepath.ToSlash(p), "/") || filepath.IsAbs(p)
}

func localFileURL(path string) string {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

// The macOS save panel remains open after a preflight refusal. Only another Save for that exact destination confirms the unchanged paths.
type saveCheck struct {
	source, warned string
	warning        error
}

func newSaveCheck(path, src string, m locales.Messages) *saveCheck {
	check := &saveCheck{source: path}
	if path == "" {
		return check
	}
	var refs []string
	for _, p := range clipProblems(src) {
		if p.kind != clipAttachment {
			continue
		}
		u, err := url.Parse(p.target)
		if err == nil && (u.IsAbs() || u.Host != "" || u.Path == "" || rootedLink(u.Path)) {
			continue
		}
		refs = append(refs, fmt.Sprintf("L%d · %s", p.line+1, p.target))
		if len(refs) == 4 {
			refs[3] = "…"
			break
		}
	}
	if len(refs) > 0 {
		check.warning = errors.New(m.SaveRelative() + "\n" + strings.Join(refs, "\n"))
	}
	return check
}

func (s *saveCheck) accept(path string) error {
	if s.warned != path {
		s.warned = ""
	}
	if samePath(s.source, path) {
		return issue(locales.Messages.ChooseName)
	}
	if s.warning != nil && s.warned != path && !samePath(filepath.Dir(s.source), filepath.Dir(path)) {
		s.warned = path
		return s.warning
	}
	return nil
}

var htmlPublisher = publication()

func exportHTML(title, source string) ([]byte, error) {
	data := []byte(source)
	root := htmlPublisher.Parser().Parse(text.NewReader(data))
	lang := prepareTypography(root, data)
	var b bytes.Buffer
	fmt.Fprintf(&b, `<!doctype html><html lang="%s"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>%s</title><style>body{max-width:46rem;margin:4rem auto;padding:0 2rem;font:17px/1.7 system-ui;color:#37352f;overflow-wrap:anywhere}pre,code{direction:ltr;unicode-bidi:isolate;text-align:left;background:#f6f5f4;border-radius:6px}pre{padding:1em;overflow:auto}blockquote{margin-inline-start:0;padding-inline-start:1em;border-inline-start:3px solid #c8c4be}table{border-collapse:collapse}td,th{border:1px solid #e5e3df;padding:.4em .8em}img{max-width:100%%}a{color:#0075de}%s</style><body>`, lang, html.EscapeString(title), typesetStyles)
	if err := htmlPublisher.Renderer().Render(&b, data, root); err != nil {
		return nil, err
	}
	b.WriteString("</body></html>")
	return typeset(context.Background(), b.Bytes())
}

// Match unchanged lines in order. Edits inherit their replaced line's
// terminator. Insertions inherit the preceding terminator. Keep this linear
// even for files with many identical blank lines.
func mixedEndings(disk []byte, source string) string {
	old := strings.Split(strings.TrimPrefix(string(disk), "\ufeff"), "\n")
	lines := strings.Split(source, "\n")
	ends := make([]bool, len(old)-1)
	byLine := make(map[string][]int)
	for i := range ends {
		old[i], ends[i] = strings.CutSuffix(old[i], "\r")
		byLine[old[i]] = append(byLine[old[i]], i)
	}
	var out strings.Builder
	out.Grow(len(source))
	cr := ends[0]
	emit := func(line string, idx int) {
		if idx >= 0 && idx < len(ends) {
			cr = ends[idx]
		}
		out.WriteString(line)
		if cr {
			out.WriteByte('\r')
		}
		out.WriteByte('\n')
	}
	a, b := 0, 0
	for j, line := range lines[:len(lines)-1] {
		indices := byLine[line]
		for len(indices) > 0 && indices[0] < a {
			indices = indices[1:]
		}
		byLine[line] = indices
		if len(indices) == 0 {
			continue
		}
		i := indices[0]
		for b < j {
			if a < i {
				emit(lines[b], a)
				a++
			} else {
				emit(lines[b], -1)
			}
			b++
		}
		emit(line, i)
		a, b = i+1, j+1
	}
	for ; b < len(lines)-1; b++ {
		emit(lines[b], a)
		a++
	}
	out.WriteString(lines[b])
	return out.String()
}
