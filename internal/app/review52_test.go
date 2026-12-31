package app

import (
	"net/http"
	"strings"
	"testing"

	"github.com/kujirahand/kt-browser/internal/core"
)

func TestReview52RequestGate(t *testing.T) {
	reached := 0
	f := NewFetcher()
	f.Client.Transport = roundTripFunc51(func(r *http.Request) (*http.Response, error) {
		reached++
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/plain"}}, Body: http.NoBody, Request: r}, nil
	})
	for _, path := range []string{"/user%EF%BC%9Asecret%EF%BC%A0intranet", "/user:sec/ret@intranet"} {
		before := reached
		if _, err := f.Fetch("https://example.test" + path); err == nil || reached != before {
			t.Fatalf("blocked %q: %v, reached %d", path, err, reached)
		}
	}
	for _, path := range []string{"/wiki/Help:Contents", "/@user/profile"} {
		before := reached
		if _, err := f.Fetch("https://example.test" + path); err != nil || reached != before+1 {
			t.Fatalf("allowed %q: %v, reached %d", path, err, reached)
		}
	}
	query := "see https://example.test/Help:Contents alice@example.com"
	normalized, err := core.NormalizeInput(query, nil)
	if err != nil {
		t.Fatal(err)
	}
	before := reached
	if _, err := f.Fetch(normalized); err != nil || reached != before+1 {
		t.Fatalf("search: %v, reached %d", err, reached)
	}
	before = reached
	if _, err := f.Fetch(core.SearchURL("lookup user:abc/my secret@intranet")); err == nil || reached != before {
		t.Fatalf("unsafe search: %v, reached %d", err, reached)
	}
	if _, err := core.NormalizeInput("lookup user:abc/my secret@intranet", nil); err == nil {
		t.Fatal("unsafe search normalized")
	}
}

func TestReview52FragmentRedactedDuringOpen(t *testing.T) {
	a, screen := newTestApp(t, 200, 24)
	target := "https://example.test/#user:%20secret@example.test"
	a.fetcher.Client.Transport = roundTripFunc51(func(r *http.Request) (*http.Response, error) {
		row := rowText(screen, 23, 200)
		if strings.Contains(row, "secret") || !strings.Contains(row, "****") {
			t.Errorf("loading row: %q", row)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/plain"}}, Body: http.NoBody, Request: r}, nil
	})
	a.open(target)
	if a.res == nil {
		t.Fatalf("open failed: %s", a.status)
	}
	a.draw()
	row := rowText(screen, 0, 200)
	if strings.Contains(row, "secret") || !strings.Contains(row, "****") {
		t.Errorf("top row: %q", row)
	}
}
