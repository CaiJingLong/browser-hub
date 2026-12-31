package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/CaiJingLong/browser-hub/internal/bridge"
	"github.com/CaiJingLong/browser-hub/internal/hub"
)

const usage = `bh serve                       start the per-user supervisor
bh shutdown                    request a graceful daemon exit
bh list                        list running managed browsers
bh extensions                  list Playwriter browser keys on this computer
bh start NAME                  start headless if stopped
bh show NAME | bh hide NAME    restart headed or headless using the same profile
bh stop NAME                   stop a managed browser
bh status NAME | bh cdp NAME   print JSON status or a CDP WebSocket URL
bh mcp NAME                    run a profile-bound Playwriter MCP adapter on stdio

NAME is a lowercase profile name. "daily" is reserved for an explicitly paired extension.`

func run(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" {
		fmt.Println(usage)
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
	op := args[0]
	name := ""
	switch op {
	case "serve", "list", "extensions", "shutdown":
		if len(args) != 1 {
			return errors.New(usage)
		}
		if op == "extensions" {
			items, err := hub.Extensions(ctx)
			if err != nil {
				return err
			}
			for i := range items {
				items[i].ExtensionID = ""
			}
			return json.NewEncoder(os.Stdout).Encode(items)
		}
		if op == "serve" {
			m := hub.Manager{Home: home, Browser: os.Getenv("BROWSER_HUB_BROWSER"), DailyKey: os.Getenv("BROWSER_HUB_DAILY_KEY")}
			return m.Serve(ctx)
		}
	case "start", "show", "hide", "stop", "status", "cdp", "mcp":
		if len(args) != 2 {
			return errors.New(usage)
		}
		name = args[1]
		if op == "mcp" {
			return bridge.Serve(ctx, home, name)
		}
		if op == "cdp" {
			op = "status"
		}
	default:
		return errors.New(usage)
	}
	profiles, err := hub.Call(ctx, home, op, name)
	if err != nil {
		return err
	}
	if args[0] == "cdp" {
		fmt.Println(profiles[0].WS)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if op == "list" || op == "shutdown" {
		return enc.Encode(profiles)
	}
	return enc.Encode(profiles[0])
}
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "bh:", err)
		os.Exit(1)
	}
}
