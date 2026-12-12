package main

import (
	"errors"
	"os"
	"slices"
	"strings"

	"jimo/apps/desktop/locales"
)

func (w *workspace) msg() locales.Messages { return locales.For(w.cx) }

const languageKey = "language"

func (w *workspace) setLanguage(lang string) {
	if lang == w.language.Get() {
		return
	}
	w.language.Set(lang)
	w.cx.SetLocale(lang)
	if lang == "" {
		w.cx.Storage().RemoveItem(languageKey)
	} else {
		w.cx.Storage().SetItem(languageKey, lang)
	}
	if w.sample && !w.dirty() && len(w.edits.steps) == 0 {
		w.load(document{original: welcome(w.msg())}, true)
	}
	w.message("")
}

func savedLanguage(tag string) string {
	if slices.Contains(locales.Catalog.Languages(), tag) {
		return tag
	}
	return ""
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
