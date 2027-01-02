# Architecture and lifecycle

## Routing

```mermaid
flowchart LR
    client[Local CDP client] -->|discover via bh cdp| hub
    panel[Local dashboard] -->|authenticated loopback HTTP| hub
    agent[MCP client] -->|stdio| adapter[Optional bh-mcp NAME]
    adapter -->|check binding| hub[bh serve]
    adapter -->|stdio| pw[Playwriter]
    hub -->|spawn and stop| managed[Managed Edge or Chromium]
    hub -->|built-in relay 19987| nativeExt[Built-in MV3 background.js]
    hub -->|optional compat 19988| relay[Playwriter relay]
    client -->|native CDP| managed
    client -->|native ext CDP| hub
    client -->|compat CDP| relay
    nativeExt -->|chrome.debugger + blocklist| daily[User-owned browser]
    relay -->|extension| daily
```

The supervisor owns process lifecycle. Clients send one JSON request per connection. CLI operations use private IPC. The dashboard has its own loopback HTTP listener. The CLI can still control profiles if the dashboard port is occupied.

| OS | Control channel | Startup |
| --- | --- | --- |
| macOS | Unix socket at `$BROWSER_HUB_HOME/hub.sock` | Per-user LaunchAgent |
| Linux | Same Unix socket and file lock | systemd user unit |
| Windows | Local named pipe scoped by user SID and data root, with a user-only ACL | Interactive scheduled task at sign-in |

On Unix the service requires private directories owned by the current user. On Windows keep the data root in a private account directory with inherited user permissions. Windows relies on Chromium's native profile ownership checks. Unix also checks the owner of the profile lock before launching. Each platform uses the same CLI verbs and MCP contract.

The CDP data path goes directly to Chromium or through Playwriter's existing relay. Browser Hub discovers endpoints and does not implement its own CDP dialect. This preserves native browser-level commands for managed profiles. Connecting directly also means a client can close the browser. Use distinct profiles for independent tasks.

## Local dashboard

The supervisor binds a loopback HTTP listener at startup (default port 19989) and embeds all assets. A failed bind leaves private IPC available. The CLI requests a private link over IPC, reusing the current listener or retrying the configured port. It rotates the bearer token with an eight-hour lifetime. The dashboard removes the fragment and stores the accepted token in origin-scoped local storage. Requests require the expected host, origin and token. No endpoint accepts scripts or daemon shutdown commands.

Changing ports binds the new listener and atomically saves settings before retiring the old one. The response supplies a fresh private link for the new origin. The previous listener drains active requests, including the redirect response. Process names and PIDs are diagnostic hints only.

## Managed profiles

1. Validate the name and look up the running child. Repeated starts return the existing endpoint. Lifecycle operations are serialized to prevent conflicting launches.
2. Let Chromium handle stale locks. Record any previous port file and require new content after launch. Pass a dedicated user-data directory and request an OS-assigned debugging port.
3. Read the new `DevToolsActivePort`, validate the port and browser path, and compare the URL against the browser's local `/json/version` response. Publish the endpoint only after the check passes.
4. On a mode change, request `Browser.close` and wait for exit. The fallback signals the owned child on Unix or terminates its process handle on Windows. Save work first. A timeout blocks relaunch. No process is killed based on a PID read from disk.
5. Reuse the same directory with the new display mode. Clients discover a new connection. Session restoration is best effort. JavaScript heaps, active downloads and unsaved forms have no continuity guarantee.

A graceful daemon exit closes its managed children. A crashed daemon can leave a browser running. A replacement daemon refuses to adopt a live singleton. Close that browser normally before starting the same profile. The daemon does not restore a list of running profiles on login.

## Daily routing

`daily` is reserved. The operator supplies one stable installation key (`bh:<Browser>:<installId>` for the built-in native MV3 extension, or `install:<Browser>:<installId>` for the optional Playwriter compatibility relay). Browser Hub scans managed profile extension storage under `<BROWSER_HUB_HOME>/profiles/*` and automatically excludes managed profiles from `daily` pairing and routing to prevent circular mis-pairing.

The supervisor never launches or closes the daily browser.

- **Built-in native extension (`127.0.0.1:19987`)**: `bh serve` runs a pure-Go WebSocket/CDP relay directly connected to the first-party MV3 `extension/background.js` (zero `content_scripts`, zero Node.js dependency). It enforces **default-allow + user blocklist** (browser internal schemes and Browser Hub's own dashboard port are always blocked; custom domain/URL-prefix rules sync bidirectionally via `browsers.json`, plus per-tab blocks in the popup) and **lazy on-demand debugger attachment** (zero `chrome.debugger` sessions while idle; per-tab 2.5s attach timeout skipping discarded/sleeping tabs; automatic detach when the last CDP client disconnects).
- **Optional Playwriter compatibility (`127.0.0.1:19988`)**: When opted in, the supervisor can host `playwriter serve --host 127.0.0.1` from `<BROWSER_HUB_HOME>/relay` or a detected system install (`bun`/`npm`/`pnpm`/`yarn`/`PATH`), reusing any already-running external relay without terminating external processes.

No automatic fallback from a failed managed launch to a user's signed-in browser is allowed.

## Optional integrations

The Skill is distributed from the repository's `skills/browser-hub` directory. No runtime process loads it. The optional Node helper reads local service state, verifies managed CDP and can submit user-selected settings through the dashboard API. Settings changes renew dashboard authorization.

The MCP adapter is a separate Go module under `mcp/`. It shares the core's IPC client via the local source checkout. The core module has no dependency on the adapter or the MCP SDK. Existing clients can launch `bh mcp NAME` to invoke an installed `bh-mcp NAME`. Native CDP and daily extension discovery work without an MCP client.

## MCP session

One adapter process starts one Playwriter stdio subprocess and one upstream session. Native profiles use an explicit WebSocket URL. The daily route supplies the configured browser key. The adapter checks the original endpoint before each execution, serializes calls, forwards tool results and requests cleanup when the client exits. Cleanup is best effort if a process crashes. Direct clients of a native browser can still see other tabs.

## Current limits

The initial design targets trusted users on one workstation. It omits remote access, account management and zero-downtime migration. It leaves browser indicators and website protections intact. The daemon reports child process state. CDP clients must handle transport failures independently.
