package hub

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestPort(t *testing.T) {
	for _, bad := range []string{"", "0\n/devtools/browser/id", "65536\n/devtools/browser/id", "1234\nws://external", "1234\n/devtools/browser/a?b", "1234\n/devtools/page/id"} {
		if _, _, err := parsePort([]byte(bad)); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	h, w, e := parsePort([]byte("49220\n/devtools/browser/abc-1\n"))
	if e != nil || h != "http://127.0.0.1:49220" || w != "ws://127.0.0.1:49220/devtools/browser/abc-1" {
		t.Fatal(h, w, e)
	}
}
func TestValidation(t *testing.T) {
	m := Manager{Home: t.TempDir(), Browser: "/nonexistent-browser"}
	for _, name := range []string{"daily", "", "..", "../daily", "two/dirs", "/root", "-a", "A", "x.y"} {
		if _, err := m.Do(t.Context(), "stop", name); err == nil {
			t.Fatalf("accepted name %q", name)
		}
	}
	if _, err := m.Do(t.Context(), "status", "daily"); err == nil {
		t.Fatal("daily must be opt-in")
	}
	if _, err := m.Do(t.Context(), "start", "agent"); err == nil {
		t.Fatal("missing executable")
	}
	if list, err := m.Do(t.Context(), "list", ""); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
}

func TestDailyPairing(t *testing.T) {
	pair := Extension{StableKey: "install:Edge:a", ExtensionID: "abcd", InventoryReady: true}
	other := Extension{StableKey: "another", ExtensionID: "efgh", InventoryReady: true}
	p, err := dailyRoute(pair.StableKey, []Extension{other, pair})
	if err != nil || p[0].WS != "ws://127.0.0.1:19988/cdp?extensionId=abcd" {
		t.Fatal(p, err)
	}
	for _, items := range [][]Extension{{other}, {pair, pair}, {{StableKey: pair.StableKey, ExtensionID: "offline"}}} {
		if _, err := dailyRoute(pair.StableKey, items); err == nil {
			t.Fatal("should fail closed", items)
		}
	}
}
func TestLiveLock(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix symlink lock")
	}
	host, _ := os.Hostname()
	for _, owner := range []string{fmt.Sprintf("%s-%d", host, os.Getpid()), "another-host-18", "not-a-pid"} {
		path := filepath.Join(t.TempDir(), "SingletonLock")
		if err := os.Symlink(owner, path); err != nil {
			t.Fatal(err)
		}
		if checkLock(path) == nil {
			t.Fatal("accepted lock", owner)
		}
		if _, err := os.Readlink(path); err != nil {
			t.Fatal(err)
		}
	}
}
func TestControl(t *testing.T) {
	home, err := os.MkdirTemp("", "bh-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	m := Manager{Home: home}
	done := make(chan error, 1)
	go func() { done <- m.Serve(ctx) }()
	for i := 0; i < 100; i++ {
		if _, err = Call(ctx, home, "list", ""); err == nil {
			break
		}
		time.Sleep(time.Millisecond * 10)
	}
	if err != nil {
		t.Fatal(err)
	}
	other := Manager{Home: home}
	limit, stop := context.WithTimeout(ctx, time.Second)
	defer stop()
	if err := other.Serve(limit); err == nil {
		t.Fatal("second daemon replaced socket")
	}
	if _, err = Call(ctx, home, "stop", "daily"); err == nil {
		t.Fatal("stopped daily")
	}
	m.mu.Lock()
	panelListener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err == nil {
		m.servePanel(panelListener)
	}
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = PanelURL(ctx, home); err != nil {
		t.Fatal(err)
	}
	if _, err = Call(ctx, home, "list", ""); err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestBrowserLifecycle(t *testing.T) {
	if os.Getenv("BH_BROWSER_TEST") != "1" {
		t.Skip("requires a local Chromium-family browser")
	}
	home := t.TempDir()
	m := Manager{Home: home, Browser: os.Getenv("BROWSER_HUB_BROWSER"), browserStderr: os.Stderr}
	if m.Browser == "" {
		m.Browser = executable()
	}
	t.Logf("testing %s", m.Browser)
	defer m.Close()
	var previous string
	for i := 0; i < 2; i++ {
		profiles, err := m.Do(t.Context(), "start", "check")
		if err != nil {
			t.Fatal(err)
		}
		p := profiles[0]
		if p.WS == previous || p.HTTP == "" || p.PID <= 0 {
			t.Fatal("missing or stale browser endpoint")
		}
		previous = p.WS
		if _, err = m.Do(t.Context(), "stop", "check"); err != nil {
			t.Fatal(err)
		}
	}
}
