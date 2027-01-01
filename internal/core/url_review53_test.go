package core

import (
	"net/url"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/kt-browser/internal/testenv"
)

func TestReview53MultiEncodedCredentials(t *testing.T) {
	base, _ := url.Parse("https://example.test/page")
	blocked := []struct {
		input string
		base  *url.URL
	}{
		{"user%253Asecret%2540intranet", nil},
		{"lookup user%253Asecret%2540intranet", nil},
		{"user%25253Asecret%252540intranet", nil},
		{"user%25EF%25BC%259Asecret%25EF%25BC%25A0intranet", nil},
		{"?q=user%253Asecret%2540intranet", base},
	}
	for _, tc := range blocked {
		if got, err := NormalizeInput(tc.input, tc.base); err == nil {
			t.Fatalf("NormalizeInput(%q) = %q, want error", tc.input, got)
		}
	}
	// 通常のパーセントエンコード検索語は通す
	if got, err := NormalizeInput("hello%2520world", nil); err != nil || got != SearchURL("hello%2520world") {
		t.Fatalf("NormalizeInput(safe) = %q, %v", got, err)
	}
}

func TestReview53FirstSegmentContextWord(t *testing.T) {
	allowed := []string{
		"https://example.test/docs:stable alice@example.com",
		"see https://example.test/docs:stable alice@example.com",
		"see https://example.test/api:latest alice@example.com",
		"see https://example.test/release:canary alice@example.com",
	}
	for _, input := range allowed {
		got, err := NormalizeInput(input, nil)
		if err != nil || got != SearchURL(input) {
			t.Fatalf("NormalizeInput(%q) = %q, %v, want search URL", input, got, err)
		}
	}
	blocked := []string{
		"open https://example.test/user:my secret@example.com",
		"open https://example.test/login:my secret@example.com",
		"open https://example.test/auth:my secret@example.com",
		"open https://example.test/admin:my secret@example.com",
		"open https://example.test/docs:stable@intranet",
	}
	for _, input := range blocked {
		if got, err := NormalizeInput(input, nil); err == nil {
			t.Fatalf("NormalizeInput(%q) = %q, want error", input, got)
		}
	}
}

func TestReview53LargeHrefLowAllocation(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	base, _ := url.Parse("https://example.test/dir/")
	hugeHref := "/user:" + strings.Repeat("a", 200000) + "@example.test"
	htmlSrc := `<p><a href="` + hugeHref + `">Huge</a> <a href="/ok">OK</a></p>`

	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	start := time.Now()
	page, err := Render(strings.NewReader(htmlSrc), base, false, 80)
	elapsed := time.Since(start)
	runtime.ReadMemStats(&after)

	if err != nil {
		t.Fatalf("Render error: %v", err)
	}
	if len(page.Links) != 1 || page.Links[0].URL != "https://example.test/ok" {
		t.Fatalf("Links = %#v, want only /ok", page.Links)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("Render took %v", elapsed)
	}
	// 大きな href で検査器の巨大補助配列が作られていないことを確認（200KB の href に対して 10MB 未満）
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 10<<20 {
		t.Fatalf("allocated %d bytes for 200KB href", allocated)
	}
}
