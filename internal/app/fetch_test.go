package app

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func TestFetchHTML(t *testing.T) {
	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.UserAgent()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, "<html><head><title>T</title></head><body>hello</body></html>")
	}))
	defer srv.Close()

	res, err := NewFetcher().Fetch(srv.URL + "/page")
	if err != nil {
		t.Fatal(err)
	}
	if res.FinalURL != srv.URL+"/page" {
		t.Errorf("FinalURL = %q", res.FinalURL)
	}
	if !res.IsHTML() {
		t.Errorf("IsHTML() = false, ContentType = %q", res.ContentType)
	}
	if res.StatusCode != http.StatusOK {
		t.Errorf("StatusCode = %d", res.StatusCode)
	}
	if !strings.Contains(string(res.Body), "hello") {
		t.Errorf("Body = %q", res.Body)
	}
	if gotUA != UserAgent {
		t.Errorf("User-Agent = %q", gotUA)
	}
}

func TestFetchPlainText(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		// プレーンテキスト内の meta タグ風の文字列は追従しない
		fmt.Fprint(w, `<meta http-equiv="refresh" content="0; url=/other">`)
	}))
	defer srv.Close()

	res, err := NewFetcher().Fetch(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if res.IsHTML() {
		t.Errorf("IsHTML() = true, ContentType = %q", res.ContentType)
	}
	if res.FinalURL != srv.URL {
		t.Errorf("FinalURL = %q", res.FinalURL)
	}
}

func TestFetchHTTPRedirect(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/new", http.StatusFound)
	})
	mux.HandleFunc("/new", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "new")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	res, err := NewFetcher().Fetch(srv.URL + "/old")
	if err != nil {
		t.Fatal(err)
	}
	if res.FinalURL != srv.URL+"/new" {
		t.Errorf("FinalURL = %q", res.FinalURL)
	}
}

func TestFetchFollowsMetaRefresh(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/a", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><head><META HTTP-EQUIV="Refresh" CONTENT="0; URL='/b'"></head></html>`)
	})
	mux.HandleFunc("/b", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<script>var s = '<meta http-equiv="refresh" content="0;url=/x">';</script>`+
			`<meta http-equiv="refresh" content="1;url=c">`)
	})
	mux.HandleFunc("/c", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "final")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	res, err := NewFetcher().Fetch(srv.URL + "/a")
	if err != nil {
		t.Fatal(err)
	}
	if res.FinalURL != srv.URL+"/c" {
		t.Errorf("FinalURL = %q", res.FinalURL)
	}
	if string(res.Body) != "final" {
		t.Errorf("Body = %q", res.Body)
	}
}

func TestFetchMetaRefreshLimit(t *testing.T) {
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		n, _ := strconv.Atoi(r.URL.Query().Get("n"))
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, `<meta http-equiv="refresh" content="0;url=/?n=%d">`, n+1)
	}))
	defer srv.Close()

	res, err := NewFetcher().Fetch(srv.URL + "/?n=0")
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("%s/?n=%d", srv.URL, DefaultMaxRefresh)
	if res.FinalURL != want {
		t.Errorf("FinalURL = %q, want %q", res.FinalURL, want)
	}
	if got := count.Load(); got != DefaultMaxRefresh+1 {
		t.Errorf("リクエスト回数 = %d, want %d", got, DefaultMaxRefresh+1)
	}
}

func TestFetchMetaRefreshNotFollowed(t *testing.T) {
	tests := []struct{ name, body string }{
		{"URLなし", `<meta http-equiv="refresh" content="30">`},
		{"自分自身", `<meta http-equiv="refresh" content="0;url=/self#top">`},
		{"http以外", `<meta http-equiv="refresh" content="0;url=ftp://example.com/">`},
		{"refresh以外", `<meta name="refresh" content="0;url=/other">`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var count atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				count.Add(1)
				w.Header().Set("Content-Type", "text/html")
				fmt.Fprint(w, tt.body)
			}))
			defer srv.Close()

			res, err := NewFetcher().Fetch(srv.URL + "/self")
			if err != nil {
				t.Fatal(err)
			}
			if res.FinalURL != srv.URL+"/self" {
				t.Errorf("FinalURL = %q", res.FinalURL)
			}
			if got := count.Load(); got != 1 {
				t.Errorf("リクエスト回数 = %d, want 1", got)
			}
		})
	}
}

func TestFetchBodySizeLimit(t *testing.T) {
	tests := []struct {
		name          string
		size          int
		contentLength bool
		wantErr       bool
	}{
		{"上限ちょうど", DefaultMaxBodySize, false, false},
		{"上限超過（chunked）", DefaultMaxBodySize + 1, false, true},
		{"上限超過（Content-Length あり）", DefaultMaxBodySize + 1, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/plain")
				if tt.contentLength {
					w.Header().Set("Content-Length", strconv.Itoa(tt.size))
				}
				chunk := []byte(strings.Repeat("a", 64<<10))
				for rest := tt.size; rest > 0; {
					n := min(rest, len(chunk))
					if _, err := w.Write(chunk[:n]); err != nil {
						return
					}
					rest -= n
				}
			}))
			defer srv.Close()

			res, err := NewFetcher().Fetch(srv.URL)
			if tt.wantErr {
				if !errors.Is(err, ErrTooLarge) {
					t.Fatalf("err = %v, want ErrTooLarge", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Body) != tt.size {
				t.Errorf("len(Body) = %d, want %d", len(res.Body), tt.size)
			}
		})
	}
}

func TestFetchRejectsContentType(t *testing.T) {
	for _, ct := range []string{"image/png", "application/json", "application/octet-stream"} {
		t.Run(ct, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", ct)
				fmt.Fprint(w, "data")
			}))
			defer srv.Close()

			if _, err := NewFetcher().Fetch(srv.URL); !errors.Is(err, ErrUnsupportedType) {
				t.Errorf("err = %v, want ErrUnsupportedType", err)
			}
		})
	}
}

func TestFetchRejectsScheme(t *testing.T) {
	for _, u := range []string{"ftp://example.com/", "file:///etc/passwd", "javascript:alert(1)", "mailto:a@example.com"} {
		t.Run(u, func(t *testing.T) {
			if _, err := NewFetcher().Fetch(u); !errors.Is(err, ErrUnsupportedScheme) {
				t.Errorf("err = %v, want ErrUnsupportedScheme", err)
			}
		})
	}
}
