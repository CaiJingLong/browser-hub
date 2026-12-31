package bridge

import (
	"github.com/CaiJingLong/browser-hub/internal/hub"
	"testing"
)

func TestSessionRoute(t *testing.T) {
	managed := upstream(hub.Profile{Name: "work", WS: "ws://127.0.0.1:34567/devtools/browser/123"})
	if len(managed) != 1 || managed["direct"] != "ws://127.0.0.1:34567/devtools/browser/123" {
		t.Fatal(managed)
	}
	daily := upstream(hub.Profile{Name: "daily", Key: "install:Edge:test", WS: "ws://127.0.0.1:19988/cdp"})
	if len(daily) != 1 || daily["browser"] != "install:Edge:test" {
		t.Fatal(daily)
	}
}
