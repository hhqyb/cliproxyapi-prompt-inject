#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

goos="$(go env GOOS)"
goarch="$(go env GOARCH)"
case "$goos" in
  darwin) ext="dylib" ;;
  windows) ext="dll" ;;
  *) ext="so" ;;
esac

out="../../plugins/${goos}/${goarch}"
mkdir -p "$out"
CGO_ENABLED=1 go build -buildmode=c-shared -trimpath -o "$out/prompt-inject.${ext}" .
rm -f "$out/prompt-inject.h"

printf 'built %s\n' "$out/prompt-inject.${ext}"
