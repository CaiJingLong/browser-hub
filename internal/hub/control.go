package hub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

var local = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func readJSON(ctx context.Context, address string, out any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return err
	}
	resp, err := local.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return errors.New(resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
}

type request struct {
	Op, Name string
	Extra    string `json:",omitempty"`
}
type response struct {
	Profiles   []Profile
	Error      string
	UI         string            `json:",omitempty"`
	Relay      *RelayStatus      `json:",omitempty"`
	Packages   *RelayPackages    `json:",omitempty"`
	NativeExts []NativeExtension `json:",omitempty"`
	Blocklist  []string          `json:",omitempty"`
}

func (m *Manager) Serve(ctx context.Context) error {
	if err := privateDir(m.Home); err != nil {
		return err
	}
	if err := privateDir(filepath.Join(m.Home, "profiles")); err != nil {
		return err
	}
	ln, release, err := m.listen()
	if err != nil {
		return err
	}
	defer release()
	defer ln.Close()
	ctx, cancelServe := context.WithCancel(ctx)
	defer cancelServe()
	defer m.Close()
	m.logf("bh serve started home=%s", m.Home)
	defer m.logf("bh serve stopped")
	if m.Dashboard {
		if _, err := m.openPanel(); err != nil {
			m.logf("dashboard unavailable: %v", err)
			fmt.Fprintln(os.Stderr, "dashboard unavailable:", err)
		}
	}
	if m.Dashboard || m.extRelayAddr != "" {
		if err := m.startExtRelay(); err != nil {
			m.logf("native extension relay unavailable: %v", err)
			fmt.Fprintln(os.Stderr, "native extension relay unavailable:", err)
		} else {
			m.logf("native extension relay listening addr=%s", m.extRelayHost())
		}
	}
	if autoStart, _ := m.relaySettings(); autoStart {
		go func() {
			startCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			if _, err := m.StartRelay(startCtx); err != nil && ctx.Err() == nil {
				m.logf("playwriter relay unavailable: %v", err)
				fmt.Fprintln(os.Stderr, "playwriter relay unavailable:", err)
			}
		}()
	}
	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go func() {
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(4 * time.Minute))
			var q request
			if json.NewDecoder(io.LimitReader(conn, 4096)).Decode(&q) != nil {
				return
			}
			timeout := 40 * time.Second
			if q.Op == "relay-install" {
				timeout = 3*time.Minute + 15*time.Second
			}
			child, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			if q.Op == "shutdown" {
				_ = json.NewEncoder(conn).Encode(response{Profiles: []Profile{}})
				cancelServe()
				return
			}
			var reply response
			var callErr error
			switch q.Op {
			case "ui":
				reply.UI, callErr = m.openPanel()
			case "relay-status":
				st := m.RelayStatus(child)
				reply.Relay = &st
			case "relay-start":
				var st RelayStatus
				st, callErr = m.StartRelay(child)
				if callErr == nil {
					reply.Relay = &st
				}
			case "relay-stop":
				var st RelayStatus
				st, callErr = m.StopRelay(child)
				if callErr == nil {
					reply.Relay = &st
				}
			case "relay-detect":
				pkgs := m.RelayPackages(child, true)
				reply.Packages = &pkgs
			case "relay-install":
				var pkgs RelayPackages
				pkgs, callErr = m.InstallRelayPackage(child, q.Name, q.Extra)
				if callErr == nil {
					reply.Packages = &pkgs
				}
			case "relay-remove":
				var pkgs RelayPackages
				pkgs, callErr = m.RemoveRelayPackage(child)
				if callErr == nil {
					reply.Packages = &pkgs
				}
			case "relay-use":
				var pkgs RelayPackages
				pkgs, callErr = m.SetRelaySource(child, q.Name)
				if callErr == nil {
					reply.Packages = &pkgs
				}
			case "ext-list":
				items := m.NativeExtensions()
				for i := range items {
					items[i].ConnID = ""
				}
				if items == nil {
					items = []NativeExtension{}
				}
				reply.NativeExts = items
			case "blocklist-list":
				m.prefsMu.Lock()
				prefs, err := m.preferences()
				m.prefsMu.Unlock()
				callErr = err
				if err == nil {
					reply.Blocklist = prefs.Blocklist
				}
			case "blocklist-add":
				reply.Blocklist, callErr = m.AddBlockRule(q.Name)
			case "blocklist-remove":
				reply.Blocklist, callErr = m.RemoveBlockRule(q.Name)
			default:
				reply.Profiles, callErr = m.Do(child, q.Op, q.Name)
			}
			if callErr != nil {
				reply.Error = callErr.Error()
			}
			_ = json.NewEncoder(conn).Encode(reply)
		}()
	}
}

