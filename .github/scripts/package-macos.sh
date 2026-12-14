#!/usr/bin/env bash
set -euo pipefail

: "${VERSION:?Missing desktop version}"
output="$RUNNER_TEMP/jimo-build"
app="$output/Jimo-$VERSION-macos_universal/Jimo.app"
dmg="$output/releases/jimo-$VERSION-macos-universal.dmg"
build=(nsgo build -target macos_universal -output "$output")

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
