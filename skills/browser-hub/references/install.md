# Installation and lifecycle

See the [upstream install guide](https://github.com/CaiJingLong/browser-hub/blob/main/INSTALL.md). The instructions below also work from a standalone Skill directory.

## Decide scope before writing

Do a read-only inventory first. Ask once in the user's language and wait for unresolved choices. For example, “I found … on this machine. The core is enough for native CDP. Which parts do you want? I can run the core temporarily or enable login startup. The Skill, MCP adapter and daily browser access are optional. Which client and scope should I configure?” Omit answered questions. Only install what was selected. Explain missing dependencies and their scope before installing them.

- Skill only — confirm the intended agent can find this Skill. Stop without changing services.
- Core — obtain the application below. Start a browser only when requested.
- MCP — reuse a running core. Install the separate adapter and Playwriter CLI per [connections](operations.md). Installing a managed-profile adapter does not require the browser extension.
- Daily browser — reuse a running core, Playwriter CLI and the approved extension. No MCP adapter required.
- For a missing dependency, confirm the added scope. Keep unrelated clients and installations intact.

## Find the current state

Use the desktop user's account. Determine OS, native CPU architecture, user session and available Edge, Chromium or Chrome executable. On Linux check that the user service manager is reachable. For a custom browser use an absolute `BROWSER_HUB_BROWSER` in the service environment. Confirm the executable is Browser Hub with `bh version`. Avoid replacing another program called bh.

Check `bh list` and the platform installer status before installing again. If installed but inactive, start the existing login service first. Check for a custom `BROWSER_HUB_HOME` when the client and supervisor disagree. The bundled login installers use the default home. Never replace another user's service. Preserve existing configuration, local checkouts and all browser data.

## Obtain the application

The upstream is [CaiJingLong/browser-hub](https://github.com/CaiJingLong/browser-hub). Keep a local copy of the matching installer for future status, upgrades and removal.

1. Prefer a published stable [release](https://github.com/CaiJingLong/browser-hub/releases/latest). Map Intel/AMD x64 to `amd64` and Apple silicon/ARM64 to `arm64`. The asset is `browser-hub-vX.Y.Z-OS-ARCH.tar.gz` for `macos` or `linux`, and `browser-hub-vX.Y.Z-windows-ARCH.zip` for Windows. Download its SHA256SUMS from the same release and compare the exact filename and SHA-256 before extracting. Stop on a mismatch. Enter the extracted directory containing `bin` and `scripts`.
2. When no compatible package exists, or when the user requests a source build, use a clean checkout. Reuse an existing matching checkout where possible. Otherwise run `git clone https://github.com/CaiJingLong/browser-hub.git` in the user's software workspace. Record the revision. Inspect the installation script. With Go 1.26+ run `go test ./...`, then `go build -trimpath -o bin/bh ./cmd/bh` (Windows output `bin/bh.exe`). A release archive needs no Go. Do not assume an unpublished tag exists.
3. Verify the built or extracted binary with `bin/bh version` or `.\bin\bh.exe version`. Native CDP needs no Playwriter installation.
4. **Optional macOS self-signing**: Browser Hub stays CLI-only (no `.app` bundle) and CI macOS releases are ad-hoc signed. Prefer `curl -L` downloads with `SHA256SUMS` verification. If the user wants a locally signed macOS build or archive using their **own** certificate, list identities with `security find-identity -v -p codesigning`, ask the user to confirm the exact identity (never auto-pick or use an employer-owned certificate without explicit approval), and run `BROWSER_HUB_CODESIGN_ID="<identity>" bash scripts/package.sh darwin <arm64|amd64>` (outputs a verified signed archive under `dist/`) or `BROWSER_HUB_CODESIGN_ID="<identity>" scripts/launchagent.sh install`.

## Install and verify

Recommend login startup for persistent use. Run the login installer only when the user chooses it. Run the matching command at the package root. Use `status` or `uninstall` in place of `install` for those operations.

| Platform | Install | Executable | Existing service |
| --- | --- | --- | --- |
| macOS | `scripts/launchagent.sh install` | `~/.local/bin/bh` | LaunchAgent `io.github.caijinglong.browser-hub` |
| Linux | `scripts/systemd.sh install` | `~/.local/bin/bh` | `systemctl --user start browser-hub.service` |
| Windows PowerShell | `.\scripts\task.ps1 install` | `& "$env:LOCALAPPDATA\BrowserHub\bh.exe"` | Scheduled task `BrowserHub-<current user SID>` |

When login startup is unwanted or unavailable, run the package binary with `serve` in a managed foreground process and use a second shell for checks. Report this as temporary. Do not register another supervisor over an existing one. Do not weaken system security settings to install.

- Verify the installer status and `bh list`. Only the supervisor starts at login. Launch the requested profile with `bh start agent` for the default case.
- Run the bundled helper with `verify agent`. Without Node, parse `bh status agent` locally, confirm its HTTP endpoint is on 127.0.0.1 and GET its `/json/version` without redirects. Confirm `webSocketDebuggerUrl` matches `bh cdp agent`. Check mode and PID. Do not print raw payloads.
- For an explicitly requested persistence test, use an isolated disposable profile and a temporary local page. Write a harmless localStorage marker, stop and restart the same profile, reconnect to the same origin and check the marker. Stop the test profile. Avoid disrupting existing sessions.
- Report executable path, version, startup mechanism, profile status and what was verified. Keep existing user profiles intact. Prompt for any genuinely required interactive step.

## Upgrade or remove

`bh update` checks GitHub. It performs no installation. For a requested upgrade, stage the new package or clean checkout first. Check active work with `bh list`, save work, and retain the previous installer for rollback. Preserve environment overrides, especially those originally passed to the macOS installer. Re-run the new installer, then restore the previously running profiles and modes and recheck readiness. Endpoints change on restart.

For removal, use the matching installer with `uninstall` or stop the foreground supervisor with `bh shutdown`. Confirm service removal and retained data under `~/.browser-hub`. Removing the skill, service, Playwriter extension and profile data are separate actions. Never delete profile data as part of a routine uninstall.
