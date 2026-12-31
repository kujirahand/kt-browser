package app

import (
	"net/http"
	"testing"

	"github.com/kujirahand/kt-browser/internal/core"
)

// TestIssue5RequestGate は Issue #5 の検索URLと通常URLが送信関門を通過し、
// 類似した認証情報URLは引き続き遮断されることを確かめる。
func TestIssue5RequestGate(t *testing.T) {
	reached := 0
	f := NewFetcher()
	f.Client.Transport = roundTripFunc51(func(r *http.Request) (*http.Response, error) {
		reached++
		return &http.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": {"text/plain"}},
			Body:       http.NoBody,
			Request:    r,
		}, nil
	})

	// 1. 通常の検索語を正規化して Fetch まで通せること
	for _, query := range []string{
		"css: @media query",
		"python: @property decorator",
		"site:x.com @alice",
		"npm install: @types/node",
		"std::vector @ cppreference",
	} {
		target, err := core.NormalizeInput(query, nil)
		if err != nil {
			t.Fatalf("NormalizeInput(%q) error: %v", query, err)
		}
		before := reached
		if _, err := f.Fetch(target); err != nil || reached != before+1 {
			t.Fatalf("Fetch(%q from %q): err=%v, reached=%d (want allowed)", target, query, err, reached-before)
		}
	}

	// 2. パスに ":" と "@" を含む通常の URL が開けること
	for _, raw := range []string{
		"https://web.archive.org/web/2020/https://medium.com/@user/post",
		"https://www.google.com/maps/place/Cafe:Bar/@35.6,139.7,15z",
		"https://en.wikipedia.org/wiki/Special:Search?search=alice@example.com",
		"https://en.wikipedia.org/wiki/Help:Contents?action&from=alice@example.com",
	} {
		before := reached
		if _, err := f.Fetch(raw); err != nil || reached != before+1 {
			t.Fatalf("Fetch(%q): err=%v, reached=%d (want allowed)", raw, err, reached-before)
		}
	}

	// 3. 類似した認証情報を含むパス・クエリは引き続き遮断されること
	for _, raw := range []string{
		"https://web.archive.org/web/2020/https://user:secret@medium.com/post",
		"https://example.test/user:sec/@intranet",
		"https://www.google.com/maps/place/Cafe:Bar/secret@example.com",
		// 認証文脈の語でない普通のユーザー名でも、"?" や "/" を含むパスワードを送らない
		"https://example.test/bob:sec?ret@example.com",
		"https://example.test/x?q=bob:sec&ret@intranet",
		"https://example.test/bob:secret/@example.com",
		"https://bob：secret/@example.com",
		"https://example.test/docs/bob:sec/ret/@example.com",
		core.SearchURL("bob: @secret@intranet"),
		core.SearchURL("site:secret @intranet"),
		core.SearchURL("user::secret @ intranet"),
		core.SearchURL("site:secret@example.com"),
		core.SearchURL("user: @intranet"),
	} {
		before := reached
		if _, err := f.Fetch(raw); err == nil || reached != before {
			t.Fatalf("Fetch(%q): err=%v, reached=%d (want blocked)", raw, err, reached-before)
		}
	}
}
