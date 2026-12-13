#!/usr/bin/env bash
set -euo pipefail

module=github.com/nsgo-dev/nsgo
version=$(go list -m -f '{{.Version}}' "$module")
if [[ ${1:-} != android ]]; then
  go install "$module/cmd/nsgo@$version"
  exit
fi

# The pinned nightly has newer Java sources than its embedded DEX. Rebuild the runtime in a private copy of the module.
go mod download "$module"
source_dir=$(go list -m -f '{{.Dir}}' "$module")
work=$(mktemp -d "$RUNNER_TEMP/nsgo.XXXXXXXX")
trap 'chmod -R u+w "$work"; rm -rf "$work"' EXIT
cp -R "$source_dir/." "$work/"
cd "$work"
chmod -R u+w internal/platform/android/runtime
sh internal/platform/android/runtime/build.sh
go install ./cmd/nsgo
