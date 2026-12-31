# Dependencies and attribution

Browser Hub's original source is MIT licensed. [go.mod](../go.mod) pins module versions. [THIRD_PARTY_LICENSES.txt](../THIRD_PARTY_LICENSES.txt) records the upstream license texts for third-party Go modules linked into the executable. Include those notices and the [Go runtime license](https://go.dev/LICENSE) with binary distributions.

| Component | Purpose | License or terms |
| --- | --- | --- |
| [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk) | MCP client, server, stdio and tool schemas | Upstream MIT and Apache-2.0 transition notice |
| [Gorilla WebSocket](https://github.com/gorilla/websocket) | Graceful CDP browser shutdown | BSD-2-Clause |
| [Microsoft go-winio](https://github.com/Microsoft/go-winio) | Windows named pipes | MIT |
| Google JSON Schema, Segmentio encoding and asm | Indirect SDK dependencies | MIT |
| URI Template and Go x modules | Indirect SDK dependencies | BSD-3-Clause |
| [Playwriter](https://github.com/remorses/playwriter) | Optional external MCP process and daily browser relay | MIT in the upstream repository, installed separately |
| Edge, Chromium or Chrome | External browser selected by the operator | Respective distribution terms |
| GitHub Actions checkout and setup-go | CI only | MIT, pinned by commit |

The repository includes no browser binary, bundled browser extension, user profile, or ChatGPT code. Playwriter runs as an independent program and has its own dependency tree and privacy settings. The adapter requests disabled Playwriter logging and telemetry. A relay already running keeps its original settings.
