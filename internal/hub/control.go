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

type request struct{ Op, Name string }
type response struct {
	Profiles []Profile
	Error    string
	UI       string `json:",omitempty"`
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
	if m.Dashboard {
		if _, err := m.openPanel(); err != nil {
			fmt.Fprintln(os.Stderr, "dashboard unavailable:", err)
		}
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
			_ = conn.SetDeadline(time.Now().Add(55 * time.Second))
			var q request
			if json.NewDecoder(io.LimitReader(conn, 4096)).Decode(&q) != nil {
				return
			}
			child, cancel := context.WithTimeout(ctx, 40*time.Second)
			defer cancel()
			if q.Op == "shutdown" {
				_ = json.NewEncoder(conn).Encode(response{Profiles: []Profile{}})
				cancelServe()
				return
			}
			var reply response
			var callErr error
			if q.Op == "ui" {
				reply.UI, callErr = m.openPanel()
			} else {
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
	reply, err := exchange(ctx, home, op, name)
	if err != nil {
		return nil, err
	}
	if op != "list" && op != "shutdown" && len(reply.Profiles) != 1 {
		return nil, errors.New("invalid daemon response")
	}
	return reply.Profiles, nil
}

func PanelURL(ctx context.Context, home string) (string, error) {
	reply, err := exchange(ctx, home, "ui", "")
	if err != nil {
		return "", err
	}
	if reply.UI == "" {
		return "", errors.New("daemon does not support the dashboard")
	}
	return reply.UI, nil
}

func exchange(ctx context.Context, home, op, name string) (*response, error) {
	dialCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	conn, err := dial(dialCtx, home)
	if err != nil {
		return nil, fmt.Errorf("start bh serve first: %w", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(55 * time.Second))
	if err := json.NewEncoder(conn).Encode(request{op, name}); err != nil {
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
