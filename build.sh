#!/usr/bin/env bash
# Cross compiles jrp for every supported platform next to this script (gitignored). Tests: ./run-tests.sh
# Usage: ./build.sh [optional version override]
set -euo pipefail

cd "$(dirname "$0")"

VERSION="${1:-$(cat VERSION)}"

# What gets released takes the library from go.mod, even where a go.work points to one that is being worked on.
export GOWORK=off

TARGETS=(
  "windows/amd64"
  "windows/arm64"
  "linux/amd64"
  "linux/arm64"
  "darwin/arm64"
)

echo "writing the licenses of Go and the modules"
go run ./tools/licenses LICENSES-third-party.txt

for target in "${TARGETS[@]}"; do
  goos="${target%/*}"
  goarch="${target#*/}"

  platform="$goos"
  if [[ "$goos" == "darwin" ]]; then
    platform="macos"
  fi

  out="jrp-${platform}-${goarch}"
  if [[ "$goos" == "windows" ]]; then
    out="${out}.exe"
  fi

  echo "building $out"
  # CGO is off so every target is a plain cross compile with no toolchain of its own; -trimpath keeps local paths out of the binary.
  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o "./$out" ./cmd/jrp
done

echo "built version ${VERSION}, done"
