package hub

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestBlocklistMatching(t *testing.T) {
	rules := NormalizeBlocklist([]string{"*.Bank.Example.com/", "https://mail.corp.local/inbox", "bank.example.com", "invalid rule with space"})
	if len(rules) != 2 {
		t.Fatalf("unexpected normalized rules: %v", rules)
	}
	// 内置保护：浏览器内部页与管理页本身始终屏蔽，about:blank 允许新建页
	for _, blocked := range []string{
		"edge://extensions",
		"chrome://settings",
		"chrome-extension://abcdef/popup.html",
		"http://127.0.0.1:19990/",
		"http://localhost:19990/api",
		"https://bank.example.com/login",
		"https://sub.bank.example.com/transfer",
		"https://mail.corp.local/inbox/123",
	} {
		if !IsURLBlocked(blocked, rules, 19990) {
			t.Fatalf("expected %q to be blocked", blocked)
		}
	}
	for _, allowed := range []string{
		"",
		"about:blank",
		"https://github.com/CaiJingLong/browser-hub",
		"https://notbank.example.com/",
		"https://mail.corp.local/calendar",
		"http://127.0.0.1:3000/",
	} {
		if IsURLBlocked(allowed, rules, 19990) {
			t.Fatalf("expected %q to be allowed", allowed)
		}
	}
}

