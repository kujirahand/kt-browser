package core

import (
	"net/url"
	"testing"
)

func TestNormalizeInputReview48(t *testing.T) {
	base, err := url.Parse("https://example.com/dir/page")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		input string
		base  *url.URL
	}{
		{"?q=user:secret@intranet", base},
		{"?q=foo:bar@example.com", base},
		{"./x?q=user:pw@example.com", base},
		{"#a:b@c", base},
		{"open https://a.example/user:my secret@b.example", nil},
		{"user%3Asecret@example.com", nil},
		{"user%3Asecret%40example.com", nil},
	} {
		if got, err := NormalizeInput(tc.input, tc.base); err == nil || got != "" {
			t.Errorf("NormalizeInput(%q) = %q, %v; want error", tc.input, got, err)
		}
	}
	for _, tc := range []struct {
		input, want string
		base        *url.URL
	}{
		{"?q=10:30", "https://example.com/dir/page?q=10:30", base},
		{"?q=alice@example.com", "https://example.com/dir/page?q=alice@example.com", base},
		{"https://en.wikipedia.org/wiki/Help:Contents alice@example.com", SearchURL("https://en.wikipedia.org/wiki/Help:Contents alice@example.com"), nil},
		{"connect to server:8080 @team", SearchURL("connect to server:8080 @team"), nil},
		{"server:8080/x", "https://server:8080/x", nil},
		{"hello%20world", SearchURL("hello%20world"), nil},
		{"alice%40example.com", SearchURL("alice%40example.com"), nil},
	} {
		if got, err := NormalizeInput(tc.input, tc.base); err != nil || got != tc.want {
			t.Errorf("NormalizeInput(%q) = %q, %v; want %q", tc.input, got, err, tc.want)
		}
	}
}
