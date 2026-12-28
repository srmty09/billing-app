#!/usr/bin/env bash
set -euo pipefail

# Usage: ./recover.sh [github-repo-url]
# Automatically pulls the latest code + database backup from GitHub,
# restores PostgreSQL, rebuilds the app if needed, and installs the desktop shortcut.

REPO_URL="${1:-}"
APP_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$APP_DIR"

if [ -n "$REPO_URL" ]; then
  git remote set-url origin "$REPO_URL" 2>/dev/null || git remote add origin "$REPO_URL"
fi

echo "1/4 Pulling latest backup from GitHub..."
git pull --ff-only origin main

echo "2/4 Restoring PostgreSQL database..."
"$APP_DIR/restore-from-backup.sh"

if command -v go >/dev/null 2>&1; then
  echo "3/4 Building billing-app binary..."
  go build -o "$APP_DIR/billing-app" "$APP_DIR"
else
  echo "3/4 Skipping build (go not found)."
fi

DESKTOP_DIR="${XDG_DATA_HOME:-$HOME/.local/share}/applications"
mkdir -p "$DESKTOP_DIR"
cat > "$DESKTOP_DIR/billing-app.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=Billing App
Comment=GST Billing, Items & Invoice Manager
Exec=$APP_DIR/BillingApp
Icon=$APP_DIR/assets/icon.svg
Terminal=false
Categories=Office;Finance;
StartupWMClass=BillingApp
EOF
chmod +x "$DESKTOP_DIR/billing-app.desktop"

echo "4/4 Recovery complete! Run $APP_DIR/BillingApp to open the app."
