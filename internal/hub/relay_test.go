package hub

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func makeFakePlaywriterPackage(t *testing.T, root, version string) string {
	t.Helper()
	pkgDir := filepath.Join(root, "node_modules", "playwriter")
	binDir := filepath.Join(root, "node_modules", ".bin")
	if err := os.MkdirAll(pkgDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(binDir, 0700); err != nil {
		t.Fatal(err)
	}
	pkgJSON := fmt.Sprintf(`{"name":"playwriter","version":%q}`, version)
	if err := os.WriteFile(filepath.Join(pkgDir, "package.json"), []byte(pkgJSON), 0600); err != nil {
		t.Fatal(err)
	}
	binName := "playwriter"
	script := "#!/bin/sh\nexit 0\n"
	if runtime.GOOS == "windows" {
		binName = "playwriter.cmd"
		script = "@echo off\r\nexit /b 0\r\n"
	}
	binPath := filepath.Join(binDir, binName)
	if err := os.WriteFile(binPath, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	return binPath
}

func TestDetectPlaywriterAndSourcePriority(t *testing.T) {
	// macOS Unix socket 路径上限为 104 字节，使用短临时目录（与 TestControl 保持一致）
	home, err := os.MkdirTemp("", "bh-relay-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	managedBin := makeFakePlaywriterPackage(t, filepath.Join(home, "relay"), "0.17.0")
	customRoot := t.TempDir()
	customBin := makeFakePlaywriterPackage(t, customRoot, "0.16.5")
	envRoot := t.TempDir()
	envBin := makeFakePlaywriterPackage(t, envRoot, "0.18.0")

	// 1. 自动选择优先命中独立管理目录
	pkgs := DetectPlaywriter(t.Context(), home, "", "")
	if pkgs.ManagedPath != managedBin || pkgs.ManagedVersion != "0.17.0" {
		t.Fatalf("managed detection failed: %+v", pkgs)
	}
	if pkgs.ActiveSource != "managed" || pkgs.ActiveVersion != "0.17.0" {
		t.Fatalf("expected managed active in auto mode, got %+v", pkgs)
	}

	// 2. 用户手动指定系统/自定义路径时，应优先使用该路径
	pkgs = DetectPlaywriter(t.Context(), home, "", customBin)
	if pkgs.ActivePath != customBin || pkgs.ActiveVersion != "0.16.5" {
		t.Fatalf("expected custom path active, got %+v", pkgs)
	}

	// 3. 环境变量 BROWSER_HUB_PLAYWRITER 优先级高于配置文件
	pkgs = DetectPlaywriter(t.Context(), home, envBin, customBin)
	if pkgs.ActivePath != envBin || pkgs.ActiveSource != "env" || pkgs.ActiveVersion != "0.18.0" {
		t.Fatalf("expected env override active, got %+v", pkgs)
	}

	// 4. 校验 Settings.PlaywriterBin 合法性
	for _, bad := range []string{"relative/playwriter", filepath.Join(t.TempDir(), "missing"), customRoot, "/tmp/bad\npath"} {
		if validatePlaywriterBin(bad) == nil {
			t.Fatalf("expected invalid PlaywriterBin %q to fail", bad)
		}
	}
	for _, okVal := range []string{"", "managed", customBin} {
		if err := validatePlaywriterBin(okVal); err != nil {
			t.Fatalf("expected valid PlaywriterBin %q to pass, got %v", okVal, err)
		}
	}

	// 5. 移除独立管理包后应清理目录并回退配置
	m := Manager{Home: home}
	// 验证 RelayPackages(false) 常驻缓存，只有 refresh=true 或配置变更后才重新扫描
	cached1 := m.RelayPackages(t.Context(), false)
	if cached1.ManagedPath != managedBin {
		t.Fatalf("expected managed bin on first scan: %+v", cached1)
	}
	if err := os.RemoveAll(filepath.Join(home, "relay")); err != nil {
		t.Fatal(err)
	}
	cached2 := m.RelayPackages(t.Context(), false)
	if cached2.ManagedPath != managedBin {
		t.Fatalf("expected cached result without rescan, got %+v", cached2)
	}
	refreshed := m.RelayPackages(t.Context(), true)
	if refreshed.ManagedPath != "" {
		t.Fatalf("expected refresh=true to rescan disk, got %+v", refreshed)
	}
	// 重新写入独立包继续测试移除逻辑
	managedBin = makeFakePlaywriterPackage(t, filepath.Join(home, "relay"), "0.17.0")
	if _, err := m.SetRelaySource(t.Context(), "managed"); err != nil {
		t.Fatal(err)
	}
	after, err := m.RemoveRelayPackage(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if after.ManagedPath != "" {
		t.Fatalf("managed dir not removed: %+v", after)
	}
	prefs, err := m.preferences()
	if err != nil || prefs.PlaywriterBin != "" {
		t.Fatalf("expected PlaywriterBin reset to auto after removing managed dir, got %+v %v", prefs, err)
	}
}

func TestExternalRelayNotStopped(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/extensions/status" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"extensions":[]}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	host := strings.TrimPrefix(srv.URL, "http://")
	m := Manager{Home: t.TempDir(), relayAddr: host}
	defer m.Close()

	// 外部中继在线时，StartRelay 应温和复用且标记 Managed=false
	st, err := m.StartRelay(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !st.Online || st.Managed {
		t.Fatalf("expected online external relay, got %+v", st)
	}
	// StopRelay 绝不能停止外部中继，应返回错误
	if _, err := m.StopRelay(t.Context()); err == nil {
		t.Fatal("expected StopRelay to refuse stopping an external relay")
	}
}

func TestManagedRelayLifecycleAndAutoStart(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX shell script mock relay")
	}
	// 挑选一个空闲本地端口作为模拟中继端口
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	// 检查本机是否有 python3 / node 用于起一个轻量 HTTP mock 中继
	nodeBin := lookUpTool("node")
	if nodeBin == "" {
		t.Skip("requires node for mock relay process test")
	}

	// macOS Unix socket 路径上限为 104 字节，使用短临时目录（与 TestControl 保持一致）
	home, err := os.MkdirTemp("", "bh-relay-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	binPath := filepath.Join(home, "relay", "node_modules", ".bin", "playwriter")
	pkgDir := filepath.Join(home, "relay", "node_modules", "playwriter")
	if err := os.MkdirAll(filepath.Dir(binPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(pkgDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "package.json"), []byte(`{"name":"playwriter","version":"0.17.0"}`), 0600); err != nil {
		t.Fatal(err)
	}
	mockScript := fmt.Sprintf(`#!%s
const http = require('node:http');
const [host, port] = %q.split(':');
const server = http.createServer((req, res) => {
  if (req.url === '/extensions/status') {
    res.writeHead(200, {'Content-Type': 'application/json'});
    res.end(JSON.stringify({extensions: []}));
    return;
  }
  res.writeHead(404);
  res.end();
});
server.listen(Number(port), host);
process.on('SIGTERM', () => { server.close(() => process.exit(0)); });
`, nodeBin, addr)
	if err := os.WriteFile(binPath, []byte(mockScript), 0700); err != nil {
		t.Fatal(err)
	}

	// 1. 直接验证 StartRelay / RelayStatus / StopRelay 完整生命周期
	m := Manager{Home: home, relayAddr: addr}
	st, err := m.StartRelay(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !st.Online || !st.Managed || st.PID <= 0 || st.Source != "managed" || st.Version != "0.17.0" {
		t.Fatalf("unexpected managed relay status: %+v", st)
	}
	// 幂等重复启动应返回同一 PID
	st2, err := m.StartRelay(t.Context())
	if err != nil || st2.PID != st.PID {
		t.Fatalf("expected idempotent start with same PID, got %+v %v", st2, err)
	}
	stopped, err := m.StopRelay(t.Context())
	if err != nil || stopped.Online || stopped.Managed {
		t.Fatalf("failed to stop managed relay: %+v %v", stopped, err)
	}
	m.Close()

	// 2. 验证 RelayAutoStart 随 Serve 自动拉起、并通过 IPC 控制与优雅退出
	if err := os.WriteFile(filepath.Join(home, "browsers.json"), []byte(`{"Port":19989,"Refresh":10,"StartMode":"headless","RelayAutoStart":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	srvMgr := Manager{Home: home, relayAddr: addr}
	done := make(chan error, 1)
	go func() { done <- srvMgr.Serve(ctx) }()

	var ipcStatus RelayStatus
	for i := 0; i < 80; i++ {
		st, err := RelayCall(ctx, home, "status")
		if err == nil && st.Online && st.Managed {
			ipcStatus = st
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !ipcStatus.Online || !ipcStatus.Managed || !ipcStatus.AutoStart {
		t.Fatalf("relay did not auto-start with Serve: %+v", ipcStatus)
	}

	pkgs, err := RelayPackagesCall(ctx, home, "detect", "", "")
	if err != nil || pkgs.ActiveSource != "managed" {
		t.Fatalf("IPC detect failed: %+v %v", pkgs, err)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	// 守护进程退出后，托管中继也应一并关闭
	if srvMgr.relayOnline(t.Context()) {
		t.Fatal("managed relay leaked after Serve exit")
	}
}

func TestPanelRelayOps(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/version" {
			_, _ = w.Write([]byte(`{"version":"0.17.0","pid":4242}`))
			return
		}
		_, _ = w.Write([]byte(`{"extensions":[{"extensionId":"ext1","stableKey":"install:Edge:abc","browser":"Edge","activeTargets":1,"playwriterVersion":"0.12.0","inventoryReady":false}]}`))
	}))
	defer srv.Close()

	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "daily.key"), []byte("install:Edge:abc"), 0600); err != nil {
		t.Fatal(err)
	}
	m := Manager{Home: home, relayAddr: strings.TrimPrefix(srv.URL, "http://")}
	defer m.Close()
	if err := os.MkdirAll(filepath.Join(m.Home, "profiles"), 0700); err != nil {
		t.Fatal(err)
	}
	const host = "127.0.0.1:32457"
	const origin = "http://" + host
	panel := &dashboard{host: host, token: "private", expires: time.Now().Add(time.Hour)}
	handler := m.panelHandler(panel)

	// 1. 验证直接访问 GET / 注入了 token 与 version
	getIndex := httptest.NewRequest("GET", origin+"/", nil)
	getIndex.Host = host
	wIdx := httptest.NewRecorder()
	handler.ServeHTTP(wIdx, getIndex)
	if wIdx.Code != 200 || !strings.Contains(wIdx.Body.String(), `name="hub-token" content="private"`) || !strings.Contains(wIdx.Body.String(), `name="hub-version"`) {
		t.Fatalf("GET / missing injected session meta: %d", wIdx.Code)
	}

	// 2. 验证 GET /session 仅放行同源、拒绝跨站 Sec-Fetch-Site
	getSess := httptest.NewRequest("GET", origin+"/session", nil)
	getSess.Host = host
	getSess.Header.Set("Sec-Fetch-Site", "same-origin")
	wSess := httptest.NewRecorder()
	handler.ServeHTTP(wSess, getSess)
	if wSess.Code != 200 || !strings.Contains(wSess.Body.String(), `"Token":"private"`) {
		t.Fatalf("GET /session same-origin failed: %d %s", wSess.Code, wSess.Body.String())
	}

	crossSess := httptest.NewRequest("GET", origin+"/session", nil)
	crossSess.Host = host
	crossSess.Header.Set("Sec-Fetch-Site", "cross-site")
	wCross := httptest.NewRecorder()
	handler.ServeHTTP(wCross, crossSess)
	if wCross.Code != 403 {
		t.Fatalf("expected 403 for cross-site /session, got %d", wCross.Code)
	}

	post := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", origin+"/api", strings.NewReader(body))
		r.Host = host
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer private")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}

	w := post(`{"Op":"relay-detect"}`)
	if w.Code != 200 {
		t.Fatalf("relay-detect: got %d %s", w.Code, w.Body.String())
	}
	var s panelState
	if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil || !s.Relay || s.RelayManaged {
		t.Fatalf("unexpected relay panel state: %+v %v", s, err)
	}
	if s.RelayRuntimeVersion != "0.17.0" || s.RelayRuntimePID != 4242 {
		t.Fatalf("missing runtime relay version/pid: %+v", s)
	}
	if s.DailyExt == nil || s.DailyExt.PlaywriterVersion != "0.12.0" || s.DailyExt.InventoryReady || s.DailyExt.ExtensionID != "" {
		t.Fatalf("unexpected DailyExt diagnostic info: %+v", s.DailyExt)
	}

	// 外部中继在线时，relay-stop 应返回 409
	w = post(`{"Op":"relay-stop"}`)
	if w.Code != 409 {
		t.Fatalf("expected 409 for external relay-stop, got %d", w.Code)
	}
}
