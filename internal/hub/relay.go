package hub

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// RelayStatus 描述本机 Playwriter 中继的运行状态、托管情况与当前生效的包来源。
type RelayStatus struct {
	Online         bool
	Managed        bool
	PID            int `json:",omitempty"`
	RuntimeVersion string `json:",omitempty"`
	RuntimePID     int `json:",omitempty"`
	AutoStart      bool
	Available      bool
	Source         string `json:",omitempty"`
	Label          string `json:",omitempty"`
	Path           string `json:",omitempty"`
	Version        string `json:",omitempty"`
	EnvOverride    bool   `json:",omitempty"`
}

type relayProcess struct {
	pid  int
	path string
	cmd  *exec.Cmd
	done chan struct{}
}

func (p *relayProcess) exited() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

func (p *relayProcess) stop() error {
	if p == nil || p.exited() {
		return nil
	}
	if err := terminate(p.cmd.Process); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	select {
	case <-p.done:
		return nil
	case <-time.After(8 * time.Second):
	}
	if err := p.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	select {
	case <-p.done:
		return nil
	case <-time.After(3 * time.Second):
		return errors.New("playwriter relay still stopping")
	}
}

func (m *Manager) relayHost() string {
	if m.relayAddr != "" {
		return m.relayAddr
	}
	return relay
}

func (m *Manager) extensions(ctx context.Context) ([]Extension, error) {
	var status struct{ Extensions []Extension }
	if err := readJSON(ctx, "http://"+m.relayHost()+"/extensions/status", &status); err != nil {
		return nil, err
	}
	return status.Extensions, nil
}

func (m *Manager) relayOnline(ctx context.Context) bool {
	checkCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_, err := m.extensions(checkCtx)
	return err == nil
}

// relayRuntimeInfo 查询运行中 Playwriter 中继的 /version 接口，获取实际运行版本号与 PID。
func (m *Manager) relayRuntimeInfo(ctx context.Context) (string, int) {
	checkCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	var meta struct {
		Version string `json:"version"`
		PID     int    `json:"pid"`
	}
	if err := readJSON(checkCtx, "http://"+m.relayHost()+"/version", &meta); err != nil {
		return "", 0
	}
	return strings.TrimSpace(meta.Version), meta.PID
}

// relayEnv 补齐最小 PATH，确保 macOS LaunchAgent / systemd 环境下脚本头部的 #!/usr/bin/env node 能找到运行时。
func relayEnv(bin string) []string {
	env := os.Environ()
	if runtime.GOOS == "windows" {
		return env
	}
	extras := append([]string{filepath.Dir(bin)}, extraBinDirs()...)
	pathIdx := -1
	current := ""
	for i, kv := range env {
		if after, ok := strings.CutPrefix(kv, "PATH="); ok {
			pathIdx = i
			current = after
			break
		}
	}
	parts := filepath.SplitList(current)
	seen := make(map[string]bool, len(parts))
	for _, p := range parts {
		if p != "" {
			seen[p] = true
		}
	}
	for _, dir := range extras {
		if dir != "" && !seen[dir] {
			parts = append(parts, dir)
			seen[dir] = true
		}
	}
	next := "PATH=" + strings.Join(parts, string(os.PathListSeparator))
	if pathIdx >= 0 {
		env[pathIdx] = next
	} else {
		env = append(env, next)
	}
	return env
}

func (m *Manager) relaySettings() (autoStart bool, selected string) {
	m.prefsMu.Lock()
	prefs, err := m.preferences()
	m.prefsMu.Unlock()
	if err != nil {
		return false, ""
	}
	return prefs.RelayAutoStart, prefs.PlaywriterBin
}

func (m *Manager) invalidateRelayPackages() {
	m.pkgMu.Lock()
	m.pkgAt = time.Time{}
	m.pkgMu.Unlock()
}

// RelayPackages 返回上游包检测结果；refresh 为 false 时 60 秒内复用缓存避免高频轮询反复调用外部包管理器。
func (m *Manager) RelayPackages(ctx context.Context, refresh bool) RelayPackages {
	_, selected := m.relaySettings()
	m.pkgMu.Lock()
	if !refresh && !m.pkgAt.IsZero() && time.Since(m.pkgAt) < 60*time.Second &&
		m.pkgCache.Selected == selected && m.pkgCache.EnvOverride == m.Playwriter {
		cached := m.pkgCache
		m.pkgMu.Unlock()
		return cached
	}
	m.pkgMu.Unlock()

	pkgs := DetectPlaywriter(ctx, m.Home, m.Playwriter, selected)
	m.pkgMu.Lock()
	m.pkgCache = pkgs
	m.pkgAt = time.Now()
	m.pkgMu.Unlock()
	return pkgs
}

