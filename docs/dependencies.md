# Dependencies and attribution

Browser Hub is MIT licensed. The [core module](https://github.com/CaiJingLong/browser-hub/blob/main/go.mod) and [optional MCP module](https://github.com/CaiJingLong/browser-hub/tree/main/mcp) have separate dependency graphs. The core binary ships with [third-party notices](../THIRD_PARTY_LICENSES.txt) and the Go runtime license. When redistributing bh-mcp, include its [separate notices](https://github.com/CaiJingLong/browser-hub/blob/main/mcp/THIRD_PARTY_LICENSES.txt) and the Go runtime license.

| Component | Purpose | License or terms |
| --- | --- | --- |
| [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk) | Optional bh-mcp client, server, stdio and tool schemas | Upstream MIT and Apache-2.0 transition notice |
| [Gorilla WebSocket](https://github.com/gorilla/websocket) | Graceful CDP browser shutdown | BSD-2-Clause |
| [Microsoft go-winio](https://github.com/Microsoft/go-winio) | Windows named pipes | MIT |
| Google JSON Schema, Segmentio encoding and asm | Indirect SDK dependencies | MIT |
| URI Template and Go x modules | Indirect SDK dependencies | BSD-3-Clause |
| [Playwriter](https://github.com/remorses/playwriter) | Optional external MCP process and daily browser relay | MIT in the upstream repository, installed separately |
| Edge, Chromium or Chrome | External browser selected by the operator | Respective distribution terms |
| GitHub Actions checkout, setup-go, upload-artifact and download-artifact | CI only | MIT, pinned by commit |

The separately installable Skill contains Markdown, agent metadata and a Node.js helper that uses built-in modules only. Neither the Skills CLI nor Node.js is required to run the core. Playwriter CLI is required for the optional MCP and daily routes. The browser extension is only needed for daily access.

The repository includes no browser binary, bundled browser extension, user profile, or ChatGPT code. Playwriter runs as an independent program and has its own dependency tree and privacy settings. The adapter requests disabled Playwriter logging and telemetry. A relay already running keeps its original settings.
