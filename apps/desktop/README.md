# Jimo desktop

Open the language picker in the status bar to follow the system or save a preference. Search using a language’s own name, its name in the current UI or English, or a language code such as `ar`, `pt-BR` or `zh-TW`. Arrow keys move through results and Return applies a choice. Escape clears a search or closes the picker. Changing languages updates the untouched welcome document and leaves your own text intact.

The picker lists the [bundled languages](locales/) automatically. Arabic, Hebrew, Persian and Urdu use a mirrored interface. Paragraphs follow their own writing direction. Source and code blocks stay left to right. HTML and PDF export infer direction from the content of each block, independently of the UI language. Language hints for font selection are heuristic, especially for scripts shared by multiple languages.

The new translations are machine-assisted. Corrections from native speakers are welcome. The app uses static resources and needs no translation service.

## Mac updates

In the macOS app, choose **Jimo → Check for Updates…** below **About**. **Automatically Check for Updates** is on by default. Turn it off in the same menu to check only when you ask. If you use 0.3.1 or earlier, install 0.3.2 or later once from [Jimo releases](https://github.com/nsgo-dev/jimo/releases/latest).

- The standard Mac build checks the latest stable GitHub release once a day while running. It retries after an hour if the request fails. It sends no document text, filenames, paths or reading positions. A new version appears in the status bar outside focus mode. Click it to read the summary. **Open Page** opens the official release with full notes and a universal DMG to install yourself.
- A Mac release with a signed update feed uses NSGo and Sparkle for the schedule, release notes, installation and restart. Automatic downloading is off by default. The GitHub page checker stays off in this mode.
- Jimo asks about unsaved work before quitting. After a version increase, a normal launch tries to reopen the last unchanged file at its previous line or PDF page. A file you open explicitly or work you start takes priority. Jimo skips password-protected PDFs, legacy Word previews and unnamed drafts. Kept drafts remain available through [local recovery](#local-recovery).

### Ejecting the installer

After copying Jimo to Applications, eject the Jimo disk in Finder. A mounted disk contains another copy of Jimo that can appear in **Open With**. Keeping the downloaded DMG file is fine.

If a current or older installer is still mounted, open the installed app and choose **DMG** in the status bar or **Eject installer disk** in the **Jimo** menu. Select the disk by name and version. Each choice ejects one disk. If the disk is busy, finish copying or close the app running from that disk and try again in Finder.

The shortcut recognizes the standard universal DMG name and layout. It checks the app signature and version on the selected disk before requesting ejection. It leaves newer installers and default file associations alone. Use Finder for renamed installers and copies in other locations.

## Document formats

This section describes a build from this branch. Downloaded releases may have a smaller feature set. Use **File → Open** or drop a file onto the window. When several documents arrive together the remaining filenames stay in a queue. Open or dismiss each one in turn. The Clips notebook stays with the window.

| Format | What you can do | What Save does |
| --- | --- | --- |
| Markdown (.md, .markdown, .mdown) | Write in the rendered editor or source, compare revisions and export HTML or PDF. | Update the local file. In a valid PDF preview, ⌘S saves the displayed PDF. |
| UTF-8 text (.txt or no extension) | Edit literal text, find and replace, wrap lines and go to a line with ⌘L. | Save UTF-8 with the existing BOM and line endings. Use .txt for new copies. |
| LaTeX (.tex, .ltx) | Edit source, navigate and search. Jimo runs no TeX engine. | Save source only. |
| PDF (.pdf) | Read locally using PDFKit on Apple platforms or PDFium on Windows, Linux and Android. Scroll, zoom, use thumbnails, bookmarks and local page links. | Read only. |
| Word (.docx) | Read extracted headings, paragraphs and tables. Use **System preview** to inspect the file on disk. | Read only. **Import a Markdown copy** opens a new draft with a separate destination. |
| Word 97–2003 (.doc) | Request a system preview if available. | Read only. |

**New** creates a Markdown draft. The File menu also offers plain text and LaTeX. The Edit menu follows the focused control. Search and notes have their own undo history. Save As keeps existing clips attached to their original file. Clips from an unnamed draft acquire a path on its first save.

For a PDF, enter a page number and press Return, or use ⌘F and Return to search across pages. Drag to highlight text directly on the page. Search matches and clip sources highlight the exact occurrence on the page, even when the same words appear twice. Choose **Page text** to switch to extracted text and choose it again to return. Reading a PDF requires no browser. Jimo cannot search a scan without a text layer and disables extraction, search and clips on copy-restricted PDFs. External links, scripts and file actions in the PDF are ignored. Passwords are used for unlocking only.

The Word content view shows document order and an outline. Look at the coverage notice before importing. It omits deleted and hidden runs, comments, headers, footers and embedded objects. Insertions and moved-in text may appear. Revisions, formatting, complex fields and table layouts can change or disappear in a copy. Review the original before relying on it. The reader rejects macros, encrypted packages and malformed files. It does not retrieve external parts.

Select text in a text file, LaTeX source, DOCX or a PDF and press ⌘⇧E. A selection spanning PDF pages copies as one passage. Adding it to Clips creates one excerpt per page so each source opens at the right location. Literal selections are fenced in the outgoing Markdown so their links and formatting remain examples. The source location and file version stay local. Read-only originals contribute only selected content and metadata to recovery. Restoring a checkpoint creates an unbound draft. Review an excerpt again when its source changes.

The native readers accept PDFs up to 256 MiB and other files up to 64 MiB. DOCX has additional limits on expanded data, XML complexity and extracted text. The app reads one file at a time. It checks disk changes before writing and uses a temporary sibling for replacement. A different program can still change a target between a successful check and the final rename.

## Read and review

- Use the outline to jump between headings. Command-click a heading link or a relative Markdown link and press ⌘[ to return. ⌘⇧R opens a read-only view with internal links. ⌘⌥T toggles typewriter scrolling.
- Press ⌘/ to switch between the rendered document and Markdown source. Jimo carries a text selection to the same occurrence, including its direction. When you select a link label in source, switch back and press ⌘⇧C, the copy contains only the original selection. Moving the selection or editing the text ends this behavior.
- If the selection cannot be carried over safely, Jimo stays in the current view. Click to place a single caret and try again. Examples include selecting only a hidden link destination, selecting across just one edge of a link in the rendered view, or using multiple cursors. A caret inside hidden syntax can fall back to the start of its block.
- Press ⌘⇧E to collect a selection, paragraph, fenced code block or table row with its header. Collecting a clip keeps the current layout and focus mode. Open **Clips** to add notes, order the excerpts and review the actual Markdown before copying it or saving a separate file. Marking a note resolved keeps the excerpt and omits that note from the handoff.
- In the file menu, choose **Compare** to review a second file or text from the clipboard. Tick individual changes on the right, then choose **Apply**. Unchecked text stays as it is in the current draft. Jimo applies the selection as one edit and keeps the current view when it can represent the result. Press ⌘Z to undo and ⇧⌘Z to redo, even after switching between the rendered document and Markdown source. Save explicitly with ⌘S.
- For a partial revision, select the passage and choose **Compare → Compare selection with Clipboard**. The diff covers the selected Markdown only. The header shows nearby characters that will remain around the replacement. For example, if only the words inside bold markers are selected, paste the replacement words without extra markers. To replace an entire link, select its full syntax in source. If a selection cannot be mapped safely, select a continuous range in source. **Compare with Clipboard** still compares the whole document.
- After an automatic reload, the right side contains the previous version. Tick a change to bring it back. If you have edits, a selection, or an incoming file that the rendered editor cannot display, Jimo keeps the current draft and shows the incoming file on the right. You can inspect either side against the shared previous version. Jimo rechecks both files before applying, and checks disk contents again before saving. Use **Save As** to retain both versions. Jimo tries to keep your place using a line unique in both versions, then the original heading path or a nearby surviving heading. The status bar shows the resulting line.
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

If an image, raw HTML or an unsupported link prevents printing, the preview shows the source line. Jump there to edit it in the current view. For a missing local image written as `![alt](path)`, choose **Replace image…** to pick a PNG, JPEG or GIF under the document folder. Review the change to that one path and apply it to the draft. You can undo it. Preview again before exporting. Shared reference definitions and more complex syntax require a source edit. Pending image picks depend on the original folder and are excluded from recovery.

PDF export requires local Chrome or Chromium. Set `JIMO_CHROME` to its executable if discovery fails. The exporter embeds [Open Sans](assets/fonts/OFL.txt) and uses system fallback fonts. Browser and font versions affect pagination. Keep images within the document folder or its subdirectories. The exporter rejects remote images, raw HTML and unsupported destinations. Broken anchors stop export unless you explicitly keep their text in the preview. The CLI always rejects broken anchors. It measures tables, images and math at the selected printable width. The preview and CLI inspect the printed PDF before saving. If Chrome used a known missing glyph, Jimo reports the first affected page and, when available, the Unicode code point. Install a font that covers the character or replace it and print again. An existing output file is preserved even with `--force`.

The check recognizes Chromium’s Type 3 glyph names and identity-mapped composite fonts. It cannot detect missing characters inside pictures or outlines, every font encoding, or incorrect shaping. Check appearance and page breaks in the preview.

Reading view, PDF and HTML support Markdown footnotes, `$…$`, `$$…$$` and fenced `math`, `tex`, `latex` and `mermaid` blocks. Inline TeX and reference definitions open in source mode to preserve the original. Math and diagrams also need local Chrome or Chromium. The bundled [KaTeX](assets/renderer/katex.LICENSE) and [Mermaid](assets/renderer/mermaid.LICENSE) scripts run in a temporary profile with network access restricted. The resulting math is MathML and diagrams are static SVG images. Diagram configuration and click directives are unsupported. See the [third-party notices](assets/renderer/mermaid.NOTICES). To rebuild the compressed assets, run `go generate .` in this directory with npm installed. The update script checks the pinned package hashes before extracting them.

## Command line

Use `open` for any supported file and `new` or `append` for writable formats. Piped input defaults to Markdown. The Markdown operations `outline`, `stats` and `export` retain their behavior for extensionless scripts. Add `--format markdown` to those commands when an existing script treats a .txt file as Markdown. For `open`, explicitly overriding a file's normal format with `--format markdown|text|latex` opens a separate draft. Choose a matching output extension for export, even with `--force`.

From this directory, run `go run . --help` for all commands. Help and human-readable statistics follow `LC_ALL`, `LC_MESSAGES` and `LANG` in that order. JSON field names are stable.

```sh
go run . export notes.md -o notes.pdf
go run . export notes.md -o pocket.pdf --paper A5 --margin-mm 15 --page-numbers
printf '# Hello\n' | go run . export - --pdf > hello.pdf
LC_ALL=fr_CA.UTF-8 go run . --help
```

## Adding a built-in format

Register the provider in `formats.go` with a stable ID, extensions, input limit, decoder, optional encoder and command IDs. Keep document decoding independent of the window. The host owns dialogs, destination checks, file changes, recovery and the notebook. Only include a writer for a format that can preserve the original. Add Finder associations in `nsgo.yaml` and test them with `TestFormatAssociations`.

Use `commands.go` for command labels, shortcuts, visibility, target resolution and native menu integration. Supply localized labels and test an RTL layout, stale callbacks and the disabled command paths. Page navigation and Markdown publication reuse `internal/pages`. Word conversion in `internal/word` has no permission to save a document. Providers are trusted Go code shipped with the app. This build has no third-party executable loader or compiler service.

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
