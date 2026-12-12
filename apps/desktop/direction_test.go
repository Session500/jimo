package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestMixedDirections(t *testing.T) {
	const src = "# 2026 — مرحبا\n\nEnglish **notes**.\n\n> مرحبا\n>\n> One\n\n- بند\n- آخر\n\n| العنوان | Value |\n| --- | --- |\n| عربي | 42 |\n\n`path` ثم نص\n\n```go\nfmt.Println(42)\n```\n"
	for name, render := range map[string]func() ([]byte, error){
		"pdf":  func() ([]byte, error) { return printDocument("test", "", src) },
		"html": func() ([]byte, error) { return exportHTML("test", src) },
	} {
		t.Run(name, func(t *testing.T) {
			content, err := render()
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{`<html lang="ar">`, `dir="rtl">2026`, `<blockquote dir="rtl">`, `<p dir="ltr">One`, `<ul dir="rtl">`, `<table dir="rtl">`, `<th dir="ltr">Value`, `<p dir="rtl"><code dir="ltr">path`} {
				if !bytes.Contains(content, []byte(want)) {
					t.Errorf("missing %s in body %s", want, content[max(0, len(content)-600):])
				}
			}
		})
	}
}

func TestScriptHints(t *testing.T) {
	for _, tc := range []struct{ source, lang string }{
		{"مرحبا", "ar"}, {"שלום", "he"}, {"گزارش", "fa"}, {"اردو ہے", "ur"},
		{"नमस्ते", "hi"}, {"বাংলা", "bn"}, {"ไทย", "th"}, {"தமிழ்", "ta"}, {"你好", "zh"}, {"日本語です", "ja"}, {"한국어", "ko"},
	} {
		b, err := exportHTML("test", "```\nمرحبا\n```\n\n"+tc.source)
		if err != nil || !strings.Contains(string(b), `lang="`+tc.lang+`"`) {
			t.Errorf("%s: %v, got %s", tc.lang, err, b)
		}
	}
}

func TestCombiningMarksInAnchors(t *testing.T) {
	ids := headingIDs([]string{"सागर", "सगर", "سَلَام", "Café"})
	for target, index := range map[string]int{"सागर": 0, "सगर": 1, "سَلَام": 2, "سلام": 2, "Cafe\u0301": 3} {
		if got := resolveID(ids, target); got != index {
			t.Errorf("%s matched %d, want %d", target, got, index)
		}
	}
	if _, err := printDocument("test", "", "# सागर\n\n[legacy](#सगर)\n"); err != nil {
		t.Fatal(err)
	}
}
