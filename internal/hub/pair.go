package hub

import (
	"context"
	"errors"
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
	items, err := Extensions(ctx)
	if err != nil {
		return nil, err
	}
	p, err := dailyRoute(key, items)
	if err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(m.Home, ".pair-")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(key)
	if err = errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return nil, err
	}
	return p, nil
}
