#!/bin/bash
# Tests and builds AI Pulse. Run it again after any change; the page is part of the program.
#   app/build.sh                 the Mac app into Applications, the Windows program into dist/
#   app/build.sh release <key>   both for every computer into dist/release/, signed for the updater with that key; publishes nothing
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
project="$(dirname "$here")"
cd "$project"
version="${VERSION:-$(cat version.txt)}"
target="/Applications/AI Pulse.app"
id="local.ai-pulse"
flags="-s -w -X main.version=$version"
machines="$(uname -m)"
if [ "${1:-}" = release ]; then
  key="${2:?Name the file with the signing key}"
  code="${CODE:-https://github.com/sole-sohail/ai-pulse}"
  flags="$flags -X main.codeHome=$code -X main.updateFrom=${FROM:-$code/releases/latest/download} -X main.updateKey=$(go run ./app/sign public "$key")"
  machines="arm64 x86_64"
fi
[ -d /Applications/Xcode.app ] && export DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer
if [ -z "${key:-}" ] && [ -e "$target" ] && [ "$(plutil -extract CFBundleIdentifier raw "$target/Contents/Info.plist")" != "$id" ]; then
  echo "$target is a different app; nothing was changed." >&2; exit 1
fi
work="$(mktemp -d)"; trap 'rm -rf "$work"' EXIT
app="$work/AI Pulse.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" "$work/icon.iconset" dist

go vet ./... && GOOS=windows go vet ./... && go test ./...
for machine in $machines; do
  CGO_ENABLED=0 GOOS=darwin GOARCH="${machine/x86_64/amd64}" go build -trimpath -ldflags "$flags" -o "$work/engine-$machine" .
  xcrun swiftc -O -swift-version 5 -target "$machine-apple-macosx13.0" "$here/main.swift" -o "$work/app-$machine"
done
lipo -create "$work"/engine-* -output "$app/Contents/MacOS/engine"
lipo -create "$work"/app-* -output "$app/Contents/MacOS/AI Pulse"
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$flags -H windowsgui" -o "$work/AI Pulse.exe" .
strip "$app/Contents/MacOS/AI Pulse"
xcrun swiftc "$here/icon.swift" -o "$work/icon" && "$work/icon" "$work/icon.png"
for size in 16 32 128 256 512; do
  sips -z $size $size "$work/icon.png" --out "$work/icon.iconset/icon_${size}x${size}.png" >/dev/null
  sips -z $((size * 2)) $((size * 2)) "$work/icon.png" --out "$work/icon.iconset/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns "$work/icon.iconset" -o "$app/Contents/Resources/icon.icns"

plist="$app/Contents/Info.plist"
why="AI Pulse shows the changed files and pictures of your sessions' projects kept here."
plutil -create xml1 "$plist"
put() { plutil -insert "$1" -"$2" "$3" "$plist"; }
put CFBundleName string "AI Pulse"
put CFBundleIdentifier string "$id"
put CFBundleExecutable string "AI Pulse"
put CFBundleIconFile string icon
put CFBundlePackageType string APPL
put CFBundleShortVersionString string "$version"
put CFBundleVersion string "$version"
put LSMinimumSystemVersion string 13.0
put LSApplicationCategoryType string public.app-category.developer-tools
put NSHighResolutionCapable bool true
put NSAppTransportSecurity json '{"NSAllowsLocalNetworking":true}'
put NSDesktopFolderUsageDescription string "$why"
put NSDocumentsFolderUsageDescription string "$why"
put NSDownloadsFolderUsageDescription string "$why"
put NSRemovableVolumesUsageDescription string "$why"
put NSNetworkVolumesUsageDescription string "$why"

codesign --force --sign - "$app/Contents/MacOS/engine"
codesign --force --sign - "$app"
if [ -n "${key:-}" ]; then
  out="${OUT:-dist/release}"
  rm -rf "$out"; mkdir -p "$out"
  ditto -c -k --keepParent "$app" "$out/AI-Pulse-mac.zip"
  cp "$work/AI Pulse.exe" "$out/AI-Pulse.exe"
  go run ./app/sign release "$key" "$version" "$out" AI-Pulse-mac.zip AI-Pulse.exe
  echo "Version $version is in $out. Nothing was published."
  exit
fi
cp "$work/AI Pulse.exe" "dist/AI Pulse.exe"
rm -rf "$target"
ditto "$app" "$target"
echo "Installed $target ($(du -sh "$target" | cut -f1 | tr -d ' '))"
