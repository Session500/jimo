#!/usr/bin/env bash
set -euo pipefail

: "${VERSION:?}"
platform=${1:?Expected windows or linux}
case "$platform" in
  windows|linux) ;;
  *) exit 2 ;;
esac
output="$RUNNER_TEMP/jimo-$platform"
nsgo build -target "${platform}_x64,${platform}_arm64" -output "$output" ./apps/desktop

mkdir -p dist/release
for arch in x64 arm64; do
  name="jimo-$VERSION-$platform-$arch"
  dir="Jimo-$VERSION-${platform}_$arch"
  if [[ "$platform" == windows ]]; then
    cp "$output/releases/$name-setup.exe" dist/release/
  else
    deb="$output/releases/$name.deb"
    expected=arm64
    if [[ "$arch" == x64 ]]; then expected=amd64; fi
    [[ "$(dpkg-deb -f "$deb" Architecture)" == "$expected" ]]
    [[ -x "$output/$dir/Jimo" ]]
    cp "$deb" dist/release/
    tar -czf "dist/release/$name.tar.gz" -C "$output" "$dir"
  fi
done
