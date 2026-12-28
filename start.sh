#!/usr/bin/env bash
set -euo pipefail

APP_DIR="$(cd "$(dirname "$0")" && pwd)"
PGDATA="$APP_DIR/.pgdata"
PGLOG="$APP_DIR/postgres.log"
PGBIN="/usr/lib/postgresql/18/bin"

if [ ! -d "$PGDATA" ]; then
  echo "Initializing local PostgreSQL cluster in $PGDATA..."
  PWFILE="$(mktemp)"
  trap 'rm -f "$PWFILE"' EXIT
  printf '%s' "billing" > "$PWFILE"
  "$PGBIN/initdb" -D "$PGDATA" -U billing --auth=scram-sha-256 --pwfile="$PWFILE" >/dev/null
  rm -f "$PWFILE"
  trap - EXIT
fi

if ! "$PGBIN/pg_ctl" -D "$PGDATA" status >/dev/null 2>&1; then
  "$PGBIN/pg_ctl" -D "$PGDATA" -l "$PGLOG" -o "-p 5433 -h 127.0.0.1 -k $PGDATA" start >/dev/null
  echo "PostgreSQL started on 127.0.0.1:5433"
fi

if [ ! -f "$APP_DIR/.env" ]; then
  cat > "$APP_DIR/.env" <<EOF
DATABASE_URL=postgres://billing:billing@127.0.0.1:5433/billing?sslmode=disable
ADDR=127.0.0.1:8080
EOF
  chmod 600 "$APP_DIR/.env"
fi

set -a
# shellcheck disable=SC1091
source "$APP_DIR/.env"
set +a

PGPASSWORD=billing psql -h 127.0.0.1 -p 5433 -U billing -d postgres -tc "SELECT 1 FROM pg_database WHERE datname = 'billing'" | grep -q 1 \
  || PGPASSWORD=billing psql -h 127.0.0.1 -p 5433 -U billing -d postgres -c "CREATE DATABASE billing OWNER billing;" >/dev/null

if [ ! -x "$APP_DIR/billing-app" ]; then
  (cd "$APP_DIR" && go build -o billing-app .)
fi

exec "$APP_DIR/billing-app"
