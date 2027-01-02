package hub

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

const nativeExtRelayAddr = "127.0.0.1:19987"

// NativeExtension 描述已连接到 Browser Hub 内置中继的一处浏览器扩展实例。
type NativeExtension struct {
	ConnID         string `json:"connId,omitempty"`
	StableKey      string `json:"stableKey"`
	Browser        string `json:"browser"`
	Version        string `json:"version,omitempty"`
	TotalTabs      int    `json:"totalTabs"`
	AllowedTabs    int    `json:"allowedTabs"`
	BlockedTabs    int    `json:"blockedTabs"`
	ManagedProfile string `json:"managedProfile,omitempty"`
}

type extMsg struct {
	ID        int64           `json:"id,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     string          `json:"error,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
}

type cdpReq struct {
	ID        int64           `json:"id"`
	Method    string          `json:"method"`
	Params    json.RawMessage `json:"params,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
}

type cdpResp struct {
	ID        int64           `json:"id"`
	SessionID string          `json:"sessionId,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *cdpError       `json:"error,omitempty"`
}

type cdpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type cdpEvent struct {
	Method    string          `json:"method"`
	Params    json.RawMessage `json:"params,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
}

type extConn struct {
	id          string
	stableKey   string
	browser     string
	version     string
	ws          *websocket.Conn
	writeMu     sync.Mutex
	mu          sync.Mutex
	totalTabs   int
	allowedTabs int
	blockedTabs int
	pending     map[int64]chan extMsg
	nextID      atomic.Int64
	clients     map[*cdpClient]struct{}
	closed      bool
}

type cdpClient struct {
	ws      *websocket.Conn
	writeMu sync.Mutex
	ext     *extConn
	qMu     sync.Mutex
	queues  map[string]chan cdpReq
	closed  bool
	wg      sync.WaitGroup
}

// dispatch 按 sessionId 严格串行派发 CDP 命令（保证同一标签页内 Page.getFrameTree -> Runtime.enable 等顺序绝不乱序），
// 同时不同 sessionId 之间仍可并发执行，避免单个标签页阻塞其他标签页。
func (c *cdpClient) dispatch(r *extRelay, q cdpReq) {
	c.qMu.Lock()
	if c.closed {
		c.qMu.Unlock()
		return
	}
	if c.queues == nil {
		c.queues = map[string]chan cdpReq{}
	}
	ch := c.queues[q.SessionID]
	if ch == nil {
		ch = make(chan cdpReq, 128)
		c.queues[q.SessionID] = ch
		c.wg.Add(1)
		go func(queue <-chan cdpReq) {
			defer c.wg.Done()
			for req := range queue {
				r.handleCDPCommand(c, c.ext, req)
			}
		}(ch)
	}
	c.qMu.Unlock()
	ch <- q
}

func (c *cdpClient) closeQueues() {
	c.qMu.Lock()
	if c.closed {
		c.qMu.Unlock()
		return
	}
	c.closed = true
	for k, ch := range c.queues {
		close(ch)
		delete(c.queues, k)
	}
	c.qMu.Unlock()
	c.wg.Wait()
}

func (c *cdpClient) sendJSON(v any) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = c.ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return c.ws.WriteJSON(v)
}

func (e *extConn) sendJSON(v any) error {
	e.writeMu.Lock()
	defer e.writeMu.Unlock()
	_ = e.ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return e.ws.WriteJSON(v)
}

func (e *extConn) call(ctx context.Context, method string, sessionID string, params any) (json.RawMessage, error) {
	var rawParams json.RawMessage
	if params != nil {
		if b, ok := params.(json.RawMessage); ok {
			rawParams = b
		} else {
			b, err := json.Marshal(params)
			if err != nil {
				return nil, err
			}
			rawParams = b
		}
	}
	id := e.nextID.Add(1)
	ch := make(chan extMsg, 1)
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return nil, errors.New("extension disconnected")
	}
	e.pending[id] = ch
	e.mu.Unlock()

	defer func() {
		e.mu.Lock()
		delete(e.pending, id)
		e.mu.Unlock()
	}()

	if err := e.sendJSON(extMsg{ID: id, Method: method, SessionID: sessionID, Params: rawParams}); err != nil {
		return nil, err
	}
	select {
	case resp, ok := <-ch:
		if !ok {
			return nil, errors.New("extension disconnected")
		}
		if resp.Error != "" {
			return nil, errors.New(resp.Error)
		}
		if len(resp.Result) == 0 {
			return json.RawMessage(`{}`), nil
		}
		return resp.Result, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (e *extConn) addClient(c *cdpClient) int {
	e.mu.Lock()
	e.clients[c] = struct{}{}
	n := len(e.clients)
	e.mu.Unlock()
	return n
}

func (e *extConn) removeClient(c *cdpClient) int {
	e.mu.Lock()
	delete(e.clients, c)
	n := len(e.clients)
	e.mu.Unlock()
	return n
}

func (e *extConn) broadcastEvent(ev cdpEvent) {
	e.mu.Lock()
	clients := make([]*cdpClient, 0, len(e.clients))
	for c := range e.clients {
		clients = append(clients, c)
	}
	e.mu.Unlock()
	for _, c := range clients {
		_ = c.sendJSON(ev)
	}
}

func (e *extConn) closeAll() {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.closed = true
	for id, ch := range e.pending {
		close(ch)
		delete(e.pending, id)
	}
	clients := make([]*cdpClient, 0, len(e.clients))
	for c := range e.clients {
		clients = append(clients, c)
	}
	e.clients = map[*cdpClient]struct{}{}
	e.mu.Unlock()
	for _, c := range clients {
		_ = c.ws.Close()
	}
	_ = e.ws.Close()
}

// extRelay 是内置在 bh serve 中的原生扩展 WebSocket / CDP 中继。
type extRelay struct {
	mgr    *Manager
	host   string
	server *http.Server
	mu     sync.RWMutex
	conns  map[string]*extConn // key: stableKey
}

func (m *Manager) startExtRelay() error {
	addr := m.extRelayAddr
	if addr == "" {
		addr = nativeExtRelayAddr
	}
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		return fmt.Errorf("native extension relay %s: %w", addr, err)
	}
	r := &extRelay{
		mgr:   m,
		host:  ln.Addr().String(),
		conns: map[string]*extConn{},
	}
	r.server = &http.Server{
		Handler:        r.handler(),
		ReadTimeout:    15 * time.Second,
		WriteTimeout:   0, // WebSocket 长连接不设 WriteTimeout
		IdleTimeout:    60 * time.Second,
		MaxHeaderBytes: 16 << 10,
	}
	m.extMu.Lock()
	m.extRelay = r
	m.extMu.Unlock()
	go func() {
		_ = r.server.Serve(ln)
	}()
	return nil
}

func (m *Manager) stopExtRelay() {
	m.extMu.Lock()
	r := m.extRelay
	m.extRelay = nil
	m.extMu.Unlock()
	if r == nil {
		return
	}
	r.mu.Lock()
	conns := make([]*extConn, 0, len(r.conns))
	for _, c := range r.conns {
		conns = append(conns, c)
	}
	r.conns = map[string]*extConn{}
	r.mu.Unlock()
	for _, c := range conns {
		c.closeAll()
	}
	_ = r.server.Close()
}

func (m *Manager) extRelayHost() string {
	m.extMu.RLock()
	defer m.extMu.RUnlock()
	if m.extRelay != nil {
		return m.extRelay.host
	}
	if m.extRelayAddr != "" {
		return m.extRelayAddr
	}
	return nativeExtRelayAddr
}

// NativeExtensions 返回当前已连接到内置中继的原生扩展列表，并自动标注属于托管实例的扩展。
func (m *Manager) NativeExtensions() []NativeExtension {
	m.extMu.RLock()
	r := m.extRelay
	m.extMu.RUnlock()
	if r == nil {
		return nil
	}
	managedIDs := managedProfileInstallIDs(m.Home)
	r.mu.RLock()
	out := make([]NativeExtension, 0, len(r.conns))
	for _, c := range r.conns {
		c.mu.Lock()
		item := NativeExtension{
			ConnID:         c.id,
			StableKey:      c.stableKey,
			Browser:        c.browser,
			Version:        c.version,
			TotalTabs:      c.totalTabs,
			AllowedTabs:    c.allowedTabs,
			BlockedTabs:    c.blockedTabs,
			ManagedProfile: managedProfileForKeyMap(managedIDs, c.stableKey),
		}
		c.mu.Unlock()
		out = append(out, item)
	}
	r.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].StableKey < out[j].StableKey })
	return out
}

// BroadcastBlocklist 将最新的黑名单规则与管理页端口实时推送到所有已连接的原生扩展。
func (m *Manager) BroadcastBlocklist() {
	m.extMu.RLock()
	r := m.extRelay
	m.extMu.RUnlock()
	if r == nil {
		return
	}
	m.prefsMu.Lock()
	prefs, err := m.preferences()
	m.prefsMu.Unlock()
	if err != nil {
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"rules":     NormalizeBlocklist(prefs.Blocklist),
		"panelPort": prefs.Port,
	})
	r.mu.RLock()
	conns := make([]*extConn, 0, len(r.conns))
	for _, c := range r.conns {
		conns = append(conns, c)
	}
	r.mu.RUnlock()
	for _, c := range conns {
		_ = c.sendJSON(extMsg{Method: "blocklist", Params: payload})
	}
}

func (r *extRelay) handler() http.Handler {
	upgrader := websocket.Upgrader{
		ReadBufferSize:  64 * 1024,
		WriteBufferSize: 64 * 1024,
		CheckOrigin: func(req *http.Request) bool {
			origin := req.Header.Get("Origin")
			if req.URL.Path == "/extension" {
				return strings.HasPrefix(origin, "chrome-extension://") || strings.HasPrefix(origin, "extension://")
			}
			// CDP 客户端（Node/Playwright/Go）不发 Origin；阻止网页跨站直连 /cdp
			return origin == "" || strings.HasPrefix(origin, "chrome-extension://")
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		// 仅接受本机回环连接
		host, _, _ := net.SplitHostPort(req.RemoteAddr)
		if host != "127.0.0.1" && host != "::1" {
			http.Error(w, "loopback only", 403)
			return
		}
		switch req.URL.Path {
		case "/status":
			w.Header().Set("Content-Type", "application/json")
			items := r.mgr.NativeExtensions()
			for i := range items {
				items[i].ConnID = ""
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"online":     true,
				"extensions": items,
			})
		case "/json/version":
			w.Header().Set("Content-Type", "application/json")
			key := req.URL.Query().Get("key")
			wsURL := "ws://" + r.host + "/cdp"
			if key != "" {
				wsURL += "?key=" + url.QueryEscape(key)
			}
			_ = json.NewEncoder(w).Encode(map[string]string{
				"Browser":              "BrowserHub/NativeExtension",
				"Protocol-Version":     "1.3",
				"webSocketDebuggerUrl": wsURL,
			})
		case "/extension":
			r.serveExtension(w, req, &upgrader)
		case "/cdp":
			r.serveCDP(w, req, &upgrader)
		default:
			http.NotFound(w, req)
		}
	})
}

func (r *extRelay) serveExtension(w http.ResponseWriter, req *http.Request, upgrader *websocket.Upgrader) {
	q := req.URL.Query()
	browser := strings.TrimSpace(q.Get("browser"))
	if browser == "" {
		browser = "Chromium"
	}
	installID := strings.TrimSpace(q.Get("installId"))
	if installID == "" || len(installID) > 64 || strings.ContainsAny(installID, " \r\n:/\\") {
		http.Error(w, "invalid installId", 400)
		return
	}
	extVersion := strings.TrimSpace(q.Get("version"))
	stableKey := "bh:" + browser + ":" + installID

	ws, err := upgrader.Upgrade(w, req, nil)
	if err != nil {
		return
	}
	conn := &extConn{
		id:        "bh_" + rand.Text()[:12],
		stableKey: stableKey,
		browser:   browser,
		version:   extVersion,
		ws:        ws,
		pending:   map[int64]chan extMsg{},
		clients:   map[*cdpClient]struct{}{},
	}

	r.mu.Lock()
	old := r.conns[stableKey]
	r.conns[stableKey] = conn
	r.mu.Unlock()
	if old != nil && old != conn {
		old.closeAll()
	}
	r.mgr.logf("native-ext connected key=%s browser=%s version=%s", stableKey, browser, extVersion)

	// 立即下发当前黑名单与管理页端口
	r.mgr.prefsMu.Lock()
	prefs, _ := r.mgr.preferences()
	r.mgr.prefsMu.Unlock()
	initPayload, _ := json.Marshal(map[string]any{
		"rules":     NormalizeBlocklist(prefs.Blocklist),
		"panelPort": prefs.Port,
		"stableKey": stableKey,
	})
	_ = conn.sendJSON(extMsg{Method: "blocklist", Params: initPayload})

	defer func() {
		r.mu.Lock()
		if r.conns[stableKey] == conn {
			delete(r.conns, stableKey)
		}
		r.mu.Unlock()
		conn.closeAll()
		r.mgr.logf("native-ext disconnected key=%s", stableKey)
	}()

	for {
		var msg extMsg
		if err := ws.ReadJSON(&msg); err != nil {
			return
		}
		if msg.ID != 0 && msg.Method == "" {
			conn.mu.Lock()
			ch := conn.pending[msg.ID]
			conn.mu.Unlock()
			if ch != nil {
				select {
				case ch <- msg:
				default:
				}
			}
			continue
		}
		switch msg.Method {
		case "ping":
			_ = conn.sendJSON(extMsg{Method: "pong"})
		case "stats":
			var st struct {
				TotalTabs   int `json:"totalTabs"`
				AllowedTabs int `json:"allowedTabs"`
				BlockedTabs int `json:"blockedTabs"`
			}
			if json.Unmarshal(msg.Params, &st) == nil {
				conn.mu.Lock()
				conn.totalTabs = st.TotalTabs
				conn.allowedTabs = st.AllowedTabs
				conn.blockedTabs = st.BlockedTabs
				conn.mu.Unlock()
			}
		case "blocklistAdd":
			var p struct {
				Rule string `json:"rule"`
			}
			if json.Unmarshal(msg.Params, &p) == nil {
				_, _ = r.mgr.AddBlockRule(p.Rule)
			}
		case "blocklistRemove":
			var p struct {
				Rule string `json:"rule"`
			}
			if json.Unmarshal(msg.Params, &p) == nil {
				_, _ = r.mgr.RemoveBlockRule(p.Rule)
			}
		case "cdpEvent":
			var ev struct {
				Method    string          `json:"method"`
				Params    json.RawMessage `json:"params"`
				SessionID string          `json:"sessionId"`
			}
			if json.Unmarshal(msg.Params, &ev) == nil && ev.Method != "" {
				conn.broadcastEvent(cdpEvent{
					Method:    ev.Method,
					Params:    ev.Params,
					SessionID: ev.SessionID,
				})
			}
		}
	}
}

func (r *extRelay) findExt(key string) *extConn {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if key != "" {
		return r.conns[key]
	}
	// 未指定 key 时，仅在存在唯一非托管扩展时匹配
	managedIDs := managedProfileInstallIDs(r.mgr.Home)
	var found *extConn
	for _, c := range r.conns {
		if managedProfileForKeyMap(managedIDs, c.stableKey) != "" {
			continue
		}
		if found != nil {
			return nil
		}
		found = c
	}
	return found
}

func (r *extRelay) serveCDP(w http.ResponseWriter, req *http.Request, upgrader *websocket.Upgrader) {
	key := req.URL.Query().Get("key")
	ext := r.findExt(key)
	if ext == nil {
		http.Error(w, "Browser Hub native extension is offline", 404)
		return
	}
	ws, err := upgrader.Upgrade(w, req, nil)
	if err != nil {
		return
	}
	client := &cdpClient{ws: ws, ext: ext}
	n := ext.addClient(client)
	r.mgr.logf("cdp-client connected key=%s clients=%d", ext.stableKey, n)
	defer func() {
		client.closeQueues()
		remaining := ext.removeClient(client)
		_ = ws.Close()
		r.mgr.logf("cdp-client disconnected key=%s remaining=%d", ext.stableKey, remaining)
		// 最后一个 CDP 客户端断开时通知扩展按需卸载 debugger，彻底消除浏览器常驻黄色调试条。
		if remaining == 0 {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if _, err := ext.call(ctx, "clientIdle", "", nil); err != nil {
				r.mgr.logf("cdp-client idle detach failed key=%s err=%v", ext.stableKey, err)
			}
			cancel()
		}
	}()

	for {
		var q cdpReq
		if err := ws.ReadJSON(&q); err != nil {
			return
		}
		client.dispatch(r, q)
	}
}

func (r *extRelay) handleCDPCommand(client *cdpClient, ext *extConn, q cdpReq) {
	sendResult := func(res any) {
		b, _ := json.Marshal(res)
		_ = client.sendJSON(cdpResp{ID: q.ID, SessionID: q.SessionID, Result: b})
	}
	sendRaw := func(raw json.RawMessage) {
		_ = client.sendJSON(cdpResp{ID: q.ID, SessionID: q.SessionID, Result: raw})
	}
	sendErr := func(msg string) {
		_ = client.sendJSON(cdpResp{ID: q.ID, SessionID: q.SessionID, Error: &cdpError{Code: -32000, Message: msg}})
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// 顶层浏览器级命令（无 sessionId）
	if q.SessionID == "" {
		switch q.Method {
		case "Browser.getVersion":
			sendResult(map[string]string{
				"protocolVersion": "1.3",
				"product":         "Chrome/132.0.0.0",
				"revision":        "@browser-hub-native",
				"userAgent":       "Mozilla/5.0 BrowserHub-NativeExtension",
				"jsVersion":       "13.2",
			})
			return
		case "Browser.getBrowserContexts":
			sendResult(map[string]any{"browserContextIds": []string{}})
			return
		case "Browser.close":
			// 仅断开 CDP 客户端，绝不关闭用户日常浏览器。
			sendResult(map[string]any{})
			return
		case "Target.setDiscoverTargets":
			sendResult(map[string]any{})
			return
		case "Target.setAutoAttach":
			var p struct {
				AutoAttach bool `json:"autoAttach"`
			}
			_ = json.Unmarshal(q.Params, &p)
			if !p.AutoAttach {
				sendResult(map[string]any{})
				return
			}
			raw, err := ext.call(ctx, "attachAll", "", nil)
			if err != nil {
				sendErr(err.Error())
				return
			}
			var attached struct {
				Targets []struct {
					SessionID  string          `json:"sessionId"`
					TargetInfo json.RawMessage `json:"targetInfo"`
				} `json:"targets"`
			}
			if json.Unmarshal(raw, &attached) == nil {
				for _, t := range attached.Targets {
					evParams, _ := json.Marshal(map[string]any{
						"sessionId":          t.SessionID,
						"targetInfo":         t.TargetInfo,
						"waitingForDebugger": false,
					})
					_ = client.sendJSON(cdpEvent{Method: "Target.attachedToTarget", Params: evParams})
				}
			}
			sendResult(map[string]any{})
			return
		case "Target.getTargets":
			raw, err := ext.call(ctx, "getTargets", "", nil)
			if err != nil {
				sendErr(err.Error())
				return
			}
			sendRaw(raw)
			return
		case "Target.createTarget":
			var p struct {
				URL string `json:"url"`
			}
			_ = json.Unmarshal(q.Params, &p)
			r.mgr.prefsMu.Lock()
			prefs, _ := r.mgr.preferences()
			r.mgr.prefsMu.Unlock()
			if IsURLBlocked(p.URL, prefs.Blocklist, prefs.Port) {
				sendErr("目标地址已被 Browser Hub 黑名单屏蔽")
				return
			}
			raw, err := ext.call(ctx, "createTarget", "", q.Params)
			if err != nil {
				sendErr(err.Error())
				return
			}
			var created struct {
				TargetID   string          `json:"targetId"`
				SessionID  string          `json:"sessionId"`
				TargetInfo json.RawMessage `json:"targetInfo"`
			}
			if json.Unmarshal(raw, &created) == nil && created.SessionID != "" {
				evParams, _ := json.Marshal(map[string]any{
					"sessionId":          created.SessionID,
					"targetInfo":         created.TargetInfo,
					"waitingForDebugger": false,
				})
				_ = client.sendJSON(cdpEvent{Method: "Target.attachedToTarget", Params: evParams})
				sendResult(map[string]string{"targetId": created.TargetID})
				return
			}
			sendRaw(raw)
			return
		case "Target.closeTarget":
			raw, err := ext.call(ctx, "closeTarget", "", q.Params)
			if err != nil {
				sendErr(err.Error())
				return
			}
			sendRaw(raw)
			return
		case "Target.activateTarget":
			raw, err := ext.call(ctx, "activateTarget", "", q.Params)
			if err != nil {
				sendErr(err.Error())
				return
			}
			sendRaw(raw)
			return
		}
	}

	// 会话级导航黑名单校验（拦截 Page.navigate 跳转到黑名单地址）
	if q.Method == "Page.navigate" {
		var p struct {
			URL string `json:"url"`
		}
		if json.Unmarshal(q.Params, &p) == nil {
			r.mgr.prefsMu.Lock()
			prefs, _ := r.mgr.preferences()
			r.mgr.prefsMu.Unlock()
			if IsURLBlocked(p.URL, prefs.Blocklist, prefs.Port) {
				sendErr("目标地址已被 Browser Hub 黑名单屏蔽")
				return
			}
		}
	}

	// 透传到扩展的 chrome.debugger.sendCommand
	payload, _ := json.Marshal(map[string]any{
		"method": q.Method,
		"params": q.Params,
	})
	raw, err := ext.call(ctx, "cdpCommand", q.SessionID, json.RawMessage(payload))
	if err != nil {
		r.mgr.logf("cdp-command error key=%s session=%s method=%s err=%v", ext.stableKey, q.SessionID, q.Method, err)
		sendErr(err.Error())
		return
	}
	sendRaw(raw)
}

// AddBlockRule 添加一条黑名单规则并实时同步到所有原生扩展。
func (m *Manager) AddBlockRule(rule string) ([]string, error) {
	norm := NormalizeBlockRule(rule)
	if norm == "" {
		return nil, errors.New("黑名单规则无效，请输入域名（如 bank.example.com）或 http(s):// URL 前缀")
	}
	m.prefsMu.Lock()
	prefs, err := m.preferences()
	if err != nil {
		m.prefsMu.Unlock()
		return nil, err
	}
	prefs.Blocklist = sortUniqueStrings(append(prefs.Blocklist, norm))
	err = m.savePreferences(prefs)
	m.prefsMu.Unlock()
	if err != nil {
		return nil, err
	}
	m.BroadcastBlocklist()
	return prefs.Blocklist, nil
}

// RemoveBlockRule 移除一条黑名单规则并实时同步到所有原生扩展。
func (m *Manager) RemoveBlockRule(rule string) ([]string, error) {
	norm := NormalizeBlockRule(rule)
	if norm == "" {
		return nil, errors.New("黑名单规则不能为空")
	}
	m.prefsMu.Lock()
	prefs, err := m.preferences()
	if err != nil {
		m.prefsMu.Unlock()
		return nil, err
	}
	next := make([]string, 0, len(prefs.Blocklist))
	for _, item := range prefs.Blocklist {
		if NormalizeBlockRule(item) != norm {
			next = append(next, item)
		}
	}
	prefs.Blocklist = sortUniqueStrings(next)
	err = m.savePreferences(prefs)
	m.prefsMu.Unlock()
	if err != nil {
		return nil, err
	}
	m.BroadcastBlocklist()
	return prefs.Blocklist, nil
}
