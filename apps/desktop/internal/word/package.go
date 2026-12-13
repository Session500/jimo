// Package word reads the visible body of a DOCX without opening external
// resources. It does not edit OOXML, evaluate fields or render page layouts.
package word

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"net/url"
	"path"
	"slices"
	"strings"
)

// Errors and loss codes must never include document text, paths or URLs.
var (
	ErrInvalid     = errors.New("invalid DOCX")
	ErrLimit       = errors.New("DOCX resource limit exceeded")
	ErrUnsupported = errors.New("unsupported DOCX")
)

const (
	maxArchive  = 64 << 20
	maxUnpacked = 128 << 20
	maxPart     = 32 << 20
	maxEntries  = 4096
	maxXMLBytes = 24 << 20
	maxXMLNodes = 300000
	maxDepth    = 64

	contentNS      = "http://schemas.openxmlformats.org/package/2006/content-types"
	relNS          = "http://schemas.openxmlformats.org/package/2006/relationships"
	officeNS       = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
	strictOfficeNS = "http://purl.oclc.org/ooxml/officeDocument/relationships/"
	wordNS         = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	strictWordNS   = "http://purl.oclc.org/ooxml/wordprocessingml/main"
	documentType   = "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"
)

type losses map[string]bool

type archive struct {
	parts                      map[string]*zip.File
	lost                       losses
	xmlBytes, textBytes, nodes int
}

// Parse accepts a complete, unencrypted DOCX. No part is extracted to disk.
func Parse(data []byte) (*Document, error) {
	a, err := openArchive(data)
	if err != nil {
		return nil, err
	}
	main, stylePart, err := a.partsForReading()
	if err != nil {
		return nil, err
	}
	var styles styleSheet
	if stylePart != "" {
		root, err := a.readXML(stylePart)
		if err != nil {
			return nil, err
		}
		styles, err = readStyles(root)
		if err != nil {
			return nil, err
		}
	}
	root, err := a.readXML(main)
	if err != nil {
		return nil, err
	}
	if root.word() != "document" || root.child("body") == nil {
		return nil, ErrInvalid
	}
	r := reader{styles: styles, lost: a.lost}
	if err := r.readBody(root.child("body")); err != nil {
		return nil, err
	}
	for key := range a.lost {
		r.doc.Losses = append(r.doc.Losses, key)
	}
	slices.Sort(r.doc.Losses)
	return &r.doc, nil
}

// Bound the central directory before archive/zip allocates one File per
// entry. Spanned, prepended and ZIP64 archives are outside this reader.
func checkDirectory(data []byte) error {
	if len(data) > maxArchive {
		return ErrLimit
	}
	if !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return ErrInvalid
	}
	for i := len(data) - 22; i >= max(0, len(data)-22-65535); i-- {
		b := data[i:]
		if !bytes.HasPrefix(b, []byte("PK\x05\x06")) {
			continue
		}
		order := binary.LittleEndian
		if len(b) != 22+int(order.Uint16(b[20:])) || order.Uint32(b[4:]) != 0 || order.Uint16(b[8:]) != order.Uint16(b[10:]) {
			return ErrInvalid
		}
		size := order.Uint32(b[12:])
		if order.Uint16(b[10:]) > maxEntries || size > 2<<20 {
			return ErrLimit
		}
		if uint64(order.Uint32(b[16:]))+uint64(size) != uint64(i) {
			return ErrInvalid
		}
		return nil
	}
	return ErrInvalid
}

func partName(s string) (string, error) {
	name, err := url.PathUnescape(s)
	if err != nil || name == "." || !fs.ValidPath(name) || len(name) > 1024 ||
		strings.ContainsAny(name, "\\:\x00?#") || strings.Count(name, "/") > 32 {
		return "", ErrInvalid
	}
	return name, nil
}

