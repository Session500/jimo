package main

import (
	"strings"
	"testing"
	"time"

	"jimo/apps/desktop/locales"

	base "github.com/nsgo-dev/nsgo/base/locales"
	"github.com/nsgo-dev/nsgo/core"
	desktop "github.com/nsgo-dev/nsgo/desktop/locales"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestRegionalLanguages(t *testing.T) {
	for _, tc := range []struct{ env, tag, copyLabel, noResults string }{
		{"de_CH.UTF-8", "de", "Kopieren", "Keine Ergebnisse"},
		{"es_MX.UTF-8", "es", "Copiar", "Sin resultados"},
		{"fr_CA.UTF-8", "fr", "Copier", "Aucun résultat"},
		{"ko_KR.UTF-8", "ko", "복사하기", "결과 없음"},
		{"pt_BR.UTF-8", "pt-BR", "Copiar", "Nenhum resultado"},
		{"vi_VN.UTF-8", "vi", "Sao chép", "Không có kết quả"},
		{"C", "en", "Copy", "No results"},
	} {
		t.Run(tc.env, func(t *testing.T) {
			t.Setenv("LC_ALL", tc.env)
			m := locales.In(tc.tag)
			if got := cli(t, 0, "", "--help"); !strings.Contains(got, m.CliHeading()) {
				t.Fatalf("expected %q in help, got %q", m.CliHeading(), got)
			}
			if got := desktop.In(tc.tag).Copy(); got != tc.copyLabel {
				t.Errorf("Copy = %q, want %q", got, tc.copyLabel)
			}
			if got := base.In(tc.tag).ListResults(0); got != tc.noResults {
				t.Errorf("ListResults(0) = %q, want %q", got, tc.noResults)
			}
		})
	}
}

func TestSavedLanguage(t *testing.T) {
	app := nsgotest.Start(t, root, nsgotest.Locale("en-US"), nsgotest.Storage(map[string]string{languageKey: "vi"}))
	app.WaitFor("id:section-0 >> text:Ghi chú viết bài", time.Second)
	app.Press("id:language")
	app.WaitFor("id:language-results", time.Second)
	app.Type("id:language-results >> role:textbox", "korean")
	app.WaitFor("id:lang-ko", time.Second)
	app.Press("id:lang-ko")
	app.WaitFor("id:section-0 >> text:글쓰기 노트", time.Second)
}

func TestWelcomeDocuments(t *testing.T) {
	for _, lang := range locales.Catalog.Languages() {
		t.Run(lang, func(t *testing.T) {
			m := locales.In(lang)
			doc := welcome(m)
			openText(t, doc)
			if _, err := printDocument(m.WelcomeTitle(), "", doc); err != nil {
				t.Fatalf("cannot print welcome document: %v", err)
			}
		})
	}
}

func TestLanguageSearch(t *testing.T) {
	items := languageChoices("zh-Hans", "fr")
	if items[0].ID != useSystem || items[1].ID != "fr" || !items[1].Checked || len(items) != len(locales.Catalog.Languages())+1 {
		t.Fatal("missing pinned language or duplicate")
	}
	for _, tc := range []struct{ query, tag string }{
		{"espanol", "es"}, {"Francais", "fr"}, {"德语", "de"}, {"Japanese", "ja"}, {"Tiếng Việt", "vi"}, {"pt_br", "pt-BR"}, {"ZH_tw", "zh-Hant"}, {"system", "system"},
		{"ar", "ar"}, {"ar_SA", "ar"}, {"阿拉伯语", "ar"}, {"العربية", "ar"}, {"Hebrew", "he"}, {"فارسی", "fa"}, {"اردو", "ur"},
	} {
		found := filterLanguages(items, tc.query)
		if len(found) == 0 || found[0].ID != tc.tag {
			t.Errorf("no top match for %q, expected %s", tc.query, tc.tag)
		}
	}
	if got := filterLanguages(items, "zzzzz"); len(got) > 0 {
		t.Fatalf("unexpected hits %v", got)
	}
}

func TestLanguagePicker(t *testing.T) {
	app := nsgotest.Start(t, root, nsgotest.Locale("zh-CN"), nsgotest.Size(800, 480))
	app.Press("id:language")
	app.WaitFor("id:language-results", time.Second)
	captureTest(t, app, "picker")
	app.Type("id:language-results >> role:textbox", "zzzz")
	app.WaitForGone("id:lang-system", time.Second)
	app.Key("escape")
	app.WaitFor("id:lang-system", time.Second)
	app.Key("escape")
	app.WaitForGone("id:language-results", time.Second)
	if _, ok := app.Storage().GetItem(languageKey); ok {
		t.Fatal("cancel changed language")
	}
}

func TestBidiWorkspace(t *testing.T) {
	const src = "# دليل Markdown\n\nهذا نص عربي مع **كلمة** ورقم 42.\n\n- بند أول\n- بند آخر\n\n> اقرأ هذا النص\n\nEnglish text (v1.2).\n\n- First item\n\n```go\nfmt.Println(42)\n```\n"
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return editorRoot(cx, launchRequest{doc: &document{original: src}}) }, nsgotest.Size(980, 740), nsgotest.Locale("en"))
	app.WaitFor("id:section-0", time.Second)
	captureTest(t, app, "mixed-en")
	app.Press("id:language")
	app.WaitFor("id:language-results", time.Second)
	app.Type("id:language-results >> role:textbox", "ar")
	app.WaitFor("id:lang-ar", time.Second)
	app.Key("enter")
	app.WaitForGone("id:language-results", time.Second)
	app.WaitFor("id:rich-editor-content >> text:English text", time.Second)
	captureTest(t, app, "mixed-ar")
	app.Press("id:file-menu")
	app.WaitFor("text:تصدير PDF…", time.Second)
	app.Press("id:focus-from-menu")
	app.WaitFor("id:exit-focus", time.Second)
	app.Press("id:exit-focus")
	app.Press("id:language")
	app.WaitFor("id:language-results", time.Second)
	captureTest(t, app, "picker-ar")
	app.Key("escape")
	app.WaitForGone("id:language-results", time.Second)
	// Let the native modal return keyboard focus to the document.
	app.Advance(350 * time.Millisecond)
	app.Key("mod+/")
	app.WaitFor("id:source", time.Second)
	captureTest(t, app, "source-ar")
	if nsgotest.Target() == "" {
		app.Key("mod+a")
		app.Key("mod+c")
		if got := app.Clipboard; got != src {
			t.Fatalf("language switch changed text: %q", got)
		}
	}
}

