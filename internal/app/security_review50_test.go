package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
)

func TestReview50QueryGate(t *testing.T) {
	var bad atomic.Int32
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			bad.Add(1)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, srv.URL+"/bad?q=user%3Asecret%40intranet", http.StatusFound)
		case "/refresh":
			fmt.Fprint(w, `<meta http-equiv="refresh" content="0;url=/bad?q=user%3Asecret%40intranet">`)
		case "/base":
			fmt.Fprintf(w, `<base href="%s/bad?q=user%%3Asecret%%40intranet"><meta http-equiv="refresh" content="0;url=#x">`, srv.URL)
		}
	}))
	defer srv.Close()
	for _, path := range []string{"/bad?q=user%3Asecret%40intranet", "/redirect", "/refresh", "/base"} {
		t.Run(path, func(t *testing.T) {
			_, err := NewFetcher().Fetch(srv.URL + path)
			if err == nil {
				t.Fatal("expected rejection")
			}
			if bad.Load() != 0 {
				t.Fatalf("unsafe requests = %d", bad.Load())
			}
		})
	}
	base, _ := url.Parse(srv.URL + "/page")
	for _, markup := range []string{`<a href="` + srv.URL + `/bad?q=user%3Asecret%40intranet">x</a>`, `<base href="` + srv.URL + `/bad?q=user%3Asecret%40intranet"><a href="#x">x</a>`} {
		page, err := core.Render(strings.NewReader(markup), base, false, 80)
		if err != nil {
			t.Fatal(err)
		}
		for _, link := range page.Links {
			_, _ = NewFetcher().Fetch(link.URL)
		}
		if bad.Load() != 0 {
			t.Fatal("unsafe link requested")
		}
	}
}

func TestReview50RelativeUserinfo(t *testing.T) {
	var auth []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = append(auth, r.Header.Get("Authorization"))
		fmt.Fprint(w, "ok")
	}))
	defer srv.Close()
	base, _ := url.Parse(strings.Replace(srv.URL, "http://", "http://user:secret@", 1) + "/page")
	f := NewFetcher()
	if _, err := f.Fetch(base.String()); err != nil {
		t.Fatal(err)
	}
	next, err := core.NormalizeInput("/next", base)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Fetch(next); err != nil {
		t.Fatal(err)
	}
	page, err := core.Render(strings.NewReader(`<a href="/next">next</a>`), base, false, 80)
	if err != nil || len(page.Links) != 1 {
		t.Fatalf("links: %+v, %v", page, err)
	}
	if _, err = f.Fetch(page.Links[0].URL); err != nil {
		t.Fatal(err)
	}
	if len(auth) != 3 || auth[0] == "" || auth[1] != "" || auth[2] != "" {
		t.Fatalf("Authorization headers: %q", auth)
	}
}

func TestReview50RedactedBars(t *testing.T) {
	raw := "https://example.test/?next=https%3A%2F%2Fuser%3Asec%20ret%40other.test"
	if got := redactAuthorities(raw); strings.Contains(got, "sec%20ret") || !strings.Contains(got, "****") {
		t.Fatalf("redaction = %q", got)
	}
	a, screen := newTestApp(t, 240, 24)
	a.res = &Result{FinalURL: raw}
	a.page = &core.Page{Title: "Title https://user:secret@other.test"}
	a.setStatus("loading: " + displayURL(raw))
	a.draw()
	for _, y := range []int{0, 23} {
		row := rowText(screen, y, 240)
		if strings.Contains(row, "sec%20ret") || strings.Contains(row, "secret") || !strings.Contains(row, "****") {
			t.Errorf("row %d = %q", y, row)
		}
	}
}

func TestReview50OpenCandidateClearsTruncation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ok") }))
	defer srv.Close()
	a, s := newTestApp(t, 80, 24)
	a.enterCommandMode()
	a.input = []rune(strings.Repeat("x", maxInputRunes))
	a.cursor = len(a.input)
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, 'x', 0))
	if !a.inputTruncated {
		t.Fatal("expected truncation")
	}
	a.draw()
	y := 0
	for !strings.Contains(rowText(s, y, 80), ":open URL") {
		if y++; y == 24 {
			t.Fatal("一覧に open がない")
		}
	}
	a.handleMouse(tcell.NewEventMouse(1, y, tcell.Button1, 0))
	if a.inputTruncated || string(a.input) != "open " {
		t.Fatalf("input = %q, truncated = %v", string(a.input), a.inputTruncated)
	}
	for _, r := range srv.URL {
		a.handleKey(tcell.NewEventKey(tcell.KeyRune, r, 0))
	}
	a.handleKey(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
	if a.res == nil || a.res.FinalURL != srv.URL {
		t.Fatalf("result = %v, status = %q", a.res, a.status)
	}
}
