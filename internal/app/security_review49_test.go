package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestReview49RedactionAndInput(t *testing.T) {
	for _, raw := range []string{"https://example.test/?next=https%3A%2F%2Fuser%3Asecret%40other.test", "?next=user:sec://ret@other.test"} {
		for _, got := range []string{displayURL(raw), redactURLPasswords(raw)} {
			if strings.Contains(got, "secret") || strings.Contains(got, "sec://ret") || !strings.Contains(got, "****") {
				t.Errorf("redaction %q: %q", raw, got)
			}
		}
	}
	a, _ := newTestApp(t, 80, 24)
	a.enterURLMode()
	a.input = []rune("user%3Asecret%40example.test")
	a.submitInput()
	if len(a.input) != 0 {
		t.Fatalf("input retained: %q", a.input)
	}
}

func TestReview49RedirectCredentials(t *testing.T) {
	received := false
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { received = true }))
	defer destination.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", strings.Replace(destination.URL, "http://", "http://user:secret@", 1))
		w.WriteHeader(http.StatusFound)
	}))
	defer source.Close()
	if _, err := NewFetcher().Fetch(source.URL); err == nil || received {
		t.Fatalf("err=%v received=%v", err, received)
	}
}

func TestReview49RelativeRedirectDropsCredentials(t *testing.T) {
	var auth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/next", http.StatusFound)
			return
		}
		auth = r.Header.Get("Authorization")
		fmt.Fprint(w, "ok")
	}))
	defer server.Close()
	target := strings.Replace(server.URL, "http://", "http://user:pass@", 1)
	if _, err := NewFetcher().Fetch(target); err != nil || auth != "" {
		t.Fatalf("err=%v authorization=%q", err, auth)
	}
}

func TestReview49WideInputMinimum(t *testing.T) {
	for _, tc := range []struct {
		m     mode
		width int
	}{{modeURL, 7}, {modeCommand, 3}} {
		a, screen := newTestApp(t, tc.width, 24)
		a.enterInput(tc.m)
		if a.mode != modeView {
			t.Fatalf("width %d accepted", tc.width)
		}
		screen.SetSize(tc.width+1, 24)
		a.enterInput(tc.m)
		a.handleInputKey(tcell.NewEventKey(tcell.KeyRune, '\u65e5', 0))
		a.draw()
		y := 1
		if tc.m == modeCommand {
			y = 22
		}
		if !strings.Contains(rowText(screen, y, tc.width+1), "\u65e5") {
			t.Fatalf("wide character missing: %q", rowText(screen, y, tc.width+1))
		}
	}
}

func TestReview49SameHostRedirectRejectedImmediately(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Location", "//:secret@"+r.Host+"/next")
		w.WriteHeader(http.StatusFound)
	}))
	defer server.Close()
	_, err := NewFetcher().Fetch(server.URL)
	if err == nil || calls != 1 || strings.Contains(err.Error(), "secret") {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}
