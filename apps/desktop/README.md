# Jimo desktop

Open the language picker in the status bar to follow the system or save a preference. Search using a language’s own name, its name in the current UI or English, or a language code such as `ar`, `pt-BR` or `zh-TW`. Arrow keys move through results and Return applies a choice. Escape clears a search or closes the picker. Changing languages updates the untouched welcome document and leaves your own text intact.

The picker lists the [bundled languages](locales/) automatically. Arabic, Hebrew, Persian and Urdu use a mirrored interface. Paragraphs follow their own writing direction. Source and code blocks stay left to right. HTML and PDF export infer direction from the content of each block, independently of the UI language. Language hints for font selection are heuristic, especially for scripts shared by multiple languages.

The new translations are machine-assisted. Corrections from native speakers are welcome. The app uses static resources and needs no translation service.

## Reading and export

- Use the outline to jump between headings. Command-click a heading link or a relative Markdown link and press ⌘[ to return.
- Press ⌘⇧E to collect a selection, paragraph, fenced code block or table row with its header. Excerpts stay in the current window. Review and copy them as Markdown or save a separate file.
- If another tool edits the file on disk, compare changes in Jimo. Save a copy to keep both versions when you have unsaved edits.
- Press ⌘P to preview and save an A4 PDF. The macOS preview uses PDFKit to display the actual output. Export requires a local Chrome or Chromium executable. Set `JIMO_CHROME` to its path if discovery fails.

PDF export embeds [Open Sans](assets/fonts/OFL.txt) and uses system fallback fonts. Font and browser versions can affect line breaks. Keep PNG, JPEG and GIF images in the document directory or its subdirectories. The exporter reports unsupported content such as remote images, raw HTML and unresolved heading links.

## Command line

From this directory, run `go run . --help` for all commands. Help and human-readable statistics follow `LC_ALL`, `LC_MESSAGES` and `LANG` in that order. JSON field names are stable.

```sh
go run . export notes.md -o notes.pdf
printf '# Hello\n' | go run . export - --pdf > hello.pdf
LC_ALL=fr_CA.UTF-8 go run . --help
```

## Contributing translations

Edit the YAML files in `locales/`. Use `en.yaml` as the source for application keys and keep parameter names, Markdown, keyboard shortcuts and CLI flags intact. Set `languageName` to the language’s own name. For languages missing in the pinned NSGo version, the package sections in each YAML file also translate shared controls. Check for newly supplied translations when upgrading NSGo.

Run these commands from `apps/desktop` with the NSGo CLI matching the repository’s `go.mod`. Commit the generated `locales/catalog_gen.go` alongside the YAML files.

```sh
nsgo i18n
go test ./...
go vet ./...
```

On macOS with Chrome or Chromium installed, run `JIMO_TEST_PDF=1 go test -count=1 ./...` to include PDF export. To test native language selection, a mixed Arabic/English draft and switching between rendered and source views, run

```sh
nsgo test -target macos -timeout 6m -run '^Test(LanguageSwitch|LanguagePicker|SavedLanguage|BidiWorkspace|EscapeAfterLanguageChange)$'
```
