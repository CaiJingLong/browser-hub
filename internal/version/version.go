// Package version checks only the project's public release channel on demand.
package version

import (
	"context"
	_ "embed"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

const Repo = "https://github.com/CaiJingLong/browser-hub"

//go:embed VERSION
var raw string
var Current = strings.TrimSpace(raw)
var number = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)
var sha = regexp.MustCompile("^[0-9a-f]{40}$")

type Result struct {
	Current, Latest, Status, URL string
}

func newer(latest, current string) bool {
	a, b := strings.Split(latest, "."), strings.Split(current, ".")
	for i := 0; i < 3; i++ {
		x, _ := strconv.Atoi(a[i])
		y, _ := strconv.Atoi(b[i])
		if x != y {
			return x > y
		}
	}
	return false
}

func Check(ctx context.Context) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, "GET", Repo+"/releases/latest", nil)
	if err != nil {
		return Result{}, err
	}
	res, err := client.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer res.Body.Close()
	location, err := res.Location()
	if err != nil || res.StatusCode < 300 || res.StatusCode >= 400 {
		return Result{}, errors.New("GitHub release lookup failed: " + res.Status)
	}
	result, err := release(location.String())
	if err == nil && result.Status == "unpublished" {
		checkMain(ctx, &result)
	}
	return result, err
}

func release(location string) (Result, error) {
	r := Result{Current: Current, URL: Repo + "/releases"}
	if location == r.URL {
		r.Status = "unpublished"
		return r, nil
	}
	latest, ok := strings.CutPrefix(location, r.URL+"/tag/v")
	if !ok || !number.MatchString(latest) || !number.MatchString(Current) {
		return Result{}, errors.New("unexpected release version")
	}
	r.Latest = latest
	r.URL = location
	r.Status = "current"
	if newer(latest, Current) {
		r.Status = "available"
	}
	return r, nil
}

// Until the first release, source builds can compare their base revision with main.
func checkMain(ctx context.Context, r *Result) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return
	}
	var base string
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" {
			base = s.Value
		}
	}
	if !sha.MatchString(base) {
		return
	}
	cmd := exec.CommandContext(ctx, "git", "-c", "credential.helper=", "ls-remote", "--exit-code", Repo+".git", "refs/heads/main")
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	output, err := cmd.Output()
	fields := strings.Fields(string(output))
	if err != nil || len(fields) != 2 || !sha.MatchString(fields[0]) {
		return
	}
	r.Latest = fields[0][:8]
	r.Status = "source-current"
	r.URL = Repo + "/commits/main"
	if base != fields[0] {
		r.Status = "source-different"
	}
}
