package core

import (
	"net/url"
	"testing"
)

func TestNormalizeInputReview49(t *testing.T) {
	base, _ := url.Parse("https://example.test/page")
	for _, tc := range []struct {
		input string
		base  *url.URL
	}{
		{"?q=user%3Asecret%40intranet", base},
		{"?q=user:secret@intranet", base},
		{"lookup user%3Asecret%40example.test %zz", nil},
		{"open https://a.example/user:my secret@b.example", nil},
	} {
		if got, err := NormalizeInput(tc.input, tc.base); err == nil || got != "" {
			t.Errorf("%q: got %q, %v; want error", tc.input, got, err)
		}
	}
	for _, tc := range []struct {
		input string
		base  *url.URL
		want  string
	}{
		{"see https://example.test/Help:Contents alice@example.com", nil, SearchURL("see https://example.test/Help:Contents alice@example.com")},
		{"?q=alice@example.com", base, "https://example.test/page?q=alice@example.com"},
		{"../other", base, "https://example.test/other"},
	} {
		if got, err := NormalizeInput(tc.input, tc.base); err != nil || got != tc.want {
			t.Errorf("%q: got %q, %v; want %q", tc.input, got, err, tc.want)
		}
	}
}
