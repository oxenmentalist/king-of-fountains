#!/bin/bash
set -euo pipefail
KOF_ROOT=$(cd "$(dirname "$0")/.." && pwd)
cd "$KOF_ROOT"
VERSION=${VERSION:-0.1.0}
[[ $VERSION =~ ^[0-9]+(\.[0-9]+){0,2}$ ]] || exit 1
mkdir -p dist
KOF_STAGE=$(mktemp -d "$KOF_ROOT/build/.archive.XXXXXX")
trap 'rm -rf "$KOF_STAGE"' EXIT
KOF_RELEASE="$KOF_STAGE/KING OF FOUNTAINS"
mkdir "$KOF_RELEASE"
ditto "build/KING OF FOUNTAINS.app" "$KOF_RELEASE/KING OF FOUNTAINS.app"
cp build/kof README.md LICENSE THIRD_PARTY_NOTICES.md plan.md "$KOF_RELEASE/"
cp -R docs "$KOF_RELEASE/"
mkdir -p "$KOF_RELEASE/integrations/neovim/lua"
cp integrations/neovim/lua/king_of_fountains.lua "$KOF_RELEASE/integrations/neovim/lua/"
mkdir -p "$KOF_RELEASE/assets" "$KOF_RELEASE/testdata/integration"
cp assets/king-of-fountains-logo.png assets/README.md "$KOF_RELEASE/assets/"
cp testdata/integration/the-last-fountain.fountain "$KOF_RELEASE/testdata/integration/"
cp -R licenses "$KOF_RELEASE/"
cp internal/render/fonts/OFL.txt "$KOF_RELEASE/licenses/Courier-Prime-OFL.txt"
ditto -c -k --sequesterRsrc --keepParent "$KOF_RELEASE" "dist/king-of-fountains-$VERSION-$(uname -m).zip"
printf 'Packaged dist/king-of-fountains-%s-%s.zip\n' "$VERSION" "$(uname -m)"