func (m *Manager) buildRelayStatus(ctx context.Context, online bool, proc *relayProcess, autoStart bool, pkgs RelayPackages) RelayStatus {
	st := RelayStatus{
		Online:      online,
		Managed:     proc != nil && !proc.exited(),
		AutoStart:   autoStart,
		Available:   pkgs.ActivePath != "",
		Source:      pkgs.ActiveSource,
		Label:       pkgs.ActiveLabel,
		Path:        pkgs.ActivePath,
		Version:     pkgs.ActiveVersion,
		EnvOverride: m.Playwriter != "",
	}
	if st.Managed {
		st.PID = proc.pid
	}
	if online {
		rtVer, rtPID := m.relayRuntimeInfo(ctx)
		st.RuntimeVersion = rtVer
		st.RuntimePID = rtPID
	}
	return st
}

// RelayStatus 返回当前 Playwriter 中继状态（只读，不启动或停止进程）。
func (m *Manager) RelayStatus(ctx context.Context) RelayStatus {
	m.relayMu.Lock()
	if m.relayProc != nil && m.relayProc.exited() {
		m.relayProc = nil
	}
	proc := m.relayProc
	m.relayMu.Unlock()

	autoStart, _ := m.relaySettings()
	pkgs := m.RelayPackages(ctx, false)
	return m.buildRelayStatus(ctx, m.relayOnline(ctx), proc, autoStart, pkgs)
}

// StartRelay 启动受 Browser Hub 托管的本机 Playwriter 中继；如已有外部中继在线则直接复用。
func (m *Manager) StartRelay(ctx context.Context) (RelayStatus, error) {
	m.relayMu.Lock()
	defer m.relayMu.Unlock()

	m.mu.Lock()
	closed := m.closed
	m.mu.Unlock()
	if closed {
		return RelayStatus{}, errors.New("daemon stopping")
	}

	autoStart, selected := m.relaySettings()
	pkgs := m.RelayPackages(ctx, false)

	if m.relayProc != nil && m.relayProc.exited() {
		m.relayProc = nil
	}
	if m.relayProc != nil {
		if m.relayOnline(ctx) {
			return m.buildRelayStatus(ctx, true, m.relayProc, autoStart, pkgs), nil
		}
		_ = m.relayProc.stop()
		m.relayProc = nil
	}
	// 若外部中继已在 19988 在线，直接复用，不抢占也不强杀。
	if m.relayOnline(ctx) {
		return m.buildRelayStatus(ctx, true, nil, autoStart, pkgs), nil
	}

	// 启动前未命中缓存时强制刷新一次探测，避免刚安装完 playwriter 仍读到旧缓存。
	if pkgs.ActivePath == "" {
		pkgs = m.RelayPackages(ctx, true)
	}
	if pkgs.ActivePath == "" {
		if m.Playwriter != "" {
			return RelayStatus{}, fmt.Errorf("未找到环境变量 BROWSER_HUB_PLAYWRITER 指定的可执行文件：%s", m.Playwriter)
		}
		if selected == "managed" {
			return RelayStatus{}, errors.New("已选择独立管理包但尚未安装，请先在设置或使用 bh relay install 安装 playwriter")
		}
		if selected != "" {
			return RelayStatus{}, fmt.Errorf("手动指定的 playwriter 路径不可用：%s", selected)
		}
		return RelayStatus{}, errors.New("未检测到可用的 playwriter，请在设置中安装独立包、指定系统路径或通过包管理器安装")
	}

	var stderr bytes.Buffer
	cmd := exec.Command(pkgs.ActivePath, "serve", "--host", "127.0.0.1")
	cmd.Env = relayEnv(pkgs.ActivePath)
	cmd.Stderr = &stderr
	setupProcess(cmd)
	if err := cmd.Start(); err != nil {
		return RelayStatus{}, fmt.Errorf("启动 Playwriter 中继失败：%w", err)
	}
	proc := &relayProcess{pid: cmd.Process.Pid, path: pkgs.ActivePath, cmd: cmd, done: make(chan struct{})}
	go func() { _ = cmd.Wait(); close(proc.done) }()

	waitCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-proc.done:
			// 并发场景下若外部中继刚刚占用了 19988，则复用外部中继。
			if m.relayOnline(ctx) {
				return m.buildRelayStatus(ctx, true, nil, autoStart, pkgs), nil
			}
			msg := strings.TrimSpace(stderr.String())
			if len(msg) > 200 {
				msg = msg[:200]
			}
			if msg != "" {
				return RelayStatus{}, fmt.Errorf("Playwriter 中继启动后提前退出（%s）：%s", cmd.ProcessState, msg)
			}
			return RelayStatus{}, fmt.Errorf("Playwriter 中继启动后提前退出（%s）。%s", cmd.ProcessState, listenerOwner(19988))
		case <-waitCtx.Done():
			_ = proc.stop()
			return RelayStatus{}, fmt.Errorf("等待 Playwriter 中继就绪超时：%w", waitCtx.Err())
		case <-tick.C:
			if m.relayOnline(waitCtx) && !proc.exited() {
				m.relayProc = proc
				return m.buildRelayStatus(ctx, true, proc, autoStart, pkgs), nil
			}
		}
	}
}