func openArchive(data []byte) (*archive, error) {
	if err := checkDirectory(data); err != nil {
		return nil, err
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, ErrInvalid
	}
	if len(z.File) > maxEntries {
		return nil, ErrLimit
	}
	a := &archive{parts: make(map[string]*zip.File), lost: losses{}}
	seen := make(map[string]bool)
	var total uint64
	for _, f := range z.File {
		name, err := partName(strings.TrimSuffix(f.Name, "/"))
		key := strings.ToLower(name)
		if err != nil || seen[key] {
			return nil, ErrInvalid
		}
		seen[key] = true
		if f.UncompressedSize64 > maxPart || f.CompressedSize64 > uint64(len(data)) {
			return nil, ErrLimit
		}
		total += f.UncompressedSize64
		if total > maxUnpacked {
			return nil, ErrLimit
		}
		if f.Flags&1 != 0 || f.Method != zip.Store && f.Method != zip.Deflate || hasMacro(key) {
			return nil, ErrUnsupported
		}
		if f.FileInfo().IsDir() {
			continue
		}
		if !f.Mode().IsRegular() {
			return nil, ErrUnsupported
		}
		a.parts[name] = f
		if strings.HasPrefix(key, "word/") {
			switch {
			case strings.HasPrefix(key, "word/header") && strings.HasSuffix(key, ".xml"):
				a.lost["header"] = true
			case strings.HasPrefix(key, "word/footer") && strings.HasSuffix(key, ".xml"):
				a.lost["footer"] = true
			case key == "word/comments.xml":
				a.lost["comments"] = true
			case key == "word/footnotes.xml":
				a.lost["footnotes"] = true
			case key == "word/endnotes.xml":
				a.lost["endnotes"] = true
			case strings.HasPrefix(key, "word/media/"):
				a.lost["media"] = true
			case strings.HasPrefix(key, "word/embeddings/"), strings.HasPrefix(key, "word/activex/"):
				a.lost["object"] = true
			}
		}
	}
	return a, nil
}

func hasMacro(lower string) bool {
	return strings.Contains(lower, "macroenabled") || strings.Contains(lower, "vbaproject") || strings.Contains(lower, "vbadata")
}

func (a *archive) partsForReading() (main, styles string, err error) {
	root, err := a.readXML("_rels/.rels")
	if err != nil {
		return "", "", err
	}
	main, err = a.relationships(root, "", "officeDocument")
	if err != nil {
		return "", "", err
	}
	if main == "" {
		return "", "", ErrInvalid
	}
	if err := a.checkTypes(main); err != nil {
		return "", "", err
	}

	// Resolve only the styles relationship. Even a valid external target
	// must not turn into an HTTP request, a file read or a clickable URL.
	dir := path.Dir(main)
	rels := path.Join(dir, "_rels", path.Base(main)+".rels")
	if a.parts[rels] != nil {
		root, err := a.readXML(rels)
		if err != nil {
			return "", "", err
		}
		styles, err = a.relationships(root, dir, "styles")
		if err != nil {
			return "", "", err
		}
	}
	if sibling := path.Join(dir, "styles.xml"); styles == "" && a.parts[sibling] != nil {
		styles = sibling
	}
	return main, styles, nil
}

func (a *archive) relationships(root *element, dir, wanted string) (string, error) {
	if root.Name != (xml.Name{Space: relNS, Local: "Relationships"}) {
		return "", ErrInvalid
	}
	var result string
	for _, rel := range root.children {
		if rel.Name != (xml.Name{Space: relNS, Local: "Relationship"}) {
			return "", ErrInvalid
		}
		kind := rel.attr("Type")
		if hasMacro(strings.ToLower(kind)) {
			return "", ErrUnsupported
		}
		external := strings.EqualFold(rel.attr("TargetMode"), "External")
		if external {
			a.lost["external"] = true
		}
		if kind != officeNS+wanted && kind != strictOfficeNS+wanted {
			continue
		}
		if external || result != "" || (rel.attr("TargetMode") != "" && rel.attr("TargetMode") != "Internal") {
			return "", ErrInvalid
		}
		target := rel.attr("Target")
		name, err := partName(strings.TrimPrefix(target, "/"))
		if err != nil {
			return "", err
		}
		result = name
		if !strings.HasPrefix(target, "/") {
			result = path.Join(dir, result)
		}
	}
	return result, nil
}

