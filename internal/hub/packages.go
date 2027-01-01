package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// PlaywriterInstall 描述本机探测到的一处 Playwriter 可执行文件安装。
type PlaywriterInstall struct {
	Source  string // managed | env | bun | npm | pnpm | yarn | path | custom
	Label   string
	Path    string
	Version string `json:",omitempty"`
	Active  bool
}

// PackageManager 描述本机可用的 JS 包管理器。
type PackageManager struct {
	Name string // bun | pnpm | npm | yarn
	Path string
}

// RelayPackages 汇总独立管理目录状态、系统探测到的安装来源与可用包管理器。
type RelayPackages struct {
	ManagedDir     string
	ManagedPath    string `json:",omitempty"`
	ManagedVersion string `json:",omitempty"`
	Selected       string // ""=自动，"managed"=强制独立管理包，或绝对路径
	EnvOverride    string `json:",omitempty"`
	ActivePath     string `json:",omitempty"`
	ActiveSource   string `json:",omitempty"`
	ActiveLabel    string `json:",omitempty"`
	ActiveVersion  string `json:",omitempty"`
	Detected       []PlaywriterInstall
	Managers       []PackageManager
}

var playwriterVersionPattern = regexp.MustCompile(`^(latest|[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?)$`)

func managedRelayDir(home string) string {
	return filepath.Join(home, "relay")
}

func managedPlaywriterBin(home string) string {
	name := "playwriter"
	if runtime.GOOS == "windows" {
		name = "playwriter.cmd"
	}
	return filepath.Join(managedRelayDir(home), "node_modules", ".bin", name)
}

func isExecutableFile(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return st.Mode().Perm()&0111 != 0
}

func canonicalPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(path)
}

// readPlaywriterVersion 沿着可执行文件及其软链目标向上查找 playwriter 的 package.json 读取版本号。
func readPlaywriterVersion(binPath string) string {
	candidates := []string{binPath}
	if resolved, err := filepath.EvalSymlinks(binPath); err == nil && resolved != binPath {
		candidates = append([]string{resolved}, candidates...)
	}
	for _, start := range candidates {
		dir := filepath.Dir(start)
		// 常见布局：.../node_modules/.bin/playwriter -> .../node_modules/playwriter/package.json
		if v := readPkgVersion(filepath.Join(dir, "..", "playwriter", "package.json")); v != "" {
			return v
		}
		if v := readPkgVersion(filepath.Join(dir, "..", "lib", "node_modules", "playwriter", "package.json")); v != "" {
			return v
		}
		// 沿着真实脚本路径向上最多查 4 层（例如 .../playwriter/bin.js）
		cur := dir
		for i := 0; i < 4; i++ {
			if v := readPkgVersion(filepath.Join(cur, "package.json")); v != "" {
				return v
			}
			parent := filepath.Dir(cur)
			if parent == cur {
				break
			}
			cur = parent
		}
	}
	return ""
}

func readPkgVersion(pkgFile string) string {
	b, err := os.ReadFile(pkgFile)
	if err != nil {
		return ""
	}
	var pkg struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	if json.Unmarshal(b, &pkg) != nil {
		return ""
	}
	if pkg.Name == "playwriter" && pkg.Version != "" {
		return pkg.Version
	}
	return ""
}

