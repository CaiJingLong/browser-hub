# Contributing

Open a focused issue or pull request in English. Describe the behavior, operating system, browser build and verification steps. Keep examples local and remove account information. By contributing you agree to license your changes under the project's MIT license.

## Local checks

```sh
make check
scripts/notices.sh
git diff --check
```

Run `go mod tidy` in the affected module and regenerate its notices. The root module builds the core. The nested `mcp/` module depends on the local root via a relative replace directive. Build optional integrations from a complete checkout. Core installation and compilation require neither Node nor the MCP SDK.

## Verification matrix

| Scope | Commands from the repository root | Prerequisites |
| --- | --- | --- |
| Core | `make check` and `scripts/notices.sh` | Go 1.26+, make and a POSIX shell |
| Desktop browser | `BH_BROWSER_TEST=1 go test -count=1 ./internal/hub` | Edge, Chrome or Chromium |
| Agent Skill | `make build` then `BH_SKILL_TEST=1 go test -count=1 -run TestAgentSkill ./cmd/bh` | Node.js 22+ and a browser |
| MCP | `make mcp`, `go -C mcp vet ./...`, `go -C mcp test ./...`, `scripts/notices.sh mcp` | Go 1.26+, source checkout |
| Windows | `go build -trimpath -o bin/bh.exe ./cmd/bh`, `go vet ./...`, `go test ./...` | Set test flags in PowerShell, e.g. `$env:BH_BROWSER_TEST = '1'` |

The Skill check uses an isolated data directory. It verifies read-only status, a settings change and real browser discovery. To test installation, target a temporary agent home, compare its installed files to `skills/browser-hub` and invoke its helper from outside the repo.

### Optional end-to-end MCP tests

Install Playwriter 0.17.0 separately. Use an absolute `BROWSER_HUB_PLAYWRITER` path when it is absent from PATH. Build the CLI and adapter, then run the following in a POSIX shell.

```sh
make build mcp
export BROWSER_HUB_MCP="$PWD/bin/bh-mcp"
BH_INTEGRATION=1 go -C mcp test -count=1 -v ./integration
BH_INTEGRATION=1 BH_HEADED=1 go -C mcp test -count=1 -v ./integration
```

The tests use disposable profiles and a local fixture to check MCP interaction, isolation and persistence. The second command briefly opens a real window. Playwriter's relay may remain running. For the optional extension route, use a dedicated test instance selected via `bin/bh extensions`. Never use a personal browser for this test.

```sh
BH_TEST_EXTENSION_KEY='your-test-key' go -C mcp test -count=1 -v ./integration -run TestPairedExtension
```

The test pairs the extension in a temporary service, opens an MCP session, checks that the page creation API is present and unpairs. It does not read tab contents.

## Packaging and release

The version in `internal/version/VERSION` is shared by the CLI, MCP adapter, dashboard and packaging jobs. The initial version is 0.0.1. Update this file before tagging a new stable version. CI cross-compiles amd64 and arm64 binaries for Linux, macOS and Windows on Ubuntu. The separate [Optional integrations workflow](https://github.com/CaiJingLong/browser-hub/actions/workflows/integrations.yml) checks the Skill and MCP module independently of core packaging. To test an archive locally run `bash scripts/package.sh linux amd64`.

Run **Release** on main with **publish** unchecked for a dry run. It runs CI, checks all six core archives for the CLI, install guide and absence of optional components, and uploads SHA256SUMS. To publish, push the matching tag (for example `v0.0.1`) or run the workflow on main with **publish** checked. Only the publish job receives write access. Packages are unsigned.
