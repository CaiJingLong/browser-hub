// Package bridge binds one stdio MCP connection to one explicitly selected profile.
package bridge

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/CaiJingLong/browser-hub/internal/hub"
	"github.com/CaiJingLong/browser-hub/internal/version"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var identity = &mcp.Implementation{Name: "browser-hub", Version: version.Current}

type input struct {
	Code string `json:"code" jsonschema:"Playwriter JavaScript. Use state and context. Create your own tab with state.page = await context.newPage(). Use console.log for results."`
}
type status struct {
	Name, Mode string
	Connected  bool
}

func upstream(p hub.Profile) map[string]any {
	if p.Name == "daily" && p.Mode != "native" {
		return map[string]any{"browser": p.Key}
	}
	return map[string]any{"direct": p.WS}
}

func Serve(ctx context.Context, home, name string) error {
	lookup := func(c context.Context) (hub.Profile, error) {
		profiles, err := hub.Call(c, home, "status", name)
		if err != nil {
			return hub.Profile{}, err
		}
		return profiles[0], nil
	}
	initial, err := lookup(ctx)
	if err != nil {
		return err
	}
	path := os.Getenv("BROWSER_HUB_PLAYWRITER")
	if path == "" {
		path = "playwriter"
	}
	cmd := exec.Command(path)
	// npm on Windows installs a .cmd shim rather than a native executable.
	if runtime.GOOS == "windows" && strings.HasSuffix(strings.ToLower(cmd.Path), ".cmd") {
		cmd = exec.Command("cmd.exe", "/d", "/c", cmd.Path)
	}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "PLAYWRITER_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "PLAYWRITER_LOG=off", "PLAYWRITER_TELEMETRY=0", "DO_NOT_TRACK=1")
	client := mcp.NewClient(identity, nil)
	peer, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		return fmt.Errorf("start Playwriter: %w", err)
	}
	defer peer.Close()
	call := func(c context.Context, tool string, args map[string]any) (*mcp.CallToolResult, error) {
		return peer.CallTool(c, &mcp.CallToolParams{Name: tool, Arguments: args})
	}
	created, err := call(ctx, "session_new", upstream(initial))
	if err != nil {
		return err
	}
	if created.IsError {
		return errors.New("Playwriter could not open the requested profile; check the endpoint and Playwriter version")
	}
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		_, _ = call(c, "session_delete", map[string]any{"closeTabs": true})
	}()
	server := mcp.NewServer(identity, nil)
	var mu sync.Mutex
	mcp.AddTool(server, &mcp.Tool{Name: "browser_status", Description: "Check the selected profile and whether its endpoint still matches."},
		func(c context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, status, error) {
			p, err := lookup(c)
			return nil, status{Name: name, Mode: p.Mode, Connected: err == nil && p.WS == initial.WS}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "browser_execute", Description: "Run code in this trusted local Playwriter session. Prefer new background tabs. Do not bring tabs to the front without a request."},
		func(c context.Context, _ *mcp.CallToolRequest, in input) (*mcp.CallToolResult, any, error) {
			mu.Lock()
			defer mu.Unlock()
			p, err := lookup(c)
			if err != nil {
				return nil, nil, err
			}
			if p.WS != initial.WS {
				return nil, nil, errors.New("profile restarted; reconnect this MCP client")
			}
			result, err := call(c, "execute", map[string]any{"code": in.Code})
			return result, nil, err
		})
	return server.Run(ctx, &mcp.StdioTransport{})
}
