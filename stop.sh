#!/usr/bin/env bash
set -euo pipefail

APP_DIR="$(cd "$(dirname "$0")" && pwd)"
PGDATA="$APP_DIR/.pgdata"
PGBIN="/usr/lib/postgresql/18/bin"

pkill -f "$APP_DIR/billing-app" 2>/dev/null || true

if [ -d "$PGDATA" ] && "$PGBIN/pg_ctl" -D "$PGDATA" status >/dev/null 2>&1; then
  "$PGBIN/pg_ctl" -D "$PGDATA" stop -m fast >/dev/null
  echo "PostgreSQL stopped"
fi
