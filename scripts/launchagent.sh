#!/bin/bash
# Manage this user's login service. The agent never starts a browser on login.
set -euo pipefail
umask 077
[[ $(uname) == Darwin && $UID != 0 ]] || { echo "Run as a macOS desktop user" >&2; exit 1; }
label=io.github.caijinglong.browser-hub
domain="gui/$UID"
plist="$HOME/Library/LaunchAgents/$label.plist"
target="$HOME/.local/lib/browser-hub/bh"
link="$HOME/.local/bin/bh"
root=$(cd "$(dirname "$0")/.." && pwd)
case "${1:-}" in
 install)
   [[ -x "$root/bin/bh" ]] || { echo "Run make build first" >&2; exit 1; }
   if [[ -e "$link" || -L "$link" ]]; then
     [[ "$(readlink "$link" || true)" == "$target" ]] || { echo "Another bh already exists at $link" >&2; exit 1; }
   fi
   mkdir -p "$(dirname "$plist")" "$(dirname "$target")" "$(dirname "$link")"
   tmp=$(mktemp "$plist.XXXXXX")
   trap 'rm -f "$tmp"' EXIT
   echo '{}' > "$tmp"
   plutil -convert xml1 "$tmp"
   plutil -insert Label -string "$label" "$tmp"
   plutil -insert ProgramArguments -array "$tmp"
   plutil -insert ProgramArguments.0 -string "$target" "$tmp"
   plutil -insert ProgramArguments.1 -string serve "$tmp"
   plutil -insert RunAtLoad -bool YES "$tmp"
   plutil -insert KeepAlive -bool YES "$tmp"
   plutil -insert ExitTimeOut -integer 45 "$tmp"
   plutil -insert EnvironmentVariables -dictionary "$tmp"
   for key in BROWSER_HUB_DAILY_KEY BROWSER_HUB_BROWSER BROWSER_HUB_PLAYWRITER; do
     if [[ -n "${!key:-}" ]]; then plutil -insert "EnvironmentVariables.$key" -string "${!key}" "$tmp"; fi
   done
   plutil -lint "$tmp"
   if launchctl print "$domain/$label" >/dev/null 2>&1; then
     launchctl bootout "$domain/$label" || true
     for ((i=0;i<60;i++)); do
       if ! launchctl print "$domain/$label" >/dev/null 2>&1; then break; fi
       sleep 0.25
     done
   fi
   install -m 755 "$root/bin/bh" "$target.new"
   if [[ -n "${BROWSER_HUB_CODESIGN_ID:-}" ]]; then
     codesign --force --sign "$BROWSER_HUB_CODESIGN_ID" --identifier "$label" "$target.new"
   fi
   mv "$target.new" "$target"
   if [[ -d "$root/extension" ]]; then
     rm -rf "$(dirname "$target")/extension"
     cp -R "$root/extension" "$(dirname "$target")/extension"
   fi
   [[ -L "$link" ]] || ln -s "$target" "$link"
   if [[ ! -f "$plist" ]] || ! cmp -s "$tmp" "$plist"; then
     mv "$tmp" "$plist"
   fi
   launchctl bootstrap "$domain" "$plist"
   for ((i=0;i<80;i++)); do
     if BROWSER_HUB_HOME="$HOME/.browser-hub" "$link" list >/dev/null 2>&1; then
       echo "Browser Hub ready at $link"; exit 0
     fi
     sleep 0.25
   done
   echo "Service did not become ready. Run $0 status" >&2
   exit 1
   ;;
 status) launchctl print "$domain/$label" ;;
 uninstall)
   if launchctl print "$domain/$label" >/dev/null 2>&1; then
     launchctl bootout "$domain/$label" || true
     for ((i=0;i<60;i++)); do
       if ! launchctl print "$domain/$label" >/dev/null 2>&1; then break; fi
       sleep 0.25
     done
   fi
   if [[ "$(readlink "$link" || true)" == "$target" ]]; then unlink "$link"; fi
   if [[ -f "$plist" ]]; then unlink "$plist"; fi
   if [[ -f "$target" ]]; then unlink "$target"; fi
   if [[ -d "$(dirname "$target")/extension" ]]; then rm -rf "$(dirname "$target")/extension"; fi
   echo "Service removed. Browser profiles retained."
   ;;
 *) echo "Usage: $0 install|status|uninstall" >&2;exit 2 ;;
esac
