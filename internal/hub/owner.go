package hub

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Diagnostic only. A process name is never authority to terminate a listener.
func listenerOwner(port int) string {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	n := strconv.Itoa(port)
	var pid, name string
	if runtime.GOOS == "windows" {
		script := "$p=Get-NetTCPConnection -LocalPort " + n + " -State Listen | Where-Object { $_.LocalAddress -in '127.0.0.1','0.0.0.0','::' } | Select-Object -First 1; if ($p) { $proc=Get-Process -Id $p.OwningProcess; Write-Output $proc.Id; Write-Output $proc.ProcessName }"
		out, _ := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script).Output()
		pid, name, _ = strings.Cut(strings.TrimSpace(string(out)), "\n")
		pid = strings.TrimSpace(pid)
	} else {
		tool := "lsof"
		if runtime.GOOS == "darwin" {
			tool = "/usr/sbin/lsof"
		}
		out, _ := exec.CommandContext(ctx, tool, "-nP", "-a", "-iTCP:"+n, "-sTCP:LISTEN", "-Fpcn").Output()
		for _, field := range strings.Split(string(out), "\n") {
			if strings.HasPrefix(field, "p") {
				pid = field[1:]
				name = ""
			}
			if strings.HasPrefix(field, "c") {
				name = field[1:]
			}
			if field == "n127.0.0.1:"+n || field == "n*:"+n || field == "n0.0.0.0:"+n {
				return describeOwner(pid, name)
			}
		}
		if runtime.GOOS == "linux" {
			out, _ = exec.CommandContext(ctx, "ss", "-H", "-ltnp", "sport", "=", ":"+n).Output()
			re := regexp.MustCompile(`\("([^"]+)",pid=([0-9]+)`)
			for _, line := range strings.Split(string(out), "\n") {
				fields := strings.Fields(line)
				if len(fields) < 4 || (fields[3] != "127.0.0.1:"+n && fields[3] != "0.0.0.0:"+n && fields[3] != "*:"+n) {
					continue
				}
				if match := re.FindStringSubmatch(line); match != nil {
					return describeOwner(match[2], match[1])
				}
			}
		}
		pid, name = "", ""
	}
	return describeOwner(pid, name)
}

func describeOwner(pid, name string) string {
	id, err := strconv.Atoi(pid)
	if err != nil || id < 1 {
		return "无法确认占用进程，请检查端口或权限。"
	}
	if id == os.Getpid() {
		return "当前 Browser Hub 进程已在使用此端口。"
	}
	if strings.EqualFold(name, "bh") || strings.EqualFold(name, "bh.exe") {
		return fmt.Sprintf("检测到另一个 bh 进程 (PID %d)，可能是旧实例，请核实后再停止。", id)
	}
	return fmt.Sprintf("占用进程 %s (PID %d)，请换一个端口。", name, id)
}
