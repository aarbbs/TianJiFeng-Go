package updates

import (
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
)

const archiveURL = "https://github.com/owner/demo/releases/download/v1.0.0/tianjifeng-go-1.0.0-windows-amd64.tar.gz"

func TestDownloadRoutes(t *testing.T) {
	prev := Mirror
	defer func() { Mirror = prev }()
	Mirror = ""
	s := Source{URL: archiveURL}
	check := func(want ...string) {
		t.Helper()
		if got := s.addresses(); !slices.Equal(got, want) {
			t.Fatalf("addresses %v, want %v", got, want)
		}
	}
	check(archiveURL)
	s.Route = ProxyOnly
	first, second, third := Proxies[0]+"/"+archiveURL, Proxies[1]+"/"+archiveURL, Proxies[2]+"/"+archiveURL
	check(first)
	s.Proxy = Proxies[1]
	check(second)
	s.Route = Automatic
	check(archiveURL, second, first, third)
	Mirror = "https://downloads.example.org/base"
	s.Proxy = "https://custom.example.org:8443/prefix"
	check(archiveURL, Mirror+strings.TrimPrefix(archiveURL, "https://github.com"), s.Proxy+"/"+archiveURL, first, second, third)
	for _, bad := range []string{"http://example.org", "https://a:b@example.org", "https://example.org/..", "https://example.org?q=1", "https://example.org/#x", "https://example.org:65536", "https://a..b", "https://example.org/%2f", "https://example.org/t -X flag"} {
		s.Proxy = bad
		check()
	}
}

func TestPrefetchFallback(t *testing.T) {
	// Exercise redirects, short reads, status handling, proxy ordering and cache
	// reuse without contacting GitHub or installing anything.
	dir := t.TempDir()
	t.Setenv("LocalAppData", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
	prev, mirror := http.DefaultTransport, Mirror
	defer func() { http.DefaultTransport = prev; Mirror = mirror }()
	Mirror = "https://mirror.example.org"
	s := Source{URL: archiveURL, Size: 4, Route: Automatic, Proxy: Proxies[1]}
	var tried []string
	http.DefaultTransport = transport(func(req *http.Request) (*http.Response, error) {
		tried = append(tried, req.URL.Host)
		status, body := 200, "good"
		header := http.Header{}
		switch req.URL.Host {
		case "github.com":
			status = 502
		case "mirror.example.org":
			body = "short"
		case "gh-proxy.org":
			status = 302
			header.Set("Location", "https://unrelated.example.org/test")
		case "gh-proxy.com":
			body = "x"
		case "ghfast.top":
		default:
			t.Fatal("unexpected target", req.URL)
		}
		return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body)), ContentLength: -1}, nil
	})
	if err := s.Prefetch(t.Context()); err != nil {
		t.Fatal(err)
	}
	path := s.cached
	r, err := s.Open(t.Context(), s.URL)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	r.Close()
	s.Clean()
	if err != nil || string(got) != "good" {
		t.Fatal(string(got), err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("cached file not cleaned up", err)
	}
	if !slices.Equal(tried, []string{"github.com", "mirror.example.org", "gh-proxy.org", "gh-proxy.com", "ghfast.top"}) {
		t.Fatal(tried)
	}
	for route, host := range map[int]string{Direct: "github.com", ProxyOnly: "gh-proxy.org"} {
		s.Route = route
		tried = nil
		if s.Prefetch(t.Context()) == nil || !slices.Equal(tried, []string{host}) {
			t.Fatal("unexpected fallback", route, tried)
		}
	}
}
