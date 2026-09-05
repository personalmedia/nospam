#!/usr/bin/env bash
# =============================================================================
#  NOSPAM.PM stylesheet build
#
#  Compiles internal/web/assets/input.css (fonts + design system) with the
#  Tailwind CSS standalone CLI into internal/web/static/css/app.css, keeping
#  only the utility classes found in the templates. No Node, no CDN: the
#  pinned binary is downloaded once into bin/.cache and its SHA-256 checked.
#  The output is committed, so a plain `go build` never needs this script;
#  run it (or bin/build.sh) after touching templates or input.css.
#
#  Usage: bin/css.sh [--watch] [--check]
#    --watch   rebuild on every change (development)
#    --check   exit 1 if app.css is out of date with its sources (CI)
# =============================================================================
set -euo pipefail

TW_VERSION=""
TW_SHA256="4af3198c015616ea7d6617974ec3d70d987ecc00c1ca8463b0a30fd65cc7c06e"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CACHE="$ROOT/bin/.cache"
BIN="$CACHE/tailwindcss-$TW_VERSION"
INPUT="internal/web/assets/input.css"
CONFIG="internal/web/assets/tailwind.config.js"
OUTPUT="internal/web/static/css/app.css"

case "$(uname -s)-$(uname -m)" in
    Linux-x86_64)  ASSET="tailwindcss-linux-x64" ;;
    Linux-aarch64) ASSET="tailwindcss-linux-arm64" ;;
    Darwin-x86_64) ASSET="tailwindcss-macos-x64" ;;
    Darwin-arm64)  ASSET="tailwindcss-macos-arm64" ;;
    *) echo "css.sh: unsupported platform $(uname -s)-$(uname -m)" >&2; exit 1 ;;
esac

cd "$ROOT"
mkdir -p "$CACHE"
if [[ ! -x "$BIN" ]]; then
    echo "css.sh: downloading tailwindcss $TW_VERSION ($ASSET)"
    curl -fsSL -o "$BIN.tmp" "https://github.com/tailwindlabs/tailwindcss/releases/download/$TW_VERSION/$ASSET"
    if [[ "$ASSET" == "tailwindcss-linux-x64" ]]; then
        echo "$TW_SHA256  $BIN.tmp" | sha256sum -c - >/dev/null || { rm -f "$BIN.tmp"; echo "css.sh: checksum mismatch" >&2; exit 1; }
    fi
    chmod +x "$BIN.tmp" && mv "$BIN.tmp" "$BIN"
fi

if [[ "${1:-}" == "--check" ]]; then
    TMP="$(mktemp)"; trap 'rm -f "$TMP"' EXIT
    BROWSERSLIST_IGNORE_OLD_DATA=1 "$BIN" -c "$CONFIG" -i "$INPUT" -o "$TMP" --minify >/dev/null 2>&1
    if cmp -s "$TMP" "$OUTPUT"; then echo "css.sh: $OUTPUT is up to date"; exit 0; fi
    echo "css.sh: $OUTPUT is out of date, run bin/css.sh" >&2; exit 1
fi

export BROWSERSLIST_IGNORE_OLD_DATA=1
exec "$BIN" -c "$CONFIG" -i "$INPUT" -o "$OUTPUT" --minify ${1:+"$1"}
