#!/bin/sh
# Run in a clean checkout. No package install and no npm lifecycle scripts.
set -eu
cd "$(dirname "$0")"
dest="$PWD"
tmp=$(mktemp -d)
trap 'rm -r "$tmp"' EXIT
cd "$tmp"
update() {
  name=$1
  archive=$(npm pack --silent --ignore-scripts "$1@$2")
  printf '%s  %s\n' "$3" "$archive" | shasum -a 256 -c -
  tar -xOf "$archive" "package/dist/$name.min.js" > "$name.js"
  gzip -nc "$name.js" > "$dest/$name.js.gz"
  tar -xOf "$archive" package/LICENSE > "$dest/$name.LICENSE"
  if [ "$name" = mermaid ]; then
    tar -xOf "$archive" package/THIRD_PARTY_NOTICES > "$dest/$name.NOTICES"
  fi
}
update katex 0.19.1 24da5a599eb2fcede2e270b99a6ff48bca816beecc95feeb84e8cccbd1bb34fd
update mermaid 12.4.1 451500a73f3f24f6c973ba489dd12cdefa393511d14c3425037b5ba022a34dd6
