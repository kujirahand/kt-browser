package app

import (
	"net/http"
	"strings"
	"testing"

	"github.com/kujirahand/kt-browser/internal/core"
)

func TestReview53PathQueryCredentialGate(t *testing.T) {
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
	blocked := []string{
		"https://example.test/user:sec?ret@example.test",
		"https://example.test/user%3Asec?ret%40example.test",
		"https://example.test/user%253Asec?ret%2540example.test",
		"https://example.test/user:sec?a=1&b=ret@example.test",
		"https://example.test/app/login:sec?ret@example.test",
		"https://example.test/user%25253Asec?ret%252540example.test",
		"https://example.test/user%EF%BC%9Asec?ret%EF%BC%A0example.test",
	}
	for _, raw := range blocked {
		before := reached
		if _, err := f.Fetch(raw); err == nil || reached != before {
			t.Fatalf("Fetch(%q): err=%v, reached=%d (want blocked)", raw, err, reached-before)
		}
	}
	allowed := []string{
		"https://example.test/wiki/Help:Contents?page=1",
		"https://en.wikipedia.org/wiki/Special:Search?search=alice@example.com",
		"https://web.archive.org/web/2020/https://example.com/a?mail=a@example.com",
		"https://github.com/a/b/compare/main...user:branch?x=@me",
		core.SearchURL("see https://example.test/docs:stable alice@example.com"),
		core.SearchURL("see https://example.test/Help:Contents alice@example.com"),
	}
	for _, raw := range allowed {
		before := reached
		if _, err := f.Fetch(raw); err != nil || reached != before+1 {
			t.Fatalf("Fetch(%q): err=%v, reached=%d (want allowed)", raw, err, reached-before)
		}
	}
}

func TestReview53RedactDoubleSlashPassword(t *testing.T) {
	cases := []string{
		"#user:%2F%2Fsecret@example.test",
		"https://example.test/#user:%2F%2Fsecret@example.test",
		"https://user://secret@example.test/",
		`Get "https://user://secret@example.test/": failed`,
		"<title>https://user://secret@example.test/</title>",
		"user%3A%2F%2Fsecret%40example.test",
	}
	for _, raw := range cases {
		for name, got := range map[string]string{
			"displayURL":         displayURL(raw),
			"redactURLPasswords": redactURLPasswords(raw),
			"redactAuthorities":  redactAuthorities(raw),
		} {
			if strings.Contains(got, "secret") || !strings.Contains(got, "****") {
				t.Errorf("%s(%q) = %q", name, raw, got)
			}
		}
	}
	// 通常のスキーム＋ユーザー名のみ（パスワードなし）は壊さない
	for _, unchanged := range []string{
		"https://admin@example.test/",
		"https://a.example/go?next=https://u2@b.example/",
	} {
		if got := redactURLPasswords(unchanged); got != unchanged {
			t.Errorf("redactURLPasswords(%q) = %q, want unchanged", unchanged, got)
		}
	}
}
