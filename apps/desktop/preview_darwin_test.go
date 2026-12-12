package main

import (
	"bytes"
	"image/png"
	"testing"
)

// A single blank A4 page keeps the native renderer test independent of Chrome.
func blankPage() []byte {
	return testPDF(
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Count 1 /Kids [3 0 R] >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << >> >>",
	)
}

func TestPDFKitPreview(t *testing.T) {
	img, n, err := pdfPage(blankPage(), 0)
	if err != nil || n != 1 {
		t.Fatalf("count %d err %v", n, err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(img))
	if err != nil || cfg.Height < 800 {
		t.Fatalf("size %v err %v", cfg, err)
	}
}
