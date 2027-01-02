package hub

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const maxLogSize = 2 * 1024 * 1024 // 单个日志文件上限 2MB，超限自动轮转至 hub.log.1

type fileLogger struct {
	mu   sync.Mutex
	path string
}

func (l *fileLogger) writef(format string, args ...any) {
	if l == nil || l.path == "" {
		return
	}
	line := fmt.Sprintf("%s %s\n", time.Now().Format(time.RFC3339), fmt.Sprintf(format, args...))
	l.mu.Lock()
	defer l.mu.Unlock()
	if st, err := os.Stat(l.path); err == nil && st.Size()+int64(len(line)) > maxLogSize {
		_ = os.Rename(l.path, l.path+".1")
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	_, _ = f.WriteString(line)
	_ = f.Close()
}

// logf 将运行期关键事件与错误写入 <BROWSER_HUB_HOME>/hub.log（仅记录脱敏摘要，不记录 token 或网页内容）。
func (m *Manager) logf(format string, args ...any) {
	if m.Home == "" {
		return
	}
	m.logMu.Lock()
	if m.logger == nil {
		m.logger = &fileLogger{path: filepath.Join(m.Home, "hub.log")}
	}
	l := m.logger
	m.logMu.Unlock()
	l.writef(format, args...)
}
