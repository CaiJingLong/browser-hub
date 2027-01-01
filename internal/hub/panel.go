package hub

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"
)

//go:embed web
var web embed.FS

// Each request over the private control socket replaces the previous dashboard.
func (m *Manager) openPanel() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return "", errors.New("daemon stopping")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	host := ln.Addr().String()
	token := rand.Text()
	server := &http.Server{Handler: m.panelHandler(host, token), ReadTimeout: 5 * time.Second, WriteTimeout: 55 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	if m.panel != nil {
		_ = m.panel.Close()
	}
	m.panel = server
	go func() {
		expiry := time.AfterFunc(8*time.Hour, func() { _ = server.Close() })
		defer expiry.Stop()
		_ = server.Serve(ln)
	}()
	return "http://" + host + "/#" + token, nil
}

type panelState struct {
	Profiles       []Profile
	Candidates     []Extension
	Daily          *Profile
	Key            string
	Managed, Relay bool
}

func (m *Manager) snapshot(ctx context.Context) (panelState, error) {
	var s panelState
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
	s.Key, err = m.pairKey()
	if err != nil {
		return s, err
	}
	items, err := Extensions(ctx)
	s.Relay = err == nil
	if p, e := dailyRoute(s.Key, items); e == nil {
		s.Daily = &p[0]
	}
	for _, item := range items {
		if _, e := dailyRoute(item.StableKey, items); e == nil && item.InventoryReady && item.ExtensionID != "" {
			item.ExtensionID = ""
			s.Candidates = append(s.Candidates, item)
		}
	}
	return s, nil
}

func (m *Manager) panelHandler(host, token string) http.Handler {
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
			h.Set("Content-Type", mime+"; charset=utf-8")
			_, _ = w.Write(data)
			return
		}
		if r.Method != "POST" || r.URL.Path != "/api" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Origin") != "http://"+host || r.Header.Get("Content-Type") != "application/json" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			http.Error(w, "forbidden", 403)
			return
		}
		var q request
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
		dec.DisallowUnknownFields()
		if dec.Decode(&q) != nil || dec.Decode(new(any)) != io.EOF {
			http.Error(w, "invalid request", 400)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		switch q.Op {
		case "state":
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
