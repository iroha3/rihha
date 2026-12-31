#!/usr/bin/env bash
# Build rihha with version metadata injected from VERSION / git.
#
# Usage:
#   bash scripts/build.sh [output-path]
#   GOOS=linux GOARCH=arm64 bash scripts/build.sh bin/rihha-linux-arm64
#
# Env:
#   REPO  GitHub repo for self-update (default: iroha3/rihha)
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

VERSION="$(tr -d '[:space:]' < VERSION)"
VERSION="${VERSION#v}"
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo none)"
BUILD_DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
REPO="${REPO:-iroha3/rihha}"

OUT="${1:-bin/rihha}"
if [ "$#" -eq 0 ] && [ "$(go env GOOS)" = "windows" ]; then
  OUT="${OUT}.exe"
fi
mkdir -p "$(dirname "$OUT")"

CGO_ENABLED=0 go build -trimpath \
  -ldflags "-s -w -X rihha/internal/version.Version=v${VERSION} -X rihha/internal/version.Commit=${COMMIT} -X rihha/internal/version.BuildDate=${BUILD_DATE} -X rihha/internal/version.DefaultRepo=${REPO}" \
  -o "$OUT" ./cmd/rihha

echo "built $OUT (v${VERSION}, ${COMMIT})"
