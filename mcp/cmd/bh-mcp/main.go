// Command bh-mcp is an optional stdio adapter. It never installs or starts the supervisor.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/CaiJingLong/browser-hub/internal/version"
	"github.com/CaiJingLong/browser-hub/mcp/internal/bridge"
)

func run(ctx context.Context) error {
	if len(os.Args) != 2 {
		return errors.New("usage: bh-mcp NAME | --version")
	}
	if os.Args[1] == "--version" {
		fmt.Println("Browser Hub MCP v" + version.Current)
		return nil
	}
	home := os.Getenv("BROWSER_HUB_HOME")
	if home == "" {
		base, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		home = filepath.Join(base, ".browser-hub")
	}
	if !filepath.IsAbs(home) {
		return errors.New("BROWSER_HUB_HOME must be absolute")
	}
	return bridge.Serve(ctx, home, os.Args[1])
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "bh-mcp:", err)
		os.Exit(1)
	}
}
