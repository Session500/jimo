# Jimo · 即墨

A native Markdown editor built with Go and [NSGo](https://github.com/nsgo-dev/nsgo). Write with inline formatting, switch to Markdown source, or hide the toolbar and outline for focus mode. Documents stay in local Markdown files.

[Website](https://jimo.nsgo.dev/) · [Downloads](https://github.com/nsgo-dev/jimo/releases/latest) · [Guide and shortcuts](https://jimo.nsgo.dev/guide/) · [CLI command builder](https://jimo.nsgo.dev/cli/)

![Jimo in writing mode with a document outline, a task list and a table](apps/web/public/writing.png)

## Install

Choose the matching file from [Releases](https://github.com/nsgo-dev/jimo/releases/latest) and compare its SHA-256 digest with the same filename in `SHA256SUMS`. On macOS use `shasum -a 256 <file>`, on Linux use `sha256sum <file>`, and in PowerShell use `Get-FileHash <file> -Algorithm SHA256`.

| Platform | Distribution starting with 0.3.1 |
| --- | --- |
| macOS | Open the signed, notarized Universal DMG and drag Jimo.app to Applications. Eject the disk image in Finder, then launch Jimo from Applications. The DMG supports Intel and Apple Silicon. |
| Windows | Run the x64 or ARM64 setup executable. Windows installers are currently unsigned. |
| Linux | Install the x64 or ARM64 Debian package, or extract the matching tarball and run `Jimo` in its directory. |
| Android | Install the signed ARM64 APK. |
| iOS | Builds go to TestFlight. Access requires a tester invitation. |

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

Markdown remains the default for new drafts. Jimo also edits UTF-8 text and LaTeX source, reads PDFs locally and opens Word documents for review. Importing a DOCX creates a separate Markdown draft. See [format support and limitations](apps/desktop/README.md#document-formats) before working with a published release.

On macOS, Jimo 0.3.2 and later include **Jimo → Check for Updates…** and an automatic check preference. [How Mac updates and reading position recovery work](apps/desktop/README.md#mac-updates).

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

With the NSGo CLI installed, run the native tests in a graphical macOS session and package the universal app.

```sh
nsgo test -target macos ./apps/desktop
nsgo build -target macos_universal -output "$PWD/dist" ./apps/desktop
```

### Website and workspace

Use Node.js 26 and pnpm 12.3.4. From the repository root, run `pnpm install --frozen-lockfile`.

| Command | Purpose |
| --- | --- |
| `pnpm dev` | Start the website development server |
| `pnpm desktop` | Run the native editor |
| `pnpm test` | Run Go tests, vet, TypeScript checks and website tests |
| `pnpm build` | Build the desktop binary and prerender the website |
| `pnpm package:mac` | Build the universal macOS app and DMG with NSGo |
| `pnpm build:pages` | Prerender the site at the root of `https://jimo.nsgo.dev/` |

The Website workflow deploys `apps/web/dist/client/` through GitHub Pages after the Release workflow completes on main, including when only TestFlight fails. Set the Pages source to GitHub Actions. Run the Website workflow manually from main to redeploy. The Pages build reads the latest stable GitHub release and fails if any expected installer or `SHA256SUMS` is missing. The prerendered download links also work when a visitor cannot reach the GitHub API.

## Releases

To release Jimo, bump `version` in `apps/desktop/nsgo.yaml` and the CLI version in `apps/desktop/cli.go` together. Use `MAJOR.MINOR.PATCH` without a leading `v`. Pull requests check the build without signing credentials.

On pushes to `main`, Release builds all five targets when the version exceeds the highest stable tag. It verifies the eight public packages against their build checksums, tags the tested commit and publishes the files with `SHA256SUMS`. Run Release on `main` to retry a failed build before publication. Existing versions are skipped.

### Mac update distribution

Without a pinned public update key, Jimo offers the stable GitHub release page. To enable in-app installation, the release maintainer sets the Ed25519 public key in `updates.key` in [nsgo.yaml](apps/desktop/nsgo.yaml) and stores its matching secret as `NSGO_UPDATES_KEY` in the release repository. Keep the secret out of the working tree. The update key is separate from the Apple signing identity. Preserve the same key across releases so installed apps can verify their successors.

The Mac packaging script selects the direct channel only when the public key is present. It embeds Sparkle, adds recent commit subjects as release notes and checks the feed URL and daily schedule in the packaged app. A signed release then verifies the update signature against the final universal DMG before including `appcast-macos_universal.xml` in the release and checksum list. A configured release fails if its key or feed is missing or invalid. Pull requests never receive release secrets. Upgrading from a build without Sparkle requires one manual installation.

### Mobile distribution

Android uses a base64 PKCS#12 keystore in `ANDROID_KEYSTORE_BASE64`, alias `jimo`, with the same `ANDROID_KEYSTORE_PASSWORD` for both the key and the store. Preserve the original key for updates. The workflow checks the APK signer against that key before upload.

After GitHub publication, a separate job signs the iOS build and uploads it to TestFlight. App Store Connect needs an app record for `dev.nsgo.jimo`, a distribution certificate in `IOS_DISTRIBUTION_P12` with `IOS_DISTRIBUTION_P12_PASSWORD`, and an API key with signing and upload permissions. A failed upload can be retried with **Re-run failed jobs** on the original run. Each attempt uses a new build number. Tester invitations and external beta review remain manual.
