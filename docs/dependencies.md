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

The repository includes a zero-dependency first-party MV3 browser extension (`extension/`) for the optional daily route and includes no browser binary, user profile, third-party extension code, or ChatGPT code. Playwriter remains an optional external compatibility dependency with its own dependency tree. The MCP adapter requests disabled Playwriter logging and telemetry, and an existing external relay keeps its original settings.
