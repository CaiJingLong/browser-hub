package hub

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPanel(t *testing.T) {
	m := Manager{Home: t.TempDir()}
	defer m.Close()
	if err := os.MkdirAll(filepath.Join(m.Home, "profiles", "saved"), 0700); err != nil {
		t.Fatal(err)
	}
	const host = "127.0.0.1:32456"
	const origin = "http://" + host
	handler := m.panelHandler(host, "private")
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
	link, err := m.openPanel()
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(link)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Fragment == "" {
		t.Fatal("missing private URL")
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
