package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/CaiJingLong/browser-hub/internal/hub"
)

// Run the separately installable Skill with its own service and data root.
func TestAgentSkill(t *testing.T) {
	if os.Getenv("BH_SKILL_TEST") != "1" {
		t.Skip("requires Node.js, a built bh and a Chromium-family browser")
	}
	home, err := os.MkdirTemp("", "bh-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	bin, err := filepath.Abs("../../bin/bh")
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	t.Setenv("BH_BIN", bin)
	t.Setenv("BROWSER_HUB_HOME", home)
	helper, err := filepath.Abs("../../skills/browser-hub/scripts/manage.mjs")
	if err != nil {
		t.Fatal(err)
	}
	// Avoid binding a developer's dashboard port.
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err = ln.Close(); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(home, "browsers.json"), []byte(fmt.Sprintf(`{"Port":%d}`, port)), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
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
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) map[string]any {
		t.Helper()
		cmd := exec.CommandContext(ctx, "node", append([]string{helper}, args...)...)
		cmd.Dir = home
		out, err := cmd.CombinedOutput()
		if strings.Contains(string(out), "ws://") || strings.Contains(string(out), "/#") {
			t.Fatal("private URL leaked")
		}
		if err != nil {
			t.Fatalf("helper %v: %v %s", args, err, out)
		}
		var result map[string]any
		if err = json.Unmarshal(out, &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	if run("doctor")["service"] != "reachable" {
		t.Fatal("service unavailable")
	}
	if items, err := hub.Call(ctx, home, "list", ""); err != nil || len(items) != 0 {
		t.Fatal("doctor changed browser state")
	}
	if run("settings", "refresh=30")["refresh"] != float64(30) {
		t.Fatal("settings not applied")
	}
	if _, err = hub.Call(ctx, home, "start", "check"); err != nil {
		t.Fatal(err)
	}
	if run("verify", "check")["cdpReady"] != true {
		t.Fatal("CDP verification failed")
	}
}
