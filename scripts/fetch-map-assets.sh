#!/usr/bin/env bash
# Download self-hosted map assets into a directory (default ./data/tiles):
#   toulouse.pmtiles        vector tiles of the Toulouse area (Protomaps daily build, ODbL)
#   fonts/<stack>/<range>.pbf  glyphs (Noto Sans, OFL) for Latin text
#   sprites/light*.{json,png}  map icons
#   places.json             place search index (streets, stops, points of interest)
#                           extracted from the tiles by tools/placesindex
# Requires go-pmtiles: go install github.com/protomaps/go-pmtiles@latest
# Usage: scripts/fetch-map-assets.sh [dest_dir]
set -euo pipefail

DEST="${1:-./data/tiles}"
BBOX="1.30,43.50,1.60,43.72" # Toulouse metropolitan area
MAXZOOM=15
ASSETS="https://protomaps.github.io/basemaps-assets"
PMTILES="$(command -v go-pmtiles || echo "$HOME/go/bin/go-pmtiles")"
[ -x "$PMTILES" ] || { echo "go-pmtiles not found (go install github.com/protomaps/go-pmtiles@latest)" >&2; exit 1; }

mkdir -p "$DEST/fonts" "$DEST/sprites"

# Latest available daily build (they are kept for a limited time).
BUILD=""
for i in $(seq 0 14); do
  d="$(date -v-"${i}"d +%Y%m%d 2>/dev/null || date -d "-$i day" +%Y%m%d)"
  if [ "$(curl -s -o /dev/null -w '%{http_code}' -I "https://build.protomaps.com/$d.pmtiles")" = 200 ]; then
    BUILD="$d"; break
  fi
done
[ -n "$BUILD" ] || { echo "no recent Protomaps build found" >&2; exit 1; }
echo "tiles: build $BUILD, bbox $BBOX, maxzoom $MAXZOOM"
"$PMTILES" extract "https://build.protomaps.com/$BUILD.pmtiles" "$DEST/toulouse.pmtiles.tmp" \
  --bbox="$BBOX" --maxzoom="$MAXZOOM" >/dev/null 2>&1
mv "$DEST/toulouse.pmtiles.tmp" "$DEST/toulouse.pmtiles"

echo "fonts and sprites"
for stack in "Noto Sans Regular" "Noto Sans Medium" "Noto Sans Italic"; do
  mkdir -p "$DEST/fonts/$stack"
  for range in 0-255 256-511 512-767 768-1023 8192-8447; do
    curl -sf -o "$DEST/fonts/$stack/$range.pbf" "$ASSETS/fonts/${stack// /%20}/$range.pbf"
  done
done
for f in light.json light.png light@2x.json light@2x.png dark.json dark.png dark@2x.json dark@2x.png; do
  curl -sf -o "$DEST/sprites/$f" "$ASSETS/sprites/v4/$f"
done
echo "place index"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DEST_ABS="$(cd "$DEST" && pwd)"
(cd "$ROOT/tools/placesindex" && go run . -pmtiles "$DEST_ABS/toulouse.pmtiles" -out "$DEST_ABS/places.json" -bbox "$BBOX")
du -sh "$DEST"
