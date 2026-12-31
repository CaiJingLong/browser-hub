package hub

import (
	"os/user"
	"strings"
	"testing"
)

func TestPipeIdentity(t *testing.T) {
	u, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	name, acl, err := pipe(`C:\Users\test\bh`)
	same, _, _ := pipe(`c:\users\test\bh`)
	other, _, _ := pipe(`C:\Users\test\other`)
	if err != nil || name != same || name == other || !strings.HasPrefix(name, `\\.\pipe\browser-hub-`) || acl != "D:P(A;;GA;;;"+u.Uid+")" {
		t.Fatal("unexpected pipe scope")
	}
}
