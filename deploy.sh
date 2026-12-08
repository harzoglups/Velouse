#!/usr/bin/env bash
# Deploy Velouse to the server described in deploy.local.conf (gitignored).
# Usage: ./deploy.sh [--with-collector] [--skip-backup] [--skip-tests] [--dry-run] [--help]
set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
CONF="$ROOT/deploy.local.conf"

RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; BLUE='\033[0;34m'; NC='\033[0m'
step() { echo -e "${YELLOW}$*${NC}"; }
ok()   { echo -e "${GREEN}✓ $*${NC}"; }
die()  { echo -e "${RED}✗ $*${NC}" >&2; exit 1; }

WITH_COLLECTOR=false SKIP_BACKUP=false SKIP_TESTS=false DRY_RUN=false
for arg in "$@"; do
  case "$arg" in
    --with-collector) WITH_COLLECTOR=true ;;
    --skip-backup)    SKIP_BACKUP=true ;;
    --skip-tests)     SKIP_TESTS=true ;;
    --dry-run)        DRY_RUN=true ;;
    --help)
      cat <<EOF
Usage: ./deploy.sh [options]
  --with-collector  also restart the collector (only needed when its code changed;
                    it is always started if not running)
  --skip-backup     do not download a database backup first
  --skip-tests      do not run go vet / go test
  --dry-run         build and show what would be synced, change nothing remotely
Configuration: deploy.local.conf (copy deploy.local.conf.example)
EOF
      exit 0 ;;
    *) die "unknown option: $arg (see --help)" ;;
  esac
done

[ -f "$CONF" ] || die "missing $CONF (copy deploy.local.conf.example)"
# shellcheck source=/dev/null
source "$CONF"
for v in VPS_USER VPS_HOST VPS_PATH APP_HOST; do
  [ -n "${!v:-}" ] || die "$v missing in deploy.local.conf"
done
# VPS_PATH is relative to the remote home directory. A "~/..." value in the
# conf file is expanded locally by `source`: turn it back into a relative path.
VPS_PATH="${VPS_PATH#"$HOME"/}"
VPS_PATH="${VPS_PATH#\~/}"
TARGET="$VPS_USER@$VPS_HOST"
# The login shell on the server may not be bash: always wrap remote commands.
remote() { ssh "$TARGET" "bash -c '$*'"; }

echo -e "${BLUE}=== Deploying Velouse to $APP_HOST ===${NC}"

step "[1/6] Checks"
ssh -q "$TARGET" exit || die "cannot connect over SSH"
remote "test -f $VPS_PATH/.env" || die "$VPS_PATH/.env missing on the server (see .env.example)"
ok "SSH and server .env"

if [ "$SKIP_TESTS" = false ]; then
  step "[2/6] Tests"
  (cd "$ROOT" && go vet ./... && go test ./...) || die "tests failed"
  ok "tests passed"
else
  step "[2/6] Tests skipped"
fi

step "[3/6] Build linux/amd64 binary"
VERSION="$(cd "$ROOT" && git describe --always --dirty 2>/dev/null || echo dev)"
(cd "$ROOT" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o dist/velouse ./cmd/velouse)
ok "dist/velouse ($VERSION, $(du -h "$ROOT/dist/velouse" | cut -f1))"

FILES=(Dockerfile .dockerignore docker-compose.yml dist/velouse)
if [ "$DRY_RUN" = true ]; then
  step "[dry-run] would sync: ${FILES[*]} -> $TARGET:$VPS_PATH"
  (cd "$ROOT" && rsync -avzn --relative "${FILES[@]}" "$TARGET:$VPS_PATH/")
  exit 0
fi

if [ "$SKIP_BACKUP" = false ] && remote "docker ps --format {{.Names}} | grep -qx velouse-collect"; then
  step "[4/6] Database backup"
  TS="$(date +%Y%m%d_%H%M%S)"
  remote "rm -f $VPS_PATH/data/backups/predeploy.db"
  remote "docker exec velouse-collect /velouse backup --data /data --out /data/backups/predeploy.db"
  mkdir -p "$ROOT/backups"
  scp -q "$TARGET:$VPS_PATH/data/backups/predeploy.db" "$ROOT/backups/velouse_$TS.db"
  remote "rm -f $VPS_PATH/data/backups/predeploy.db"
  [ -s "$ROOT/backups/velouse_$TS.db" ] || die "empty backup, aborting"
  (cd "$ROOT/backups" && ls -t velouse_*.db | tail -n +11 | xargs -r rm --)
  ok "backups/velouse_$TS.db"
else
  step "[4/6] Backup skipped"
fi

step "[5/6] Sync and restart"
remote "mkdir -p $VPS_PATH/data $VPS_PATH/dist"
(cd "$ROOT" && rsync -az --relative "${FILES[@]}" "$TARGET:$VPS_PATH/")
remote "cd $VPS_PATH && docker-compose build serve && docker-compose up -d --no-deps serve"
if [ "$WITH_COLLECTOR" = true ] || ! remote "docker ps --format {{.Names}} | grep -qx velouse-collect"; then
  remote "cd $VPS_PATH && docker-compose up -d --no-deps collect"
  ok "collector (re)started"
else
  ok "collector left running (use --with-collector to restart it)"
fi

step "[6/6] Health check"
for i in $(seq 1 30); do
  code="$(curl -s -o /dev/null -w '%{http_code}' "https://$APP_HOST/healthz" || true)"
  [ "$code" = "200" ] && { ok "https://$APP_HOST/healthz OK"; break; }
  [ "$i" = 30 ] && die "health check failed (HTTP $code). Logs: ssh $TARGET \"bash -c 'cd $VPS_PATH && docker-compose logs --tail=50'\""
  sleep 4
done

echo -e "${GREEN}=== Deployed $VERSION ===${NC}"
