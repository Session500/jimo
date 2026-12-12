package main

import (
	"slices"
	"strings"
	"unicode"

	"jimo/apps/desktop/locales"

	"github.com/nsgo-dev/nsgo/base"
	controls "github.com/nsgo-dev/nsgo/base/locales"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
	"golang.org/x/text/unicode/norm"
)

const useSystem = "system"

func languageChoices(current, selected string) []base.CommandItem {
	lang := language.Make(current)
	names := display.Tags(lang)
	english := display.English.Tags()
	system := base.CommandItem{ID: useSystem, Label: locales.In(current).LanguageSystem(),
		Checked: selected == "", Keywords: []string{"system default", "auto"}}
	if system.Checked {
		system.Description = locales.In(current).LanguageName()
	}
	items := []base.CommandItem{system}
	for _, id := range locales.Catalog.Languages() {
		tag := language.Make(id)
		native := locales.In(id).LanguageName()
		name := english.Name(tag)
		if names != nil {
			if local := names.Name(tag); local != "" {
				name = local
			}
		}
		keywords := []string{id, english.Name(tag), name}
		if strings.EqualFold(name, native) {
			name = ""
		}
		items = append(items, base.CommandItem{ID: id, Label: native, Description: name,
			Keywords: keywords, Checked: id == selected})
	}
	order := collate.New(lang, collate.IgnoreCase)
	slices.SortStableFunc(items[1:], func(a, b base.CommandItem) int {
		if a.Checked != b.Checked {
			if a.Checked {
				return -1
			}
			return 1
		}
		return order.CompareString(a.Keywords[2], b.Keywords[2])
	})
	return items
}

// Fold accents for search only. Keep native spelling in labels and documents.
func searchName(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		if r == '_' {
			return '-'
		}
		return unicode.ToLower(r)
	}, norm.NFD.String(s))
}

func filterLanguages(items []base.CommandItem, query string) []base.CommandItem {
	query = searchName(strings.TrimSpace(query))
	if query == "" {
		return items
	}
	// Treat typed region codes like the app locale without mapping unknown queries to English.
	tag := query
	if strings.Contains(query, "-") {
		if _, err := language.Parse(query); err == nil {
			candidate := locales.Catalog.Match(query)
			if candidate != "en" || strings.HasPrefix(query, "en-") {
				tag = strings.ToLower(candidate)
			}
		}
	}
	var exact, matches []base.CommandItem
	terms := strings.Fields(query)
	for _, item := range items {
		if strings.ToLower(item.ID) == tag || searchName(item.Label) == query {
			exact = append(exact, item)
			continue
		}
		names := searchName(item.Label + " " + strings.Join(item.Keywords, " "))
		if !slices.ContainsFunc(terms, func(term string) bool { return !strings.Contains(names, term) }) {
			matches = append(matches, item)
		}
	}
	return append(exact, matches...)
}

func languageRow(e base.CommandEntry) core.Node {
	var content []core.Node
	lang := e.ID
	if e.ID == useSystem {
		lang = ""
		content = append(content, ui.Icon(lucide.Monitor, 16, func() core.Color { return muted }))
	}
	content = append(content, core.Text{Content: e.Label, MaxLines: 1,
		Style: core.Style{Language: lang, WritingDirection: core.WritingAuto, FontSize: 15, LineHeight: 22, Color: ink}},
		core.Text{Content: e.Description, MaxLines: 1, Style: fill.Merge(caption)})
	if e.ID != useSystem {
		content = append(content, core.Text{Content: e.ID, Style: caption.Merge(core.Style{WritingDirection: core.WritingLTR})})
	}
	if e.Checked {
		content = append(content, ui.Icon(lucide.Check, 16, func() core.Color { return accent }))
	} else {
		content = append(content, core.View{Style: core.Style{Width: core.Pt(16)}})
	}
	return core.View{TestID: "lang-" + e.ID, Style: fill.Merge(row).Merge(core.Style{Gap: 12}), Children: content}
}

func (w *workspace) languageDialog() core.Node {
	m := w.msg()
	cx := w.cx
	// Let NSGo dismiss the modal before SetLocale replaces the localized tree.
	var pending string
	return ui.CommandDialog{
		TestID: "language-dialog", Open: w.choosingLanguage.Get,
		OnClose: func() {
			id := pending
			pending = ""
			if id != "" {
				if id == useSystem {
					id = ""
				}
				w.setLanguage(id)
			}
			w.focusEditor()
		},
		OnOpenChange: func(open bool, _ base.Reason) { w.choosingLanguage.Set(open) },
		Style:        core.Style{Width: core.Pt(468)},
		Command: ui.Command{
			TestID: "language-results", Label: m.Language(), SearchLabel: m.Language(),
			SearchSuffix: icon("close-languages", m.Close(), "", lucide.X, func() { w.choosingLanguage.Set(false) }),
			Placeholder:  controls.ListSearch(cx) + "  ·  English, العربية, zh…",
			EmptyText:    controls.ListNothingFound(cx),
			Items: func() []base.CommandItem {
				return languageChoices(cx.Env().Language(), w.language.Get())
			},
			Filter: filterLanguages, RenderItem: languageRow,
			Style: core.Style{Height: core.Pt(min(420, cx.Env().Window().Height-80))},
			OnSelect: func(id string) {
				pending = id
				w.choosingLanguage.Set(false)
			},
		},
	}
}
