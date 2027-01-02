# Changelog

All notable changes to Browser Hub are documented in this file.

## v0.1.1 (2027-01-02)

### Native Extension CDP Stability & Observability
- Fixed a race condition where concurrent per-session CDP command dispatch in the built-in relay (`internal/hub/extrelay.go`) could allow `Runtime.enable` to complete before `Page.getFrameTree`, causing Playwright to drop `Runtime.executionContextCreated` and hang `evaluate()` on already-loaded tabs until reload. Commands within each `sessionId` are now strictly serialized FIFO while distinct tabs remain concurrent.
- Added `Runtime.disable` → `Runtime.enable` replay in `extension/background.js` when reusing an already-attached tab session (e.g. concurrent clients or quick reconnects), plus a 20-second per-command timeout on `chrome.debugger.sendCommand` so stalled commands fail cleanly instead of hanging indefinitely.
- Added rolling server diagnostics logging to `~/.browser-hub/hub.log` (`0600`, auto-rotates at 2 MB to `hub.log.1`, sanitized with no tokens or page content).

## v0.1.0 (2027-01-02)

### Built-in Native MV3 Extension & Pure-Go Relay (`daily`)
- Added a zero-dependency, first-party MV3 browser extension (`extension/`) running strictly in `background.js` (no injected webpage `content_scripts` or floating toolbars).
- Added a built-in loopback WebSocket/CDP relay inside `bh serve` on `127.0.0.1:19987` (no external Node.js or Playwriter process required for the daily route).
- Implemented **default-allow + user blocklist** access control:
  - Browser internal pages (`edge://`, `chrome://`, `chrome-extension://`, `devtools://`, etc.) and Browser Hub's own dashboard port are always blocked.
  - Users can block/unblock domains, URL prefixes, or individual tabs from the extension popup, the dashboard **黑名单** dialog, or `bh blocklist [list|add|remove]`, with live bidirectional sync persisted in `~/.browser-hub/browsers.json`.
- Implemented **lazy on-demand `chrome.debugger` attachment**:
  - Zero debugger sessions attached while idle (no permanent browser debugging banner and no 15-second sleeping-tab handshake loops).
  - Skips discarded/sleeping tabs with per-tab 2.5s attach timeouts and automatically detaches debuggers when the last CDP client disconnects.
- Automatically detects and excludes Browser Hub managed profiles (such as `agent`) from `daily` pairing and routing to prevent circular mis-pairing when browser account sync installs extensions into managed profiles.
- Updated `bh-mcp` (`mcp/internal/bridge`) to route native `daily` profiles directly via `direct: ws://127.0.0.1:19987/cdp?key=...`.
- Packaged `extension/` alongside `bh` in `scripts/package.sh`, `scripts/launchagent.sh`, `scripts/systemd.sh`, and `scripts/task.ps1`, and added `bh extension [path|status]`.

### Dashboard & Session Experience
- Enabled seamless local dashboard opening without returning to a terminal: same-origin `GET /` injects the current session token and version, and `GET /session` (same-origin guarded) automatically renews expired/rotated tokens on `403`.
- Surfaced Browser Hub version in the top header bar, live relay runtime version (`/version`), extension version, unready-extension diagnostics in the pairing dialog, and one-click blocklist/extension-path controls on the main dashboard view.

### Optional Playwriter Compatibility & Upstream Package Detector
- Retained full compatibility with the external Playwriter extension (`127.0.0.1:19988`), including zero-shared start documentation (`context.newPage()`).
- Added optional Playwriter relay lifecycle management (`bh relay [status|start|stop|detect|install|remove|use]`) with `RelayAutoStart` in `browsers.json`, isolated package management under `~/.browser-hub/relay/`, and a built-in upstream package detector for `bun`, `pnpm`, `npm`, `yarn`, and `PATH` (cached until invalidated).
- External relays already listening on `127.0.0.1:19988` are reused safely and never terminated.

### macOS Installer, Packaging & Agent Skill
- Added optional local macOS code signing (`BROWSER_HUB_CODESIGN_ID`) to `scripts/package.sh` and `scripts/launchagent.sh`, avoided redundant `.plist` rewrites when unchanged, and waited for `launchctl bootout` to finish unloading before `bootstrap`.
- Updated `skills/browser-hub` (`SKILL.md`, `references/install.md`, `references/operations.md`, `scripts/manage.mjs`) and bilingual documentation (`README`, `INSTALL`, `SECURITY`, `docs/architecture.md`, `docs/dependencies.md`).

## v0.0.1 (2027-01-01)

- Initial release with core CLI (`bh`), per-user supervisor (`bh serve`), persistent managed Edge/Chromium profiles, native CDP discovery, local loopback dashboard (`bh ui`), Playwriter daily browser pairing, optional standalone `bh-mcp` adapter, installable Agent Skill, and cross-platform CI/release archives.
