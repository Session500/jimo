#!/usr/bin/env bash
set -euo pipefail

: "${VERSION:?}" "${GITHUB_RUN_NUMBER:?}"
output="$RUNNER_TEMP/jimo-android"
build=(nsgo build -target android_arm64 -build-number "$GITHUB_RUN_NUMBER" -output "$output")
if [[ ${1:-} == --sign ]]; then
  : "${ANDROID_KEYSTORE_BASE64:?Missing Android release keystore}" "${NSGO_KEYSTORE_PASSWORD:?}"
  keystore="$RUNNER_TEMP/jimo.p12"
  trap 'rm -f "$keystore"' EXIT
  (umask 077; printf '%s' "$ANDROID_KEYSTORE_BASE64" | base64 --decode > "$keystore")
  unset ANDROID_KEYSTORE_BASE64
  build+=(-keystore "$keystore" -key-alias jimo)
fi

"${build[@]}" ./apps/desktop
apk="$output/releases/jimo-$VERSION-android-arm64.apk"
tools="$ANDROID_HOME/build-tools/36.0.0"
"$tools/apksigner" verify --verbose "$apk"
if [[ ${1:-} == --sign ]]; then
  expected=$(keytool -exportcert -keystore "$keystore" -storepass:env NSGO_KEYSTORE_PASSWORD -alias jimo | sha256sum | cut -d' ' -f1)
  actual=$("$tools/apksigner" verify --print-certs "$apk" | awk '/Signer #1 certificate SHA-256 digest:/ { print $NF }')
  [[ -n "$actual" && "$actual" == "$expected" ]] || { echo "::error::Unexpected APK signer"; exit 1; }
  mkdir -p dist/release
  cp "$apk" dist/release/
fi
