//go:build linux || darwin

package hub

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

func privateDir(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !st.IsDir() || st.Mode().Perm()&0077 != 0 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return fmt.Errorf("%s must be a private directory owned by the current user (0700)", dir)
	}
	return nil
}

// A crashed process can leave a lock behind. Chromium handles its own stale
// symlink. Never unlink the lock or signal a PID obtained from disk.
func checkLock(path string) error {
	target, err := os.Readlink(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	host, err := os.Hostname()
	if err != nil {
		return err
	}
	tail, ok := strings.CutPrefix(target, host+"-")
	pid, err := strconv.Atoi(tail)
	if !ok || err != nil || pid <= 0 || pid > 2147483647 || !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		return errors.New("profile locked by a live or unknown owner")
	}
	return nil
}

func (m *Manager) listen() (net.Listener, func(), error) {
	lock, err := os.OpenFile(filepath.Join(m.Home, "daemon.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		if err != nil {
			lock.Close()
		}
	}()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return nil, nil, fmt.Errorf("daemon lock: %w", err)
	}
	path := filepath.Join(m.Home, "hub.sock")
	var st os.FileInfo
	if st, err = os.Lstat(path); err == nil {
		if st.Mode()&os.ModeSocket == 0 {
			err = errors.New("refusing to replace a non-socket")
			return nil, nil, err
		}
		if err = os.Remove(path); err != nil {
			return nil, nil, err
		}
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, nil, err
	}

	return ln, func() { lock.Close() }, nil
}
func dial(ctx context.Context, home string) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, "unix", filepath.Join(home, "hub.sock"))
}
func setupProcess(cmd *exec.Cmd)    { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }
func terminate(p *os.Process) error { return p.Signal(syscall.SIGTERM) }
func systemBrowsers() []string {
	if runtime.GOOS == "linux" {
		return []string{"google-chrome", "google-chrome-stable", "microsoft-edge", "microsoft-edge-stable", "chromium", "chromium-browser"}
	}
	return []string{"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge", "microsoft-edge", "microsoft-edge-stable", "chromium", "chromium-browser", "google-chrome", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"}
}