func (a *archive) checkTypes(main string) error {
	root, err := a.readXML("[Content_Types].xml")
	if err != nil {
		return err
	}
	if root.Name != (xml.Name{Space: contentNS, Local: "Types"}) {
		return ErrInvalid
	}
	found := false
	for _, item := range root.children {
		if item.Space != contentNS || item.Local != "Default" && item.Local != "Override" {
			return ErrInvalid
		}
		mime := strings.ToLower(item.attr("ContentType"))
		if hasMacro(mime) {
			return ErrUnsupported
		}
		if item.Local != "Override" {
			continue
		}
		p := item.attr("PartName")
		name, err := partName(strings.TrimPrefix(p, "/"))
		if err != nil || !strings.HasPrefix(p, "/") {
			return ErrInvalid
		}
		if name == main {
			if found || mime != documentType {
				return ErrInvalid
			}
			found = true
		}
		if a.parts[name] != nil {
			part := strings.TrimPrefix(strings.TrimSuffix(mime, "+xml"), "application/vnd.openxmlformats-officedocument.wordprocessingml.")
			switch part {
			case "header", "footer", "comments", "footnotes", "endnotes":
				a.lost[part] = true
			}
		}
	}
	if !found {
		return ErrInvalid
	}
	return nil
}

// A small bounded tree lets the reader inspect properties before text, even
// when run properties appear last. It never retains raw XML in Document.
type element struct {
	xml.Name
	attrs    []xml.Attr
	children []*element
	text     []byte
}

func (e *element) word() string {
	if e != nil && (e.Space == wordNS || e.Space == strictWordNS) {
		return e.Local
	}
	return ""
}

func (e *element) child(name string) *element {
	if e != nil {
		for _, c := range e.children {
			if c.word() == name {
				return c
			}
		}
	}
	return nil
}

func (e *element) attr(name string) string {
	if e != nil {
		for _, a := range e.attrs {
			if a.Name.Local == name && (a.Name.Space == "" || a.Name.Space == e.Space) {
				return a.Value
			}
		}
	}
	return ""
}

func (a *archive) readXML(name string) (*element, error) {
	file := a.parts[name]
	if file == nil {
		return nil, ErrInvalid
	}
	a.xmlBytes += int(file.UncompressedSize64)
	if a.xmlBytes > maxXMLBytes {
		return nil, ErrLimit
	}
	f, err := file.Open()
	if err != nil {
		return nil, ErrInvalid
	}
	defer f.Close()
	d := xml.NewDecoder(io.LimitReader(f, int64(file.UncompressedSize64)+1))
	var root *element
	var stack []*element
	for {
		token, err := d.Token()
		if err == io.EOF {
			if root == nil || len(stack) != 0 {
				return nil, ErrInvalid
			}
			return root, nil
		}
		if err != nil {
			return nil, ErrInvalid
		}
		switch t := token.(type) {
		case xml.StartElement:
			a.nodes += 1 + len(t.Attr)
			if a.nodes > maxXMLNodes || len(stack) >= maxDepth || len(t.Attr) > 128 {
				return nil, ErrLimit
			}
			// Reject ambiguous attributes before looking up visibility,
			// part identities or relationship targets by name.
			for i, attr := range t.Attr {
				for _, prev := range t.Attr[:i] {
					if attr.Name == prev.Name || attr.Name.Local == prev.Name.Local &&
						(attr.Name.Space == "" && prev.Name.Space == t.Name.Space || prev.Name.Space == "" && attr.Name.Space == t.Name.Space) {
						return nil, ErrInvalid
					}
				}
			}
			node := &element{Name: t.Name, attrs: t.Attr}
			if len(stack) != 0 {
				parent := stack[len(stack)-1]
				switch node.word() {
				case "body", "pPr", "rPr", "tcPr", "trPr", "tblPr", "rStyle", "pStyle", "basedOn":
					if parent.child(node.word()) != nil {
						return nil, ErrInvalid
					}
				}
				parent.children = append(parent.children, node)
			} else if root == nil {
				root = node
			} else {
				return nil, ErrInvalid
			}
			stack = append(stack, node)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) == 0 {
				if len(bytes.TrimSpace(bytes.TrimPrefix(t, []byte("\xef\xbb\xbf")))) != 0 {
					return nil, ErrInvalid
				}
			} else if node := stack[len(stack)-1]; node.word() == "t" {
				a.textBytes += len(t)
				if a.textBytes > 8<<20 {
					return nil, ErrLimit
				}
				node.text = append(node.text, t...)
			}
		case xml.Directive:
			return nil, ErrUnsupported
		case xml.ProcInst:
			if t.Target != "xml" || root != nil {
				return nil, ErrUnsupported
			}
		}
	}
}
