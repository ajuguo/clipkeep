#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TARGET="${1:-}"
OUTPUT_PATH="${2:-}"

if [[ -z "${TARGET}" || -z "${OUTPUT_PATH}" ]]; then
  echo "Usage: $(basename "$0") <target> <output-path>"
  exit 1
fi

mkdir -p "$(dirname "${OUTPUT_PATH}")"

case "${TARGET}" in
  windows-amd64)
    (
      cd "${ROOT_DIR}"
      if command -v zig >/dev/null 2>&1; then
        GOOS=windows GOARCH=amd64 CGO_ENABLED=1 \
          CC="zig cc -target x86_64-windows-gnu" \
          CXX="zig c++ -target x86_64-windows-gnu" \
          go build -tags production -trimpath -ldflags="-s -w -H windowsgui" -o "${OUTPUT_PATH}" ./cmd/clipkeeper
      else
        echo "zig is required to cross-build the Wails Windows app from this environment."
        echo "Install zig or build on Windows with a native C toolchain."
        exit 1
      fi
    )
    ;;
  *)
    echo "Unsupported target: ${TARGET}"
    echo "Supported targets: windows-amd64"
    exit 1
    ;;
esac
