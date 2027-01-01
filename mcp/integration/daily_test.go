package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/CaiJingLong/browser-hub/internal/hub"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Only run against a test extension you selected. This reads no page content.
func TestPairedExtension(t *testing.T) {
	key := os.Getenv("BH_TEST_EXTENSION_KEY")
	if key == "" {
		t.Skip("set BH_TEST_EXTENSION_KEY for an explicitly paired test instance")
	}
	home, err := os.MkdirTemp("", "bh-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	t.Setenv("BROWSER_HUB_HOME", home)
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	m := hub.Manager{Home: home}
	done := make(chan error, 1)
	go func() { done <- m.Serve(ctx) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	for i := 0; i < 100; i++ {
		if _, err = hub.Call(ctx, home, "list", ""); err == nil {
			break
		}
		time.Sleep(time.Millisecond * 10)
	}
	if _, err = hub.Call(ctx, home, "pair", key); err != nil {
		t.Fatal(err)
	}
	if _, err = hub.Call(ctx, home, "status", "daily"); err != nil {
		t.Fatal(err)
	}
	bin, err := filepath.Abs("../../bin/bh")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if err != nil {
		t.Fatal(err)
	}
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1.0"}, nil)
	s, err := c.Connect(ctx, &mcp.CommandTransport{Command: exec.Command(bin, "mcp", "daily")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	res, err := s.CallTool(ctx, &mcp.CallToolParams{Name: "browser_execute", Arguments: map[string]any{"code": "console.log(typeof context.newPage)"}})
	if err != nil || res.IsError {
		t.Fatalf("paired session failed: %v", err)
	}
	if _, err = hub.Call(ctx, home, "unpair", ""); err != nil {
		t.Fatal(err)
	}
	if _, err = hub.Call(ctx, home, "status", "daily"); err == nil {
		t.Fatal("daily still enabled")
	}
}
