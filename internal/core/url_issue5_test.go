package core

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/kt-browser/internal/testenv"
)

// TestIssue5AllowedAndBlockedSearches は Issue #5 で挙げられた通常の検索語が通ることと、
// 類似した認証情報パターンが引き続き遮断されることを確かめる。
func TestIssue5AllowedAndBlockedSearches(t *testing.T) {
	allowed := []string{
		"css: @media query",
		"python: @property decorator",
		"site:x.com @alice",
		"npm install: @types/node",
		"std::vector @ cppreference",
		// 類似の通常の検索語
		"css:\u3000@media query",
		"filetype:pdf @team",
		"std::chrono::system_clock @ docs",
		"tokio::spawn @team",
	}
	for _, input := range allowed {
		got, err := NormalizeInput(input, nil)
		if err != nil || got != SearchURL(input) {
			t.Errorf("NormalizeInput(%q) = %q, %v; want %q", input, got, err, SearchURL(input))
		}
	}

	blocked := []string{
		// コロン直後の空白＋"@" でも認証文脈語・ドメイン付き・IPv6・前の語に "@" は遮断を維持する
		"user: @intranet",
		"css: @example.com",
		"css: @[::1]/",
		"alice@corp.com: @intranet",
		// 検索演算子でも同一語内 "@" やドメイン付きホストは遮断を維持する
		"lookup site:secret@example.com",
		"site:secret @example.com",
		"site:secret @[::1]/",
		// "::" でも認証文脈語・同一語内 "@"・ドメイン付き・後続の単一コロンは遮断を維持する
		"user::secret @ intranet",
		"lookup std::vector@example.com",
		"lookup std::vector@intranet",
		"std::vector secret@intranet",
		"std::vector @example.com",
		"std::vector @[::1]/",
		"std::vector:secret @intranet",
	}
	for _, input := range blocked {
		if got, err := NormalizeInput(input, nil); err == nil || got != "" {
			t.Errorf("NormalizeInput(%q) = %q, %v; want error", input, got, err)
		}
	}
	for _, input := range []string{"site:secret@example.com", "std::vector@example.com", "std::vector@intranet"} {
		if !ContainsDecodedCredentials(input) {
			t.Errorf("ContainsDecodedCredentials(%q) = false; want true", input)
		}
	}
}

// TestIssue5RelativeLinksAndPaths は Issue #5 のパス・相対リンクが正しく解決・許可され、
// 認証情報を含むパス・相対リンクは引き続き遮断されることを確かめる。
func TestIssue5RelativeLinksAndPaths(t *testing.T) {
	archiveBase, _ := url.Parse("https://web.archive.org/web/")
	wikiBase, _ := url.Parse("https://en.wikipedia.org/wiki/Main_Page")
	mapsBase, _ := url.Parse("https://www.google.com/maps")

	allowedRel := []struct {
		href string
		base *url.URL
		want string
	}{
		{"/web/2020/https://medium.com/@user/post", archiveBase, "https://web.archive.org/web/2020/https://medium.com/@user/post"},
		{"/wiki/Special:Search?search=alice@example.com", wikiBase, "https://en.wikipedia.org/wiki/Special:Search?search=alice@example.com"},
		{"/maps/place/Cafe:Bar/@35.6,139.7,15z", mapsBase, "https://www.google.com/maps/place/Cafe:Bar/@35.6,139.7,15z"},
	}
	for _, tc := range allowedRel {
		// アドレス欄からの相対参照入力
		if got, err := NormalizeInput(tc.href, tc.base); err != nil || got != tc.want {
			t.Errorf("NormalizeInput(%q) = %q, %v; want %q", tc.href, got, err, tc.want)
		}
		// ページ内の相対リンク
		page, err := Render(strings.NewReader(`<a href="`+tc.href+`">link</a>`), tc.base, false, 80)
		if err != nil {
			t.Fatalf("Render(%q) error: %v", tc.href, err)
		}
		if len(page.Links) != 1 || page.Links[0].URL != tc.want {
			t.Errorf("Render(%q) links = %#v; want %q", tc.href, page.Links, tc.want)
		}
	}

	blockedRel := []struct {
		href string
		base *url.URL
	}{
		{"/web/2020/https://user:secret@medium.com/post", archiveBase},
		{"/user:sec?ret@example.com", wikiBase},
		{"/user:sec/@intranet", mapsBase},
		{"/user:/@intranet", mapsBase},
		{"/user://@intranet", mapsBase},
		{"/maps/place/Cafe:Bar/secret@example.com", mapsBase},
		{"#a:b@c", wikiBase},
	}
	for _, tc := range blockedRel {
		if got, err := NormalizeInput(tc.href, tc.base); err == nil || got != "" {
			t.Errorf("NormalizeInput(%q) = %q, %v; want error", tc.href, got, err)
		}
		page, err := Render(strings.NewReader(`<a href="`+tc.href+`">link</a>`), tc.base, false, 80)
		if err != nil {
			t.Fatalf("Render(%q) error: %v", tc.href, err)
		}
		if len(page.Links) != 0 {
			t.Errorf("Render(%q) links = %#v; want blocked (0 links)", tc.href, page.Links)
		}
	}
}

