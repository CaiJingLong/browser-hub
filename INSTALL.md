# Install Browser Hub by component

[中文安装指南](INSTALL.zh-CN.md) · [Usage](README.md) · [Security](SECURITY.md)

This guide is for agents and people. If installing manually, follow only the sections you choose.

## Ask before changing the machine

1. Check the OS, CPU, desktop session, user service manager and available Chromium-family browsers. Inspect existing installations of Browser Hub, the Skill, MCP adapter and Playwriter. Identify the correct executable before running `bh version` and `bh list`. Keep this check read-only. Leave page content and credentials alone.
2. Summarize what can be reused and the smallest setup for the goal. Ask one plain-language question about any undecided components and wait for the user's reply. Honor explicit choices already made. An unspecified installation request does not select add-ons or login startup.
3. Explain required dependencies and installation scope before proceeding. Only install selected components. If a dependency or requested scope changes, resolve that choice first. Preserve unselected components and other clients.

Adapt this prompt to the user's language and remove answered parts.

> I found … on this computer. For an isolated browser with native CDP, the core is sufficient. Which components would you like? The core can run temporarily or start at sign-in. You can also choose the Agent Skill, an MCP adapter, or daily browser access. For Skill or MCP, which client and project or user scope should I use?

| Choice | What it adds | Requirements |
| --- | --- | --- |
| Core `bh` | Supervisor, CLI, dashboard, persistent managed profiles and native CDP | Edge, Chrome or Chromium to run a managed browser |
| Start at sign-in | Current user's supervisor starts at login. Browsers launch on demand. | Core and a supported user session |
| Agent Skill | Instructions for one selected agent | Can be installed alone. Optional diagnostic helper uses Node.js 22+. |
| MCP | Profile-bound stdio tools for a selected client | Running core, separate `bh-mcp` and Playwriter CLI. Managed profiles need no extension. |
| Daily browser | Reuse your daily browser's signed-in session (zero-shared start via new controlled tabs, or explicitly shared tabs) over a subset of CDP | Core, Playwriter CLI, browser extension and pairing. Skill and MCP are optional. |

## 1. Obtain the core

Skip to section 3 for a Skill-only request. Reuse a working installation. For a new installation, choose one source.