func TestManagedProfileAutoExcludedFromDaily(t *testing.T) {
	home := t.TempDir()
	extDir := filepath.Join(home, "profiles", "agent", "Default", "Local Extension Settings", "jfeammnjpkecdekppnclgkkffahnhfhe")
	if err := os.MkdirAll(extDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(extDir, "000005.ldb"), []byte("playwriterInstallId\"h9o1uw2q8fet\""), 0600); err != nil {
		t.Fatal(err)
	}
	if prof := managedProfileForKey(home, "install:Edge:h9o1uw2q8fet"); prof != "agent" {
		t.Fatalf("expected agent, got %q", prof)
	}
	if prof := managedProfileForKey(home, "install:Edge:zx7amzzkrhaj"); prof != "" {
		t.Fatalf("expected empty for daily browser, got %q", prof)
	}
	m := Manager{Home: home}
	if _, err := m.Do(t.Context(), "pair", "install:Edge:h9o1uw2q8fet"); err == nil {
		t.Fatal("expected pairing managed profile to be rejected")
	}
	// 即便历史 daily.key 已误指向托管实例，daily 路由也必须拦截
	if err := os.WriteFile(filepath.Join(home, "daily.key"), []byte("install:Edge:h9o1uw2q8fet"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Do(t.Context(), "status", "daily"); err == nil || !strings.Contains(err.Error(), "agent") {
		t.Fatalf("expected daily status to reject managed profile conflict, got %v", err)
	}
}

func TestNativeExtRelayEndToEnd(t *testing.T) {
	home := t.TempDir()
	m := Manager{Home: home, extRelayAddr: "127.0.0.1:0"}
	if err := m.startExtRelay(); err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	host := m.extRelayHost()

	// 1. 校验非扩展 Origin 访问 /extension 被拒绝
	_, resp, err := websocket.DefaultDialer.Dial("ws://"+host+"/extension?browser=Edge&installId=dailyabc123&version=0.1.0", http.Header{"Origin": {"https://evil.example"}})
	if err == nil || resp == nil || resp.StatusCode != 403 {
		t.Fatalf("expected 403 for non-extension origin, got err=%v resp=%v", err, resp)
	}

	// 2. 模拟 MV3 扩展连接内置中继
	extWS, _, err := websocket.DefaultDialer.Dial("ws://"+host+"/extension?browser=Edge&installId=dailyabc123&version=0.1.0", http.Header{"Origin": {"chrome-extension://testext"}})
	if err != nil {
		t.Fatal(err)
	}
	defer extWS.Close()

	// 读取初始下发的黑名单消息
	var initMsg extMsg
	_ = extWS.SetReadDeadline(time.Now().Add(3 * time.Second))
	if err := extWS.ReadJSON(&initMsg); err != nil || initMsg.Method != "blocklist" {
		t.Fatalf("expected initial blocklist push, got %+v %v", initMsg, err)
	}
	_ = extWS.SetReadDeadline(time.Time{})

	idleCh := make(chan struct{}, 1)
	blockUpdates := make(chan []string, 4)
	go func() {
		for {
			var msg extMsg
			if err := extWS.ReadJSON(&msg); err != nil {
				return
			}
			switch msg.Method {
			case "blocklist":
				var p struct {
					Rules []string `json:"rules"`
				}
				if json.Unmarshal(msg.Params, &p) == nil {
					blockUpdates <- p.Rules
				}
			case "attachAll":
				_ = extWS.WriteJSON(extMsg{
					ID:     msg.ID,
					Result: json.RawMessage(`{"targets":[{"sessionId":"bh-sess-1","targetInfo":{"targetId":"t1","type":"page","title":"Demo","url":"https://example.com/","attached":true}}]}`),
				})
			case "createTarget":
				_ = extWS.WriteJSON(extMsg{
					ID:     msg.ID,
					Result: json.RawMessage(`{"targetId":"t2","sessionId":"bh-sess-2","targetInfo":{"targetId":"t2","type":"page","title":"","url":"https://example.org/","attached":true}}`),
				})
			case "cdpCommand":
				_ = extWS.WriteJSON(extMsg{
					ID:     msg.ID,
					Result: json.RawMessage(`{"frameId":"f1"}`),
				})
			case "clientIdle":
				_ = extWS.WriteJSON(extMsg{ID: msg.ID, Result: json.RawMessage(`{"detached":true}`)})
				select {
				case idleCh <- struct{}{}:
				default:
				}
			}
		}
	}()

	// 3. 配对原生扩展并获取 daily CDP 地址
	paired, err := m.Do(t.Context(), "pair", "bh:Edge:dailyabc123")
	if err != nil || len(paired) != 1 || paired[0].Mode != "native" || !strings.HasPrefix(paired[0].WS, "ws://"+host+"/cdp?") {
		t.Fatalf("native pair failed: %+v %v", paired, err)
	}

	// 4. 添加黑名单规则应持久化并推送到扩展
	rules, err := m.AddBlockRule("secret.bank.com")
	if err != nil || len(rules) != 1 || rules[0] != "secret.bank.com" {
		t.Fatalf("AddBlockRule failed: %v %v", rules, err)
	}
	select {
	case got := <-blockUpdates:
		if len(got) != 1 || got[0] != "secret.bank.com" {
			t.Fatalf("unexpected broadcasted rules: %v", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for blocklist broadcast")
	}

	// 5. 模拟 Playwright CDP 客户端连接并验证黑名单拦截与正常转发
	cdpWS, _, err := websocket.DefaultDialer.Dial(paired[0].WS, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = cdpWS.SetReadDeadline(time.Now().Add(5 * time.Second))

	// Browser.getVersion
	if err := cdpWS.WriteJSON(cdpReq{ID: 1, Method: "Browser.getVersion"}); err != nil {
		t.Fatal(err)
	}
	var r1 cdpResp
	if err := cdpWS.ReadJSON(&r1); err != nil || r1.ID != 1 || r1.Error != nil {
		t.Fatalf("Browser.getVersion failed: %+v %v", r1, err)
	}

	// Target.setAutoAttach 应先推 Target.attachedToTarget 再返回响应
	if err := cdpWS.WriteJSON(cdpReq{ID: 2, Method: "Target.setAutoAttach", Params: json.RawMessage(`{"autoAttach":true}`)}); err != nil {
		t.Fatal(err)
	}
	var ev map[string]any
	if err := cdpWS.ReadJSON(&ev); err != nil || ev["method"] != "Target.attachedToTarget" {
		t.Fatalf("expected Target.attachedToTarget event, got %+v %v", ev, err)
	}
	var r2 cdpResp
	if err := cdpWS.ReadJSON(&r2); err != nil || r2.ID != 2 || r2.Error != nil {
		t.Fatalf("Target.setAutoAttach response failed: %+v %v", r2, err)
	}

	// 黑名单地址应被 Target.createTarget 直接拒绝
	if err := cdpWS.WriteJSON(cdpReq{ID: 3, Method: "Target.createTarget", Params: json.RawMessage(`{"url":"https://sub.secret.bank.com/pay"}`)}); err != nil {
		t.Fatal(err)
	}
	var r3 cdpResp
	if err := cdpWS.ReadJSON(&r3); err != nil || r3.ID != 3 || r3.Error == nil {
		t.Fatalf("expected blocklist error for createTarget, got %+v %v", r3, err)
	}

	// 允许地址应成功创建并返回事件 + targetId
	if err := cdpWS.WriteJSON(cdpReq{ID: 4, Method: "Target.createTarget", Params: json.RawMessage(`{"url":"https://example.org/"}`)}); err != nil {
		t.Fatal(err)
	}
	var ev4 map[string]any
	if err := cdpWS.ReadJSON(&ev4); err != nil || ev4["method"] != "Target.attachedToTarget" {
		t.Fatalf("expected Target.attachedToTarget on createTarget, got %+v %v", ev4, err)
	}
	var r4 cdpResp
	if err := cdpWS.ReadJSON(&r4); err != nil || r4.ID != 4 || r4.Error != nil {
		t.Fatalf("createTarget failed: %+v %v", r4, err)
	}

	// Page.navigate 跳转到黑名单域名应被拦截
	if err := cdpWS.WriteJSON(cdpReq{ID: 5, SessionID: "bh-sess-1", Method: "Page.navigate", Params: json.RawMessage(`{"url":"https://secret.bank.com/"}`)}); err != nil {
		t.Fatal(err)
	}
	var r5 cdpResp
	if err := cdpWS.ReadJSON(&r5); err != nil || r5.ID != 5 || r5.Error == nil {
		t.Fatalf("expected blocklist error for Page.navigate, got %+v %v", r5, err)
	}

	// 断开最后一个 CDP 客户端后，应自动通知扩展执行 clientIdle 卸载 debugger
	_ = cdpWS.Close()
	select {
	case <-idleCh:
	case <-time.After(3 * time.Second):
		t.Fatal("expected clientIdle notification after last CDP client disconnected")
	}

	// 验证服务端落盘日志已生成且包含连接记录
	logBytes, err := os.ReadFile(filepath.Join(home, "hub.log"))
	if err != nil || !strings.Contains(string(logBytes), "native-ext connected") || !strings.Contains(string(logBytes), "cdp-client connected") {
		t.Fatalf("expected hub.log entries, got err=%v content=%q", err, string(logBytes))
	}
}

func TestNativeExtRelayStrictPerSessionFIFO(t *testing.T) {
	home := t.TempDir()
	m := Manager{Home: home, extRelayAddr: "127.0.0.1:0"}
	if err := m.startExtRelay(); err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	host := m.extRelayHost()
	extWS, _, err := websocket.DefaultDialer.Dial("ws://"+host+"/extension?browser=Edge&installId=fifotest123&version=0.1.0", http.Header{"Origin": {"chrome-extension://testext"}})
	if err != nil {
		t.Fatal(err)
	}
	defer extWS.Close()

	var initMsg extMsg
	if err := extWS.ReadJSON(&initMsg); err != nil {
		t.Fatal(err)
	}

	// 记录同一 session 下扩展端实际收到的命令顺序
	orderCh := make(chan string, 4)
	go func() {
		for {
			var msg extMsg
			if err := extWS.ReadJSON(&msg); err != nil {
				return
			}
			if msg.Method != "cdpCommand" {
				_ = extWS.WriteJSON(extMsg{ID: msg.ID, Result: json.RawMessage(`{}`)})
				continue
			}
			var p struct {
				Method string `json:"method"`
			}
			_ = json.Unmarshal(msg.Params, &p)
			orderCh <- p.Method
			// 故意让 Page.getFrameTree 耗时 60ms，检验 Runtime.enable 绝不会抢先发出
			if p.Method == "Page.getFrameTree" {
				time.Sleep(60 * time.Millisecond)
			}
			_ = extWS.WriteJSON(extMsg{ID: msg.ID, Result: json.RawMessage(`{}`)})
		}
	}()

	paired, err := m.Do(t.Context(), "pair", "bh:Edge:fifotest123")
	if err != nil {
		t.Fatal(err)
	}
	cdpWS, _, err := websocket.DefaultDialer.Dial(paired[0].WS, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cdpWS.Close()

	// 连续背靠背发送 Page.getFrameTree 与 Runtime.enable（模拟 Playwright 初始化）
	if err := cdpWS.WriteJSON(cdpReq{ID: 10, SessionID: "bh-sess-1", Method: "Page.getFrameTree"}); err != nil {
		t.Fatal(err)
	}
	if err := cdpWS.WriteJSON(cdpReq{ID: 11, SessionID: "bh-sess-1", Method: "Runtime.enable"}); err != nil {
		t.Fatal(err)
	}

	// 响应也必须严格按 id=10 -> id=11 返回
	_ = cdpWS.SetReadDeadline(time.Now().Add(3 * time.Second))
	var first, second cdpResp
	if err := cdpWS.ReadJSON(&first); err != nil || first.ID != 10 {
		t.Fatalf("expected id=10 first, got %+v %v", first, err)
	}
	if err := cdpWS.ReadJSON(&second); err != nil || second.ID != 11 {
		t.Fatalf("expected id=11 second, got %+v %v", second, err)
	}
	if m1, m2 := <-orderCh, <-orderCh; m1 != "Page.getFrameTree" || m2 != "Runtime.enable" {
		t.Fatalf("expected strict FIFO [Page.getFrameTree Runtime.enable], got [%s %s]", m1, m2)
	}
}
