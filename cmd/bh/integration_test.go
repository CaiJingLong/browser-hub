package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/CaiJingLong/browser-hub/internal/hub"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// This runs only against fresh data directories and a local fixture.
func TestManagedBrowser(t *testing.T) {
	if os.Getenv("BH_INTEGRATION") != "1" {
		t.Skip("set BH_INTEGRATION=1 with a built bh, Chromium and Playwriter")
	}
	home, err := os.MkdirTemp("", "bh-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	t.Setenv("BROWSER_HUB_HOME", home)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Second)
	defer cancel()
	m := hub.Manager{Home: home, Browser: os.Getenv("BROWSER_HUB_BROWSER")}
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
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<!doctype html><button onclick="this.textContent=event.isTrusted?'clicked':'untrusted'">test</button>`)
	}))
	defer fixture.Close()
	do := func(op, name string) hub.Profile {
		p, e := hub.Call(ctx, home, op, name)
		if e != nil {
			t.Fatal(e)
		}
		return p[0]
	}
	p := do("start", "alpha")
	if p.Mode != "headless" || p.WS != do("start", "alpha").WS || p.WS == do("start", "beta").WS {
		t.Fatal("unexpected ownership")
	}
	bin, err := filepath.Abs("../../bin/bh")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if err != nil {
		t.Fatal(err)
	}
	exercise := func(name, expected string) {
		c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1.0.0"}, nil)
		s, err := c.Connect(ctx, &mcp.CommandTransport{Command: exec.Command(bin, "mcp", name)}, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		code := fmt.Sprintf(`state.p = await context.newPage(); await state.p.goto(%q); await state.p.locator("button").click(); console.log(await state.p.locator("button").innerText(), await state.p.evaluate(() => { const old = localStorage.getItem("fixture") || "empty"; localStorage.setItem("fixture","saved"); return old; })); await state.p.close()`, fixture.URL)
		result, err := s.CallTool(ctx, &mcp.CallToolParams{Name: "browser_execute", Arguments: map[string]any{"code": code}})
		if err != nil {
			t.Fatal(err)
		}
		var text string
		for _, v := range result.Content {
			if msg, ok := v.(*mcp.TextContent); ok {
				text += msg.Text
			}
		}
		if result.IsError || !strings.Contains(text, "clicked "+expected) {
			t.Fatalf("expected %s: %s", expected, text)
		}
	}
	exercise("alpha", "empty")
	exercise("beta", "empty")
	do("stop", "alpha")
	if do("start", "alpha").WS == p.WS {
		t.Fatal("endpoint did not rotate")
	}
	exercise("alpha", "saved")
	if os.Getenv("BH_HEADED") == "1" {
		if do("show", "alpha").Mode != "headed" {
			t.Fatal("show failed")
		}
		if do("hide", "alpha").Mode != "headless" {
			t.Fatal("hide failed")
		}
		exercise("alpha", "saved")
	}
}
