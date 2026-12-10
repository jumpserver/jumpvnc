#!/bin/bash
# Package the two native installers from the verified universal Viewer distribution.
set -euo pipefail

package=${1:?Usage: package-viewer.sh PACKAGE_DIR OUTPUT_DIR [--release]}
output=${2:?Missing output directory}
work=$(mktemp -d)
mount="$work/mounted"
cleanup() {
  if mount | grep -Fq " on $mount ("; then hdiutil detach "$mount"; fi
  rm -rf "$work"
}
trap cleanup EXIT
app=JumpVNC.app
binary="$app/Contents/MacOS/JumpVNC"
codesign --verify --deep --strict "$package/$app"
mkdir -p "$output" "$work/image/Documentation"
cp "$package/LICENSE" "$package/THIRD_PARTY_NOTICES.md" "$work/image/Documentation/"
ditto "$package/sources" "$work/image/Documentation/sources"
ln -s /Applications "$work/image/Applications"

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
  lipo "$package/$binary" -thin "$arch" -output "$work/image/$binary"
  [[ $(lipo -archs "$work/image/$binary") == "$arch" ]]
  codesign --force "${signing[@]}" "$work/image/$app"
  codesign --verify --deep --strict "$work/image/$app"
  hdiutil create -volname JumpVNC -fs HFS+ -format UDZO -srcfolder "$work/image" "$work/$name"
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
  cmp "$package/LICENSE" "$mount/Documentation/LICENSE"
  cmp "$package/sources/jumpvnc.tar.gz" "$mount/Documentation/sources/jumpvnc.tar.gz"
  if [[ ${3:-} == --release ]]; then
    spctl --assess --type execute "$mount/$app"
  fi
  hdiutil detach -quiet "$mount"
  mv "$work/$name" "$output/$name"
  (cd "$output" && shasum -a 256 "$name" > "$name.sha256")
  rm -rf "$work/image/$app"
done
