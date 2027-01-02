#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
target=$1
arch=$2
version=$(cat internal/version/VERSION)
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
[[ $arch == arm64 || $arch == amd64 ]]
binary=bh
case "$target" in
 darwin) os=macos; installer=launchagent.sh ;;
 linux) os=linux; installer=systemd.sh ;;
 windows) os=windows; installer=task.ps1; binary=bh.exe ;;
 *) exit 2 ;;
esac
base="browser-hub-v$version-$os-$arch"
mkdir -p bin/package
stage=$(mktemp -d "$PWD/bin/package/build.XXXXXXXX")
dir="$stage/$base"
mkdir -p "$dir/bin" "$dir/scripts" "$dir/docs" dist
CGO_ENABLED=0 GOOS="$target" GOARCH="$arch" go build -trimpath -buildvcs=true -ldflags="-s -w" -o "$dir/bin/$binary" ./cmd/bh
go version -m "$dir/bin/$binary" | grep -F "GOOS=$target"
go version -m "$dir/bin/$binary" | grep -F "GOARCH=$arch"
if [[ "$target" == darwin && -n "${BROWSER_HUB_CODESIGN_ID:-}" ]]; then
 [[ $(uname -s) == Darwin ]] || { echo "BROWSER_HUB_CODESIGN_ID requires macOS" >&2; exit 1; }
 codesign --force --sign "$BROWSER_HUB_CODESIGN_ID" --identifier io.github.caijinglong.browser-hub "$dir/bin/$binary"
 codesign --verify --strict "$dir/bin/$binary"
fi
cp "scripts/$installer" "$dir/scripts/"
if [[ -d extension ]]; then
 cp -R extension "$dir/extension"
fi
cp LICENSE THIRD_PARTY_LICENSES.txt CHANGELOG.md README*.md INSTALL*.md SECURITY.md CONTRIBUTING.md "$dir/"
cp docs/* "$dir/docs/"
goroot=$(go env GOROOT)
license="$goroot/LICENSE"
if [[ ! -f "$license" ]]; then license="$goroot/../LICENSE"; fi
grep -qi 'The Go Authors' "$license"
cp "$license" "$dir/GO_LICENSE.txt"
if [[ $target == windows ]]; then
 (cd "$stage" && zip -qr "$base.zip" "$base")
 mv "$stage/$base.zip" "dist/$base.zip"
else
 tar -czf "dist/$base.tar.gz" -C "$stage" "$base"
fi