func Call(ctx context.Context, home, op, name string) ([]Profile, error) {
	reply, err := exchange(ctx, home, op, name, "")
	if err != nil {
		return nil, err
	}
	if op != "list" && op != "shutdown" && len(reply.Profiles) != 1 {
		return nil, errors.New("invalid daemon response")
	}
	return reply.Profiles, nil
}

func PanelURL(ctx context.Context, home string) (string, error) {
	reply, err := exchange(ctx, home, "ui", "", "")
	if err != nil {
		return "", err
	}
	if reply.UI == "" {
		return "", errors.New("daemon does not support the dashboard")
	}
	return reply.UI, nil
}

// RelayCall 通过本地 IPC 查询或控制 Playwriter 中继（action 为 status / start / stop）。
func RelayCall(ctx context.Context, home, action string) (RelayStatus, error) {
	switch action {
	case "status", "start", "stop":
	default:
		return RelayStatus{}, errors.New("invalid relay action; use status, start or stop")
	}
	reply, err := exchange(ctx, home, "relay-"+action, "", "")
	if err != nil {
		return RelayStatus{}, err
	}
	if reply.Relay == nil {
		return RelayStatus{}, errors.New("daemon does not support Playwriter relay control")
	}
	return *reply.Relay, nil
}

// RelayPackagesCall 通过本地 IPC 执行上游包检测、独立包安装/移除或切换来源。
func RelayPackagesCall(ctx context.Context, home, action, arg, extra string) (RelayPackages, error) {
	switch action {
	case "detect", "install", "remove", "use":
	default:
		return RelayPackages{}, errors.New("invalid relay package action")
	}
	reply, err := exchange(ctx, home, "relay-"+action, arg, extra)
	if err != nil {
		return RelayPackages{}, err
	}
	if reply.Packages == nil {
		return RelayPackages{}, errors.New("daemon does not support Playwriter package management")
	}
	return *reply.Packages, nil
}

// NativeExtensionsCall 通过本地 IPC 获取连接到内置中继的 Browser Hub 原生扩展列表。
func NativeExtensionsCall(ctx context.Context, home string) ([]NativeExtension, error) {
	reply, err := exchange(ctx, home, "ext-list", "", "")
	if err != nil {
		return nil, err
	}
	if reply.NativeExts == nil {
		return []NativeExtension{}, nil
	}
	return reply.NativeExts, nil
}

// BlocklistCall 通过本地 IPC 查看、添加或移除黑名单规则。
func BlocklistCall(ctx context.Context, home, action, rule string) ([]string, error) {
	switch action {
	case "list", "add", "remove":
	default:
		return nil, errors.New("invalid blocklist action; use list, add or remove")
	}
	reply, err := exchange(ctx, home, "blocklist-"+action, rule, "")
	if err != nil {
		return nil, err
	}
	if reply.Blocklist == nil {
		return []string{}, nil
	}
	return reply.Blocklist, nil
}

func exchange(ctx context.Context, home, op, name, extra string) (*response, error) {
	dialCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	conn, err := dial(dialCtx, home)
	if err != nil {
		return nil, fmt.Errorf("start bh serve first: %w", err)
	}
	defer conn.Close()
	deadline := 55 * time.Second
	if op == "relay-install" {
		deadline = 4 * time.Minute
	}
	_ = conn.SetDeadline(time.Now().Add(deadline))
	if err := json.NewEncoder(conn).Encode(request{Op: op, Name: name, Extra: extra}); err != nil {
		return nil, err
	}
	var reply response
	if err := json.NewDecoder(conn).Decode(&reply); err != nil {
		return nil, err
	}
	if reply.Error != "" {
		return nil, errors.New(reply.Error)
	}
	return &reply, nil
}