// extraBinDirs 返回常见用户级和包管理器二进制目录，弥补 LaunchAgent / systemd 下精简 PATH。
func extraBinDirs() []string {
	home, _ := os.UserHomeDir()
	var dirs []string
	if runtime.GOOS == "windows" {
		if appData := os.Getenv("APPDATA"); appData != "" {
			dirs = append(dirs, filepath.Join(appData, "npm"))
		}
		if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
			dirs = append(dirs, filepath.Join(localApp, "pnpm"))
		}
		if home != "" {
			dirs = append(dirs,
				filepath.Join(home, ".bun", "bin"),
				filepath.Join(home, ".volta", "bin"),
			)
		}
		return dirs
	}
	if home != "" {
		dirs = append(dirs,
			filepath.Join(home, ".local", "bin"),
			filepath.Join(home, ".bun", "bin"),
			filepath.Join(home, ".npm-global", "bin"),
			filepath.Join(home, ".volta", "bin"),
			filepath.Join(home, ".yarn", "bin"),
			filepath.Join(home, "Library", "pnpm"),
			filepath.Join(home, ".local", "share", "pnpm"),
		)
	}
	if bunInstall := os.Getenv("BUN_INSTALL"); bunInstall != "" {
		dirs = append(dirs, filepath.Join(bunInstall, "bin"))
	}
	if pnpmHome := os.Getenv("PNPM_HOME"); pnpmHome != "" {
		dirs = append(dirs, pnpmHome)
	}
	dirs = append(dirs, "/opt/homebrew/bin", "/usr/local/bin")
	return dirs
}

func lookUpTool(name string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	names := []string{name}
	if runtime.GOOS == "windows" {
		names = []string{name + ".exe", name + ".cmd", name + ".bat", name}
	}
	for _, dir := range extraBinDirs() {
		for _, n := range names {
			full := filepath.Join(dir, n)
			if isExecutableFile(full) {
				return full
			}
		}
	}
	return ""
}

// DetectPackageManagers 探测本机可用的 bun / npm / pnpm / yarn 包管理器。
func DetectPackageManagers() []PackageManager {
	var out []PackageManager
	for _, name := range []string{"bun", "pnpm", "npm", "yarn"} {
		if p := lookUpTool(name); p != "" {
			out = append(out, PackageManager{Name: name, Path: p})
		}
	}
	return out
}

func runToolLine(ctx context.Context, bin string, args ...string) string {
	runCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, bin, args...)
	cmd.Env = relayEnv(bin)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func playwriterBinNames() []string {
	if runtime.GOOS == "windows" {
		return []string{"playwriter.cmd", "playwriter.exe", "playwriter"}
	}
	return []string{"playwriter"}
}

