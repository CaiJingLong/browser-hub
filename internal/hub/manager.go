// Package hub manages only browser processes spawned by this daemon.
package hub

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type Profile struct {
	Name string
	Mode string
	PID  int
	HTTP string
	WS   string
	Key  string `json:",omitempty"`
}
type process struct {
	Profile
	cmd  *exec.Cmd
	done chan struct{}
}
type Manager struct {
	Home, Browser, DailyKey, Playwriter string
	mu                                  sync.Mutex
	running                             map[string]*process
	browserStderr                       *os.File
	closed                              bool
	Dashboard                           bool
	panel                               *dashboard
	prefsMu                             sync.Mutex
	pairMu                              sync.Mutex
	relayAddr                           string
	relayMu                             sync.Mutex
	relayProc                           *relayProcess
	pkgMu                               sync.Mutex
	pkgCache                            RelayPackages
	pkgAt                               time.Time
	extRelayAddr                        string
	extMu                               sync.RWMutex
	extRelay                            *extRelay
	logMu                               sync.Mutex
	logger                              *fileLogger
}

var namePattern = regexp.MustCompile("^[a-z][a-z0-9_-]{0,39}$")
var wsPath = regexp.MustCompile("^/devtools/browser/[a-zA-Z0-9-]+$")

func parsePort(b []byte) (string, string, error) {
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 2 || !wsPath.MatchString(lines[1]) {
		return "", "", errors.New("invalid DevToolsActivePort")
	}
	port, err := strconv.Atoi(lines[0])
	if err != nil || port <= 0 || port > 65535 {
		return "", "", errors.New("invalid browser port")
	}
	host := "127.0.0.1:" + strconv.Itoa(port)
	return "http://" + host, "ws://" + host + lines[1], nil
}

func executable() string {
	for _, s := range systemBrowsers() {
		if p, err := exec.LookPath(s); err == nil {
			return p
		}
	}
	return ""
}

func (p *process) exited() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}
func (p *process) stop() error {
	if p.exited() {
		return nil
	}
	// Let Chromium flush its profile and release the singleton before relaunch.
	if p.WS != "" {
		dialer := websocket.Dialer{HandshakeTimeout: 2 * time.Second}
		if conn, _, err := dialer.Dial(p.WS, nil); err == nil {
			_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
			err = conn.WriteJSON(map[string]any{"id": 1, "method": "Browser.close"})
			_ = conn.Close()
			if err == nil {
				select {
				case <-p.done:
					return nil
				case <-time.After(5 * time.Second):
				}
			}
		}
	}
	if err := terminate(p.cmd.Process); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	select {
	case <-p.done:
		return nil
	case <-time.After(12 * time.Second):
		return errors.New("browser still closing; refusing to reuse the profile")
	}
}

func (m *Manager) start(ctx context.Context, name, mode string) (*process, error) {
	bin := m.Browser
	if bin == "" {
		bin = executable()
	}
	if bin == "" {
		return nil, errors.New("no browser found; set BROWSER_HUB_BROWSER to an executable path")
	}
	dir := filepath.Join(m.Home, "profiles", name)
	if err := privateDir(dir); err != nil {
		return nil, err
	}
	// Never trust a port file left by an earlier browser or profile owner.
	portFile := filepath.Join(dir, "DevToolsActivePort")
	if err := checkLock(filepath.Join(dir, "SingletonLock")); err != nil {
		return nil, err
	}
	prior, _ := os.ReadFile(portFile)
	args := []string{"--user-data-dir=" + dir, "--remote-debugging-port=0", "--remote-debugging-address=127.0.0.1", "--no-first-run", "--no-default-browser-check", "--restore-last-session"}
	if mode == "headless" {
		args = append(args, "--headless=new")
	}
	cmd := exec.Command(bin, args...)
	if m.browserStderr != nil {
		cmd.Stderr = m.browserStderr
	}
	setupProcess(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &process{Profile: Profile{Name: name, Mode: mode, PID: cmd.Process.Pid}, cmd: cmd, done: make(chan struct{})}
	go func() { _ = cmd.Wait(); close(p.done) }()
	m.running[name] = p
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-p.done:
			return nil, fmt.Errorf("%s (%s, %s) exited before CDP was ready; check BROWSER_HUB_BROWSER and display", name, bin, cmd.ProcessState)
		case <-ctx.Done():
			err := p.stop()
			return nil, errors.Join(fmt.Errorf("waiting for CDP: %w", ctx.Err()), err)
		case <-tick.C:
			data, err := os.ReadFile(portFile)
			if err != nil || string(data) == string(prior) {
				continue
			}
			httpURL, ws, err := parsePort(data)
			if err != nil {
				continue
			}
			var version struct{ WebSocketDebuggerURL string }
			if readJSON(ctx, httpURL+"/json/version", &version) == nil && version.WebSocketDebuggerURL == ws && !p.exited() {
				p.HTTP = httpURL
				p.WS = ws
				return p, nil
			}
		}
	}
}

