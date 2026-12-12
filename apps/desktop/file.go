package main

import (
	"jimo/apps/desktop/locales"

	"bytes"
	"context"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/text"
)

type document struct {
	path      string
	original  string
	disk      []byte
	bom, crlf bool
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
	data, err := os.ReadFile(name)
	if err != nil {
		return document{}, err
	}
	return decodeDocument(name, data)
}

func decodeDocument(name string, data []byte) (document, error) {
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return document{}, issue(locales.Messages.UtfOnly)
	}
	raw := string(data)
	d := document{path: name, disk: data, bom: strings.HasPrefix(raw, "\ufeff"), crlf: strings.Contains(raw, "\r\n")}
	d.original = strings.ReplaceAll(strings.TrimPrefix(raw, "\ufeff"), "\r\n", "\n")
	return d, nil
}

func (d document) encode(source string) []byte {
	if d.disk != nil && source == d.original {
		return d.disk
	}
	if d.crlf {
		source = strings.ReplaceAll(source, "\n", "\r\n")
	}
	if d.bom {
		source = "\ufeff" + source
	}
	return []byte(source)
}

var errChanged = issue(locales.Messages.Changed)

func (d *document) save(source string) error {
	data := d.encode(source)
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
