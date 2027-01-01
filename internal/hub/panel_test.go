package hub

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPanel(t *testing.T) {
	m := Manager{Home: t.TempDir()}
	defer m.Close()
	if err := os.MkdirAll(filepath.Join(m.Home, "profiles", "saved"), 0700); err != nil {
		t.Fatal(err)
	}
	const host = "127.0.0.1:32456"
	const origin = "http://" + host
	handler := m.panelHandler(&dashboard{host: host, token: "private", expires: time.Now().Add(time.Hour)})
	for _, tc := range []struct {
		host, origin, auth, op string
		status                 int
	}{
		{"invalid.example", origin, "private", "state", 403},
		{host, "http://invalid.example", "private", "state", 403},
		{host, origin, "wrong", "state", 403},
		{host, origin, "private", "shutdown", 400},
		{host, origin, "private", "ui", 400},
		{host, origin, "private", "stop", 409},
		{host, origin, "private", "state", 200},
	} {
		r := httptest.NewRequest("POST", origin+"/api", strings.NewReader(`{"Op":"`+tc.op+`","Name":"daily"}`))
		r.Host = tc.host
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+tc.auth)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("%s: got %d, want %d", tc.op, w.Code, tc.status)
		}
		if w.Code == 200 {
			var s panelState
			if json.Unmarshal(w.Body.Bytes(), &s) != nil || len(s.Profiles) != 1 || s.Profiles[0].Mode != "stopped" || s.Daily != nil {
				t.Fatal("unexpected state")
			}
			for _, e := range s.Candidates {
				if e.ExtensionID != "" {
					t.Fatal("unexpected connection ID")
				}
			}
		}
	}
	for _, asset := range []string{"/", "/app.css", "/app.js"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", origin+asset, nil))
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || w.Body.Len() == 0 {
			t.Fatal(asset)
		}
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	m.servePanel(ln)
	link, err := m.openPanel()
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(link)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Fragment == "" {
		t.Fatal("missing private URL")
	}
	if defaultSettings.Port != 19989 {
		t.Fatal("unexpected default port")
	}
	next, err := m.openPanel()
	if err != nil || !strings.HasPrefix(next, "http://"+u.Host+"/#") || next == link {
		t.Fatal("failed to reuse listener or rotate token")
	}
	blocked, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer blocked.Close()
	settings := Settings{Port: blocked.Addr().(*net.TCPAddr).Port, Refresh: 30, StartMode: "headed"}
	if _, err = m.updateSettings(m.panel, settings); err == nil {
		t.Fatal("accepted occupied port")
	}
	if p, err := m.preferences(); err != nil || p.Settings != defaultSettings {
		t.Fatal("changed preferences on failure")
	}
	if err = blocked.Close(); err != nil {
		t.Fatal(err)
	}
	redirect, err := m.updateSettings(m.panel, settings)
	if err != nil || !strings.HasPrefix(redirect, "http://"+blocked.Addr().String()+"/#") {
		t.Fatal("missing redirect", err)
	}
	if r, err := http.Get(strings.Split(redirect, "#")[0]); err != nil {
		t.Fatal(err)
	} else {
		r.Body.Close()
	}
	if err = m.labelBrowser("test-key", "Test browser", true); err != nil {
		t.Fatal(err)
	}
	if p, err := m.preferences(); err != nil || p.Settings != settings || p.Pinned != "test-key" || p.Labels["test-key"] != "Test browser" {
		t.Fatal("saved preferences lost")
	}
	for _, port := range []int{0, 80, 8770, 19988, 65536, 6000} {
		settings.Port = port
		if settings.validate() == nil {
			t.Fatal("accepted", port)
		}
	}
}

func TestSavedPair(t *testing.T) {
	m := Manager{Home: t.TempDir()}
	if err := os.WriteFile(filepath.Join(m.Home, "daily.key"), []byte("saved"), 0600); err != nil {
		t.Fatal(err)
	}
	if key, err := m.pairKey(); err != nil || key != "saved" {
		t.Fatal("failed to restore")
	}
	m.DailyKey = "fixed"
	if _, err := m.Do(t.Context(), "unpair", ""); err == nil {
		t.Fatal("overrode environment")
	}
	m.DailyKey = ""
	if _, err := m.Do(t.Context(), "unpair", ""); err != nil {
		t.Fatal(err)
	}
	if key, err := m.pairKey(); err != nil || key != "" {
		t.Fatal("failed to unpair")
	}
}
