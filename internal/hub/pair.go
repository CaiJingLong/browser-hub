package hub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Callers hold pairMu. An administrator-supplied value is read-only.
func (m *Manager) pairKey() (string, error) {
	if m.DailyKey != "" {
		return m.DailyKey, nil
	}
	if m.Home == "" {
		return "", nil
	}
	b, err := os.ReadFile(filepath.Join(m.Home, "daily.key"))
	if os.IsNotExist(err) {
		return "", nil
	}
	return string(b), err
}

func (m *Manager) setPair(ctx context.Context, op, key string) ([]Profile, error) {
	m.pairMu.Lock()
	defer m.pairMu.Unlock()
	if m.DailyKey != "" {
		return nil, errors.New("remove BROWSER_HUB_DAILY_KEY from the service environment first")
	}
	path := filepath.Join(m.Home, "daily.key")
	if op == "unpair" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		return []Profile{{Name: "daily", Mode: "unpaired"}}, nil
	}
	if key == "" || len(key) > 512 || strings.ContainsAny(key, "\x00\r\n") {
		return nil, errors.New("invalid extension key")
	}
	if prof := managedProfileForKey(m.Home, key); prof != "" {
		return nil, fmt.Errorf("该扩展属于 Browser Hub 托管实例 %s，不能配对为日常浏览器", prof)
	}
	if strings.HasPrefix(key, "bh:") {
		for _, item := range m.NativeExtensions() {
			if item.StableKey == key && item.ManagedProfile == "" {
				if err := savePrivate(path, []byte(key)); err != nil {
					return nil, err
				}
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
		return nil, errors.New("未检测到对应的 Browser Hub 原生扩展在线，请确认扩展已启用")
	}
	items, err := m.extensions(ctx)
	if err != nil {
		return nil, err
	}
	p, err := dailyRouteAt(m.relayHost(), key, items)
	if err != nil {
		return nil, err
	}
	if err := savePrivate(path, []byte(key)); err != nil {
		return nil, err
	}
	return p, nil
}

func savePrivate(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".pair-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Labels are local display hints. They never select or authorize a route.
type preferences struct {
	Settings
	Labels    map[string]string
	Pinned    string
	Blocklist []string
}

func (m *Manager) preferences() (preferences, error) {
	prefs := preferences{Settings: defaultSettings}
	data, err := os.ReadFile(filepath.Join(m.Home, "browsers.json"))
	if err != nil && !os.IsNotExist(err) {
		return prefs, err
	}
	if err == nil {
		if err := json.Unmarshal(data, &prefs); err != nil {
			return preferences{}, err
		}
	}
	if prefs.Labels == nil {
		prefs.Labels = make(map[string]string)
	}
	if prefs.Blocklist == nil {
		prefs.Blocklist = []string{}
	} else {
		prefs.Blocklist = NormalizeBlocklist(prefs.Blocklist)
	}
	return prefs, nil
}

func (m *Manager) labelBrowser(key, label string, pin bool) error {
	label = strings.TrimSpace(label)
	if key == "" || len(key) > 512 || len([]rune(label)) > 32 || strings.ContainsAny(key+label, "\r\n\x00") {
		return errors.New("invalid browser label or identifier")
	}
	m.prefsMu.Lock()
	defer m.prefsMu.Unlock()
	prefs, err := m.preferences()
	if err != nil {
		return err
	}
	if label == "" {
		delete(prefs.Labels, key)
	} else {
		prefs.Labels[key] = label
	}
	if pin {
		prefs.Pinned = key
	} else if prefs.Pinned == key {
		prefs.Pinned = ""
	}
	return m.savePreferences(prefs)
}

func (m *Manager) savePreferences(prefs preferences) error {
	data, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return err
	}
	return savePrivate(filepath.Join(m.Home, "browsers.json"), data)
}
