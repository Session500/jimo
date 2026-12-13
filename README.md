# Jimo · 即墨

A native Markdown editor for macOS built with Go and [NSGo](https://github.com/nsgo-dev/nsgo). Write with inline formatting, switch to Markdown source, or hide the toolbar and outline for focus mode. Documents stay in local Markdown files.

[Website](https://jimo.nsgo.dev/) · [Download for Apple Silicon](https://github.com/nsgo-dev/jimo/releases/latest) · [Guide and shortcuts](https://jimo.nsgo.dev/guide/) · [CLI command builder](https://jimo.nsgo.dev/cli/)

![Jimo in writing mode with a document outline, a task list and a table](apps/web/public/writing.png)

## Install

The [v0.2.1 release](https://github.com/nsgo-dev/jimo/releases/tag/v0.2.1) targets Apple Silicon. YLDM Co., Ltd. (Team ID `LXCL4Z68GU`) signed Jimo.app with a Developer ID certificate. Apple notarized the app and the ZIP includes the stapled ticket.

1. Download the ZIP archive and `SHA256SUMS` from the [same release](https://github.com/nsgo-dev/jimo/releases/latest).
2. Run `shasum -a 256 -c SHA256SUMS` in the download directory. Verify that the archive reports `OK`.
3. Unzip the archive and move `Jimo.app` into `/Applications`.

Press **⌘ N** to create a document, **⌘ /** to toggle source mode and **⇧ ⌘ F** to toggle focus mode. Save with **⌘ S**.

## Command line

The app includes the CLI. Make it available in your current shell with a symlink and add the directory to your shell profile to keep it on your search path.

```sh
mkdir -p "$HOME/.local/bin"
ln -s /Applications/Jimo.app/Contents/MacOS/Jimo "$HOME/.local/bin/jimo"
export PATH="$HOME/.local/bin:$PATH"
jimo --version
```

```sh
printf '# Notes\n' | jimo new --stdin notes.md
printf '\nFirst draft.\n' | jimo append notes.md
jimo outline notes.md --json
jimo stats notes.md --json
jimo export notes.md -o notes.html
jimo open --source --line 3 notes.md
```

Use `-` as the input for `open`, `outline`, `stats` or `export` to read from a pipe. Use `jimo open --wait notes.md` to wait for the editor window to close. Run `jimo --help` for all options.

## Document formats on the development branch

Markdown remains the default for new drafts. The development build also edits UTF-8 text and LaTeX source, reads PDFs locally with PDFKit and opens Word documents for review. Importing a DOCX creates a separate Markdown draft. See [format support and limitations](apps/desktop/README.md#document-formats) before working with a published release.

## Development

| Path | Contents |
| --- | --- |
| [apps/desktop](apps/desktop) | Native editor, CLI, NSGo configuration, locales and tests |
| [apps/web](apps/web) | TanStack Start website, interactive examples and static assets |

### Desktop

Use Go 1.27.5 on macOS. The Go module lives at the repository root. Building and testing the editor does not require Node.js.

```sh
go test ./...
go vet ./...
go build -o dist/jimo ./apps/desktop
./dist/jimo --version
```

With the NSGo CLI installed, run the native tests in a graphical macOS session and package the app for Apple Silicon.

```sh
nsgo test -target macos ./apps/desktop
nsgo build -target macos_arm64 -installers=false -output "$PWD/dist" ./apps/desktop
```

### Website and workspace

Use Node.js 26 and pnpm 12.3.4. From the repository root, run `pnpm install --frozen-lockfile`.

| Command | Purpose |
| --- | --- |
| `pnpm dev` | Start the website development server |
| `pnpm desktop` | Run the native editor |
| `pnpm test` | Run Go tests, vet, TypeScript checks and website tests |
| `pnpm build` | Build the desktop binary and prerender the website |
| `pnpm package:mac` | Build the Apple Silicon app bundle with NSGo |
| `pnpm build:pages` | Prerender the site at the root of `https://jimo.nsgo.dev/` |

GitHub Pages serves the root of the `gh-pages` branch. Publish the contents of `apps/web/dist/client/`, including `CNAME` and `.nojekyll`, after building with `pnpm build:pages`.

## Desktop releases

To release Jimo, bump `version` in `apps/desktop/nsgo.yaml` and the CLI version in `apps/desktop/cli.go` together. Use `MAJOR.MINOR.PATCH` without a leading `v`. Pull requests check the build without signing credentials.

On a push to `main`, the Release workflow compares the desktop version with the highest stable tag. A higher version triggers tests, Developer ID signing and Apple notarization. Once the checks pass, the workflow tags the tested commit and publishes the Apple Silicon ZIP and `SHA256SUMS`. To retry a failed build, run Release on `main` from the Actions tab. Existing versions are skipped.
