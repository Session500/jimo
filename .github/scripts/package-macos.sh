#!/usr/bin/env bash
set -euo pipefail

: "${VERSION:?Missing desktop version}"
output="$RUNNER_TEMP/jimo-build"
app="$output/Jimo-$VERSION-macos_universal/Jimo.app"
dmg="$output/releases/jimo-$VERSION-macos-universal.dmg"
build=(nsgo build -target macos_universal -output "$output")
key=$(ruby -ryaml -e 'puts YAML.safe_load(File.read("apps/desktop/nsgo.yaml")).dig("updates", "key").to_s.strip')
feed="$output/releases/appcast-macos_universal.xml"
if [[ -n "$key" ]]; then
  if [[ ${1:-} == --sign ]]; then
    : "${NSGO_UPDATES_KEY:?Missing the update signing key for the configured public key}"
  fi
  # Render commit subjects as literal text, without links or remote images.
  base=$(git describe --tags --abbrev=0 --match 'v[0-9]*.[0-9]*.[0-9]*' HEAD^ 2>/dev/null || true)
  notes="$RUNNER_TEMP/jimo-notes.md"
  git log --max-count=20 --format=%s "${base:+$base..}HEAD" |
    ruby -ne 'puts "- " + $_.chomp.gsub(/[[:punct:]]/) { |c| "&##{c.ord};" }' > "$notes"
  build+=(-channel direct -release-notes "$notes")
fi

if [[ ${1:-} == --sign ]]; then
  : "${MACOS_CERTIFICATE:?}" "${MACOS_CERTIFICATE_PASSWORD:?}" "${APPSTORE_API_KEY_P8:?}" "${NSGO_NOTARY_KEY_ID:?}" "${NSGO_NOTARY_ISSUER:?}"
  keychain="$RUNNER_TEMP/jimo.keychain-db"
  cert="$RUNNER_TEMP/jimo.p12"
  export NSGO_NOTARY_KEY="$RUNNER_TEMP/jimo.p8"
  trap 'rm -f "$cert" "$NSGO_NOTARY_KEY"; security delete-keychain "$keychain" 2>/dev/null || true' EXIT
  password=$(openssl rand -base64 32)
  security create-keychain -p "$password" "$keychain"
  security set-keychain-settings -lut 3600 "$keychain"
  security unlock-keychain -p "$password" "$keychain"
  (umask 077; printf '%s' "$MACOS_CERTIFICATE" | base64 --decode > "$cert")
  security import "$cert" -k "$keychain" -P "$MACOS_CERTIFICATE_PASSWORD" -T /usr/bin/codesign
  rm "$cert"
  security set-key-partition-list -S apple-tool:,apple: -s -k "$password" "$keychain" >/dev/null
  security list-keychains -d user -s "$keychain" "$HOME/Library/Keychains/login.keychain-db"
  identity="Developer ID Application: YLDM Co., Ltd. (LXCL4Z68GU)"
  security find-identity -v -p codesigning "$keychain" | grep -F "$identity"
  (umask 077; printf '%s' "$APPSTORE_API_KEY_P8" | base64 --decode > "$NSGO_NOTARY_KEY")
  unset MACOS_CERTIFICATE MACOS_CERTIFICATE_PASSWORD APPSTORE_API_KEY_P8
  build+=(-sign "$identity")
fi

"${build[@]}" ./apps/desktop
unset NSGO_UPDATES_KEY
if [[ -n "$key" ]]; then
  info="$app/Contents/Info.plist"
  test -d "$app/Contents/Frameworks/Sparkle.framework"
  test "$(plutil -extract SUPublicEDKey raw "$info")" = "$key"
  test "$(plutil -extract SUFeedURL raw "$info")" = "https://github.com/nsgo-dev/jimo/releases/latest/download/appcast-macos_universal.xml"
  test "$(plutil -extract SUEnableAutomaticChecks raw "$info")" = true
  test "$(plutil -extract SUScheduledCheckInterval raw "$info")" = 86400
  test "$(plutil -extract SUAutomaticallyUpdate raw "$info")" = false
fi
archs=$(lipo -archs "$app/Contents/MacOS/Jimo")
for arch in arm64 x86_64; do
  if [[ " $archs " != *" $arch "* ]]; then
    echo "::error::Missing $arch in universal app (found $archs)"
    exit 1
  fi
done
hdiutil verify "$dmg"
codesign --verify --deep --strict "$app"
if [[ ${1:-} == --sign ]]; then
  codesign --verify --strict "$dmg"
  xcrun stapler validate "$dmg"
  xcrun stapler validate "$app"
  spctl --assess --type execute --verbose "$app"
fi

bundle=$(plutil -extract CFBundleShortVersionString raw "$app/Contents/Info.plist")
cli=$("$app/Contents/MacOS/Jimo" --version)
if [[ "$bundle" != "$VERSION" || "$cli" != "Jimo $VERSION" ]]; then
  echo "::error::Expected $VERSION, got bundle $bundle and CLI $cli"
  exit 1
fi

mkdir -p dist/release
cp "$dmg" dist/release/
if [[ -n "$key" && ${1:-} == --sign ]]; then
  go run .github/scripts/verify-appcast.go "$key" "$feed" "$dmg" "$VERSION"
  cp "$feed" dist/release/
fi
