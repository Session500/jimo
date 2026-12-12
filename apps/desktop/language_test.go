package main

import (
	"strings"
	"testing"
	"time"

	"jimo/apps/desktop/locales"

	base "github.com/nsgo-dev/nsgo/base/locales"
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
