#!/usr/bin/env bash
set -euo pipefail

: "${VERSION:?}" "${GITHUB_RUN_NUMBER:?}" "${GITHUB_RUN_ATTEMPT:?}"
: "${NSGO_APPLE_CERTIFICATE:?}" "${NSGO_APPLE_CERTIFICATE_PASSWORD:?}" "${APPSTORE_API_KEY_P8:?}" "${NSGO_APP_STORE_KEY_ID:?}" "${NSGO_APP_STORE_ISSUER:?}"

keychain="$RUNNER_TEMP/ios.keychain-db"
cert="$RUNNER_TEMP/distribution.p12"
export NSGO_APP_STORE_KEY="$RUNNER_TEMP/AuthKey_$NSGO_APP_STORE_KEY_ID.p8"
trap 'rm -f "$cert" "$NSGO_APP_STORE_KEY"; security delete-keychain "$keychain" 2>/dev/null || true' EXIT
password=$(openssl rand -base64 32)
security create-keychain -p "$password" "$keychain"
security set-keychain-settings -lut 3600 "$keychain"
security unlock-keychain -p "$password" "$keychain"
(umask 077; printf '%s' "$NSGO_APPLE_CERTIFICATE" | base64 --decode > "$cert")
security import "$cert" -k "$keychain" -P "$NSGO_APPLE_CERTIFICATE_PASSWORD" -T /usr/bin/codesign
rm "$cert"
security set-key-partition-list -S apple-tool:,apple: -s -k "$password" "$keychain" >/dev/null
security list-keychains -d user -s "$keychain" "$HOME/Library/Keychains/login.keychain-db"
security find-identity -v -p codesigning "$keychain" | grep -F 'Apple Distribution:' | grep -F '(LXCL4Z68GU)'
(umask 077; printf '%s' "$APPSTORE_API_KEY_P8" | base64 --decode > "$NSGO_APP_STORE_KEY")
unset APPSTORE_API_KEY_P8

cd apps/desktop
nsgo sign -target ios
unset NSGO_APPLE_CERTIFICATE NSGO_APPLE_CERTIFICATE_PASSWORD

# Each retry needs a distinct CFBundleVersion if the previous upload already reached Apple.
build_number=$((GITHUB_RUN_NUMBER * 100 + GITHUB_RUN_ATTEMPT))
output="$RUNNER_TEMP/testflight"
nsgo build -target ios -channel store -build-number "$build_number" -output "$output" .
app="$output/Jimo-$VERSION-ios/Jimo.app"
test -s "$app/embedded.mobileprovision"
codesign --verify --strict --deep "$app"
ipa="$output/releases/jimo-$VERSION-ios.ipa"
nsgo publish ios -dry-run -notify=false -submit=false "$ipa"
nsgo publish ios -notify=false -submit=false "$ipa"
