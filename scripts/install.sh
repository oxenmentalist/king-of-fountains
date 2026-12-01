#!/bin/bash
set -euo pipefail
KOF_ROOT=$(cd "$(dirname "$0")/.." && pwd)
APP_DIR=${APP_DIR:-"$HOME/Applications"}
BIN_DIR=${BIN_DIR:-"$HOME/.local/bin"}
[[ -d "$KOF_ROOT/build/KING OF FOUNTAINS.app" ]] || { printf 'Run make build first.\n' >&2; exit 1; }
mkdir -p "$APP_DIR" "$BIN_DIR"
KOF_STAGE=$(mktemp -d "$APP_DIR/.kof-install.XXXXXX")
trap 'rm -rf "$KOF_STAGE"' EXIT
ditto "$KOF_ROOT/build/KING OF FOUNTAINS.app" "$KOF_STAGE/KING OF FOUNTAINS.app"
codesign --verify --strict "$KOF_STAGE/KING OF FOUNTAINS.app"
# Only the app bundle owned by this installer is replaced. Screenplays are untouched.
if [[ -e "$APP_DIR/KING OF FOUNTAINS.app" ]]; then
 identifier=$(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$APP_DIR/KING OF FOUNTAINS.app/Contents/Info.plist" 2>/dev/null || true)
 [[ "$identifier" == dev.kingoffountains.app ]] || { printf 'Refusing to replace an unrelated app bundle.\n' >&2; exit 1; }
 rm -rf "$APP_DIR/KING OF FOUNTAINS.app"
fi
mv "$KOF_STAGE/KING OF FOUNTAINS.app" "$APP_DIR/KING OF FOUNTAINS.app"
install -m 755 "$KOF_ROOT/build/kof" "$BIN_DIR/kof"
printf '%s/KING OF FOUNTAINS.app\n' "$(cd "$APP_DIR" && pwd)" > "$BIN_DIR/kof.app-path"
printf 'Installed %s/KING OF FOUNTAINS.app and %s/kof.\nNo default file associations were changed.\n' "$APP_DIR" "$BIN_DIR"