// TestIssue5LinearTime は "::" や ": " を大量に含む入力でも線形時間で終わることを確かめる。
func TestIssue5LinearTime(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	const n = 40000
	for _, input := range []string{
		strings.Repeat("a::", n) + " @example.com",
		strings.Repeat("css: ", n) + "@media",
		strings.Repeat("site:x ", n) + "@alice",
		"/maps/" + strings.Repeat("a:b/", n) + "@35.6,139.7,15z",
	} {
		start := time.Now()
		ContainsDecodedCredentials(input)
		if d := time.Since(start); d > 2*time.Second {
			t.Errorf("input %.20q... (%d bytes) took %v", input, len(input), d)
		}
	}
}

// TestIssue5SplitAndSlashedSecrets は、認証文脈の語でない普通のユーザー名でも、パスワード内の "?" "#" "&" "/" "@" で
// 判定をすり抜けないことと、似た形の通常の入力を拒否しないことを確かめる。
func TestIssue5SplitAndSlashedSecrets(t *testing.T) {
	base, _ := url.Parse("https://site.test/dir/page")
	links := func(href string) int {
		page, err := Render(strings.NewReader(`<a href="`+href+`">link</a>`), base, false, 80)
		if err != nil {
			t.Fatalf("Render(%q) error: %v", href, err)
		}
		return len(page.Links)
	}
	for _, input := range []string{
		"/bob:sec?ret@example.com",
		"/docs/bob:sec?ret@intranet",
		"./bob:sec?ret@example.com",
		"/bob:sec?ret%40example.com",
		"/bob%3Asec?ret@example.com",
		"/bob：sec?ret＠example.com",
		"/bob:sec?=ret@example.com",
		"/bob:sec?r&et@example.com",
		"/bob:sec?ret@example.com?a=b",
		"/bob:sec#ret@example.com",
		"/bob:sec?r#et@example.com",
		"?q=bob:sec#ret@intranet",
		"?q=bob:sec&ret@intranet",
		"/bob:secret/@example.com",
		"/docs/bob:secret/@intranet",
		"/docs/bob:sec/ret/@example.com",
		"/bob:secret/@35.example.com",
		"/bob:secret/@35.6,139.7@example.com",
		"/user: @intranet",
		"/docs/password: ＠intranet",
		"?q=user: @intranet",
	} {
		if got, err := NormalizeInput(input, base); err == nil || got != "" {
			t.Errorf("NormalizeInput(%q) = %q, %v; want error", input, got, err)
		}
		if links(input) != 0 {
			t.Errorf("Render(%q) registered a link; want blocked", input)
		}
	}
	for _, input := range []string{
		"/wiki/Special:Search?search=alice@example.com",
		"/wiki/Help:Contents?from=alice@example.com&lang=ja",
		"/wiki/Help:Contents?action&from=alice@example.com",
		"/wiki/Help:Contents?printable#section",
		"/wiki/Help:Contents#to=alice@example.com",
		"?t=a:b&email=alice@example.com",
		"/docs/page?alice@example.com",
		"/maps/place/Cafe:Bar/@-35.6,139.7,15z/data=x",
	} {
		if _, err := NormalizeInput(input, base); err != nil {
			t.Errorf("NormalizeInput(%q) error: %v; want allowed", input, err)
		}
		if links(input) != 1 {
			t.Errorf("Render(%q) links != 1; want allowed", input)
		}
	}
	// 全角の記号を含む権限部はホスト名として扱われるので、リンクにも送信関門にも通さない。
	for _, href := range []string{"//bob：secret/@intranet", "//bob:secret＠example.com/", "//bob：secret＠example.com/"} {
		if links(href) != 0 {
			t.Errorf("Render(%q) registered a link; want blocked", href)
		}
	}
	if links("//example.com/docs") != 1 {
		t.Error("通常の // リンクが登録されない")
	}
	for _, input := range []string{
		"docs/bob:secret/@example.com",
		"https://h.test/password: @localhost:8080",
		"bob: @secret@intranet",
		"bob: @secret @example.com",
		"bob: @secret @intranet",
		"site:secret @intranet",
		"site:x.com @secret@intranet",
	} {
		if got, err := NormalizeInput(input, nil); err == nil || got != "" {
			t.Errorf("NormalizeInput(%q) = %q, %v; want error", input, got, err)
		}
	}
	for _, input := range []string{"site:x.com/blog @alice", "SITE:example.co.jp @alice"} {
		if got, err := NormalizeInput(input, nil); err != nil || got != SearchURL(input) {
			t.Errorf("NormalizeInput(%q) = %q, %v; want search", input, got, err)
		}
	}
}

// TestIssue5SplitLinearTime は部品やコロンが多い URL でも線形時間で判定が終わることを確かめる。
func TestIssue5SplitLinearTime(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	const n = 40000
	for _, u := range []*url.URL{
		{Path: "/a:b", RawQuery: strings.Repeat("a&", n) + "b"},
		{Path: "/a:b", RawQuery: strings.Repeat("k=a:b&c&", n)},
		{Path: "/" + strings.Repeat("a:b/", n) + "@35." + strings.Repeat("6", n) + ",139.7"},
		{Path: "/x", RawQuery: "q=" + strings.Repeat("site:x.com ", n) + "@alice"},
	} {
		start := time.Now()
		_ = CheckURLCredentials(u, true)
		if d := time.Since(start); d > 2*time.Second {
			t.Errorf("%.20q?%.20q took %v", u.Path, u.RawQuery, d)
		}
	}
}
