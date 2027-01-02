# Browser Hub

[![Release](https://img.shields.io/github/v/release/CaiJingLong/browser-hub)](https://github.com/CaiJingLong/browser-hub/releases/latest)
[![CI](https://github.com/CaiJingLong/browser-hub/actions/workflows/ci.yml/badge.svg)](https://github.com/CaiJingLong/browser-hub/actions/workflows/ci.yml)
[![Optional integrations](https://github.com/CaiJingLong/browser-hub/actions/workflows/integrations.yml/badge.svg)](https://github.com/CaiJingLong/browser-hub/actions/workflows/integrations.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Platforms](https://img.shields.io/badge/Platform-macOS%20%7C%20Windows%20%7C%20Linux-lightgrey.svg)](INSTALL.md)

[Install](INSTALL.md) · [中文说明](README.zh-CN.md) · [Changelog](CHANGELOG.md) · [Architecture](docs/architecture.md) · [Security](SECURITY.md) · [Contributing](CONTRIBUTING.md)

Browser Hub gives local AI agents, Playwright scripts, and CDP clients a named browser to work with. Start a persistent Edge, Chrome, or Chromium profile in the background, switch to a visible window for login or 2FA, then return to headless mode. A separate, opt-in `daily` route lets trusted clients borrow your everyday browser's signed-in session via zero-shared new tabs—or act on an explicitly shared tab—without copying your profile.

## Highlights

- **Persistent named profiles** — isolate accounts and cookies under `~/.browser-hub/profiles/<name>`, managed by a lightweight local Go supervisor (`bh`).
- **Headless ↔ headed switching** — run background automation with `bh start`, pop open a real window with `bh show` for manual steps, and return to headless with `bh hide`.
- **Native CDP discovery** — `bh cdp <name>` returns a standard local WebSocket endpoint for Playwright, Puppeteer, or any Chrome DevTools Protocol client.
- **Daily browser with zero-shared start (`daily`)** — pair your existing Edge/Chromium browser once via Playwriter, keep personal tabs private (`ActiveTargets: 0`), and open fresh controlled tabs with `context.newPage()` that reuse your signed-in session.
- **Local web dashboard** — manage profiles, display modes, CDP endpoints, settings, and extension pairing at `bh ui`.
- **Modular by design** — core works standalone with zero Node.js dependency; the [Agent Skill](skills/browser-hub/SKILL.md) and [MCP adapter](mcp/) are completely optional.

## Install with one agent prompt

> Read https://github.com/CaiJingLong/browser-hub/blob/main/INSTALL.md and inspect this machine without making changes. Tell me what is already installed and ask which components I want and whether to start at sign-in. Wait for my choice, then install and verify only the selected items.

The [installation guide](INSTALL.md) covers temporary operation, user services, release archives and source builds. Core includes the CLI, supervisor and dashboard. The [Agent Skill](https://github.com/CaiJingLong/browser-hub/tree/main/skills/browser-hub), [MCP adapter](#optional-playwriter-adapter) and [daily browser connection](#pair-a-daily-browser) are independent choices. A managed CDP browser needs none of these add-ons.

For **Skill only** in Codex, the following [Skills CLI](https://github.com/vercel-labs/skills) command uses current-user scope. Omit `-g` for project scope. Replace `codex` with the intended agent ID if needed.

```sh
npx -y skills@1.13.1 add CaiJingLong/browser-hub --skill browser-hub -g -a codex -y
```

Try “Use $browser-hub to check my service and verify the agent profile”. Installing the Skill alone leaves the service and MCP settings unchanged.

To make Browser Hub the default for a particular agent, add this to that agent's personal instructions. Keep agents that should use native controls, such as Codex with Computer Use, outside the rule. If several agents share a skills directory, install or link the [Skill](skills/browser-hub/SKILL.md#choose-and-control-a-browser) only in the intended clients.

> Use native search for public information. When a task requires browser interaction or rendering, follow the browser-hub Skill and use Browser Hub unless I specify another tool. Use my daily browser only when I request its session or an existing tab.

## CLI example with a running service

```sh
bh start research
bh cdp research       # a WebSocket URL for a CDP client
bh show research      # restart with a window
bh hide research      # restart headless
bh stop research      # keep the data directory
```

Profiles live under `~/.browser-hub/profiles/NAME`. Names start with a lowercase letter, then use lowercase letters, digits, hyphens or underscores, up to 40 characters total. A mode change restarts the browser and disconnects clients. Save work before switching.

| Route | Managed profile such as `research` | `daily` |
| --- | --- | --- |
| Owner | Browser Hub | You |
| Data | One dedicated directory per name | The existing browser profile |
| CDP | Native HTTP discovery and WebSocket | Playwriter extension relay with a selected browser key |
| Lifecycle | Start, stop, show, hide | No lifecycle commands |
| Requirements | Installed Chromium-family browser | Playwriter relay and explicitly paired extension |

## Native CDP

Run `bh list` to see running managed instances. `bh status NAME` reports a single instance. Starting a running profile keeps its current mode. The dashboard also lists stopped profiles.

`status` includes the PID, mode, HTTP base URL and WebSocket endpoint. Append `/json/version` or `/json/list` to the managed HTTP base. Discover the address again after every restart. For example, with Playwright installed in your own JS project:

```js
import { chromium } from 'playwright'
import { execFileSync } from 'node:child_process'

const endpoint = execFileSync('bh', ['cdp', 'agent'], { encoding: 'utf8' }).trim()
const browser = await chromium.connectOverCDP(endpoint)
const page = await browser.contexts()[0].newPage()
await page.goto('https://example.org/')
console.log(await page.title())
await page.close()
await browser.close() // disconnect this Playwright client
```

The example expects `bh` on PATH. Use a distinct profile per independent account. Clients attached to the same native endpoint can operate the same tabs.

## Local dashboard

Run `bh ui` after the service starts. The dashboard currently uses Chinese labels. Create, start and stop persistent profiles, switch display modes, copy CDP endpoints and manage daily browser pairing. The dashboard shows the extension connection and the number of active targets separately.

![Browser Hub dashboard showing a managed profile and an unpaired daily browser](docs/dashboard.png)

The supervisor listens at [127.0.0.1:19989](http://127.0.0.1:19989/) by default. You can open or bookmark that loopback URL directly in your local browser (or launch it with `bh ui`); same-origin local page loads receive and renew the session token automatically, so refreshing after a restart works without returning to the terminal. Keep the full link from `bh ui --print` private.

Settings persist in `~/.browser-hub/browsers.json`. Change the port, refresh interval or default mode for new dashboard profiles. A successful port change redirects the current page. On a conflict the old listener stays available and the service attempts to identify the occupying process without stopping it. You can label and pin extension instances. A count increase after opening the pairing dialog highlights newly shared targets.

## Packages and updates

Use `bh version` to see the installed version and `bh update` or `bh update --check` to check [GitHub Releases](https://github.com/CaiJingLong/browser-hub/releases). For source builds without a published release tag, checks fall back to comparing the base revision against main when Git is available. Checks never replace the binary or restart the service. Download the matching package, verify SHA256SUMS and extract it. Run the platform installer below from the extracted directory. No Go toolchain is needed for packaged binaries.

## Configuration

See [installation and removal](INSTALL.md) for per-platform commands. Login startup launches the supervisor only. A visible window needs a graphical session. A locked desktop can prevent manual interaction. An awake system can continue to run headless profiles.

| Variable | Scope | Default |
| --- | --- | --- |
| `BROWSER_HUB_HOME` | Foreground supervisor and clients | `~/.browser-hub` in the current user's home |
| `BROWSER_HUB_BROWSER` | Supervisor | Prefer Edge on macOS and Windows, Google Chrome on Linux. Set an absolute path to override. |
| `BROWSER_HUB_DAILY_KEY` | Supervisor | Optional override for the saved pairing. Unpaired by default. |
| `BROWSER_HUB_MCP` | Optional launcher for `bh mcp NAME` | Absolute adapter path, otherwise `bh-mcp` on PATH |
| `BROWSER_HUB_PLAYWRITER` | Supervisor relay launcher and MCP adapter | Optional absolute `playwriter` path override; by default Browser Hub uses `~/.browser-hub/relay` or detected system installs (`bun`/`npm`/`pnpm`/`yarn`/`PATH`) |

On macOS, pass the browser executable and daily key as environment variables when installing or reinstalling. On Linux, set them in `~/.config/browser-hub/service.env` (one `NAME=value` per line) and run `systemctl --user restart browser-hub`. On Windows set persistent user environment variables and sign out and back in before testing the scheduled task. Keep the default data root for the supplied installers.

## Optional Playwriter adapter

Install [the separate adapter and Playwriter CLI](INSTALL.md#4-optional-mcp-adapter) only when a client needs MCP. For native CDP skip both. The adapter launches Playwriter over stdio. Start the named browser before starting your client. Configure only the selected client and keep its other entries.

```json
{
  "mcpServers": {
    "browser-hub": {
      "command": "/absolute/path/to/bh-mcp",
      "args": ["agent"],
      "env": { "BROWSER_HUB_PLAYWRITER": "/absolute/path/to/playwriter" }
    }
  }
}
```

Existing `bh mcp NAME` configurations can use the separately installed adapter through PATH or `BROWSER_HUB_MCP`. The launcher never downloads an adapter. Use `browser_status` to check the binding. `browser_execute` accepts Playwriter code, for example `state.page = await context.newPage(); console.log(await state.page.title())`. Variables in `state` last for that MCP connection. Reconnect after a mode change. Only give trusted clients this tool. It executes JavaScript with browser access.

## Pair a daily browser

### Recommended: Built-in native MV3 extension (blocklist mode, zero Node.js dependency)

`bh serve` includes a built-in Go WebSocket/CDP relay on `127.0.0.1:19987` and ships a lightweight MV3 `background.js`-only extension (`extension/`, no injected webpage toolbars or content scripts):

1. Run `bh extension path` (or click **复制扩展路径** in `bh ui`) to locate the unpacked `extension/` directory.
2. Open `edge://extensions` or `chrome://extensions` in your daily browser, enable **Developer mode**, click **Load unpacked**, and select that directory.
3. Pair the detected native extension (`bh:...`) in `bh ui` or via `bh extensions` + `bh pair STABLE_KEY`. Browser Hub automatically detects and excludes managed profiles (such as `agent`) so they cannot be mis-paired as `daily`.
4. **Default-allow with user blocklist**: browser internal pages (`edge://`, `chrome://`, etc.) and Browser Hub's own dashboard are always blocked; all other ordinary pages are accessible by default unless you block a domain, URL prefix, or individual tab from the extension popup, the dashboard **黑名单** dialog, or `bh blocklist list|add|remove`.
5. **Lazy debugger attach**: no `chrome.debugger` sessions are attached while idle (no permanent debugging banner and no sleeping-tab handshake loops); tabs are attached on demand with per-tab timeouts when a CDP client connects and cleanly detached when idle.

### Legacy / optional compatibility: Playwriter extension

1. Review the [Playwriter extension](https://chromewebstore.google.com/detail/playwriter/jfeammnjpkecdekppnclgkkffahnhfhe) in the intended browser. No MCP adapter is required.
2. Provide the local Playwriter relay in whichever way fits you best:
   - **Managed inside Browser Hub**: install or update an isolated `playwriter` package under `~/.browser-hub/relay/` via `bh relay install [VERSION]` or the dashboard **Settings → Playwriter relay** section (remove anytime with `bh relay remove` to save space).
   - **Reuse an existing system install**: the built-in upstream package detector scans `bun`, `npm`, `pnpm`, `yarn` and `PATH` (`bh relay detect` or **Settings** in `bh ui`). Pick `auto` (prefers managed, then system), select any detected install, or set a custom absolute path via `bh relay use <auto|managed|PATH>`.
   - Start or stop a managed relay directly from the dashboard (**启动中继 / 停止中继**) or `bh relay start|stop|status`, and optionally enable `RelayAutoStart` in **Settings** (`browsers.json`) so `bh serve` starts the relay at login without a second OS startup service. If an external relay is already listening on `127.0.0.1:19988`, Browser Hub reuses it and never terminates external processes.
3. Run `bh extensions` or open the pairing dialog in `bh ui` to identify the intended `StableKey`. When multiple browser instances are connected, temporarily share a harmless ordinary page with the extension and compare the newly shared count, local label, and key suffix (you can unshare that tab right after pairing). Avoid guessing by position.
4. Select the intended extension in `bh ui` or run `bh pair STABLE_KEY`. The selection is stored in the service data directory as `daily.key`. An explicit `BROWSER_HUB_DAILY_KEY` overrides the saved selection and disables pairing changes until removed.
5. Run `bh cdp daily` for the extension-backed URL or set the standalone adapter arguments to `["daily"]`. The extension supports a subset of native CDP. The browser may display its debugging indicator.

Once paired and online, `daily` supports two workflows:

- **Zero-shared start** (recommended when you only want the daily browser's signed-in session): leave your personal tabs unshared (`ActiveTargets: 0`). A client attached to `bh cdp daily` can call `context.newPage()` directly to open a fresh controlled tab that inherits the profile's cookies and login state while keeping your other existing tabs isolated and invisible, then close only the tab it created.
- **Share an existing tab**: click the Playwriter extension icon on a specific open page only when you want the client to inspect or continue working in that tab.

```js
import { chromium } from 'playwright'
import { execFileSync } from 'node:child_process'

const endpoint = execFileSync('bh', ['cdp', 'daily'], { encoding: 'utf8' }).trim()
const browser = await chromium.connectOverCDP(endpoint)
const page = await browser.contexts()[0].newPage()
try {
  await page.goto('https://github.com/notifications', { waitUntil: 'domcontentloaded' })
  console.log(await page.title())
} finally {
  await page.close()    // close only the controlled tab created by this client
  await browser.close() // disconnect CDP without closing your daily browser
}
```

Run `bh unpair` to forget a saved selection. Because an online, paired extension can still open new tabs in your daily profile even with zero shared tabs, disconnect or disable the extension to fully revoke access. See [Security](SECURITY.md) before granting access. Browser Hub does not use ChatGPT's private extension or copy user profiles.

## Development and license

Run `make check` for the core build, vet and race tests. Optional integrations have a separate workflow. See [the test guide](CONTRIBUTING.md) for real-browser checks. Browser Hub is [MIT licensed](LICENSE). See [dependency notes](docs/dependencies.md) and [third-party license texts](THIRD_PARTY_LICENSES.txt).
