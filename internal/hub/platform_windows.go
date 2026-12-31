package hub

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"

	"github.com/Microsoft/go-winio"
)

func privateDir(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s must be a directory in the current user's private profile", dir)
	}
	return nil
}

func pipe(home string) (string, string, error) {
	who, err := user.Current()
	if err != nil {
		return "", "", err
	}
	id := sha256.Sum256([]byte(who.Uid + "|" + strings.ToLower(filepath.Clean(home))))
	return fmt.Sprintf(`\\.\pipe\browser-hub-%x`, id[:16]), "D:P(A;;GA;;;" + who.Uid + ")", nil
}

func (m *Manager) listen() (net.Listener, func(), error) {
	path, acl, err := pipe(m.Home)
	if err != nil {
		return nil, nil, err
	}
	ln, err := winio.ListenPipe(path, &winio.PipeConfig{SecurityDescriptor: acl})
	if err != nil {
		return nil, nil, err
	}
	return ln, func() {}, nil
}
func dial(ctx context.Context, home string) (net.Conn, error) {
	path, _, err := pipe(home)
	if err != nil {
		return nil, err
	}
	return winio.DialPipeContext(ctx, path)
}

// Chromium enforces single ownership via its own Windows process singleton.
func checkLock(string) error { return nil }
func setupProcess(*exec.Cmd) {}
func terminate(p *os.Process) error {
	// SIGTERM is unavailable. Only stop the process handle we created.
	return p.Kill()
}

func systemBrowsers() []string {
	var paths []string
	for _, relative := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`, `Chromium\Application\chrome.exe`} {
		for _, key := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
			if base := os.Getenv(key); base != "" {
				paths = append(paths, filepath.Join(base, relative))
			}
		}
	}
	return append(paths, "msedge.exe", "chrome.exe", "chromium.exe")
}
