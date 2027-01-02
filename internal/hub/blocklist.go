package hub

import (
	"bytes"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// NormalizeBlockRule 规范化单条黑名单规则（域名、通配域名或 URL 前缀）。
func NormalizeBlockRule(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 512 || strings.ContainsAny(s, "\r\n\x00") {
		return ""
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return s
	}
	// 域名规则统一小写并去掉尾部斜杠
	lower = strings.TrimPrefix(lower, "*.")
	lower = strings.TrimSuffix(lower, "/")
	if strings.ContainsAny(lower, " /\\") {
		return ""
	}
	return lower
}

// NormalizeBlocklist 去重并清洗黑名单规则列表。
func NormalizeBlocklist(rules []string) []string {
	seen := make(map[string]bool, len(rules))
	out := make([]string, 0, len(rules))
	for _, r := range rules {
		n := NormalizeBlockRule(r)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}

// IsURLBlocked 判断指定 URL 是否命中内置保护规则或用户黑名单。
// 内置保护：屏蔽浏览器内部页、扩展页及 Browser Hub 自身管理中台；about:blank 允许用于新建空白页。
func IsURLBlocked(rawURL string, userRules []string, panelPort int) bool {
	u := strings.TrimSpace(rawURL)
	if u == "" || u == "about:blank" {
		return false
	}
	lower := strings.ToLower(u)
	for _, prefix := range []string{
		"chrome://",
		"edge://",
		"chrome-extension://",
		"extension://",
		"devtools://",
		"view-source:",
		"brave://",
		"opera://",
		"vivaldi://",
		"about:",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	parsed, err := url.Parse(u)
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	port := parsed.Port()
	if panelPort > 0 && (host == "127.0.0.1" || host == "localhost") && port == strconv.Itoa(panelPort) {
		return true
	}

	for _, rule := range userRules {
		r := NormalizeBlockRule(rule)
		if r == "" {
			continue
		}
		rLower := strings.ToLower(r)
		if strings.HasPrefix(rLower, "http://") || strings.HasPrefix(rLower, "https://") {
			if strings.HasPrefix(lower, rLower) {
				return true
			}
			continue
		}
		if host == rLower || strings.HasSuffix(host, "."+rLower) {
			return true
		}
	}
	return false
}

var (
	pwInstallIDRe = regexp.MustCompile(`playwriterInstallId.{0,12}?([a-z0-9]{8,24})`)
	bhInstallIDRe = regexp.MustCompile(`bhInstallId.{0,12}?([a-z0-9]{8,24})`)
)

// managedProfileInstallIDs 扫描 <home>/profiles/* 中可能被账号同步带入的扩展 installId，
// 用于自动识别并排除 Browser Hub 自身托管实例，防止误配为 daily 日常浏览器。
func managedProfileInstallIDs(home string) map[string]string {
	out := map[string]string{}
	if home == "" {
		return out
	}
	profilesDir := filepath.Join(home, "profiles")
	entries, err := os.ReadDir(profilesDir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if !e.IsDir() || !namePattern.MatchString(e.Name()) || e.Name() == "daily" {
			continue
		}
		profileName := e.Name()
		// 扫描 Default 与 Profile * 下的 Local Extension Settings
		profBase := filepath.Join(profilesDir, profileName)
		subDirs, err := os.ReadDir(profBase)
		if err != nil {
			continue
		}
		for _, sub := range subDirs {
			if !sub.IsDir() {
				continue
			}
			subName := sub.Name()
			if subName != "Default" && !strings.HasPrefix(subName, "Profile ") {
				continue
			}
			extSettingsDir := filepath.Join(profBase, subName, "Local Extension Settings")
			extDirs, err := os.ReadDir(extSettingsDir)
			if err != nil {
				continue
			}
			for _, ed := range extDirs {
				if !ed.IsDir() {
					continue
				}
				files, err := os.ReadDir(filepath.Join(extSettingsDir, ed.Name()))
				if err != nil {
					continue
				}
				for _, f := range files {
					if f.IsDir() {
						continue
					}
					fn := f.Name()
					if !strings.HasSuffix(fn, ".ldb") && !strings.HasSuffix(fn, ".log") {
						continue
					}
					info, err := f.Info()
					if err != nil || info.Size() > 512*1024 {
						continue
					}
					data, err := os.ReadFile(filepath.Join(extSettingsDir, ed.Name(), fn))
					if err != nil {
						continue
					}
					if bytes.Contains(data, []byte("playwriterInstallId")) {
						for _, m := range pwInstallIDRe.FindAllSubmatch(data, -1) {
							if len(m) > 1 {
								out[string(m[1])] = profileName
							}
						}
					}
					if bytes.Contains(data, []byte("bhInstallId")) {
						for _, m := range bhInstallIDRe.FindAllSubmatch(data, -1) {
							if len(m) > 1 {
								out[string(m[1])] = profileName
							}
						}
					}
				}
			}
		}
	}
	return out
}

// managedProfileForKey 判断某个 StableKey（bh:... 或 install:...）是否属于本机托管实例。
func managedProfileForKey(home, stableKey string) string {
	parts := strings.Split(stableKey, ":")
	if len(parts) < 3 {
		return ""
	}
	installID := parts[len(parts)-1]
	if installID == "" {
		return ""
	}
	return managedProfileInstallIDs(home)[installID]
}

// managedProfileForKeyCached 使用预扫描的 map 判断归属。
func managedProfileForKeyMap(ids map[string]string, stableKey string) string {
	parts := strings.Split(stableKey, ":")
	if len(parts) < 3 {
		return ""
	}
	return ids[parts[len(parts)-1]]
}

// sortStringsSorted 返回去重排序后的副本，便于 UI 稳定渲染。
func sortUniqueStrings(in []string) []string {
	cleaned := NormalizeBlocklist(in)
	sort.Strings(cleaned)
	return cleaned
}
