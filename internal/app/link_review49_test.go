package app

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/kujirahand/kt-browser/internal/core"
)

func TestRelativeCredentialLinksDoNotRequest(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1) }))
	defer srv.Close()
	base, _ := url.Parse(srv.URL + "/page")
	for _, href := range []string{"?q=user:secret@intranet", "?q=user%3Asecret%40intranet"} {
		t.Run(href, func(t *testing.T) {
			a, _ := newTestApp(t, 80, 24)
			page, err := core.Render(strings.NewReader(`<a href="`+href+`">bad</a>`), base, false, 80)
			if err != nil {
				t.Fatal(err)
			}
			a.page = page
			if len(page.Links) != 0 {
				t.Fatalf("unsafe link retained: %+v", page.Links)
			}
			a.follow(1)
			a.handleKey(tcell.NewEventKey(tcell.KeyRune, '0', 0))
			a.handleKey(tcell.NewEventKey(tcell.KeyRune, '1', 0))
			a.draw()
			_, top, _ := a.layout()
			a.click(0, top)
			if got := requests.Load(); got != 0 {
				t.Fatalf("requests = %d, want 0", got)
			}
		})
	}
	for _, href := range []string{"/next", "?q=alice@example.com"} {
		t.Run(href, func(t *testing.T) {
			a, _ := newTestApp(t, 80, 24)
			page, err := core.Render(strings.NewReader(`<a href="`+href+`">good</a>`), base, false, 80)
			if err != nil {
				t.Fatal(err)
			}
			a.page = page
			if len(page.Links) != 1 {
				t.Fatalf("links = %+v", page.Links)
			}
			before := requests.Load()
			a.follow(1)
			if got := requests.Load(); got != before+1 {
				t.Fatalf("requests = %d, want %d", got, before+1)
			}
		})
	}
}
