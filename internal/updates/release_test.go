package updates

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (t transport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }
func TestGitHubReleases(t *testing.T) {
	for _, tc := range []struct {
		raw, want string
		fail      bool
	}{
		{`{"tag_name":"v0.5.10","body":"changes","html_url":"https://example.com"}`, "0.5.10", false},
		{`{"tag_name":"1.0.0"}`, "1.0.0", false},
		{`{"tag_name":"v0.5.2"}`, "", false},
		{`{"tag_name":"v0.4.20"}`, "", false},
		{`{"tag_name":"v1.0.0","draft":true}`, "", true},
		{`{"tag_name":"v1.0.0","prerelease":true}`, "", true},
		{`{"tag_name":"v1.0.0-beta.3"}`, "", true},
		{`{"tag_name":"v1.0.0/../other"}`, "", true},
		{strings.Repeat(" ", 1<<20+1), "", true},
	} {
		c := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != "https://api.github.com/repos/owner/demo/releases/latest" {
				t.Fatal(r.URL)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.raw))}, nil
		})}
		rel, err := latest(t.Context(), c, "owner/demo", "0.5.2")
		if (err != nil) != tc.fail || rel.Version != tc.want {
			t.Fatal(rel, err)
		}
		if tc.want != "" && !strings.HasPrefix(rel.Page, "https://github.com/owner/demo/releases/tag/") {
			t.Fatal(rel)
		}
	}
	if _, e := latest(t.Context(), nil, "", "0.5.0"); e == nil {
		t.Fatal("unbound build")
	}
}

func TestUpdatePolicy(t *testing.T) {
	if newer, err := Newer("1.0.0", "1.0.0-beta.1"); err != nil || !newer {
		t.Fatal(newer, err)
	}
	const valid = `{"version":"0.6.0","size":1024,"signature2":"test","url":"https://github.com/owner/project/releases/download/v0.6.0/tianjifeng-go-0.6.0-windows-amd64.tar.gz"}`
	pre := strings.ReplaceAll(valid, "0.6.0", "0.6.0-beta.1")
	for _, tc := range []struct {
		raw      string
		beta, ok bool
	}{
		{valid, false, true}, {pre, false, false}, {pre, true, true},
		{strings.Replace(valid, "owner/project", "other/project", 1), false, false},
		{strings.Replace(valid, "signature2", "signature", 1), false, false},
		{strings.Replace(valid, "1024", "100000000", 1), false, false},
		{strings.Replace(valid, "windows-amd64", "windows-arm64", 1), false, false},
		{strings.Replace(valid, "v0.6.0", "v0.5.0", 1), false, false},
	} {
		src := &Source{Repo: "owner/project"}
		if err := src.validate([]byte(tc.raw), tc.beta); (err == nil) != tc.ok {
			t.Fatalf("%s: %v", tc.raw, err)
		}
		if _, err := src.Open(t.Context(), "https://example.org/archive"); err == nil {
			t.Fatal("unexpected URL accepted")
		}
	}
}
