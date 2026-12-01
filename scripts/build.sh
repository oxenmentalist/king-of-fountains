#!/bin/bash
# Build approach adapted from King of Lunch (MIT); see licenses/king-of-lunch.txt.
set -euo pipefail
KOF_ROOT=$(cd "$(dirname "$0")/.." && pwd)
cd "$KOF_ROOT"
VERSION=${VERSION:-0.1.0}
[[ $(uname -s) == Darwin ]] || { printf 'Building requires macOS.\n' >&2; exit 1; }
[[ $VERSION =~ ^[0-9]+(\.[0-9]+){0,2}$ ]] || { printf 'VERSION must be numeric, such as 0.1.0.\n' >&2; exit 1; }
for tool in go xcrun sips iconutil codesign plutil; do
 command -v "$tool" >/dev/null || { printf 'Missing build tool: %s\n' "$tool" >&2; exit 1; }
done
xcrun --find clang >/dev/null
export GOPATH="${GOPATH:-$KOF_ROOT/.cache/go}"
export GOCACHE="${GOCACHE:-$KOF_ROOT/.cache/go-build}"
export GOMODCACHE="${GOMODCACHE:-$KOF_ROOT/.cache/go-mod}"
export CGO_ENABLED=1
export MACOSX_DEPLOYMENT_TARGET=13.0
export CGO_CFLAGS="${CGO_CFLAGS:-} -mmacosx-version-min=13.0"
export CGO_LDFLAGS="${CGO_LDFLAGS:-} -mmacosx-version-min=13.0"
mkdir -p build
KOF_STAGE=$(mktemp -d "$KOF_ROOT/build/.package.XXXXXX")
trap 'rm -rf "$KOF_STAGE"' EXIT
KOF_APP="$KOF_STAGE/KING OF FOUNTAINS.app"
mkdir -p "$KOF_APP/Contents/MacOS" "$KOF_APP/Contents/Resources"
go build -trimpath -ldflags='-s -w -buildid=' -o "$KOF_APP/Contents/MacOS/king-of-fountains" ./cmd/king-of-fountains
go build -trimpath -ldflags='-s -w -buildid=' -o "$KOF_STAGE/kof" ./cmd/kof
cp packaging/Info.plist "$KOF_APP/Contents/Info.plist"
/usr/libexec/PlistBuddy -c "Set :CFBundleShortVersionString $VERSION" "$KOF_APP/Contents/Info.plist"
/usr/libexec/PlistBuddy -c "Set :CFBundleVersion $VERSION" "$KOF_APP/Contents/Info.plist"
plutil -lint "$KOF_APP/Contents/Info.plist"
printf 'APPL????' > "$KOF_APP/Contents/PkgInfo"
KOF_ICONS="$KOF_STAGE/AppIcon.iconset"
mkdir "$KOF_ICONS"
for size in 16 32 128 256 512; do
 sips -z "$size" "$size" assets/king-of-fountains-icon.png --out "$KOF_ICONS/icon_${size}x${size}.png" >/dev/null
 retina=$((size * 2))
 sips -z "$retina" "$retina" assets/king-of-fountains-icon.png --out "$KOF_ICONS/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns "$KOF_ICONS" -o "$KOF_APP/Contents/Resources/AppIcon.icns"
cp LICENSE THIRD_PARTY_NOTICES.md "$KOF_APP/Contents/Resources/"
cp -R licenses "$KOF_APP/Contents/Resources/"
cp internal/render/fonts/OFL.txt "$KOF_APP/Contents/Resources/licenses/Courier-Prime-OFL.txt"
codesign --force --sign - "$KOF_APP"
codesign --force --sign - "$KOF_STAGE/kof"
codesign --verify --strict "$KOF_APP"
codesign --verify --strict "$KOF_STAGE/kof"
rm -rf "build/KING OF FOUNTAINS.app"
mv "$KOF_APP" "build/KING OF FOUNTAINS.app"
mv -f "$KOF_STAGE/kof" build/kof
printf 'Built build/KING OF FOUNTAINS.app and build/kof.\n'
