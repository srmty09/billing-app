#!/usr/bin/env bash
set -euo pipefail

APP_DIR="$(cd "$(dirname "$0")" && pwd)"
PGDATA="$APP_DIR/.pgdata"
PGLOG="$APP_DIR/postgres.log"
PGBIN="/usr/lib/postgresql/18/bin"
DUMP_FILE="$APP_DIR/db-backup/billing-latest.sql"

if [ ! -f "$DUMP_FILE" ]; then
  echo "Backup file not found: $DUMP_FILE" >&2
  exit 1
fi

if [ ! -d "$PGDATA" ]; then
  PWFILE="$(mktemp)"
  trap 'rm -f "$PWFILE"' EXIT
  printf '%s' "billing" > "$PWFILE"
  "$PGBIN/initdb" -D "$PGDATA" -U billing --auth=scram-sha-256 --pwfile="$PWFILE" >/dev/null
  rm -f "$PWFILE"
  trap - EXIT
fi

if ! "$PGBIN/pg_ctl" -D "$PGDATA" status >/dev/null 2>&1; then
  "$PGBIN/pg_ctl" -D "$PGDATA" -l "$PGLOG" -o "-p 5433 -h 127.0.0.1 -k $PGDATA" start >/dev/null
fi

PGPASSWORD=billing psql -h 127.0.0.1 -p 5433 -U billing -d postgres -tc "SELECT 1 FROM pg_database WHERE datname = 'billing'" | grep -q 1 \
  || PGPASSWORD=billing psql -h 127.0.0.1 -p 5433 -U billing -d postgres -c "CREATE DATABASE billing OWNER billing;" >/dev/null

PGPASSWORD=billing psql -h 127.0.0.1 -p 5433 -U billing -d billing -v ON_ERROR_STOP=1 -f "$DUMP_FILE" >/dev/null
echo "Database restored from $DUMP_FILE"
