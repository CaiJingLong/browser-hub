package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	"github.com/CaiJingLong/browser-hub/internal/hub"
	"github.com/CaiJingLong/browser-hub/internal/version"
)

const usage = `bh serve                       start the per-user supervisor
bh version                     print installed version
bh update [--check]            check GitHub for a new version without installing
bh ui [--print]                open the local dashboard or print its private link
bh pair STABLE_KEY             pair a ready Playwriter extension
bh unpair                      forget the saved daily route
bh relay [status|start|stop]   check, start or stop the local Playwriter relay
bh relay detect                detect local Playwriter installs (managed/bun/npm/pnpm/yarn)
bh relay install [VERSION]     install or update managed Playwriter under BROWSER_HUB_HOME/relay
bh relay remove                remove the managed Playwriter directory
bh relay use auto|managed|PATH select which Playwriter binary Browser Hub uses
bh shutdown                    request a graceful daemon exit
bh list                        list running managed browsers
bh extensions                  list Playwriter browser keys on this computer
bh start NAME                  start headless if stopped
bh show NAME | bh hide NAME    restart headed or headless using the same profile
bh stop NAME                   stop a managed browser
bh status NAME | bh cdp NAME   print JSON status or a CDP WebSocket URL
bh mcp NAME                    run the separately installed bh-mcp adapter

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
	case "version", "--version":
		fmt.Println("Browser Hub v" + version.Current)
		return nil
	case "update":
		if len(args) > 2 || len(args) == 2 && args[1] != "--check" {
			return errors.New(usage)
		}
		r, err := version.Check(ctx)
		if err != nil {
			return err
		}
		fmt.Println("Browser Hub v" + r.Current)
		switch r.Status {
		case "available":
			fmt.Println("Update available: v" + r.Latest)
		case "current":
			fmt.Println("Up to date. Latest release: v" + r.Latest)
		case "source-current":
			fmt.Println("No release yet. Built from current main: " + r.Latest)
		case "source-different":
			fmt.Println("No release yet. GitHub main differs from this build: " + r.Latest)
		default:
			fmt.Println("No release published yet.")
		}
		fmt.Println(r.URL)
		return nil
	case "ui":
		if len(args) > 2 || len(args) == 2 && args[1] != "--print" {
			return errors.New(usage)
		}
		link, err := hub.PanelURL(ctx, home)
		if err != nil {
			return err
		}
		if len(args) == 1 {
			var cmd *exec.Cmd
			switch runtime.GOOS {
			case "darwin":
				cmd = exec.Command("open", link)
			case "windows":
				cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", link)
			default:
				cmd = exec.Command("xdg-open", link)
			}
			if cmd.Run() == nil {
				return nil
			}
		}
		fmt.Println(link)
		return nil
	case "serve", "list", "extensions", "shutdown", "unpair":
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
			m := hub.Manager{
				Home:       home,
				Browser:    os.Getenv("BROWSER_HUB_BROWSER"),
				DailyKey:   os.Getenv("BROWSER_HUB_DAILY_KEY"),
				Playwriter: os.Getenv("BROWSER_HUB_PLAYWRITER"),
				Dashboard:  true,
			}
			return m.Serve(ctx)
		}
	case "relay":
		sub := "status"
		if len(args) >= 2 {
			sub = args[1]
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		switch sub {
		case "status", "start", "stop":
			if len(args) > 2 {
				return errors.New(usage)
			}
			st, err := hub.RelayCall(ctx, home, sub)
			if err != nil {
				return err
			}
			return enc.Encode(st)
		case "detect", "remove":
			if len(args) > 2 {
				return errors.New(usage)
			}
			pkgs, err := hub.RelayPackagesCall(ctx, home, sub, "", "")
			if err != nil {
				return err
			}
			return enc.Encode(pkgs)
		case "install":
			ver, mgr := "", ""
			for i := 2; i < len(args); i++ {
				if args[i] == "--manager" && i+1 < len(args) {
					mgr = args[i+1]
					i++
				} else if ver == "" {
					ver = args[i]
				} else {
					return errors.New(usage)
				}
			}
			pkgs, err := hub.RelayPackagesCall(ctx, home, "install", ver, mgr)
			if err != nil {
				return err
			}
			return enc.Encode(pkgs)
		case "use":
			if len(args) != 3 {
				return errors.New(usage)
			}
			pkgs, err := hub.RelayPackagesCall(ctx, home, "use", args[2], "")
			if err != nil {
				return err
			}
			return enc.Encode(pkgs)
		default:
			return errors.New(usage)
		}
	case "start", "show", "hide", "stop", "status", "cdp", "mcp", "pair":
		if len(args) != 2 {
			return errors.New(usage)
		}
		name = args[1]
		if op == "mcp" {
			adapter := os.Getenv("BROWSER_HUB_MCP")
			if adapter == "" {
				adapter = "bh-mcp"
			} else if !filepath.IsAbs(adapter) {
				return errors.New("BROWSER_HUB_MCP must be an absolute executable path")
			}
			cmd := exec.CommandContext(ctx, adapter, name)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
			if cmd.Err != nil {
				return errors.New("optional bh-mcp not found. Install it separately or set BROWSER_HUB_MCP (see INSTALL.md)")
			}
			return cmd.Run()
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
