---
name: browser-hub
description: Install, verify, configure, update or remove CaiJingLong/browser-hub and manage its bh service, persistent browser profiles, local dashboard, CDP endpoints, Playwriter pairing and MCP routing on macOS, Linux and Windows. Use for Browser Hub management requests such as 安装浏览器中台、管理 bh 实例、切换有头无头、配置日常浏览器. Ordinary web browsing does not need this skill.
---

# Browser Hub

Manage the user's local Browser Hub installation in their language. Run the requested operations and verify the result. Resolve this skill's files relative to this SKILL.md. A standalone skill installation may contain no Go source or service binary.

## Start here

- For installation, repair, upgrades, login startup or removal, read [installation and lifecycle](references/install.md). Start with read-only checks. Before installation, explain what is present and ask in one ordinary message which components, client scope and startup mode the user wants. Wait for their reply where choices are unresolved. Honor explicit selections. Selecting the Skill alone never authorizes installing the service, MCP or browser extensions.
- Only start a profile if requested. Use `agent` in headless mode for an unspecified isolated browser. Never treat a general service installation as consent to pair a daily browser. Keep unselected components unchanged.
- For existing installations, check `bh version` and `bh list`. Use the installed absolute path if PATH lacks it. With Node.js 22+, run `node "<skill-dir>/scripts/manage.mjs" doctor` for a local, read-only inventory that omits endpoints, extension identifiers and private links. Set `BH_BIN` to the absolute executable path for a custom installation.
- Distinguish a missing executable, an unreachable service, and a stopped profile. An empty list means the service is reachable. A healthy installation needs no reinstall. Do not start browsers for a status-only request.
- Use [connections and settings](references/operations.md) for the dashboard, daily browser, Playwriter, MCP, settings or diagnostics.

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
| Open the authorized local dashboard | `bh ui` |
| Check for a newer build | `bh update --check` |

Use a lowercase letter followed by up to 39 lowercase letters, numbers, underscores or hyphens. `daily` is reserved for the explicitly paired browser. Never fall back to it when an isolated profile fails. Do not copy an existing browser profile or automatically choose an extension by position.

A mode switch restarts that browser and invalidates current CDP and MCP connections. Preserve work before switching. A visible window needs an interactive desktop. For independent accounts use different names. When stopping, verify absence from `bh list`. After starting or switching, verify the requested mode and CDP readiness with `node "<skill-dir>/scripts/manage.mjs" verify NAME` or the equivalent check in the install guide. Reconnect affected clients using fresh addresses.

Keep the dashboard and browser endpoints on loopback. Avoid logging tokens, raw status dumps or private links. Only give a CDP address to the intended client or a user who specifically requested it. Report the installed version, affected instance or setting, observed result and any unverified step concisely.