func (m *Manager) Do(ctx context.Context, op, name string) ([]Profile, error) {
	if op == "pair" || op == "unpair" {
		return m.setPair(ctx, op, name)
	}
	if op != "list" && !namePattern.MatchString(name) {
		return nil, errors.New("use a lowercase name starting with a letter, up to 40 letters, digits, - or _")
	}
	if name == "daily" {
		if op != "status" {
			return nil, errors.New("daily is externally owned; only status and cdp are available")
		}
		return m.daily(ctx)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, errors.New("daemon stopping")
	}
	if m.running == nil {
		m.running = map[string]*process{}
	}
	for id, p := range m.running {
		if p.exited() {
			delete(m.running, id)
		}
	}
	if op == "list" {
		out := []Profile{}
		for _, p := range m.running {
			out = append(out, p.Profile)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
		return out, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p := m.running[name]
	if p != nil && p.WS == "" && op != "stop" {
		return nil, errors.New("previous browser is still stopping")
	}
	switch op {
	case "status":
		if p == nil {
			return nil, fmt.Errorf("%s is stopped", name)
		}
	case "stop":
		if p != nil {
			if err := p.stop(); err != nil {
				return nil, err
			}
			delete(m.running, name)
		}
		return []Profile{{Name: name, Mode: "stopped"}}, nil
	case "start", "show", "hide":
		mode := "headless"
		if op == "show" {
			mode = "headed"
		}
		if p != nil && p.Mode != mode && op != "start" {
			if err := p.stop(); err != nil {
				return nil, err
			}
			delete(m.running, name)
			p = nil
		}
		if p == nil {
			var err error
			if p, err = m.start(ctx, name, mode); err != nil {
				return nil, err
			}
		}
	default:
		return nil, errors.New("unknown operation")
	}
	return []Profile{p.Profile}, nil
}

func (m *Manager) Close() {
	m.mu.Lock()
	m.closed = true
	if m.panel != nil {
		_ = m.panel.server.Close()
	}
	var wg sync.WaitGroup
	for _, p := range m.running {
		wg.Add(1)
		go func() { defer wg.Done(); _ = p.stop() }()
	}
	m.mu.Unlock()
	m.stopManagedRelay()
	m.stopExtRelay()
	wg.Wait()
}

const relay = "127.0.0.1:19988"

// Extension deliberately excludes account email and tab details.
type Extension struct {
	Browser, StableKey string
	ActiveTargets      int
	InventoryReady     bool
	PlaywriterVersion  string `json:"playwriterVersion,omitempty"`
	Source             string `json:"source,omitempty"`
	ManagedProfile     string `json:"managedProfile,omitempty"`
	ExtensionID        string `json:"extensionId,omitempty"`
}

func Extensions(ctx context.Context) ([]Extension, error) {
	var status struct{ Extensions []Extension }
	if err := readJSON(ctx, "http://"+relay+"/extensions/status", &status); err != nil {
		return nil, err
	}
	return status.Extensions, nil
}

func (m *Manager) daily(ctx context.Context) ([]Profile, error) {
	m.pairMu.Lock()
	defer m.pairMu.Unlock()
	key, err := m.pairKey()
	if err != nil {
		return nil, err
	}
	if key == "" {
		return nil, errors.New("daily disabled; use bh ui or bh pair STABLE_KEY")
	}
	if prof := managedProfileForKey(m.Home, key); prof != "" {
		return nil, fmt.Errorf("daily 当前误配到了托管实例 %s，请取消配对后重新选择日常浏览器", prof)
	}
	// 优先匹配 Browser Hub 原生扩展通道（bh:...）
	if strings.HasPrefix(key, "bh:") {
		for _, item := range m.NativeExtensions() {
			if item.StableKey == key && item.ManagedProfile == "" {
				host := m.extRelayHost()
				return []Profile{{
					Name: "daily",
					Mode: "native",
					Key:  key,
					HTTP: "http://" + host,
					WS:   "ws://" + host + "/cdp?key=" + url.QueryEscape(key),
				}}, nil
			}
		}
		return nil, errors.New("已配对的 Browser Hub 原生扩展当前离线，请确认日常浏览器已打开并启用 Browser Hub Bridge 扩展")
	}
	items, err := m.extensions(ctx)
	if err != nil {
		return nil, err
	}
	return dailyRouteAt(m.relayHost(), key, items)
}

func dailyRoute(key string, items []Extension) ([]Profile, error) {
	return dailyRouteAt(relay, key, items)
}

func dailyRouteAt(host, key string, items []Extension) ([]Profile, error) {
	var found string
	for _, e := range items {
		if key != "" && e.StableKey == key && e.InventoryReady && e.ExtensionID != "" {
			if found != "" {
				return nil, errors.New("ambiguous daily browser")
			}
			found = e.ExtensionID
		}
	}
	if found == "" {
		return nil, errors.New("selected Playwriter extension is offline or not ready")
	}
	return []Profile{{Name: "daily", Mode: "external", Key: key, WS: "ws://" + host + "/cdp?extensionId=" + url.QueryEscape(found)}}, nil
}
