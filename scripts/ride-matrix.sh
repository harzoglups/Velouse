#!/usr/bin/env bash
# Rebuild the station-to-station bike ride matrix (data/ride/matrix.json).
# Runs ON THE SERVER, from the service directory, weekly via cron:
#   1. download the OpenStreetMap extract if it changed (Geofabrik, ODbL)
#   2. prepare OSRM routing data with the bicycle profile (only if needed)
#   3. start OSRM for a few minutes, query the matrix, stop OSRM
# The previous matrix is kept if anything fails.
set -euo pipefail
export PATH="/usr/local/bin:/usr/bin:/bin:$PATH" # cron runs with a minimal PATH
cd "$(dirname "$0")/.."

IMAGE="ghcr.io/project-osrm/osrm-backend:v5.27.1"
PBF_URL="https://download.geofabrik.de/europe/france/midi-pyrenees-latest.osm.pbf"
DIR="data/osrm"
NET="$(basename "$PWD")_default" # docker-compose default network of this project
USER_ID="$(id -u):$(id -g)"
log() { echo "$(date '+%F %T') $*"; }

mkdir -p "$DIR"
log "downloading OSM extract (if changed)"
if [ -f "$DIR/region.osm.pbf" ]; then
  curl -fsSL -z "$DIR/region.osm.pbf" -o "$DIR/region.osm.pbf.new" "$PBF_URL"
else
  curl -fsSL -o "$DIR/region.osm.pbf.new" "$PBF_URL"
fi
if [ -s "$DIR/region.osm.pbf.new" ]; then
  mv "$DIR/region.osm.pbf.new" "$DIR/region.osm.pbf"
  rm -f "$DIR"/region.osrm*
  log "new extract: $(du -h "$DIR/region.osm.pbf" | cut -f1)"
else
  rm -f "$DIR/region.osm.pbf.new"
  log "extract unchanged"
fi

osrm() { docker run --rm -u "$USER_ID" -v "$PWD/$DIR:/data" "$IMAGE" "$@"; }
if [ ! -f "$DIR/region.osrm.mldgr" ]; then
  log "preparing routing data (bicycle profile)"
  # OSRM is verbose (thousands of map data warnings): keep its output aside
  {
    osrm osrm-extract -p /opt/bicycle.lua /data/region.osm.pbf
    osrm osrm-partition /data/region.osrm
    osrm osrm-customize /data/region.osrm
  } >"$DIR/prepare.log" 2>&1 || { log "preparation failed, see $DIR/prepare.log"; exit 1; }
fi

log "starting OSRM"
docker rm -f velouse-osrm >/dev/null 2>&1 || true
trap 'docker rm -f velouse-osrm >/dev/null 2>&1 || true' EXIT
docker run -d --name velouse-osrm --network "$NET" -u "$USER_ID" -v "$PWD/$DIR:/data" "$IMAGE" \
  osrm-routed --algorithm mld --max-table-size 1000 /data/region.osrm >/dev/null

log "building matrix"
docker-compose run --rm collect build-ride-matrix --data /data --osrm http://velouse-osrm:5000
log "done"