// DetectPlaywriter 独立的上游包检测服务：只读扫描独立管理目录与本机常见包管理器（bun/npm/pnpm/yarn/PATH）。
func DetectPlaywriter(ctx context.Context, home, envBin, selected string) RelayPackages {
	res := RelayPackages{
		ManagedDir:  managedRelayDir(home),
		Selected:    selected,
		EnvOverride: envBin,
		Managers:    DetectPackageManagers(),
		Detected:    []PlaywriterInstall{},
	}

	seen := map[string]bool{}
	add := func(source, label, path string) {
		if !isExecutableFile(path) {
			return
		}
		key := canonicalPath(path)
		if seen[key] {
			return
		}
		seen[key] = true
		ver := readPlaywriterVersion(path)
		res.Detected = append(res.Detected, PlaywriterInstall{
			Source:  source,
			Label:   label,
			Path:    path,
			Version: ver,
		})
	}

	// 1. Browser Hub 独立管理目录（~/.browser-hub/relay）
	managedBin := managedPlaywriterBin(home)
	if isExecutableFile(managedBin) {
		res.ManagedPath = managedBin
		res.ManagedVersion = readPlaywriterVersion(managedBin)
		add("managed", "Browser Hub 独立管理", managedBin)
	}

	// 2. 服务环境变量指定
	if envBin != "" && filepath.IsAbs(envBin) {
		add("env", "服务环境变量", envBin)
	}

	// 3. 用户在配置中手动指定的路径
	if selected != "" && selected != "managed" && filepath.IsAbs(selected) {
		add("custom", "手动指定路径", selected)
	}

	homeDir, _ := os.UserHomeDir()
	binNames := playwriterBinNames()

	addDir := func(source, label, dir string) {
		if dir == "" {
			return
		}
		for _, n := range binNames {
			add(source, label, filepath.Join(dir, n))
		}
	}

	// 4. Bun 全局目录
	if bunInstall := os.Getenv("BUN_INSTALL"); bunInstall != "" {
		addDir("bun", "Bun 全局", filepath.Join(bunInstall, "bin"))
		addDir("bun", "Bun 全局", filepath.Join(bunInstall, "install", "global", "node_modules", ".bin"))
	}
	if homeDir != "" {
		addDir("bun", "Bun 全局", filepath.Join(homeDir, ".bun", "bin"))
		addDir("bun", "Bun 全局", filepath.Join(homeDir, ".bun", "install", "global", "node_modules", ".bin"))
	}

	// 5. pnpm 全局目录
	if pnpmHome := os.Getenv("PNPM_HOME"); pnpmHome != "" {
		addDir("pnpm", "pnpm 全局", pnpmHome)
	}
	if homeDir != "" {
		addDir("pnpm", "pnpm 全局", filepath.Join(homeDir, "Library", "pnpm"))
		addDir("pnpm", "pnpm 全局", filepath.Join(homeDir, ".local", "share", "pnpm"))
	}
	if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
		addDir("pnpm", "pnpm 全局", filepath.Join(localApp, "pnpm"))
	}
	if pnpmBin := lookUpTool("pnpm"); pnpmBin != "" {
		if dir := runToolLine(ctx, pnpmBin, "bin", "-g"); dir != "" {
			addDir("pnpm", "pnpm 全局", dir)
		}
	}

	// 6. npm 全局目录
	if homeDir != "" {
		addDir("npm", "npm 全局", filepath.Join(homeDir, ".npm-global", "bin"))
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		addDir("npm", "npm 全局", filepath.Join(appData, "npm"))
	}
	if npmBin := lookUpTool("npm"); npmBin != "" {
		if prefix := runToolLine(ctx, npmBin, "prefix", "-g"); prefix != "" {
			if runtime.GOOS == "windows" {
				addDir("npm", "npm 全局", prefix)
			} else {
				addDir("npm", "npm 全局", filepath.Join(prefix, "bin"))
			}
		}
	}

	// 7. Yarn 全局目录
	if homeDir != "" {
		addDir("yarn", "Yarn 全局", filepath.Join(homeDir, ".yarn", "bin"))
		addDir("yarn", "Yarn 全局", filepath.Join(homeDir, ".config", "yarn", "global", "node_modules", ".bin"))
	}
	if yarnBin := lookUpTool("yarn"); yarnBin != "" {
		if dir := runToolLine(ctx, yarnBin, "global", "bin"); dir != "" {
			addDir("yarn", "Yarn 全局", dir)
		}
	}

	// 8. 系统 PATH 与常见安装目录
	if p, err := exec.LookPath("playwriter"); err == nil {
		add("path", "系统 PATH", p)
	}
	if runtime.GOOS != "windows" {
		if homeDir != "" {
			addDir("path", "用户本地目录", filepath.Join(homeDir, ".local", "bin"))
		}
		addDir("path", "Homebrew", "/opt/homebrew/bin")
		addDir("path", "系统目录", "/usr/local/bin")
	}

	// 计算当前生效项：环境变量 > 配置指定 > 自动（优先独立管理包，其次首个已探测项）
	activeIdx := -1
	findByPath := func(target string) int {
		want := canonicalPath(target)
		for i, item := range res.Detected {
			if canonicalPath(item.Path) == want {
				return i
			}
		}
		return -1
	}
	switch {
	case envBin != "":
		activeIdx = findByPath(envBin)
	case selected == "managed":
		for i, item := range res.Detected {
			if item.Source == "managed" {
				activeIdx = i
				break
			}
		}
	case selected != "":
		activeIdx = findByPath(selected)
	default:
		if len(res.Detected) > 0 {
			activeIdx = 0
		}
	}
	if activeIdx >= 0 {
		res.Detected[activeIdx].Active = true
		res.ActivePath = res.Detected[activeIdx].Path
		res.ActiveSource = res.Detected[activeIdx].Source
		res.ActiveLabel = res.Detected[activeIdx].Label
		res.ActiveVersion = res.Detected[activeIdx].Version
	}
	return res
}

