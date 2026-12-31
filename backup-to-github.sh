#!/usr/bin/env bash
set -euo pipefail

APP_DIR="$(cd "$(dirname "$0")" && pwd)"
PGDATA="$APP_DIR/.pgdata"
PGLOG="$APP_DIR/postgres.log"
PGBIN="/usr/lib/postgresql/18/bin"
BACKUP_DIR="$APP_DIR/db-backup"
DUMP_FILE="$BACKUP_DIR/billing-latest.sql"

cd "$APP_DIR"

# Start local PostgreSQL briefly if not already running
STARTED_PG=0
if [ -d "$PGDATA" ] && ! "$PGBIN/pg_ctl" -D "$PGDATA" status >/dev/null 2>&1; then
  "$PGBIN/pg_ctl" -D "$PGDATA" -l "$PGLOG" -o "-p 5433 -h 127.0.0.1 -k $PGDATA" start >/dev/null
  STARTED_PG=1
fi
cleanup() {
  if [ "$STARTED_PG" -eq 1 ] && [ -d "$PGDATA" ]; then
    "$PGBIN/pg_ctl" -D "$PGDATA" stop -m fast >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

mkdir -p "$BACKUP_DIR"

# Dump database cleanly (excluding transient user_sessions)
PGPASSWORD=billing pg_dump \
  -h 127.0.0.1 -p 5433 -U billing -d billing \
  --clean --if-exists --no-owner --no-privileges \
  --exclude-table-data='public.user_sessions' \
  -f "$DUMP_FILE"

# Strip PostgreSQL 17+/18-only lines so PostgreSQL 14 (Windows 7) can restore cleanly
sed -i '/^\\restrict /d; /^\\unrestrict /d; /^SET transaction_timeout = 0;/d' "$DUMP_FILE"

# Stage all tracked changes + the database backup
git add -A

if git diff --cached --quiet; then
  echo "No changes to backup."
  exit 0
fi

git commit -m "Auto backup $(date '+%Y-%m-%d %H:%M')"
git push -u origin main
echo "Backup pushed to GitHub."
