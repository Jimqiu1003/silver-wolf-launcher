package update

import "testing"

func TestIsGitHubAssetHost(t *testing.T) {
	cases := map[string]bool{
		"github.com":                           true,
		"GITHUB.COM":                           true,
		"objects.githubusercontent.com":        true,
		"release-assets.githubusercontent.com": true,
		"api.github.com":                       false,
		"codeload.github.com":                  false,
		"evil-github.com":                      false,
		"github.com.evil.example":              false,
		"":                                     false,
	}
	for host, want := range cases {
		if got := isGitHubAssetHost(host); got != want {
			t.Errorf("isGitHubAssetHost(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestParseWindowsProxyServer(t *testing.T) {
	cases := []struct {
		raw, scheme, want string
	}{
		{"127.0.0.1:7897", "https", "http://127.0.0.1:7897"},
		{"http://127.0.0.1:7897", "https", "http://127.0.0.1:7897"},
		{"http=127.0.0.1:7890;https=127.0.0.1:7897;ftp=127.0.0.1:21", "https", "http://127.0.0.1:7897"},
		{"http=127.0.0.1:7890", "https", "http://127.0.0.1:7890"},
		{"socks=127.0.0.1:1080", "https", ""},
		{"", "https", ""},
	}
	for _, c := range cases {
		u := parseWindowsProxyServer(c.raw, c.scheme)
		got := ""
		if u != nil {
			got = u.String()
		}
		if got != c.want {
			t.Errorf("parseWindowsProxyServer(%q, %q) = %q, want %q", c.raw, c.scheme, got, c.want)
		}
	}
}
