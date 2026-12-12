package main

import (
	"errors"
	"os"
	"strings"

	"jimo/apps/desktop/locales"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (w *workspace) msg() locales.Messages { return locales.For(w.cx) }

const languageKey = "language"

func (w *workspace) languageMenu() core.Node {
	item := func(lang, label string) core.Node {
		return ui.MenuItem{Text: label, TestID: "lang-" + lang, Checked: func() bool { return w.language.Get() == lang }, OnSelect: func() {
			w.language.Set(lang)
			w.cx.SetLocale(lang)
			if lang == "" {
				w.cx.Storage().RemoveItem(languageKey)
			} else {
				w.cx.Storage().SetItem(languageKey, lang)
			}
			if w.sample && !w.dirty() {
				w.load(document{original: welcome(w.msg())}, true)
			}
			w.message("")
		}}
	}
	items := []core.Node{item("", w.msg().LanguageSystem()), ui.MenuSeparator{}}
	for _, lang := range locales.Catalog.Languages() {
		items = append(items, item(lang, locales.In(lang).LanguageName()))
	}
	return ui.Menu{Placement: core.PlaceTop, Align: core.AlignEnd, Label: w.msg().Language(), TestID: "language", Trigger: ui.Button{Variant: ui.ButtonGhost, Label: w.msg().Language(), Icon: lucide.Languages}, Children: items}
}

func cliMessages() locales.Messages {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if tag := os.Getenv(key); tag != "" {
			tag, _, _ = strings.Cut(tag, ".")
			return locales.In(strings.ReplaceAll(tag, "_", "-"))
		}
	}
	return locales.In("en")
}

// Defer translation until a worker error reaches the app or CLI.
type problem struct {
	message func(locales.Messages) string
	detail  string
	cause   error
}

func issue(msg func(locales.Messages) string) *problem { return &problem{message: msg} }
func (p *problem) Error() string                       { return p.describe(cliMessages()) }
func (p *problem) Unwrap() error                       { return p.cause }
func (p *problem) describe(m locales.Messages) string {
	parts := []string{p.message(m)}
	if p.detail != "" {
		parts = append(parts, p.detail)
	}
	if p.cause != nil {
		parts = append(parts, describeError(m, p.cause))
	}
	return strings.Join(parts, " · ")
}
func describeError(m locales.Messages, err error) string {
	var p *problem
	if errors.As(err, &p) {
		return p.describe(m)
	}
	return err.Error()
}
