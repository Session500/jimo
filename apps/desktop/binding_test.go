package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestClipBinding(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("requires mock Save As")
	}
	for _, mode := range []string{"return", "update", "first-save"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			a, b := filepath.Join(dir, "before.md"), filepath.Join(dir, "after.md")
			write := func(path, src string) {
				t.Helper()
				if err := os.WriteFile(path, []byte(src), 0600); err != nil {
					t.Fatal(err)
				}
			}
			d := document{original: readerSample}
			if mode != "first-save" {
				write(a, readerSample)
				var err error
				d, err = readDocument(a)
				if err != nil {
					t.Fatal(err)
				}
			}
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return editorRoot(cx, launchRequest{doc: &d}) }, nsgotest.Size(1100, 780), nsgotest.Locale("en"))
			app.Press("id:section-1")
			app.Press("id:clips")
			app.Press("id:clip-section")
			app.SaveFile = func(nsgotest.FileSave) string { return b }
			app.Key("mod+shift+s")
			app.WaitFor("text:after.md >> nth=0", time.Second)
			if got, err := os.ReadFile(b); err != nil || string(got) != readerSample {
				t.Fatal("missing saved copy", err)
			}
			if mode == "first-save" {
				app.Press("id:new")
				a = b
			}
			write(a, strings.Replace(readerSample, "08:30", "11:45", 1))
			if mode == "update" {
				app.Press("id:review-clips")
				app.Press("id:clip-0-update")
				app.WaitFor("id:section-diff", time.Second)
				app.Press("id:apply-section")
				app.Press("id:review-clips")
				app.Press("id:clips-copy")
				if !strings.Contains(app.Clipboard, "11:45") {
					t.Error(app.Clipboard)
				}
			} else {
				app.Press("id:clip-0-source")
				app.WaitFor("text:11:45", time.Second)
			}
			if mode != "first-save" {
				if got, err := os.ReadFile(b); err != nil || string(got) != readerSample {
					t.Fatal("modified copy", err)
				}
			}
		})
	}
}

func TestMixedLineEndings(t *testing.T) {
	for _, tt := range []struct{ input, src, want string }{
		{"one\r\ntwo\nthree", "one\ntwo\nTHREE", "one\r\ntwo\nTHREE"},
		{"\ufeff一\n二\r\n三\n", "一\nB\n三\n", "\ufeff一\nB\r\n三\n"},
		{"a\r\nb\nc\r\nd\n", "a\nx\nb\nc\nd\n", "a\r\nx\r\nb\nc\r\nd\n"},
		{"a\r\nb\nc\r\nd\n", "a\nc\nd\n", "a\r\nc\r\nd\n"},
		{"a\r\nb\nc\r\nd\n", "A\nb\nc\nD\n", "A\r\nb\nc\r\nD\n"},
	} {
		d, err := decodeDocument("", []byte(tt.input))
		if err != nil {
			t.Fatal(err)
		}
		if got := string(d.encode(tt.src)); got != tt.want {
			t.Errorf("%q => %q, want %q", tt.input, got, tt.want)
		}
	}
}
