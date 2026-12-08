#!/usr/bin/env bash
# Pull an off-server copy of the raw archive and of the nightly database
# backups. Settings come from deploy.local.conf (gitignored):
#   VPS_USER, VPS_HOST, VPS_PATH, and optionally LOCAL_BACKUP_DIR
#   (default: ~/Backups/velouse).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
# shellcheck source=/dev/null
source "$ROOT/deploy.local.conf"
VPS_PATH="${VPS_PATH#"$HOME"/}"
VPS_PATH="${VPS_PATH#\~/}"
DEST="${LOCAL_BACKUP_DIR:-$HOME/Backups/velouse}"
SRC="$VPS_USER@$VPS_HOST:$VPS_PATH/data"

mkdir -p "$DEST/raw" "$DEST/backups"
echo "$(date '+%F %T') pulling $SRC -> $DEST"
# raw/: append-only archive, never delete locally.
rsync -az --timeout=120 "$SRC/raw/" "$DEST/raw/"
# backups/: mirror the server's rotation (7 nightly copies).
rsync -az --timeout=120 --delete "$SRC/backups/" "$DEST/backups/"
echo "$(date '+%F %T') done: $(du -sh "$DEST" | cut -f1)"