// StopRelay 仅停止由本 Browser Hub 进程拉起的中继；绝不终止外部中继进程。
func (m *Manager) StopRelay(ctx context.Context) (RelayStatus, error) {
	m.relayMu.Lock()
	defer m.relayMu.Unlock()

	autoStart, _ := m.relaySettings()
	pkgs := m.RelayPackages(ctx, false)

	if m.relayProc != nil && m.relayProc.exited() {
		m.relayProc = nil
	}
	if m.relayProc == nil {
		if m.relayOnline(ctx) {
			return RelayStatus{}, errors.New("当前 Playwriter 中继由外部进程运行，Browser Hub 不会停止外部中继")
		}
		return m.buildRelayStatus(ctx, false, nil, autoStart, pkgs), nil
	}
	if err := m.relayProc.stop(); err != nil {
		return RelayStatus{}, err
	}
	m.relayProc = nil
	return m.buildRelayStatus(ctx, m.relayOnline(ctx), nil, autoStart, pkgs), nil
}

// InstallRelayPackage 在 <home>/relay 独立安装或更新 playwriter；若当前正在运行独立包中继，会先停再升级并自动恢复。
func (m *Manager) InstallRelayPackage(ctx context.Context, version, managerName string) (RelayPackages, error) {
	m.relayMu.Lock()
	wasManagedRunning := false
	managedPrefix := canonicalPath(managedRelayDir(m.Home)) + string(os.PathSeparator)
	if m.relayProc != nil && !m.relayProc.exited() && strings.HasPrefix(canonicalPath(m.relayProc.path), managedPrefix) {
		wasManagedRunning = true
		if err := m.relayProc.stop(); err != nil {
			m.relayMu.Unlock()
			return RelayPackages{}, err
		}
		m.relayProc = nil
	}
	_, err := InstallManagedPlaywriter(ctx, m.Home, version, managerName)
	m.relayMu.Unlock()
	m.invalidateRelayPackages()
	if err != nil {
		return RelayPackages{}, err
	}
	if wasManagedRunning {
		_, _ = m.StartRelay(ctx)
	}
	return m.RelayPackages(ctx, true), nil
}

// RemoveRelayPackage 移除 <home>/relay 独立管理包；若正在运行则先停止，若配置锁定了 managed 则切回自动选择。
func (m *Manager) RemoveRelayPackage(ctx context.Context) (RelayPackages, error) {
	m.relayMu.Lock()
	managedPrefix := canonicalPath(managedRelayDir(m.Home)) + string(os.PathSeparator)
	if m.relayProc != nil && !m.relayProc.exited() && strings.HasPrefix(canonicalPath(m.relayProc.path), managedPrefix) {
		if err := m.relayProc.stop(); err != nil {
			m.relayMu.Unlock()
			return RelayPackages{}, err
		}
		m.relayProc = nil
	}
	err := RemoveManagedPlaywriter(m.Home)
	m.relayMu.Unlock()
	if err != nil {
		return RelayPackages{}, err
	}
	m.prefsMu.Lock()
	if prefs, perr := m.preferences(); perr == nil && prefs.PlaywriterBin == "managed" {
		prefs.PlaywriterBin = ""
		_ = m.savePreferences(prefs)
	}
	m.prefsMu.Unlock()
	m.invalidateRelayPackages()
	return m.RelayPackages(ctx, true), nil
}

// SetRelaySource 设置 browsers.json 中的 PlaywriterBin（auto/""、managed 或可执行文件绝对路径）。
func (m *Manager) SetRelaySource(ctx context.Context, target string) (RelayPackages, error) {
	if m.Playwriter != "" {
		return RelayPackages{}, errors.New("当前由服务环境变量 BROWSER_HUB_PLAYWRITER 固定指定，请先移除该环境变量")
	}
	target = strings.TrimSpace(target)
	if target == "auto" {
		target = ""
	}
	if err := validatePlaywriterBin(target); err != nil {
		return RelayPackages{}, err
	}
	m.prefsMu.Lock()
	prefs, err := m.preferences()
	if err != nil {
		m.prefsMu.Unlock()
		return RelayPackages{}, err
	}
	prefs.PlaywriterBin = target
	err = m.savePreferences(prefs)
	m.prefsMu.Unlock()
	if err != nil {
		return RelayPackages{}, err
	}
	m.invalidateRelayPackages()
	return m.RelayPackages(ctx, true), nil
}

func (m *Manager) stopManagedRelay() {
	m.relayMu.Lock()
	proc := m.relayProc
	m.relayProc = nil
	m.relayMu.Unlock()
	if proc != nil {
		_ = proc.stop()
	}
}
