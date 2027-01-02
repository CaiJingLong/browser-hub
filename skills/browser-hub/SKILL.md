---
name: browser-hub
description: Use Browser Hub for browser control, rendered pages, clicks, forms, screenshots and authorized interactions with existing tabs when selected by the user or agent policy. Install, verify, configure, update or remove CaiJingLong/browser-hub and manage bh profiles, CDP, Playwriter pairing and optional MCP. 适用于操作网页、查看动态内容、使用已共享的日常标签页、管理浏览器中台和切换有头无头。普通信息检索优先使用原生搜索。
---

# Browser Hub

Manage the user's local Browser Hub installation in their language. Run the requested operations and verify the result. Resolve this skill's files relative to this SKILL.md. A standalone skill installation may contain no Go source or service binary.

## Start here

- For installation, repair, upgrades, login startup or removal, read [installation and lifecycle](references/install.md). Start with read-only checks. Before installation, explain what is present and ask in one ordinary message which components, client scope and startup mode the user wants. Wait for their reply where choices are unresolved. Honor explicit selections. Selecting the Skill alone never authorizes installing the service, MCP or browser extensions.
- For browser tasks, follow the user's choice and the host agent's routing rules. Keep an existing preference for native browser control unless the user selects Browser Hub. Installation alone never authorizes starting a browser or pairing a daily browser.
- For existing installations, check `bh version` and `bh list`. Use the installed absolute path if PATH lacks it. With Node.js 22+, run `node "<skill-dir>/scripts/manage.mjs" doctor` for a local, read-only inventory that omits endpoints, extension identifiers and private links. Set `BH_BIN` to the absolute executable path for a custom installation.
- Distinguish a missing executable, an unreachable service, and a stopped profile. An empty list means the service is reachable. A healthy installation needs no reinstall. Do not start browsers for a status-only request.
- Use [connections and settings](references/operations.md) for the dashboard, daily browser, Playwriter, MCP, settings or diagnostics.

## Choose and control a browser

1. Use native search for public information and direct retrieval for readable pages. Open a browser when the task needs rendering, interaction or browser state.
2. For Browser Hub tasks, reuse the named managed profile or default to `agent`. If stopped, run `bh start agent` to start it headless. Respect an already visible window. Use a separate tab for the task and a separate profile for an independent account.
3. Use `daily` only when the user wants their existing browser session or tab. Check `bh status daily`. If `Mode` is `native` (the preferred built-in MV3 extension), ordinary non-blocked tabs are accessible by default via `bh cdp daily` (browser internal pages, Browser Hub's dashboard, and user blocklist rules are enforced automatically). If `Mode` is `external` (legacy Playwriter), confirm the intended page is shared when inspecting an existing tab, or use zero-shared start (`context.newPage()`) when only the signed-in session is needed. If unavailable or ambiguous, follow the [pairing guide](references/operations.md#daily-browser) with the user. Never silently switch profiles, pair an extension or inspect unrelated tabs.
4. Pass the output of `bh cdp NAME` directly to a client that attaches to an existing browser. For example, use Playwright's `chromium.connectOverCDP` and the existing context (`browser.contexts()[0]`) for both managed profiles and `daily`. Avoid launching a second browser. An already configured MCP adapter for the same profile is also suitable. Verify the actual page result, close only tabs you created and disconnect your client.
5. For a manual step on a managed profile, save work and coordinate the restart before `bh show NAME`. Let the user complete the step on an unlocked desktop. Return a previously headless profile to that mode with `bh hide NAME` when the user is finished and it is safe to restart. Reconnect after **each** change. Never use these commands on `daily`.
6. On failure, check the executable, service, profile and client in that order. Resume an existing stopped service if appropriate, verify readiness and retry the connection. If still blocked, explain the failing step. Do not launch an unmanaged browser, attach to another debugging port or replay an action whose outcome is uncertain.

## Operate named profiles

| User intent | Command |
| --- | --- |
| List running managed instances | `bh list` |
| Start if stopped, retain current mode if already running | `bh start NAME` |
| Check an instance | `bh status NAME` |
| Get the current local CDP WebSocket for a client | `bh cdp NAME` |
| Open a window for a manual step | `bh show NAME` |
| Return to headless mode | `bh hide NAME` |
| Stop while retaining data | `bh stop NAME` |
| Print built-in MV3 extension path or connected native browsers | `bh extension [path\|status]` |
| Manage daily browser blocklist rules | `bh blocklist [list\|add\|remove]` |
| Check, start or stop the local Playwriter relay | `bh relay [status\|start\|stop]` |
| Detect local Playwriter installs (`managed`/`bun`/`npm`/`pnpm`/`yarn`) | `bh relay detect` |
| Install or update managed Playwriter in `~/.browser-hub/relay` | `bh relay install [VERSION]` |
| Select Playwriter source (`auto`, `managed` or absolute path) | `bh relay use TARGET` |
| Open the authorized local dashboard | `bh ui` |
| Check for a newer build | `bh update --check` |

Use a lowercase letter followed by up to 39 lowercase letters, numbers, underscores or hyphens. `daily` is reserved for the explicitly paired browser. Never fall back to it when an isolated profile fails. Do not copy an existing browser profile or automatically choose an extension by position.

A mode switch restarts that browser and invalidates current CDP and MCP connections. Preserve work before switching. A visible window needs an interactive desktop. For independent accounts use different names. When stopping, verify absence from `bh list`. After starting or switching, verify the requested mode and CDP readiness with `node "<skill-dir>/scripts/manage.mjs" verify NAME` or the equivalent check in the install guide. Reconnect affected clients using fresh addresses.

Keep the dashboard and browser endpoints on loopback. Avoid logging tokens, raw status dumps or private links. Only give a CDP address to the intended client or a user who specifically requested it. Report the installed version, affected instance or setting, observed result and any unverified step concisely.