- **Release.** Use [GitHub Releases](https://github.com/CaiJingLong/browser-hub/releases). Select `browser-hub-vX.Y.Z-OS-ARCH` using `macos`, `linux` or `windows` and `amd64` (Intel/AMD x64) or `arm64` (Apple silicon or ARM64). Windows uses ZIP, Unix uses tar.gz. Compare the exact filename and SHA-256 with the same release's SHA256SUMS using `shasum -a 256`, `sha256sum` or PowerShell `Get-FileHash -Algorithm SHA256`. Stop on mismatch. Extract and enter the directory containing bin and scripts. No Go toolchain is needed.
- **Source.** When no matching archive exists, or when requested, reuse the correct checkout or run `git clone https://github.com/CaiJingLong/browser-hub.git` and enter `browser-hub`. Preserve local changes and record the revision. Inspect the installer. With Go 1.26+ run `go test ./...`, then `go build -trimpath -o bin/bh ./cmd/bh` on Unix or `go build -trimpath -o bin/bh.exe ./cmd/bh` on Windows.

Check `./bin/bh version` or `.\bin\bh.exe version`. A source version or CI build does not imply a published release. The core archive excludes the Skill, MCP adapter, browser and Playwriter.

### macOS downloads and optional self-signing packager

Browser Hub ships as a pure CLI and background supervisor (no macOS `.app` bundle is planned). CI-built macOS release archives are ad-hoc signed without Apple notarization. Prefer downloading releases from a terminal (`curl -L`) and verifying `SHA256SUMS`; if a browser-downloaded binary is blocked by Gatekeeper, allow it in **System Settings → Privacy & Security** after verifying its SHA-256.

If a macOS user wants a binary signed with **their own** code-signing certificate (for example a personal self-signed certificate, to keep a stable signing identity across local upgrades), an agent can inspect available identities and wait for the user to choose one explicitly (never auto-select a certificate or use an employer-owned certificate for a personal project):

```sh
security find-identity -v -p codesigning
```

- **Package a locally signed macOS archive from a source checkout** (replace `arm64` with `amd64` on Intel):

  ```sh
  BROWSER_HUB_CODESIGN_ID="<your-signing-identity>" bash scripts/package.sh darwin arm64
  ```

  This builds, signs with identifier `io.github.caijinglong.browser-hub`, verifies with `codesign --verify --strict`, and outputs `dist/browser-hub-vX.Y.Z-macos-arm64.tar.gz`.
- **Sign during LaunchAgent installation** (works from either a source checkout or an extracted archive):

  ```sh
  BROWSER_HUB_CODESIGN_ID="<your-signing-identity>" scripts/launchagent.sh install
  ```

## 2. Start and verify the core

For a temporary setup, run `./bin/bh serve` or `.\bin\bh.exe serve` in a dedicated terminal and issue commands from a second one. This also works without a service manager. Save work before stopping with `bh shutdown`.

For requested login startup, use the current desktop account. Save work before stopping an existing foreground supervisor. From the package or repository root run the matching command.

| Platform | Install and start | Installed command |
| --- | --- | --- |
| macOS LaunchAgent | `scripts/launchagent.sh install` | `~/.local/bin/bh` |
| Linux systemd user unit | `scripts/systemd.sh install` | `~/.local/bin/bh` |
| Windows PowerShell logon task | `.\scripts\task.ps1 install` | `& "$env:LOCALAPPDATA\BrowserHub\bh.exe"` |

Use the full path when `bh` is absent from PATH. Keep the installer. Replace `install` with `status` to verify login startup.

- Run `bh list`. An empty array confirms the service is reachable. Stop here for a service-only request.
- For a requested isolated browser, use `bh start agent`, `bh status agent` and `bh cdp agent`. Check mode and PID. Verify that the managed HTTP base's `/json/version` reports the same WebSocket URL. Rediscover after restarts. Test persistence only in a disposable instance using a local page and harmless marker.
- Run `bh ui` to open the dashboard on request. The default loopback port is 19989. Do not paste the private link into chat or logs.

## 3. Optional Agent Skill

Use the target agent's installer with [skills/browser-hub](https://github.com/CaiJingLong/browser-hub/tree/main/skills/browser-hub). Alternatively, the following command installs just the Skill for the current user's Codex.

```sh
npx -y skills@1.13.1 add CaiJingLong/browser-hub --skill browser-hub -g -a codex -y
```

For project scope omit `-g` and run in the target project. Use the corresponding agent ID for another client. Check discovery of `$browser-hub` in a new session. A Skill-only install ends here.

## 4. Optional MCP adapter

From the matching **source checkout** use Go 1.26+ and run `go -C mcp install ./cmd/bh-mcp`. The executable goes to `go env GOBIN`, typically the first GOPATH entry's bin directory when unset. On Windows the filename is `bh-mcp.exe`. Verify `bh-mcp --version`.

Reuse Playwriter or install it in the agreed scope. The tested combination uses Node.js 22.23+ and `npm install -g playwriter@0.17.0`. Preserve existing client entries. Use [the MCP example](README.md#optional-playwriter-adapter) with absolute paths. Start the desired profile and call `browser_status` from the chosen MCP client to verify the binding. Avoid executing page code during setup.

## 5. Optional daily browser

**Recommended: Built-in native MV3 extension (`extension/`, zero Node.js dependency)**

1. Run `bh extension path` (or click **复制扩展路径** in the dashboard) to get the unpacked `extension/` directory installed alongside `bh`.
2. In your daily Edge or Chrome, open `edge://extensions` or `chrome://extensions`, enable **Developer mode**, click **Load unpacked**, and select that directory.
3. Pair the detected native extension (`bh:...`) in the dashboard or via `bh extensions` and `bh pair STABLE_KEY`. Browser Hub automatically excludes managed profiles (such as `agent`) from daily pairing and routing.
4. The native extension connects directly to the built-in loopback relay on `127.0.0.1:19987` with **default-allow + user blocklist** (browser internal pages and Browser Hub's own dashboard are always blocked; block sensitive domains or individual tabs from the extension popup, dashboard, or `bh blocklist add|remove`) and lazy on-demand debugger attachment.

**Optional Playwriter compatibility**

If you prefer the external [Playwriter extension](https://chromewebstore.google.com/detail/playwriter/jfeammnjpkecdekppnclgkkffahnhfhe), reuse or install Playwriter via `bh relay install [VERSION]` (isolated under `~/.browser-hub/relay`) or select a detected system install (`bh relay detect`, `bh relay use`), then pair its `install:...` key via `bh ui` or `bh pair STABLE_KEY`. Verify `bh status daily` and the shared-target count separately. Once paired and online, you can keep zero existing tabs shared and let clients open fresh controlled tabs via `context.newPage()`, or share a specific open tab when needed.

## 6. Handoff and maintenance

Report selections, reused and skipped components, versions, paths, startup status, completed checks and any unresolved steps. `bh update` only checks versions. For a requested upgrade verify the new archive, preserve service environment overrides, save work and run the new installer. Restore previously needed profiles and reconnect clients.

For removal, replace `install` with `uninstall` in section 2. Data remains under `~/.browser-hub`. Remove a Skill through the selected agent. Remove MCP client entries and its binary separately. Playwriter may still be in use by the daily route. `bh unpair` forgets the saved choice; because an online paired extension can still open new tabs even with zero shared tabs, disconnect or disable the extension to fully revoke access. Leave user profiles intact.
## Troubleshooting

| Symptom | Check first |
| --- | --- |
| `bh list` cannot reach the service | Check the user session, foreground process or login service, and matching `BROWSER_HUB_HOME` values. |
| Dashboard unavailable | Run `bh ui` for fresh authorization. Check a reported port owner's PID before acting. The CLI can still work after a failed dashboard bind. |
| Browser fails to launch | Check the browser executable, display session and profile owner. Leave live lock files intact. |
| MCP adapter missing | Verify the user selected MCP, check `bh-mcp --version`, and set absolute executable paths. Older launcher configurations need the separate adapter. |
| Daily browser ready but empty | Check the selected extension and the shared-target count separately. Zero shared targets keeps existing tabs private; share an existing tab to inspect it, or open a fresh controlled tab via `context.newPage()` for zero-shared start. |

Dashboard port 19989 is configurable. The built-in native extension relay uses 19987. The optional Playwriter relay uses 19988. Managed browser CDP ports are ephemeral. Each has a different role.
