package app

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// httpConfigApp は設定ファイルに config を書いたときの App を作る。
func httpConfigApp(t *testing.T, config string) *App {
	t.Helper()
	a, _ := newTestApp(t, 60, 10)
	a.bookmarks.path = filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, a.bookmarks.path, config)
	a.loadHTTPConfig()
	return a
}

func TestHTTPConfigDefaults(t *testing.T) {
	for _, config := range []string{"", "[ui]\nlanguage = \"ja\"\n", "[http]\ntimeout = 0\naccept_language = 1\n", "[http\n"} {
		f := httpConfigApp(t, config).fetcher
		if f.Timeout != DefaultTimeout || f.AcceptLanguage != "" || f.Client.Transport != nil {
			t.Errorf("%q: %v, %q, %v", config, f.Timeout, f.AcceptLanguage, f.Client.Transport)
		}
	}
}

// ページ・画像・ダウンロードのどれもプロキシを通り、リダイレクトの後も Accept-Language を送る。
func TestProxyAndAcceptLanguage(t *testing.T) {
	var got []string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.URL.String()+" "+r.Header.Get("Accept-Language"))
		if want := "Basic " + base64.StdEncoding.EncodeToString([]byte("me:p@ss")); r.Header.Get("Proxy-Authorization") != want {
			t.Errorf("Proxy-Authorization = %q", r.Header.Get("Proxy-Authorization"))
		}
		switch r.URL.Path {
		case "/go":
			http.Redirect(w, r, "http://other.test/", http.StatusFound)
		case "/i.png":
			w.Header().Set("Content-Type", "image/png")
		default:
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, "<p>ok")
		}
	}))
	defer proxy.Close()
	f := httpConfigApp(t, "[http]\nproxy = \""+strings.Replace(proxy.URL, "//", "//me:p%40ss@", 1)+"\"\naccept_language = \"ja,en;q=0.8\"\n").fetcher
	res, err := f.Fetch("http://site.test/go")
	if err != nil || res.FinalURL != "http://other.test/" {
		t.Fatalf("%v, %v", res, err)
	}
	page, _ := url.Parse("http://site.test/")
	if _, err := f.FetchImage(context.Background(), "http://site.test/i.png", page); err != nil {
		t.Error(err)
	}
	if _, err := f.Download(context.Background(), "http://site.test/f", t.TempDir()); err != nil {
		t.Error(err)
	}
	want := "http://site.test/go ja,en;q=0.8|http://other.test/ ja,en;q=0.8|http://site.test/i.png ja,en;q=0.8|http://site.test/f ja,en;q=0.8"
	if strings.Join(got, "|") != want {
		t.Errorf("要求 = %q", got)
	}
}

// プロキシにつながらない・指定が誤っているときに、直接つながず、パスワードも出さない。
func TestProxyNeverFallsBack(t *testing.T) {
	var direct atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { direct.Add(1) }))
	defer srv.Close()
	dead := httptest.NewServer(nil)
	dead.Close()
	for _, config := range []string{
		"[http]\nproxy = \"" + strings.Replace(dead.URL, "//", "//me:secret@", 1) + "\"\n",
		"[http]\nproxy = \"" + strings.Replace(dead.URL, "http://", "socks5://me:secret@", 1) + "\"\n",
		"[http]\nproxy = \"me:secret@127.0.0.1:1\"\n",
		"[http\nproxy = \"http://me:secret@127.0.0.1:1\"\n",
	} {
		a := httpConfigApp(t, config)
		a.open(srv.URL)
		if !a.statusErr || strings.Contains(a.status, "secret") {
			t.Errorf("%q: status = %q", config, a.status)
		}
		page, _ := url.Parse(srv.URL)
		if _, err := a.fetcher.FetchImage(context.Background(), srv.URL+"/i.png", page); err == nil {
			t.Errorf("%q: 画像を取得した", config)
		}
	}
	a := httpConfigApp(t, "")
	writeFile(t, a.bookmarks.path, strings.Repeat("#", maxConfigBytes+1)) // 読めないファイルには、プロキシの指定があるかもしれない
	a.loadHTTPConfig()
	if a.open(srv.URL); !a.statusErr {
		t.Errorf("status = %q", a.status)
	}
	if n := direct.Load(); n != 0 {
		t.Errorf("直接 %d 回つないだ", n)
	}
	a = httpConfigApp(t, "")
	a.bookmarks.path = t.TempDir() // ファイルでなければ、/dev/null と同じく設定なしとして扱う
	a.loadHTTPConfig()
	if a.fetcher.Client.Transport != nil {
		t.Error("設定がないのに通信を止めた")
	}
}

func TestConfiguredTimeout(t *testing.T) {
	stop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-stop:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(stop)
	f := httpConfigApp(t, "[http]\ntimeout = 1\n").fetcher
	start := time.Now()
	if _, err := f.Fetch(srv.URL); err == nil || time.Since(start) > 5*time.Second {
		t.Errorf("%v, %v", err, time.Since(start))
	}
	// 標準の10秒で TLS の準備を打ち切らない。プロキシの環境変数には従う
	tr := httpConfigApp(t, "[http]\ntimeout = 60\n").fetcher.Client.Transport.(*http.Transport)
	if tr.TLSHandshakeTimeout != time.Minute || tr.Proxy == nil {
		t.Errorf("TLS = %v", tr.TLSHandshakeTimeout)
	}
}

// accept_language を変えたら、前の言語で保存したページを出さない。
func TestCacheSeparatesAcceptLanguage(t *testing.T) {
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		if r.Header.Get("If-None-Match") != "" {
			t.Error("前の言語の ETag を送った")
		}
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Cache-Control", "max-age=600")
		w.Header().Set("ETag", `"x"`)
		fmt.Fprint(w, "<p>"+r.Header.Get("Accept-Language"))
	}))
	defer srv.Close()
	dir := t.TempDir()
	for i, c := range []struct {
		lang     string
		requests int
	}{{"", 1}, {"", 1}, {"ja", 2}, {"ja", 2}, {"en", 3}} {
		f := NewFetcher()
		f.cache = newHTTPCache(dir) // 起動し直したのと同じ
		a := &App{fetcher: f}
		a.bookmarks.path = filepath.Join(t.TempDir(), "config.toml")
		writeFile(t, a.bookmarks.path, "[http]\naccept_language = \""+c.lang+"\"\n")
		a.loadHTTPConfig()
		res, err := f.Fetch(srv.URL)
		if err != nil || string(res.Body) != "<p>"+c.lang || n != c.requests {
			t.Errorf("%d: %v, %v, 要求 %d 回", i, res, err, n)
		}
	}
}
