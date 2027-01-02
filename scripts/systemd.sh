#!/bin/sh
set -eu
umask 077
[ "$(uname -s)" = Linux ] && [ "$(id -u)" != 0 ] || { echo "Run as the Linux desktop user" >&2; exit 1; }
root=$(cd "$(dirname "$0")/.." && pwd)
unit="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user/browser-hub.service"
install_dir="$HOME/.local/lib/browser-hub"
link="$HOME/.local/bin/bh"
case "${1:-}" in
 install)
   [ -x "$root/bin/bh" ] || { echo "Build bin/bh first" >&2; exit 1; }
   if [ -e "$link" ] || [ -L "$link" ]; then
     [ "$(readlink "$link" || true)" = "$install_dir/bh" ] || { echo "Another bh exists at $link" >&2; exit 1; }
   fi
   systemctl --user show-environment >/dev/null
   mkdir -p "$install_dir" "$(dirname "$link")" "$(dirname "$unit")"
   install -m 755 "$root/bin/bh" "$install_dir/bh.new"
   mv "$install_dir/bh.new" "$install_dir/bh"
   if [ -d "$root/extension" ]; then
     rm -rf "$install_dir/extension"
     cp -R "$root/extension" "$install_dir/extension"
   fi
   [ -L "$link" ] || ln -s "$install_dir/bh" "$link"
   cat >"$unit" <<'UNIT'
[Unit]
Description=Browser Hub user service
[Service]
ExecStart="%h/.local/lib/browser-hub/bh" serve
EnvironmentFile=-%h/.config/browser-hub/service.env
Restart=on-failure
RestartSec=3
KillMode=mixed
TimeoutStopSec=45
UMask=0077
[Install]
WantedBy=default.target
UNIT
   systemctl --user daemon-reload
   systemctl --user enable browser-hub.service
   systemctl --user restart browser-hub.service
   i=0
   until "$link" list >/dev/null 2>&1; do
     i=$((i+1))
     [ "$i" -lt 40 ] || { echo "Check journalctl --user -u browser-hub" >&2; exit 1; }
     sleep 0.25
   done
   echo "Browser Hub ready at $link" ;;
 status) systemctl --user status --no-pager browser-hub.service ;;
 uninstall)
   if [ -f "$unit" ]; then
     systemctl --user disable --now browser-hub.service
     unlink "$unit"
     systemctl --user daemon-reload
   fi
   if [ "$(readlink "$link" || true)" = "$install_dir/bh" ]; then unlink "$link"; fi
   if [ -f "$install_dir/bh" ]; then unlink "$install_dir/bh"; fi
   if [ -d "$install_dir/extension" ]; then rm -rf "$install_dir/extension"; fi
   echo "Service removed. Browser profiles retained." ;;
 *) echo "Usage: $0 install|status|uninstall" >&2; exit 2 ;;
esac
