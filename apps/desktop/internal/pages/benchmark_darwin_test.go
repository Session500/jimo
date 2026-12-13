package pages

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image/png"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Only the page tree grows. Each 700x1000-point page references the same
// content stream and the same compressed 700x1000 grayscale image.
func bookSample(n int) []byte {
	var compressed bytes.Buffer
	w := zlib.NewWriter(&compressed)
	var row [700]byte
	for y := range 1000 {
		for x := range row {
			row[x] = byte((x/10 + y/10) % 256)
		}
		w.Write(row[:])
	}
	w.Close()
	const contents = "q 700 0 0 1000 0 0 cm /PageImage Do Q"
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"", // filled after allocating the page indices
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(contents), contents),
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 700 /Height 1000 /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream", compressed.Len(), compressed.Bytes()),
	}
	var kids strings.Builder
	for range n {
		fmt.Fprintf(&kids, "%d 0 R ", len(objects)+1)
		objects = append(objects, "<< /Type /Page /Parent 2 0 R /Contents 3 0 R >>")
	}
	objects[1] = fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] /MediaBox [0 0 700 1000] /Resources << /XObject << /PageImage 4 0 R >> >> >>", n, kids.String())
	return pdfBytes(objects)
}

// Run each page count in a fresh process for independent peak RSS readings.
// -benchtime=1x includes first-use loading of PDFKit. The first-page metric
// covers Open through Render and excludes fixture setup, Close and validation.
func BenchmarkOpenFirstPage(b *testing.B) {
	for _, n := range []int{10, 1000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			data := bookSample(n)
			var elapsed time.Duration
			var pixels []byte
			b.ReportAllocs()
			for b.Loop() {
				start := time.Now()
				doc, err := Open(data, "")
				if err != nil {
					b.Fatal(err)
				}
				pixels, err = doc.Render(0, 1400)
				elapsed += time.Since(start)
				doc.Close()
				if err != nil || doc.Count() != n {
					b.Fatalf("count=%d err=%v", doc.Count(), err)
				}
			}
			var usage syscall.Rusage
			if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
				b.Fatal(err)
			}
			b.ReportMetric(float64(usage.Maxrss), "peak-RSS-B")
			b.ReportMetric(float64(len(data)), "PDF-B")
			b.ReportMetric(float64(elapsed.Nanoseconds())/float64(b.N), "ns/first-page")
			// A blank or incorrectly scaled page would distort the measurement.
			img, err := png.Decode(bytes.NewReader(pixels))
			if err != nil {
				b.Fatal(err)
			}
			r, _, _, _ := img.At(100, 100).RGBA()
			if size := img.Bounds().Size(); size.X != 1400 || size.Y != 2000 || r > 0x8000 {
				b.Fatalf("size=%v pixel=%x", size, r)
			}
		})
	}
}
