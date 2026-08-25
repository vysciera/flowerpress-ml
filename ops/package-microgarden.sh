#!/bin/sh
set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
OUTPUT=${1:-"$ROOT/dist/flowerpress-microgarden.zip"}

case "$OUTPUT" in
  /*) ;;
  *) OUTPUT="$PWD/$OUTPUT" ;;
esac

STAGE=$(mktemp -d "${TMPDIR:-/tmp}/flowerpress-microgarden.XXXXXX")
trap 'rm -rf "$STAGE"' EXIT INT TERM HUP

mkdir -p "$(dirname -- "$OUTPUT")"
rm -f "$OUTPUT"

# Keep the Dockerfile at the archive root so Microgarden/Microflower can use
# the ZIP directly as a container build context. Runtime state, local secrets,
# host metadata, and platform-specific dependency trees are intentionally omitted.
tar -C "$ROOT" -cf - \
  --exclude='./.git' \
  --exclude='./.env' \
  --exclude='./__MACOSX' \
  --exclude='*/.DS_Store' \
  --exclude='./frontend/node_modules' \
  --exclude='./frontend/dist' \
  --exclude='./backend/bin' \
  --exclude='./backend/.env' \
  --exclude='./data' \
  --exclude='./dist' \
  --exclude='*.zip' \
  --exclude='*.log' \
  . | tar -C "$STAGE" -xf -

(
  cd "$STAGE"
  zip -qr "$OUTPUT" .
)

printf 'wrote %s\n' "$OUTPUT"
