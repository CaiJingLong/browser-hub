# Connections and settings

## Dashboard

Use `bh ui` to open the console on request. Its default origin is `http://127.0.0.1:19989`. Reopening with the CLI rotates the private link. Authorization expires in eight hours or when the service stops. Avoid opening or sharing the management page through a managed session.

For a read-only check use `node "<skill-dir>/scripts/manage.mjs" doctor`. For a requested setting change, the helper uses the local dashboard API, which renews dashboard authorization. Use only the supplied settings. Examples follow.

```sh
node "<skill-dir>/scripts/manage.mjs" settings refresh=30
node "<skill-dir>/scripts/manage.mjs" settings port=19990 mode=headless
node "<skill-dir>/scripts/manage.mjs" settings relay_auto_start=true playwriter=auto
node "<skill-dir>/scripts/manage.mjs" label STABLE_KEY "Work Edge" --pin
```

Refresh accepts 0 (manual), 5, 10, 30 or 60 seconds. Mode is `headed` or `headless` and applies to new instances created in the UI. A port change moves the dashboard only. Verify the new origin and run `bh ui` when the user wants to view it. A failed bind keeps the original settings. Check the reported process owner before acting. Never kill a process by port alone. Without Node, use the dashboard settings and pairing dialogs. Preferences are in `browsers.json` at the service data root.

## Daily browser

Use only for an explicit request. Leave an unpaired browser unpaired during ordinary setup.

**Preferred built-in native extension (`extension/`)**: `bh serve` hosts a built-in loopback extension relay on `127.0.0.1:19987` with zero Node.js dependency. Load the directory printed by `bh extension path` as an unpacked MV3 extension in the daily browser, then pair its `bh:...` key via `bh ui` or `bh pair STABLE_KEY`. It uses **default-allow + user blocklist** (internal browser pages and Browser Hub's own dashboard are always blocked; add/remove domain or URL-prefix rules via the extension popup, dashboard, or `bh blocklist add|remove`) and lazy on-demand debugger attachment so idle/sleeping tabs never block connections. Browser Hub automatically excludes managed profiles (e.g. `agent`) from `daily` pairing and routing.

**Optional Playwriter compatibility**: The [Playwriter extension](https://chromewebstore.google.com/detail/playwriter/jfeammnjpkecdekppnclgkkffahnhfhe) requires review and consent in the intended profile. Browser Hub can host the local [Playwriter](https://github.com/remorses/playwriter) relay on `127.0.0.1:19988` using either an isolated managed install under `<BROWSER_HUB_HOME>/relay` (`bh relay install [VERSION]`) or an existing system install detected from `bun`, `npm`, `pnpm`, `yarn` or `PATH` (`bh relay detect`, `bh relay use auto|managed|PATH`). Start or stop a managed relay via `bh relay start|stop` or the dashboard, and optionally enable `RelayAutoStart` in `browsers.json` (`relay_auto_start=true`) so `bh serve` launches it on startup. Existing external relays on `19988` are reused and never terminated.

Run `bh extensions` to identify ready extensions. When ambiguous, compare the inventory before and after the user shares a harmless intended page using the extension. A new shared target is a hint. Confirm the intended instance before `bh pair STABLE_KEY`. Labels and pinning do not grant access. If `BROWSER_HUB_DAILY_KEY` is set on the supervisor, it takes precedence. Verify `bh status daily` and `bh cdp daily`. A connected extension with zero shared targets keeps existing unshared tabs isolated and unreadable, while still allowing a connected `daily` client to use zero-shared start by opening a new controlled tab via `context.newPage()` (reusing that profile's signed-in session) and closing only the tab it created. Share an existing tab with the extension only when the client needs to inspect or act on that specific already-open page. The relay implements a subset of CDP. Browser debugging indicators may appear.

`bh unpair` forgets the saved selection. Because an online paired extension can still open new tabs in the daily profile even with zero shared targets, disconnect or disable the extension to fully revoke access. Do not issue lifecycle commands against daily.

## Connect another agent

Use the managed CDP endpoint directly when supported. MCP is an independent choice. From the matching Browser Hub source checkout, build and install the optional adapter with Go 1.26+ using `go -C mcp install ./cmd/bh-mcp`. Locate the resulting binary in GOBIN or the first GOPATH bin directory, and verify with `bh-mcp --version`. Install Playwriter separately if selected and needed. The tested CLI version is 0.17.0.

Start the chosen profile, then configure only the requested client, preserving unrelated entries. Launch the absolute `bh-mcp` binary with arguments `["agent"]` over stdio, substituting the selected profile. Existing `bh mcp NAME` configurations require the separate adapter on PATH or an absolute `BROWSER_HUB_MCP` path. Set `BROWSER_HUB_PLAYWRITER` to the absolute Playwriter executable if necessary. Verify with `browser_status`. Only trusted clients should receive `browser_execute`. Reconnect after a mode change. Never embed CDP URLs or dashboard credentials in a persistent configuration.

## Troubleshooting

For a stopped service check the installer status and the service manager first. If the browser fails to launch, verify the executable, display and profile ownership. Do not remove locks for a live or unknown process. A locked desktop may prevent manual interaction. Do not bypass consent prompts, expose remote debugging to a network or use unrelated browser sessions.
