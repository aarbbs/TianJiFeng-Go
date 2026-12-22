// Package updates resolves public stable releases. Only the signed MyGo
// updater is allowed to modify a running installation.
package updates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// Repository is set by tools/release at link time. Unconfigured builds
// never send update requests.
var Repository string
var repoPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9_.-]{1,100}$`)

func Configured(repo string) bool {
	return repoPattern.MatchString(repo) && !strings.HasSuffix(repo, "/.") && !strings.HasSuffix(repo, "/..")
}

type Release struct{ Version, Notes, Page string }

func version(v string) ([]int, error) {
	fields := strings.Split(v, ".")
	if len(fields) != 3 {
		return nil, errors.New("invalid version")
	}
	result := make([]int, 3)
	for i, s := range fields {
		n, err := strconv.ParseUint(s, 10, 31)
		if err != nil || strconv.FormatUint(n, 10) != s {
			return nil, errors.New("invalid version")
		}
		result[i] = int(n)
	}
	return result, nil
}

func Newer(next, current string) (bool, error) {
	if _, e := version(next); e != nil {
		return false, e
	}
	if !tagPattern.MatchString(current) {
		return false, errors.New("invalid current version")
	}
	base, _, _ := strings.Cut(current, "-")
	if _, e := version(base); e != nil {
		return false, e
	}
	return mygo.CompareUpdateVersions(next, current) > 0, nil
}

func Page(repo, tag string) string {
	if !Configured(repo) {
		return ""
	}
	if !tagPattern.MatchString(strings.TrimPrefix(tag, "v")) {
		return ""
	}
	return "https://github.com/" + repo + "/releases/tag/" + tag
}

func Latest(ctx context.Context, repo, current string) (Release, error) {
	return latest(ctx, &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, repo, current)
}
func latest(ctx context.Context, c *http.Client, repo, current string) (Release, error) {
	var none Release
	if !Configured(repo) {
		return none, errors.New("未配置更新仓库")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://api.github.com/repos/"+repo+"/releases/latest", nil)
	if err != nil {
		return none, err
	}
	req.Header.Set("User-Agent", "TianJiFeng-Go/"+current)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := c.Do(req)
	if err != nil {
		return none, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return none, fmt.Errorf("GitHub HTTP %d", resp.StatusCode)
	}
	var record struct {
		Tag               string `json:"tag_name"`
		Body              string
		Draft, Prerelease bool
	}
	const limit = 1 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(body) > limit || json.Unmarshal(body, &record) != nil || record.Draft || record.Prerelease {
		return none, errors.New("无有效的正式版信息")
	}
	next := strings.TrimPrefix(record.Tag, "v")
	ok, err := Newer(next, current)
	if !ok || err != nil {
		return none, err
	}
	return Release{Version: next, Page: Page(repo, record.Tag), Notes: record.Body}, nil
}
