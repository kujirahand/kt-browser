package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/kujirahand/kt-browser/internal/core"
)

func TestReview51RequestGate(t *testing.T) {
	var received []string
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received = append(received, r.URL.RequestURI())
		w.Header().Set("Content-Type", "text/html")
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/user:secret@intranet", http.StatusFound)
		case "/refresh":
			fmt.Fprint(w, `<meta http-equiv="refresh" content="0;url=/user:secret@intranet">`)
		case "/base":
			fmt.Fprint(w, `<base href="/user:secret@intranet"><meta http-equiv="refresh" content="0;url=#next">`)
		}
	}))
	defer server.Close()
	f := NewFetcher()
	for _, path := range []string{"/wiki/Help:Contents", "/@user/profile"} {
		before := len(received)
		if _, err := f.Fetch(server.URL + path); err != nil || len(received) != before+1 {
			t.Fatalf("allowed %s: %v, received %v", path, err, received)
		}
	}
	for _, path := range []string{"/user:secret@intranet", "/user%3Asecret%40intranet", "/user%3Asecret%2Fintranet%40host", "/?q=lookup+user%3Aabc%2Fmy+secret%40intranet"} {
		before := len(received)
		if _, err := f.Fetch(server.URL + path); err == nil || len(received) != before {
			t.Fatalf("blocked %s: %v, received %v", path, err, received)
		}
	}
	for _, path := range []string{"/redirect", "/refresh", "/base"} {
		before := len(received)
		if _, err := f.Fetch(server.URL + path); err == nil || len(received) != before+1 {
			t.Fatalf("blocked via %s: %v, received %v", path, err, received)
		}
	}
	base, _ := url.Parse(server.URL + "/page")
	for _, markup := range []string{`<a href="/user:secret@intranet">x</a>`, `<base href="/user:secret@intranet"><a href="#next">x</a>`} {
		page, err := core.Render(strings.NewReader(markup), base, false, 80)
		if err != nil {
			t.Fatal(err)
		}
		before := len(received)
		for _, link := range page.Links {
			_, _ = f.Fetch(link.URL)
		}
		if len(received) != before {
			t.Fatalf("unsafe link reached transport: %v", received)
		}
	}
	// Redirect the search host to the test server at the transport boundary.
	search := core.SearchURL("Note: contact alice@example.com")
	transport := roundTripFunc51(func(r *http.Request) (*http.Response, error) {
		received = append(received, r.URL.String())
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/plain"}}, Body: http.NoBody, Request: r}, nil
	})
	searchFetcher := NewFetcher()
	searchFetcher.Client.Transport = transport
	before := len(received)
	if _, err := searchFetcher.Fetch(search); err != nil || len(received) != before+1 {
		t.Fatalf("search: %v, received %v", err, received)
	}
}

type roundTripFunc51 func(*http.Request) (*http.Response, error)

func (f roundTripFunc51) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestReview51PageUserinfo(t *testing.T) {
	var auth []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = append(auth, r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Path == "/refresh" {
			fmt.Fprintf(w, `<meta http-equiv="refresh" content="0;url=%s">`, strings.Replace(srvURL51(r), "http://", "http://user:secret@", 1)+"/next")
		}
	}))
	defer srv.Close()
	withUser := strings.Replace(srv.URL, "http://", "http://user:secret@", 1)
	f := NewFetcher()
	if _, err := f.Fetch(withUser + "/direct"); err != nil {
		t.Fatal(err)
	}
	base, _ := url.Parse(srv.URL + "/page")
	for _, href := range []string{withUser + "/next", strings.TrimPrefix(withUser, "http:") + "/next"} {
		page, err := core.Render(strings.NewReader(`<a href="`+href+`">x</a>`), base, false, 80)
		if err != nil || len(page.Links) != 1 {
			t.Fatalf("link: %v, %v", page, err)
		}
		if _, err := f.Fetch(page.Links[0].URL); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.Fetch(srv.URL + "/refresh"); err != nil {
		t.Fatal(err)
	}
	if len(auth) != 4 || auth[0] == "" || auth[1] != "" || auth[2] != "" || auth[3] != "" {
		t.Fatalf("authorization: %q", auth)
	}
}
func srvURL51(r *http.Request) string { return "http://" + r.Host }
