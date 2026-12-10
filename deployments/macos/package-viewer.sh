#!/bin/bash
# Package the two native installers from the verified universal Viewer distribution.
set -euo pipefail

package=${1:?Usage: package-viewer.sh PACKAGE_DIR OUTPUT_DIR [--release]}
output=${2:?Missing output directory}
resources=$(cd "$(dirname "$0")" && pwd)
work=$(cd "$(mktemp -d)" && pwd -P)
mount="$work/mounted"
cleanup() {
  if [[ -d "$mount/JumpVNC.app" ]]; then hdiutil detach "$mount" || return; fi
  rm -rf "$work"
}
trap cleanup EXIT
app=JumpVNC.app
binary="$app/Contents/MacOS/JumpVNC"
codesign --verify --deep --strict "$package/$app"
docs="$app/Contents/Resources/Documentation"
mkdir -p "$output" "$work/image"
python3 -m venv "$work/tools"
"$work/tools/bin/python" -m pip install --disable-pip-version-check --only-binary=:all: \
  --require-hashes -r "$resources/dmg-requirements.txt"

case "${3:-}" in
  --release)
    identity=$(security find-identity -v -p codesigning | awk '/"Developer ID Application:/ {print $2; exit}')
    : "${identity:?No Developer ID Application signing identity is available}"
    signing=(--sign "$identity" --options runtime --timestamp)
    ;;
  '') signing=(--sign -) ;;
  *) echo "Unknown packaging mode: $3" >&2; exit 2 ;;
esac

for arch in arm64 x86_64; do
  label=$arch
  if [[ $arch == x86_64 ]]; then label=x64; fi
  name="jumpvnc-viewer-macos-$label.dmg"
  ditto "$package/$app" "$work/image/$app"
  mkdir -p "$work/image/$docs"
  cp "$package/LICENSE" "$package/THIRD_PARTY_NOTICES.md" "$work/image/$docs/"
  ditto "$package/sources" "$work/image/$docs/sources"
  lipo "$package/$binary" -thin "$arch" -output "$work/image/$binary"
  [[ $(lipo -archs "$work/image/$binary") == "$arch" ]]
  codesign --force "${signing[@]}" "$work/image/$app"
  codesign --verify --deep --strict "$work/image/$app"
  "$work/tools/bin/dmgbuild" -s "$resources/dmg-settings.py" \
    -D app="$work/image/$app" -D background="$resources/dmg-background.png" JumpVNC "$work/$name"
  if [[ ${3:-} == --release ]]; then
    codesign --sign "$identity" --timestamp "$work/$name"
    xcrun notarytool submit "$work/$name" --keychain-profile JumpVNC-notary --wait --timeout 30m
    xcrun stapler staple "$work/$name"
    xcrun stapler validate "$work/$name"
    spctl --assess --type open --context context:primary-signature "$work/$name"
  fi
  hdiutil verify -quiet "$work/$name"
  hdiutil attach -quiet -readonly -nobrowse -mountpoint "$mount" "$work/$name"
  [[ $(lipo -archs "$mount/$binary") == "$arch" ]]
  [[ $(readlink "$mount/Applications") == /Applications ]]
  codesign --verify --deep --strict "$mount/$app"
  "$work/tools/bin/python" - "$mount" <<'PYTHON'
from pathlib import Path
import sys
from ds_store import DSStore

volume = Path(sys.argv[1])
assert {p.name for p in volume.iterdir() if not p.name.startswith(".")} == {"JumpVNC.app", "Applications"}
with DSStore.open(str(volume / ".DS_Store"), "r") as store:
    app_x, app_y = store["JumpVNC.app"]["Iloc"]
    target_x, target_y = store["Applications"]["Iloc"]
    assert app_x < target_x and app_y == target_y
    assert store["."]["icvp"]["backgroundImageAlias"] and (volume / ".background.png").is_file()
PYTHON
  cmp "$package/LICENSE" "$mount/$docs/LICENSE"
  cmp "$package/THIRD_PARTY_NOTICES.md" "$mount/$docs/THIRD_PARTY_NOTICES.md"
  cmp "$package/sources/jumpvnc.tar.gz" "$mount/$docs/sources/jumpvnc.tar.gz"
  if [[ ${3:-} == --release ]]; then
    spctl --assess --type execute "$mount/$app"
  fi
  hdiutil detach -quiet "$mount"
  mv "$work/$name" "$output/$name"
  (cd "$output" && shasum -a 256 "$name" > "$name.sha256")
  rm -rf "$work/image/$app"
done
