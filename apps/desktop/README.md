# Jimo desktop

Use the language button in the bottom-right corner to follow the system language or save a preference. Jimo supports Deutsch, English, Español, Français, 日本語, 한국어, Português (Brasil), Tiếng Việt, 简体中文 and 繁體中文. Switching languages updates the unedited welcome document and leaves your own text intact.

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

On macOS with Chrome or Chromium installed, run `JIMO_TEST_PDF=1 go test -count=1 ./...` to include PDF export. Run `nsgo test -target macos -run '^TestLanguageSwitch$'` for the native menu and draft-preservation test.
