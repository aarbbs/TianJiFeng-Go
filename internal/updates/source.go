package updates

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

var tagPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-(alpha|beta|rc)\.[0-9]+)?$`)

func Channel(ctx context.Context, repo, current string, beta bool) (Release, error) {
	if !beta {
		return Latest(ctx, repo, current)
	}
	var best Release
	if !Configured(repo) {
		return best, errors.New("invalid repository")
	}
	b, err := fetch(ctx, "https://api.github.com/repos/"+repo+"/releases?per_page=30", 2<<20)
	if err != nil {
		return best, err
	}
	var records []struct {
		Tag   string `json:"tag_name"`
		Draft bool
		Body  string
	}
	if err = json.Unmarshal(b, &records); err != nil {
		return best, err
	}
	for _, r := range records {
		v := strings.TrimPrefix(r.Tag, "v")
		if r.Draft || !tagPattern.MatchString(v) || mygo.CompareUpdateVersions(v, current) <= 0 || best.Version != "" && mygo.CompareUpdateVersions(v, best.Version) <= 0 {
			continue
		}
		best = Release{Version: v, Page: Page(repo, r.Tag), Notes: r.Body}
	}
	return best, nil
}

// Source accepts only the specified repository's Windows archive. Downloads
// stay inert in the cache. MyGo verifies the embedded key, target, version
// and signature before it replaces any installed files.
type Source struct {
	Repo         string
	Route        int
	Proxy        string
	URL, Version string
	Size         int64
	cached       string
}

func fetch(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	c := http.Client{Timeout: 25 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		host := req.URL.Hostname()
		if len(via) > 5 || req.URL.Scheme != "https" || !(host == "github.com" || strings.HasSuffix(host, ".githubusercontent.com")) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errors.New(resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, errors.New("invalid response size")
	}
	return b, nil
}
func (s *Source) Manifest(ctx context.Context, beta bool) (io.ReadCloser, error) {
	if !Configured(s.Repo) {
		return nil, errors.New("invalid repository")
	}
	path := "latest/download"
	if beta {
		rel, err := Channel(ctx, s.Repo, "0.0.0", true)
		if err != nil {
			return nil, err
		}
		if rel.Version != "" {
			path = "download/v" + rel.Version
		}
	}
	raw, err := fetch(ctx, "https://github.com/"+s.Repo+"/releases/"+path+"/update-windows-amd64.json", 1<<20)
	if err != nil {
		return nil, err
	}
	if err = s.validate(raw, beta); err != nil {
		return nil, err
	}
	return io.NopCloser(bytes.NewReader(raw)), nil
}
func (s *Source) validate(raw []byte, beta bool) error {
	var m struct {
		Version, URL, Signature2 string
		Size                     int64
	}
	if json.Unmarshal(raw, &m) != nil || !tagPattern.MatchString(m.Version) || (!beta && strings.Contains(m.Version, "-")) || m.Signature2 == "" || m.Size < 1 || m.Size > 64<<20 {
		return errors.New("invalid manifest")
	}
	expected := "https://github.com/" + s.Repo + "/releases/download/v" + m.Version + "/tianjifeng-go-" + m.Version + "-windows-amd64.tar.gz"
	if m.URL != expected {
		return errors.New("unexpected release location")
	}
	s.URL, s.Version, s.Size = m.URL, m.Version, m.Size
	return nil
}

// tryArchive retries transport failures and short reads only on the routes
// allowed by the user. The manifest and the URL handed to MyGo stay unchanged.
func (s *Source) tryArchive(ctx context.Context, dst *os.File) (io.ReadCloser, error) {
	if s.URL == "" || s.Size <= 0 {
		return nil, errors.New("missing archive")
	}
	var last error = errors.New("invalid download route")
	for _, address := range s.addresses() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		body, err := s.requestArchive(ctx, address)
		if err != nil {
			last = err
			continue
		}
		if dst == nil {
			return body, nil
		}
		if _, err = dst.Seek(0, io.SeekStart); err != nil {
			body.Close()
			return nil, err
		}
		n, err := io.Copy(dst, io.LimitReader(body, s.Size+1))
		body.Close()
		if err == nil && n == s.Size {
			return nil, dst.Truncate(n)
		}
		last = errors.New("incomplete download")
	}
	return nil, last
}

func (s *Source) requestArchive(ctx context.Context, address string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return nil, err
	}
	resp, err := (&http.Client{Timeout: 3 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || r.URL.Scheme != "https" || r.URL.User != nil {
			return http.ErrUseLastResponse
		}
		host := r.URL.Hostname()
		if r.URL.Host != req.URL.Host && host != "github.com" && !strings.HasSuffix(host, ".githubusercontent.com") {
			return http.ErrUseLastResponse
		}
		return nil
	}}).Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 || resp.ContentLength >= 0 && resp.ContentLength != s.Size {
		resp.Body.Close()
		return nil, errors.New("archive status or size mismatch")
	}
	return resp.Body, nil
}

func (s *Source) Prefetch(ctx context.Context) error {
	root, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(root, "TianJiFeng-Go", "updates")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, copyErr := s.tryArchive(ctx, f)
	if err = f.Close(); err != nil {
		return err
	}
	if copyErr != nil {
		return copyErr
	}
	target := filepath.Join(dir, "pending.tar.gz")
	if err = os.Rename(f.Name(), target); err != nil {
		return err
	}
	s.cached = target
	return nil
}
func (s *Source) Open(ctx context.Context, url string) (io.ReadCloser, error) {
	if url == "" || url != s.URL {
		return nil, errors.New("unexpected archive")
	}
	if s.cached != "" {
		if f, e := os.Open(s.cached); e == nil {
			return f, nil
		}
	}
	return s.tryArchive(ctx, nil)
}
func (s *Source) Clean() {
	if s.cached != "" {
		os.Remove(s.cached)
		s.cached = ""
	}
}
