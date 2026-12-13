# Jimo desktop

Open the language picker in the status bar to follow the system or save a preference. Search using a language’s own name, its name in the current UI or English, or a language code such as `ar`, `pt-BR` or `zh-TW`. Arrow keys move through results and Return applies a choice. Escape clears a search or closes the picker. Changing languages updates the untouched welcome document and leaves your own text intact.

The picker lists the [bundled languages](locales/) automatically. Arabic, Hebrew, Persian and Urdu use a mirrored interface. Paragraphs follow their own writing direction. Source and code blocks stay left to right. HTML and PDF export infer direction from the content of each block, independently of the UI language. Language hints for font selection are heuristic, especially for scripts shared by multiple languages.

The new translations are machine-assisted. Corrections from native speakers are welcome. The app uses static resources and needs no translation service.

## Read and review

- Use the outline to jump between headings. Command-click a heading link or a relative Markdown link and press ⌘[ to return. ⌘⇧R opens a read-only view with internal links. ⌘⌥T toggles typewriter scrolling.
- Press ⌘/ to switch between the rendered document and Markdown source. Jimo carries a text selection to the same occurrence, including its direction. When you select a link label in source, switch back and press ⌘⇧C, the copy contains only the original selection. Moving the selection or editing the text ends this behavior.
- If the selection cannot be carried over safely, Jimo stays in the current view. Click to place a single caret and try again. Examples include selecting only a hidden link destination, selecting across just one edge of a link in the rendered view, or using multiple cursors. A caret inside hidden syntax can fall back to the start of its block.
- Press ⌘⇧E to collect a selection, paragraph, fenced code block or table row with its header. Add notes, order the excerpts and review the actual Markdown before copying it or saving a separate file. Marking a note resolved keeps the excerpt and omits that note from the handoff.
- In the file menu, choose **Compare** to review a second file or text from the clipboard. Tick individual changes on the right, then choose **Apply**. Unchecked text stays as it is in the current draft. Jimo applies the selection as one edit. Press ⌘Z to undo and ⇧⌘Z to redo, even after switching between the rendered document and Markdown source. Save explicitly with ⌘S.
- For a partial revision, select the passage and choose **Compare → Compare selection with Clipboard**. The diff covers the selected Markdown only. The header shows nearby characters that will remain around the replacement. For example, if only the words inside bold markers are selected, paste the replacement words without extra markers. To replace an entire link, select its full syntax in source. If a selection cannot be mapped safely, select a continuous range in source. **Compare with Clipboard** still compares the whole document.
- After an automatic reload, the right side contains the previous version. Tick a change to bring it back. If you have edits, the right side contains the incoming file. You can inspect either side against the shared previous version. Jimo rechecks both files before applying, and checks disk contents again before saving. Use **Save As** to retain both versions. Jimo tries to keep your place using a line unique in both versions, then the original heading path or a nearby surviving heading. The status bar shows the resulting line.
- When you save an existing Markdown file in another folder, Jimo warns about relative links and images. Check the examples in the macOS save panel. Save again to the same destination to keep the paths as written, or choose the original folder. Jimo leaves the linked files in place.
- Drop a local Markdown file into the editor to open it. Save a new document before attaching images. For a PNG, JPEG or GIF outside its folder Jimo asks before copying it beside the document. It reuses identical images and chooses a new name on collision. Undoing an insertion leaves the copied image on disk.

### Review a copy

Each new clip starts with **Include in copy** checked. Clear it to omit that excerpt, its heading and its note. A partial delivery keeps the remaining clips pending. **Copy section** includes subsections and shows the copied line range.

For a table, **Clip this row** takes the entire data row even when you have highlighted text in one cell. Use ⌘⇧E to keep only that text. With titles enabled, the copy includes the Markdown heading path above the excerpt. Jimo omits headings containing `<`, avoids repeating a section’s own heading and never adds a filename to the path. Selections crossing headings can omit the path.

If a source changes, **Latest section** lets you compare an entire clipped section against its new version. Jimo uses the complete heading path when it uniquely identifies a section in both versions. Use **Latest row** for a data row in a top-level Markdown table. Both versions must have a unique table with the same heading path, header and delimiter line, and the first cell’s text must be nonempty and unique in that table. This lets you check a row after it moves. For ambiguous matches or smaller selections, revisit the document and select the text yourself.

Check the diff before adopting a change. Jimo rechecks the source when you apply it and keeps your note. If you keep a snapshot, **Recheck source** turns change detection back on.

Open **Review Markdown** in the Clips pane. Edit the text for this handoff without changing the original files, notes or collected excerpts. Use the arrows to step through warnings and the jump button to select a target or go to the line that uses it. You can supply a missing definition, remove the reference, or keep a relative path and deliver the file yourself.

Jimo checks the combined Markdown, including headings and unresolved notes. It flags local file and image references, missing heading targets, missing footnotes and simple explicit reference links such as `[manual][guide]`, and duplicate definitions. It skips code examples. It does not open linked files, fetch URLs, include attachments or infer whether a standalone `[word]` was meant to reference another document. Look over any private text or paths you selected before sharing.

**Copy** (⌘⇧C) and **Save As** (⌘S or ⌘⇧S inside this dialog) use the edited copy. If a source changes, review the snapshot before trying again. Canceling the file picker keeps your edits. The temporary copy is discarded after delivery or explicit dismissal. It is excluded from crash recovery. Original clips remain available.

## Local recovery

Undo history stays in memory for the current document and resets when you open, reload or create a document. Jimo keeps up to 500 edits within a 32 MiB change budget, always retaining the latest edit. Restoring syntax that requires source mode opens that view automatically.

The desktop app keeps up to eight recent paths. After a short pause in editing, Jimo writes one private JSON checkpoint per window under `Drafts` in the app data directory. The checkpoint can include the draft, source paths, annotations and a proposed revision. Checkpoints with excluded clips or a selection review require this version or newer to restore their scope. These files are local plaintext. Normal saves clear checkpoints once there is no outstanding work. Closing with pending notes or a comparison gives a choice to keep a snapshot or discard it.

Use **Recent files → Recover a copy** after an interruption. Recovery opens an unsaved copy, never writes to the original and keeps any clips already in the window. If the app stops before the next checkpoint, recent keystrokes may be lost. CLI-only exports do not create checkpoints.

## PDF and technical documents

Press ⌘P to preview the actual PDF with PDFKit on macOS. The default is A4 with the Jimo margins. Choose A5 or Letter, uniform margins and optional page numbers. Successful changes are remembered. The saved file uses the previewed bytes, with fresh checks of the source, disk and images. For a missing heading, jump to the source or choose a replacement for a simple inline link and review that edit. Choose **Keep as text in PDF** to print just that broken link’s label and formatting for this preview. The original Markdown stays unchanged. After saving a PDF, HTML or a Markdown excerpt file, the folder button in the status bar briefly offers **Show in Finder**.

If an image, raw HTML or an unsupported link prevents printing, the preview shows the source line. Jump there to edit it. For a missing local image written as `![alt](path)`, choose **Replace image…** to pick a PNG, JPEG or GIF under the document folder. Review the change to that one path and apply it to the draft. You can undo it. Preview again before exporting. Shared reference definitions and more complex syntax require a source edit. Pending image picks depend on the original folder and are excluded from recovery.

PDF export requires local Chrome or Chromium. Set `JIMO_CHROME` to its executable if discovery fails. The exporter embeds [Open Sans](assets/fonts/OFL.txt) and uses system fallback fonts. Browser and font versions affect pagination. Keep images within the document folder or its subdirectories. The exporter rejects remote images, raw HTML and unsupported destinations. Broken anchors stop export unless you explicitly keep their text in the preview. The CLI always rejects broken anchors. It measures tables, images and math at the selected printable width. The preview and CLI inspect the printed PDF before saving. If Chrome used a known missing glyph, Jimo reports the first affected page and, when available, the Unicode code point. Install a font that covers the character or replace it and print again. An existing output file is preserved even with `--force`.

The check recognizes Chromium’s Type 3 glyph names and identity-mapped composite fonts. It cannot detect missing characters inside pictures or outlines, every font encoding, or incorrect shaping. Check appearance and page breaks in the preview.

Reading view, PDF and HTML support Markdown footnotes, `$…$`, `$$…$$` and fenced `math`, `tex`, `latex` and `mermaid` blocks. Inline TeX and reference definitions open in source mode to preserve the original. Math and diagrams also need local Chrome or Chromium. The bundled [KaTeX](assets/renderer/katex.LICENSE) and [Mermaid](assets/renderer/mermaid.LICENSE) scripts run in a temporary profile with network access restricted. The resulting math is MathML and diagrams are static SVG images. Diagram configuration and click directives are unsupported. See the [third-party notices](assets/renderer/mermaid.NOTICES). To rebuild the compressed assets, run `go generate .` in this directory with npm installed. The update script checks the pinned package hashes before extracting them.

## Command line

From this directory, run `go run . --help` for all commands. Help and human-readable statistics follow `LC_ALL`, `LC_MESSAGES` and `LANG` in that order. JSON field names are stable.

```sh
go run . export notes.md -o notes.pdf
go run . export notes.md -o pocket.pdf --paper A5 --margin-mm 15 --page-numbers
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
