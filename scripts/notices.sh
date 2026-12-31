#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
out=$(mktemp)
trap 'rm -f "$out"' EXIT
# Include platform-specific modules even when regenerating on a Mac.
deps=$(for platform in darwin windows linux; do
  GOOS=$platform GOARCH=amd64 CGO_ENABLED=0 go list -deps -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}{{end}}{{end}}' ./cmd/bh
done)
modules=$(printf '%s\n' "$deps" | LC_ALL=C sort -u)
test -n "$modules"
for module in $modules; do
  dir=$(go list -m -f '{{.Dir}}' "$module")
  test -s "$dir/LICENSE"
  go list -m -f '--- {{.Path}} {{.Version}} ---' "$module" >> "$out"
  cat "$dir/LICENSE" >> "$out"
  if [ -s "$dir/NOTICE" ]; then cat "$dir/NOTICE" >> "$out"; fi
  printf '\n\n' >> "$out"
done
sed 's/[[:space:]]*$//' "$out" | awk 'NF {while (blanks>0) {print ""; blanks--}; print; next} {blanks++}' > THIRD_PARTY_LICENSES.txt
