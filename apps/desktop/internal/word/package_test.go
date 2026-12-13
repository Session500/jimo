package word

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
)

func TestRejectNonDOCX(t *testing.T) {
	for _, bad := range [][]byte{nil, []byte("not a ZIP"), []byte("PK\x03\x04"), pack(t, map[string]string{mainFile: "<document/>"})} {
		if doc, err := Parse(bad); doc != nil || !errors.Is(err, ErrInvalid) {
			t.Fatal(doc, err)
		}
	}
	for _, tc := range []struct {
		name   string
		change func(map[string]string)
		want   error
	}{
		{"no relationships", func(p map[string]string) { delete(p, rootRels) }, ErrInvalid},
		{"no manifest", func(p map[string]string) { delete(p, typeFile) }, ErrInvalid},
		{"duplicate body", func(p map[string]string) {
			p[mainFile] = strings.Replace(p[mainFile], "</w:body>", "</w:body><w:body/>", 1)
		}, ErrInvalid},
		{"ambiguous hidden", func(p map[string]string) {
			p[mainFile] = parts(`<w:p><w:r><w:rPr/><w:rPr><w:vanish/></w:rPr><w:t>SECRET</w:t></w:r></w:p>`)[mainFile]
		}, ErrInvalid},
		{"ambiguous value", func(p map[string]string) {
			p[mainFile] = parts(`<w:p><w:r><w:rPr><w:vanish val="false" w:val="true"/></w:rPr><w:t>SECRET</w:t></w:r></w:p>`)[mainFile]
		}, ErrInvalid},
		{"no body", func(p map[string]string) { p[mainFile] = `<w:document xmlns:w="` + wordNS + `"/>` }, ErrInvalid},
		{"other namespace", func(p map[string]string) { p[mainFile] = strings.ReplaceAll(p[mainFile], wordNS, "urn:not-word") }, ErrInvalid},
		{"extra root", func(p map[string]string) { p[mainFile] += "<second/>" }, ErrInvalid},
		{"truncated XML", func(p map[string]string) { p[mainFile] = strings.TrimSuffix(p[mainFile], "</w:document>") }, ErrInvalid},
		{"DOCTYPE", func(p map[string]string) {
			p[mainFile] = `<!DOCTYPE d [ <!ENTITY file SYSTEM "file:///SECRET"> ]>` + p[mainFile]
		}, ErrUnsupported},
		{"processing instruction", func(p map[string]string) {
			p[mainFile] = `<?xml-stylesheet type="text/xsl" href="SECRET"?>` + p[mainFile]
		}, ErrUnsupported},
		{"mislabelled", func(p map[string]string) { p[typeFile] = strings.ReplaceAll(p[typeFile], documentType, "text/plain") }, ErrInvalid},
		{"other relationship type", func(p map[string]string) { p[rootRels] = strings.ReplaceAll(p[rootRels], officeNS, "urn:other") }, ErrInvalid},
		{"duplicate main reference", func(p map[string]string) {
			p[rootRels] = strings.Replace(p[rootRels], "</Relationships>", `<Relationship Id="r2" Target="word/document.xml" Type="`+officeNS+`officeDocument"/></Relationships>`, 1)
		}, ErrInvalid},
		{"external document", func(p map[string]string) {
			p[rootRels] = strings.ReplaceAll(p[rootRels], `Target="`, `TargetMode="External" Target="`)
		}, ErrInvalid},
		{"external styles", func(p map[string]string) {
			p[mainRels] = `<Relationships xmlns="` + relNS + `"><Relationship Id="r1" Type="` + officeNS + `styles" TargetMode="External" Target="https://example.invalid/SECRET"/></Relationships>`
		}, ErrInvalid},
		{"ambiguous part", func(p map[string]string) { p["WORD/document.xml"] = "SECRET" }, ErrInvalid},
		{"parent path", func(p map[string]string) { p["word/../SECRET"] = "data" }, ErrInvalid},
		{"encoded parent path", func(p map[string]string) { p["word/%2e%2e/SECRET"] = "data" }, ErrInvalid},
		{"macro file", func(p map[string]string) { p["word/VBAproject.bin"] = "data" }, ErrUnsupported},
		{"macro content type", func(p map[string]string) {
			p[typeFile] = strings.ReplaceAll(p[typeFile], documentType, "application/vnd.ms-word.document.macroEnabled.main+xml")
		}, ErrUnsupported},
		{"macro relationship", func(p map[string]string) {
			p[mainRels] = `<Relationships xmlns="` + relNS + `"><Relationship Id="r2" Target="other.bin" Type="http://schemas.microsoft.com/office/2006/relationships/vbaProject"/></Relationships>`
		}, ErrUnsupported},
		{"cyclic styles", func(p map[string]string) {
			p["word/styles.xml"] = `<w:styles xmlns:w="` + wordNS + `"><w:style w:styleId="x"><w:basedOn w:val="x"/></w:style></w:styles>`
		}, ErrInvalid},
		{"deep", func(p map[string]string) {
			p[mainFile] = strings.Repeat("<a>", maxDepth+1) + strings.Repeat("</a>", maxDepth+1)
		}, ErrLimit},
		{"large span", func(p map[string]string) {
			p[mainFile] = parts(`<w:tbl><w:tr><w:tc><w:tcPr><w:gridSpan w:val="1000000"/></w:tcPr></w:tc></w:tr></w:tbl>`)[mainFile]
		}, ErrLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := parts(para("Visible"))
			tc.change(p)
			if d, err := Parse(pack(t, p)); d != nil || !errors.Is(err, tc.want) || strings.Contains(err.Error(), "SECRET") {
				t.Fatalf("doc=%v err=%v want=%v", d, err, tc.want)
			}
		})
	}
}

func TestArchiveLimits(t *testing.T) {
	// Modify size fields on tiny in-memory fixtures instead of allocating
	// large documents. A small declared size must not hide a longer stream.
	p := parts(para(strings.Repeat("small", 1000)))
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		p[name] = "test"
	}
	input := pack(t, p)
	for _, tc := range []struct {
		name string
		size uint32
		all  bool
		want error
	}{
		{"understated", 2, false, ErrInvalid},
		{"one part", maxPart + 1, false, ErrLimit},
		{"aggregate", maxPart, true, ErrLimit},
		{"XML budget", maxXMLBytes + 1, false, ErrLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := bytes.Clone(input)
			order := binary.LittleEndian
			for offset := int(order.Uint32(b[len(b)-6:])); offset < len(b)-22; {
				h := b[offset:]
				n := int(order.Uint16(h[28:]))
				if tc.all || string(h[46:46+n]) == mainFile {
					order.PutUint32(h[24:], tc.size)
				}
				offset += 46 + n + int(order.Uint16(h[30:])) + int(order.Uint16(h[32:]))
			}
			if doc, err := Parse(b); doc != nil || !errors.Is(err, tc.want) {
				t.Fatal(doc, err)
			}
		})
	}
	b := bytes.Clone(input)
	for _, offset := range []int{8, 10} {
		binary.LittleEndian.PutUint16(b[len(b)-22+offset:], maxEntries+1)
	}
	if d, err := Parse(b); d != nil || !errors.Is(err, ErrLimit) {
		t.Fatal(d, err)
	}
}

func FuzzRead(f *testing.F) {
	f.Add(pack(f, parts(para("Word"))))
	f.Add([]byte("PK\x03\x04"))
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := Parse(data)
		if err == nil {
			if d.Markdown() != d.Markdown() {
				t.Fatal("unstable conversion")
			}
		} else if d != nil {
			t.Fatal("partial document")
		}
	})
}
