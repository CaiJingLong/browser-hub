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
dir="bin/package/$base"
mkdir -p "$dir/bin" "$dir/scripts" "$dir/docs" dist
CGO_ENABLED=0 GOOS="$target" GOARCH="$arch" go build -trimpath -buildvcs=true -ldflags="-s -w" -o "$dir/bin/$binary" ./cmd/bh
go version -m "$dir/bin/$binary" | grep -F "GOOS=$target"
go version -m "$dir/bin/$binary" | grep -F "GOARCH=$arch"
cp "scripts/$installer" "$dir/scripts/"
cp LICENSE THIRD_PARTY_LICENSES.txt README*.md SECURITY.md CONTRIBUTING.md "$dir/"
cp docs/* "$dir/docs/"
mkdir -p "$dir/skills"
cp -R skills/browser-hub "$dir/skills/"
goroot=$(go env GOROOT)
license="$goroot/LICENSE"
if [[ ! -f "$license" ]]; then license="$goroot/../LICENSE"; fi
grep -qi 'The Go Authors' "$license"
cp "$license" "$dir/GO_LICENSE.txt"
if [[ $target == windows ]]; then
 (cd bin/package && zip -qr "../../dist/$base.zip" "$base")
else
 tar -czf "dist/$base.tar.gz" -C bin/package "$base"
fi
