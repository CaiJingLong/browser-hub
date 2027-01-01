# Browser Hub

[中文说明](README.zh-CN.md) · [Architecture](docs/architecture.md) · [Security](SECURITY.md) · [Contributing](CONTRIBUTING.md)

Browser Hub gives local tools a named browser to work with. Start a persistent Edge or Chromium profile in the background, open it for a manual step, then return to headless mode. A separate, opt-in route connects to a browser you already use.

## Give this prompt to your agent

> Install Browser Hub from https://github.com/CaiJingLong/browser-hub on this computer. Detect my OS, CPU, user session and available browsers, read the current README and inspect the installer. Reuse an existing checkout without overwriting local changes. Check Go 1.26+ and Edge, Chromium or Chrome, then build and test the CLI. Recommend automatic startup at sign-in and set it up for my user with the matching LaunchAgent, Task Scheduler task or systemd user unit if permitted. If no user service manager is available, run in the foreground and explain what is missing. Keep the default browser profile separate, use a persistent headless profile named agent and keep CDP local. Do not pair my daily browser or change other agents without my approval. Verify the service, start the profile, check CDP discovery, restart it and confirm persistence using a disposable local test page. Show me how to open the dashboard with `bh ui`, connect an MCP client with Playwriter, switch between headed and headless modes, check status and uninstall while retaining data. Report the tested commands, installed paths, startup state and any incomplete checks.

```sh
bh start research
bh cdp research       # a WebSocket URL for a CDP client
bh show research      # restart with a window
bh hide research      # restart headless
bh stop research      # keep the data directory
```

**Early version.** Targets macOS, Windows and Linux. A mode change restarts the browser and disconnects clients. Save work before switching.

| Route | Managed profile such as `research` | `daily` |
| --- | --- | --- |
| Owner | Browser Hub | You |
| Data | One dedicated directory per name | The existing browser profile |
| CDP | Native HTTP discovery and WebSocket | Playwriter extension relay with a selected browser key |
| Lifecycle | Start, stop, show, hide | No lifecycle commands |
| Requirements | Installed Chromium-family browser | Playwriter relay and explicitly paired extension |

## Quick start

Install Go 1.26 or newer and a Chromium-family browser. The native CDP path needs no extensions or Node.js. On Windows, use `go build -trimpath -o bin/bh.exe ./cmd/bh` instead of `make build`, then run `.\bin\bh.exe serve`.

```sh
git clone https://github.com/CaiJingLong/browser-hub.git
cd browser-hub
make build
./bin/bh serve
```

In another terminal, from the same directory:

```sh
./bin/bh start agent
./bin/bh list
./bin/bh status agent
./bin/bh cdp agent
```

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

The supervisor listens at [127.0.0.1:19989](http://127.0.0.1:19989/) by default. Use `bh ui` once to authorize the browser, then bookmark the address without its fragment. Keep the full link from `bh ui --print` private. Each invocation rotates authorization, which expires after eight hours or when the supervisor stops.

Settings persist in `~/.browser-hub/browsers.json`. Change the port, refresh interval or default mode for new dashboard profiles. A successful port change redirects the current page. On a conflict the old listener stays available and the service attempts to identify the occupying process without stopping it. You can label and pin extension instances. A count increase after opening the pairing dialog highlights newly shared targets.

## Packages and updates

Use `bh version` to see the installed version and `bh update` or `bh update --check` to check [GitHub Releases](https://github.com/CaiJingLong/browser-hub/releases). Before the first release, source builds compare their base revision to main when Git is available. Checks never replace the binary or restart the service. Download the matching package, verify SHA256SUMS and extract it. Run the platform installer below from the extracted directory. No Go toolchain is needed for packaged binaries.

## Run at sign-in

Stop a foreground supervisor with `bh shutdown` before installing. Save work before upgrading or removing a service. Use your desktop account. Each installer accepts `install`, `status` or `uninstall`. Removing a service retains profiles.

| Platform | Install after building | User service | CLI |
| --- | --- | --- | --- |
| macOS | `scripts/launchagent.sh install` | LaunchAgent | `~/.local/bin/bh` |
| Linux | `scripts/systemd.sh install` | systemd user unit | `~/.local/bin/bh` |
| Windows | `.\scripts\task.ps1 install` in PowerShell | Interactive logon task | `$env:LOCALAPPDATA\BrowserHub\bh.exe` |

Add the CLI directory to your PATH or use its full path. Login startup makes the supervisor available. Start browsers on demand. Linux hosts without systemd can run `bh serve` under their own user supervisor. Headed mode needs a graphical session and a valid display environment.

| Variable | Scope | Default |
| --- | --- | --- |
| `BROWSER_HUB_HOME` | Foreground supervisor and clients | `~/.browser-hub` in the current user's home |
| `BROWSER_HUB_BROWSER` | Supervisor | Prefer Edge on macOS and Windows, Google Chrome on Linux. Set an absolute path to override. |
| `BROWSER_HUB_DAILY_KEY` | Supervisor | Optional override for the saved pairing. Unpaired by default. |
| `BROWSER_HUB_PLAYWRITER` | MCP adapter | `playwriter` on PATH |

On macOS, pass the browser executable and daily key as environment variables when installing or reinstalling. On Linux, set them in `~/.config/browser-hub/service.env` (one `NAME=value` per line) and run `systemctl --user restart browser-hub`. On Windows set persistent user environment variables and sign out and back in before testing the scheduled task. Keep the default data root for the supplied installers.

## Optional Playwriter adapter

Install [Playwriter](https://github.com/remorses/playwriter) separately. The tested CLI version is `0.17.0`. For example, use `npm install -g playwriter@0.17.0` with Node.js 22.23 or newer. The adapter invokes the local executable over stdio. Start the named browser before starting your MCP client.

```json
{
  "mcpServers": {
    "browser-hub": {
      "command": "/absolute/path/to/bh",
      "args": ["mcp", "agent"],
      "env": { "BROWSER_HUB_PLAYWRITER": "/absolute/path/to/playwriter" }
    }
  }
}
```

Use `browser_status` to check the binding. `browser_execute` accepts Playwriter code, for example `state.page = await context.newPage(); console.log(await state.page.title())`. Variables in `state` last for that MCP connection. Reconnect after a mode change. Only give trusted clients this tool. It executes JavaScript with browser access.

### Pair a daily browser

1. Review and install the [Playwriter extension](https://chromewebstore.google.com/detail/playwriter/jfeammnjpkecdekppnclgkkffahnhfhe) in the intended browser. Start the local relay with `playwriter serve --host 127.0.0.1` if it is not running.
2. Enable the extension on a page you want to share. Run `bh extensions` and identify the intended `StableKey`. If uncertain, disconnect other instances before pairing.
3. Select the intended extension in `bh ui` or run `bh pair STABLE_KEY`. The selection is stored in the service data directory as `daily.key`. An explicit `BROWSER_HUB_DAILY_KEY` overrides the saved selection and disables pairing changes until removed.
4. Run `bh cdp daily` for the extension-backed URL or set the MCP arguments to `["mcp", "daily"]`. The extension supports a subset of native CDP. The browser may display its debugging indicator.

Run `bh unpair` to forget a saved selection. Disconnect the extension to end existing access. See [Security](SECURITY.md) before granting access. Browser Hub does not use ChatGPT's private extension or copy user profiles.

## Development and license

Run `make check` for the build, vet and race tests. See [the test guide](CONTRIBUTING.md) for real-browser checks. Browser Hub is [MIT licensed](LICENSE). See [dependency notes](docs/dependencies.md) and [third-party license texts](THIRD_PARTY_LICENSES.txt).
