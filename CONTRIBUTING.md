# Contributing

Open a focused issue or pull request in English. Describe the behavior, operating system, browser build and verification steps. Keep examples local and remove account information. By contributing you agree to license your changes under the project's MIT license.

## Local checks

```sh
make check
scripts/notices.sh
git diff --check
```

Keep dependencies minimal. Run `go mod tidy` and regenerate the third-party notices after changing Go imports. The default suite runs offline after modules have been downloaded.

## Optional browser checks

Install Edge or Chromium, Node.js and Playwriter 0.17.0. Build the CLI first. The integration test creates disposable profiles, opens a local page through MCP, clicks a button, checks storage separation and restarts the browser. Windows contributors can use `go build -trimpath -o bin/bh.exe ./cmd/bh`, `go vet ./...` and `go test ./...`. Set flags in PowerShell with `$env:BH_INTEGRATION = '1'`. For a browser-only startup test with no MCP dependency set `BH_BROWSER_TEST=1` and run `go test -count=1 ./internal/hub`.

```sh
make build
BH_INTEGRATION=1 go test -count=1 -v ./cmd/bh
BH_INTEGRATION=1 BH_HEADED=1 go test -count=1 -v ./cmd/bh
```

The second command briefly opens a real window. The test starts or reuses Playwriter's local relay, which may remain available afterwards. To exercise the extension route, select a dedicated test instance with `bin/bh extensions` and run:

```sh
BH_TEST_EXTENSION_KEY='your-test-key' go test -count=1 -v ./cmd/bh -run TestPairedExtension
```

The extension check opens an MCP session and checks that the page creation API is present. It does not read tab contents. Do not use your primary browser for this check.

## Packaging and release

The version in `internal/version/VERSION` is shared by the CLI, MCP adapter, dashboard and packaging jobs. Start with 0.0.1. Update this file before tagging a new stable version. CI cross-compiles amd64 and arm64 binaries for Linux, macOS and Windows on Ubuntu. To test an archive locally run `bash scripts/package.sh linux amd64`.

Run **Release** on main with **publish** unchecked for a dry run. It runs CI, checks all six archives and uploads SHA256SUMS. To publish, push the matching tag (for example `v0.0.1`) or run the workflow on main with **publish** checked. Only the publish job receives write access. Packages are unsigned.
