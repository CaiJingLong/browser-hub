package hub

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/CaiJingLong/browser-hub/internal/version"
)

//go:embed web
var web embed.FS

type panelState struct {
	Version string
	preferences
	Profiles            []Profile
	Candidates          []Extension
	Daily               *Profile
	DailyExt            *Extension `json:",omitempty"`
	Key                 string
	Managed, Relay      bool
	RelayManaged        bool
	RelayPID            int    `json:",omitempty"`
	RelayRuntimeVersion string `json:",omitempty"`
	RelayRuntimePID     int    `json:",omitempty"`
	RelayAvailable      bool
	RelayPackages       RelayPackages
}

func (m *Manager) snapshot(ctx context.Context) (panelState, error) {
	var s panelState
	s.Version = version.Current
	profiles, err := m.Do(ctx, "list", "")
	if err != nil {
		return s, err
	}
	s.Profiles = profiles
	names := map[string]bool{}
	for _, p := range profiles {
		names[p.Name] = true
	}
	entries, err := os.ReadDir(filepath.Join(m.Home, "profiles"))
	if err != nil {
		return s, err
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() && !names[name] && name != "daily" && namePattern.MatchString(name) {
			s.Profiles = append(s.Profiles, Profile{Name: name, Mode: "stopped"})
		}
	}
	sort.Slice(s.Profiles, func(i, j int) bool { return s.Profiles[i].Name < s.Profiles[j].Name })
	m.pairMu.Lock()
	defer m.pairMu.Unlock()
	s.Managed = m.DailyKey != ""
	m.prefsMu.Lock()
	s.preferences, err = m.preferences()
	m.prefsMu.Unlock()
	if err != nil {
		return s, err
	}
	s.Key, err = m.pairKey()
	if err != nil {
		return s, err
	}
	items, err := m.extensions(ctx)
	pkgs := m.RelayPackages(ctx, false)
	relaySt := m.RelayStatus(ctx)
	s.Relay = err == nil || relaySt.Online
	s.RelayManaged = relaySt.Managed
	s.RelayPID = relaySt.PID
	s.RelayRuntimeVersion = relaySt.RuntimeVersion
	s.RelayRuntimePID = relaySt.RuntimePID
	s.RelayAvailable = pkgs.ActivePath != ""
	s.RelayPackages = pkgs
	if p, e := dailyRouteAt(m.relayHost(), s.Key, items); e == nil {
		s.Daily = &p[0]
	}
	for _, item := range items {
		if s.Key != "" && item.StableKey == s.Key && s.DailyExt == nil {
			copyItem := item
			copyItem.ExtensionID = ""
			s.DailyExt = &copyItem
		}
		if _, e := dailyRouteAt(m.relayHost(), item.StableKey, items); e == nil && item.InventoryReady && item.ExtensionID != "" {
			item.ExtensionID = ""
			s.Candidates = append(s.Candidates, item)
		}
	}
	return s, nil
}

func (m *Manager) panelHandler(panel *dashboard) http.Handler {
	host := panel.host
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; connect-src 'self'; script-src 'self'; style-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		if r.Host != host {
			http.Error(w, "invalid host", 403)
			return
		}
		if r.Method == "GET" {
			path := r.URL.Path
			if path == "/session" {
				// 仅允许同源或本机直接访问续签，阻止跨站脚本获取会话 token。
				if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
					http.Error(w, "forbidden", 403)
					return
				}
				h.Set("Content-Type", "application/json; charset=utf-8")
				_ = json.NewEncoder(w).Encode(map[string]string{
					"Token":   panel.currentToken(),
					"Version": version.Current,
				})
				return
			}
			if path == "/" {
				path = "/index.html"
			}
			mime := map[string]string{"/index.html": "text/html", "/app.css": "text/css", "/app.js": "text/javascript"}[path]
			if mime == "" {
				http.NotFound(w, r)
				return
			}
			data, err := web.ReadFile("web" + path)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			if path == "/index.html" {
				// 直接向同源页面注入当前会话 token 与版本号，避免本机直接打开 http://127.0.0.1:<port>/ 因无 token 空白。
				meta := `<meta name="hub-token" content="` + panel.currentToken() + `"><meta name="hub-version" content="` + version.Current + `">`
				data = bytes.Replace(data, []byte("</head>"), []byte(meta+"\n</head>"), 1)
			}
			h.Set("Content-Type", mime+"; charset=utf-8")
			_, _ = w.Write(data)
			return
		}
		if r.Method != "POST" || r.URL.Path != "/api" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Origin") != "http://"+host || r.Header.Get("Content-Type") != "application/json" || !panel.authorized(r.Header.Get("Authorization")) {
			http.Error(w, "forbidden", 403)
			return
		}
		var q struct {
			request
			Settings
			Label   string
			Pin     bool
			Version string
			Manager string
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		dec.DisallowUnknownFields()
		if dec.Decode(&q) != nil || dec.Decode(new(any)) != io.EOF {
			http.Error(w, "invalid request", 400)
			return
		}
		timeout := 45 * time.Second
		if q.Op == "relay-install" {
			timeout = 3*time.Minute + 15*time.Second
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		switch q.Op {
		case "state":
		case "update":
			result, err := version.Check(ctx)
			if err != nil {
				http.Error(w, "无法检查更新，请检查 GitHub 连接。", 502)
				return
			}
			h.Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(result)
			return
		case "relay-latest":
			latest, err := LatestPlaywriterVersion(ctx)
			if err != nil {
				http.Error(w, "无法查询 npm 上的最新版本，请检查网络连接。", 502)
				return
			}
			pkgs := m.RelayPackages(ctx, false)
			h.Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{
				"Latest":  latest,
				"Managed": pkgs.ManagedVersion,
				"Active":  pkgs.ActiveVersion,
			})
			return
		case "settings":
			link, err := m.updateSettings(panel, q.Settings)
			if err != nil {
				http.Error(w, err.Error(), 409)
				return
			}
			if link != "" {
				h.Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]string{"Redirect": link})
				return
			}
		case "label":
			if err := m.labelBrowser(q.Name, q.Label, q.Pin); err != nil {
				http.Error(w, err.Error(), 409)
				return
			}
		case "relay-start":
			if _, err := m.StartRelay(ctx); err != nil {
				http.Error(w, err.Error(), 409)
				return
			}
		case "relay-stop":
			if _, err := m.StopRelay(ctx); err != nil {
				http.Error(w, err.Error(), 409)
				return
			}
		case "relay-detect":
			m.RelayPackages(ctx, true)
		case "relay-install":
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(4 * time.Minute))
			if _, err := m.InstallRelayPackage(ctx, q.Version, q.Manager); err != nil {
				http.Error(w, err.Error(), 409)
				return
			}
		case "relay-remove":
			if _, err := m.RemoveRelayPackage(ctx); err != nil {
				http.Error(w, err.Error(), 409)
				return
			}
		case "start", "stop", "show", "hide", "pair", "unpair":
			if _, err := m.Do(ctx, q.Op, q.Name); err != nil {
				http.Error(w, err.Error(), 409)
				return
			}
		default:
			http.Error(w, "unknown action", 400)
			return
		}
		s, err := m.snapshot(ctx)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		h.Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(s)
	})
}
