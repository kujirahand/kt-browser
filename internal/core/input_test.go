package core

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/kt-browser/internal/testenv"
)

func TestResolveInput(t *testing.T) {
	base, _ := url.Parse("https://site.test/dir/page")
	const pass, confirm, reject = "pass", "confirm", "reject"
	for _, tc := range []struct{ input, want string }{
		// 確認なしで開く
		{"", pass},
		{"hello world", pass},
		{"css: @media query", pass},
		{"site:x.com @alice", pass},
		{"std::vector push_back", pass},
		{"connect to [::1]:8080 @team", pass},
		{"Note: contact alice@example.com", pass},
		{"meeting 10:30 @station", pass},
		{"example.com/docs", pass},
		{"user:secret@example.com", pass}, // URL の正規の位置の認証情報（Basic 認証）
		{"https://user:secret@example.com/", pass},
		{"https://example.com/?q=10:30", pass},
		{"https://example.com/search?mail=alice@example.com", pass},
		{"https://example.com/#a:b@c", pass}, // フラグメントは送信しない
		{"https://www.google.com/maps/place/Cafe:Bar/@35.6,139.7,15z?entry=ttu", pass},
		{"https://web.archive.org/web/2020/https://medium.com/@user/post", pass},
		{"/wiki/Help:Contents?page=1", pass},
		{"https://en.cppreference.com/w/cpp/container/std::vector", pass},
		{"https://example.com/std::vector?mail=alice@example.com", confirm}, // "/bob:sec?r=et@..." と同じ形
		// 曖昧なので確認する
		{"bob: my secret @example.com", confirm},
		{"user:my secret@intranet", confirm},
		{"bob: @secret @example.com", confirm},
		{"site:secret @intranet", confirm},
		{"bob::secret @intranet", confirm},
		{"std::vector @ cppreference", confirm},
		{"bob%3A%3Asecret @intranet", confirm},
		{"bob：：secret ＠intranet", confirm},
		{"/bob:sec?ret@example.com", confirm},
		{"/bob:sec?r=et@example.com", confirm},
		{"/bob:sec#ret@example.com", confirm},
		{"?q=user:my secret@intranet", confirm},
		{"/wiki/Special:Search?search=alice@example.com", confirm},
		{"https://h.test/bob:sec?ret@example.com", confirm},
		{"https://h.test/bob:sec?r=et@example.com", confirm},
		{"https://h.test/bob:sec#ret@example.com", confirm},
		{"https://h.test/bob::secret%20%40intranet", confirm},
		{"https://h.test/?q=bob::secret+%40intranet", confirm},
		{"/bob::secret%20%40intranet", confirm},
		// 明らかなので拒否する
		{"lookup user:secret@example.com", reject},
		{"docs/bob:secret/@example.com", reject},
		{"lookup user%3Asecret%40intranet", reject},
		{"lookup user%253Asecret%2540intranet", reject},
		{"user：secret＠example.com", reject},
		{"https://user:my secret@example.com/", reject},
		{"/bob:secret@example.com", reject},
		{"/user:sec?ret@example.com", reject},
		{"?q=bob:secret@intranet", reject},
		{"#a:b@c", reject},
		{"https://h.test/bob:secret@example.com", reject},
		{"https://h.test/user:sec?ret@example.com", reject},
		{"https://bob：secret/@example.com", reject},
		{"mailto:alice", reject},
	} {
		got, err := ResolveInput(tc.input, base)
		result := pass
		if err != nil {
			result = reject
			if got.URL != "" || strings.Contains(err.Error(), "secret") {
				t.Errorf("ResolveInput(%q) = %+v, %v; エラーに入力を含めない", tc.input, got, err)
			}
		} else if got.Confirm {
			result = confirm
		}
		if result != tc.want {
			t.Errorf("ResolveInput(%q) = %s (%+v, %v), want %s", tc.input, result, got, err, tc.want)
		}
	}
}

func TestResolveInputSearch(t *testing.T) {
	for _, input := range []string{"hello world", " bob: my secret @example.com "} {
		got, err := ResolveInput(input, nil)
		if err != nil || !got.Search || got.URL != SearchURL(strings.TrimSpace(input)) {
			t.Errorf("ResolveInput(%q) = %+v, %v", input, got, err)
		}
	}
}

func TestResolveInputLinearTime(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	base, _ := url.Parse("https://site.test/")
	const n = 40000
	for _, input := range []string{
		strings.Repeat("a::", n) + "b @intranet",
		strings.Repeat("a::b ", n) + "@intranet",
		strings.Repeat("a:b ", n) + "@example.com",
		strings.Repeat("a ", n) + "a:b c@example.com",
		"/a:b?" + strings.Repeat("k=a:b&", n) + "c=d@example.com",
		"https://h.test/" + strings.Repeat("a:b/", n) + "?c=d@example.com",
	} {
		start := time.Now()
		_, _ = ResolveInput(input, base)
		if d := time.Since(start); d > 2*time.Second {
			t.Errorf("input %.20q... took %v", input, d)
		}
	}
}
