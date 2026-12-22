package updates

import (
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Values 0 and 1 were saved by older releases. Do not silently opt direct
// downloads into a third-party proxy when loading those preferences.
const (
	Direct = iota
	ProxyOnly
	Automatic
)

// Mirror is an optional publisher-provided HTTPS base for GitHub release paths.
var Mirror string

var Proxies = [...]string{"https://gh-proxy.com", "https://gh-proxy.org", "https://ghfast.top"}

var prefixPattern = regexp.MustCompile(`^https://[a-zA-Z0-9.-]+(:[0-9]{1,5})?(/[a-zA-Z0-9._~-]+)*$`)

// Accept only a base URL. Credentials, query strings, fragments and escaped
// paths have no place in the prefix prepended to a public release URL.
func ValidPrefix(raw string) bool {
	if len(raw) > 256 || !prefixPattern.MatchString(raw) {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.Contains(u.Hostname(), ".") || strings.Contains(u.Hostname(), "..") {
		return false
	}
	if p := u.Port(); p != "" {
		port, err := strconv.ParseUint(p, 10, 16)
		if err != nil || port == 0 {
			return false
		}
	}
	for _, label := range strings.Split(u.Hostname(), ".") {
		if label == "" || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
	}
	for _, part := range strings.Split(u.Path, "/") {
		if part == "." || part == ".." {
			return false
		}
	}
	return true
}

func (s *Source) addresses() []string {
	switch s.Route {
	case Direct:
		return []string{s.URL}
	case ProxyOnly, Automatic:
	default:
		return nil
	}
	proxy := s.Proxy
	if proxy == "" {
		proxy = Proxies[0]
	}
	if !ValidPrefix(proxy) {
		return nil
	}
	if s.Route == ProxyOnly {
		return []string{proxy + "/" + s.URL}
	}

	urls := []string{s.URL}
	if ValidPrefix(Mirror) {
		urls = append(urls, Mirror+strings.TrimPrefix(s.URL, "https://github.com"))
	}
	for _, base := range append([]string{proxy}, Proxies[:]...) {
		address := base + "/" + s.URL
		if !slices.Contains(urls, address) {
			urls = append(urls, address)
		}
	}
	return urls
}
