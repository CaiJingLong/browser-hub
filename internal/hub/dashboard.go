package hub

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Settings struct {
	Port           int
	Refresh        int
	StartMode      string
	RelayAutoStart bool
	PlaywriterBin  string
}

var defaultSettings = Settings{Port: 19989, Refresh: 10, StartMode: "headless"}

func validatePlaywriterBin(bin string) error {
	bin = strings.TrimSpace(bin)
	if bin == "" || bin == "managed" {
		return nil
	}
	if len(bin) > 1024 || strings.ContainsAny(bin, "\r\n\x00") || !filepath.IsAbs(bin) {
		return errors.New("Playwriter 路径必须是有效的绝对路径")
	}
	if !isExecutableFile(bin) {
		return errors.New("指定的 Playwriter 可执行文件不存在或不可执行")
	}
	return nil
}

func (s Settings) validate() error {
	if s.Port < 1024 || s.Port > 65535 {
		return errors.New("管理端口应在 1024–65535 之间")
	}
	switch s.Port {
	case 8770, 19987, 19988:
		return errors.New("此端口已预留，请选择其他端口")
	case 1719, 1720, 1723, 2049, 3659, 4045, 5060, 5061, 6000, 6566, 6665, 6666, 6667, 6668, 6669, 6697, 10080:
		return errors.New("浏览器可能会拦截此端口，请选择其他端口")
	}
	switch s.Refresh {
	case 0, 5, 10, 30, 60:
	default:
		return errors.New("请选择有效的刷新间隔")
	}
	if s.StartMode != "headless" && s.StartMode != "headed" {
		return errors.New("请选择有效的启动模式")
	}
	return validatePlaywriterBin(s.PlaywriterBin)
}

type dashboard struct {
	host    string
	server  *http.Server
	mu      sync.Mutex
	token   string
	expires time.Time
}

// currentToken 返回当前有效的会话 token；若尚未生成或已过期则自动签发新 token，确保本机直接打开管理页可用。
func (p *dashboard) currentToken() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.token == "" || !time.Now().Before(p.expires) {
		p.token = rand.Text()
		p.expires = time.Now().Add(8 * time.Hour)
	}
	return p.token
}

func (p *dashboard) link() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.token = rand.Text()
	p.expires = time.Now().Add(8 * time.Hour)
	return "http://" + p.host + "/#" + p.token
}

func (p *dashboard) authorized(header string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.token != "" && time.Now().Before(p.expires) && subtle.ConstantTimeCompare([]byte(header), []byte("Bearer "+p.token)) == 1
}

func (m *Manager) servePanel(ln net.Listener) *dashboard {
	p := &dashboard{host: ln.Addr().String()}
	p.server = &http.Server{Handler: m.panelHandler(p), ReadTimeout: 5 * time.Second, WriteTimeout: 55 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	m.panel = p
	go func() {
		_ = p.server.Serve(ln)
		m.mu.Lock()
		if m.panel == p {
			m.panel = nil
		}
		m.mu.Unlock()
	}()
	return p
}

func bindPanel(port int) (net.Listener, error) {
	host := "127.0.0.1:" + strconv.Itoa(port)
	ln, err := net.Listen("tcp4", host)
	if err != nil {
		return nil, fmt.Errorf("%s 无法监听。%s (%w)", host, listenerOwner(port), err)
	}
	return ln, nil
}

// Reuse the supervisor's listener. Only the private access link rotates.
func (m *Manager) openPanel() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return "", errors.New("daemon stopping")
	}
	if m.panel != nil {
		return m.panel.link(), nil
	}
	m.prefsMu.Lock()
	prefs, err := m.preferences()
	m.prefsMu.Unlock()
	if err != nil {
		return "", err
	}
	if err = prefs.validate(); err != nil {
		return "", err
	}
	ln, err := bindPanel(prefs.Port)
	if err != nil {
		return "", err
	}
	return m.servePanel(ln).link(), nil
}

// Bind before committing. A failed bind or write leaves the old UI usable.
func (m *Manager) updateSettings(current *dashboard, s Settings) (string, error) {
	s.PlaywriterBin = strings.TrimSpace(s.PlaywriterBin)
	if err := s.validate(); err != nil {
		return "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.panel != current {
		return "", errors.New("管理页面已变更，请重新打开 bh ui")
	}
	m.prefsMu.Lock()
	defer m.prefsMu.Unlock()
	prefs, err := m.preferences()
	if err != nil {
		return "", err
	}
	if m.Playwriter != "" {
		// 服务环境变量固定指定时保留原有 PlaywriterBin，不覆盖。
		s.PlaywriterBin = prefs.PlaywriterBin
	}
	prefs.Settings = s
	if current.host == "127.0.0.1:"+strconv.Itoa(s.Port) {
		err = m.savePreferences(prefs)
		if err == nil {
			m.invalidateRelayPackages()
		}
		return "", err
	}
	ln, err := bindPanel(s.Port)
	if err != nil {
		return "", err
	}
	if err = m.savePreferences(prefs); err != nil {
		_ = ln.Close()
		return "", err
	}
	m.invalidateRelayPackages()
	go m.BroadcastBlocklist()
	link := m.servePanel(ln).link()
	current.mu.Lock()
	current.expires = time.Time{}
	current.mu.Unlock()
	// Drain the request carrying the replacement URL before closing its connection.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if current.server.Shutdown(ctx) != nil {
			_ = current.server.Close()
		}
	}()
	return link, nil
}