// InstallManagedPlaywriter 在 <home>/relay 下独立安装或更新 playwriter 包。
func InstallManagedPlaywriter(ctx context.Context, home, version, managerName string) (PlaywriterInstall, error) {
	version = strings.TrimSpace(version)
	if version == "" {
		version = "latest"
	}
	if !playwriterVersionPattern.MatchString(version) {
		return PlaywriterInstall{}, errors.New("版本号格式无效，请使用 latest 或标准语义化版本（如 0.17.0）")
	}

	managers := DetectPackageManagers()
	var pm PackageManager
	if managerName != "" {
		for _, item := range managers {
			if item.Name == managerName {
				pm = item
				break
			}
		}
		if pm.Path == "" {
			return PlaywriterInstall{}, fmt.Errorf("未检测到包管理器 %s", managerName)
		}
	} else {
		// 优先选择本机最常用且稳定的包管理器（npm / bun / pnpm / yarn）
		for _, prefer := range []string{"bun", "npm", "pnpm", "yarn"} {
			for _, item := range managers {
				if item.Name == prefer {
					pm = item
					break
				}
			}
			if pm.Path != "" {
				break
			}
		}
		if pm.Path == "" {
			return PlaywriterInstall{}, errors.New("本机未检测到 bun、npm、pnpm 或 yarn，无法自动安装 playwriter")
		}
	}

	dir := managedRelayDir(home)
	if err := privateDir(dir); err != nil {
		return PlaywriterInstall{}, err
	}
	pkgPath := filepath.Join(dir, "package.json")
	if _, err := os.Stat(pkgPath); os.IsNotExist(err) {
		initPkg := []byte("{\n  \"name\": \"browser-hub-relay\",\n  \"private\": true\n}\n")
		if err := savePrivate(pkgPath, initPkg); err != nil {
			return PlaywriterInstall{}, err
		}
	}

	spec := "playwriter@" + version
	var args []string
	switch pm.Name {
	case "bun":
		args = []string{"add", "--exact", spec}
		if version == "latest" {
			args = []string{"add", spec}
		}
	case "npm":
		args = []string{"install", "--no-audit", "--no-fund", spec}
	case "pnpm":
		args = []string{"add", spec}
	case "yarn":
		args = []string{"add", spec}
	default:
		return PlaywriterInstall{}, fmt.Errorf("不支持的包管理器：%s", pm.Name)
	}

	installCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(installCtx, pm.Path, args...)
	cmd.Dir = dir
	cmd.Env = relayEnv(pm.Path)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(out.String())
		if len(detail) > 260 {
			detail = detail[len(detail)-260:]
		}
		if detail != "" {
			return PlaywriterInstall{}, fmt.Errorf("使用 %s 安装 %s 失败：%s", pm.Name, spec, detail)
		}
		return PlaywriterInstall{}, fmt.Errorf("使用 %s 安装 %s 失败：%w", pm.Name, spec, err)
	}

	bin := managedPlaywriterBin(home)
	if !isExecutableFile(bin) {
		return PlaywriterInstall{}, fmt.Errorf("安装完成但未找到可执行文件：%s", bin)
	}
	return PlaywriterInstall{
		Source:  "managed",
		Label:   "Browser Hub 独立管理",
		Path:    bin,
		Version: readPlaywriterVersion(bin),
		Active:  true,
	}, nil
}

// RemoveManagedPlaywriter 移除 <home>/relay 独立管理包目录以释放磁盘空间。
func RemoveManagedPlaywriter(home string) error {
	dir := managedRelayDir(home)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil
	}
	return os.RemoveAll(dir)
}

// LatestPlaywriterVersion 查询 npm registry 获取上游 playwriter 最新版本号。
func LatestPlaywriterVersion(ctx context.Context) (string, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, "GET", "https://registry.npmjs.org/playwriter/latest", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("registry HTTP %d", resp.StatusCode)
	}
	var meta struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&meta); err != nil {
		return "", err
	}
	if meta.Version == "" {
		return "", errors.New("empty version from registry")
	}
	return meta.Version, nil
}