func TestEscapeAfterLanguageChange(t *testing.T) {
	app := nsgotest.Start(t, root, nsgotest.Locale("en"), nsgotest.Size(800, 480))
	app.Press("id:language")
	app.WaitFor("id:language-results", time.Second)
	app.Type("id:language-results >> role:textbox", "ar")
	app.Key("enter")
	app.WaitForGone("id:language-results", time.Second)
	app.WaitFor("id:section-0 >> text:"+locales.In("ar").WelcomeTitle(), time.Second)
	app.Press("id:focus")
	app.WaitFor("id:exit-focus", time.Second)
	app.Key("mod+f")
	app.WaitFor("id:query", time.Second)
	app.Key("escape")
	app.WaitForGone("id:query", time.Second)
	app.WaitFor("id:exit-focus", time.Second)
	app.Key("escape")
	app.WaitForGone("id:exit-focus", time.Second)
	app.Press("id:file-menu")
	app.WaitFor("text:"+locales.In("ar").ExportPdf(), time.Second)
	app.Key("escape")
	app.WaitForGone("id:focus-from-menu", time.Second)
}

func TestEveryLanguage(t *testing.T) {
	items := languageChoices("en", "")
	for _, tag := range locales.Catalog.Languages() {
		t.Run(tag, func(t *testing.T) {
			m := locales.In(tag)
			for _, query := range []string{tag, m.LanguageName()} {
				results := filterLanguages(items, query)
				if len(results) == 0 || results[0].ID != tag {
					t.Errorf("%s did not select %s", query, tag)
				}
			}
			if !strings.Contains(m.ExportPdf(), "PDF") || !strings.Contains(m.SavePdf(), "PDF") || !strings.Contains(m.CliOutput(), "--pdf") {
				t.Errorf("unexpected PDF labels %q / %q or CLI flags in %q", m.ExportPdf(), m.SavePdf(), m.CliOutput())
			}
			if got := locales.Catalog.Match(tag); got != tag {
				t.Errorf("locale %s resolved to %s", tag, got)
			}
			if !strings.Contains(m.SaveChanges("notes.md"), "notes.md") {
				t.Error("missing filename in save prompt")
			}
			if m.Discard() == m.Cancel() || m.Discard() == m.Save() || m.Save() == m.Cancel() {
				t.Errorf("ambiguous save prompt: %q / %q / %q", m.Save(), m.Discard(), m.Cancel())
			}
			if m.PreviousPage() == m.NextPage() {
				t.Errorf("ambiguous PDF page controls: %q", m.NextPage())
			}
			if got := desktop.In(tag).Copy(); got == "" {
				t.Error("missing native Copy")
			}
			if base.In(tag).ListResults(2) == base.In(tag).ListResults(3) {
				t.Error("non-varying result count")
			}
		})
	}
}
