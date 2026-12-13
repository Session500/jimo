package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"jimo/apps/desktop/internal/pages"
	"jimo/apps/desktop/internal/word"
	"jimo/apps/desktop/locales"
)

// Format IDs are persisted. The zero value keeps v1/v2 drafts and stdin Markdown.
type formatID string

const (
	mdFormat   formatID = ""
	plain      formatID = "text"
	latex      formatID = "latex"
	pdfFormat  formatID = "pdf"
	docx       formatID = "docx"
	legacyWord formatID = "doc"
)

// Only trusted, compiled-in providers participate. A viewer does not get
// an encoder. Import and publication create separate, unbound outputs.
type provider struct {
	id         formatID
	extensions []string
	limit      int64
	decode     func(*document, []byte) error
	encode     func(document, string) []byte
	commands   []commandID
}

var formats = []provider{
	{mdFormat, []string{".md", ".markdown", ".mdown"}, 64 << 20, decodeText, document.encode, []commandID{
		cmdCopy, cmdPDF, "markdown.html", "markdown.link", "markdown.section", "markdown.code", "markdown.compare", "markdown.read", "markdown.source", "markdown.typewriter", "markdown.clipSection", "view.outline",
	}},
	{plain, []string{".txt"}, 64 << 20, decodeText, document.encode, []commandID{cmdWrap, cmdLine}},
	{latex, []string{".tex", ".ltx"}, 64 << 20, decodeText, document.encode, []commandID{cmdWrap, cmdLine}},
	{pdfFormat, []string{".pdf"}, pages.MaxFileSize, decodePDF, nil, []commandID{cmdPageBack, cmdPageNext, cmdFit, cmdZoomIn, cmdZoomOut, "view.outline"}},
	{docx, []string{".docx"}, 64 << 20, decodeWord, nil, []commandID{cmdPreview, cmdImport, "view.outline"}},
	{legacyWord, []string{".doc"}, 64 << 20, decodeLegacy, nil, []commandID{cmdPreview}},
}

func (id formatID) provider() *provider {
	for i := range formats {
		if formats[i].id == id {
			return &formats[i]
		}
	}
	return nil
}
func (id formatID) writable() bool {
	p := id.provider()
	return p != nil && p.encode != nil
}
func formatFor(path string) *provider {
	ext := strings.ToLower(filepath.Ext(path))
	if path == "" {
		return mdFormat.provider()
	}
	if ext == "" {
		return plain.provider()
	}
	for i := range formats {
		if slices.Contains(formats[i].extensions, ext) {
			return &formats[i]
		}
	}
	return nil
}
func openTypes() []string {
	var types []string
	for _, p := range formats {
		types = append(types, p.extensions...)
	}
	return types
}
func decodeDocument(name string, data []byte) (document, error) {
	p := formatFor(name)
	if p == nil || int64(len(data)) > p.limit {
		return document{}, issue(locales.Messages.UnsupportedFile)
	}
	d := document{path: name, format: p.id, disk: data}
	if err := p.decode(&d, data); err != nil {
		return document{}, err
	}
	if !p.id.writable() {
		d.digest = sha256.Sum256(data)
	}
	return d, nil
}
func decodePDF(d *document, data []byte) error {
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return issue(locales.Messages.UnsupportedFile)
	}
	return nil
}
func decodeLegacy(d *document, data []byte) error {
	if !bytes.HasPrefix(data, []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1}) {
		return issue(locales.Messages.UnsupportedFile)
	}
	return nil
}
func decodeWord(d *document, data []byte) error {
	content, err := word.Parse(data)
	if err != nil {
		return issue(locales.Messages.UnsupportedFile)
	}
	d.word = content
	d.original = content.Text
	return nil
}

func (d document) version(src string) [32]byte {
	if !d.format.writable() {
		return d.digest
	}
	return textHash(src)
}

// An imported document keeps its provenance across Save As and recovery.
// Save panels may run the preflight more than once.
func (d document) protects(path string) bool {
	return samePath(d.path, path) || samePath(d.importedFrom, path)
}
func (d document) acceptCopy(path string) error {
	p := formatFor(path)
	if !d.format.writable() || p == nil || p.id != d.format || filepath.Ext(path) == "" || d.protects(path) {
		return issue(locales.Messages.FormatMismatch)
	}
	if info, err := os.Lstat(path); err == nil {
		if d.importedFrom != "" || !info.Mode().IsRegular() {
			return issue(locales.Messages.FormatMismatch)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func fileDigest(path string, limit int64) ([32]byte, error) {
	var digest [32]byte
	info, err := os.Stat(path)
	if err != nil {
		return digest, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return digest, issue(locales.Messages.UnsupportedFile)
	}
	f, err := os.Open(path)
	if err != nil {
		return digest, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, limit+1))
	if err != nil {
		return digest, err
	}
	if n > limit {
		return digest, issue(locales.Messages.UnsupportedFile)
	}
	copy(digest[:], h.Sum(nil))
	return digest, nil
}

func htmlName(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".html" || ext == ".htm"
}

func (id formatID) language() string {
	switch id {
	case mdFormat:
		return "markdown"
	case latex:
		return "latex"
	default:
		return ""
	}
}
