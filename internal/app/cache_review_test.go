package app

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// cacheTestResponse は "名前: 値" の形のヘッダーを付けた応答を返す。
func cacheTestResponse(r *http.Request, status int, body string, headers ...string) *http.Response {
	h := http.Header{"Content-Type": {"text/html; charset=utf-8"}}
	for _, line := range headers {
		name, value, _ := strings.Cut(line, ": ")
		h.Set(name, value)
	}
	return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(body)), Request: r}
}

func newCacheFetcher(dir string, handler roundTripFunc51) *Fetcher {
	f := NewFetcher()
	f.cache = newHTTPCache(dir)
	f.cookies = newCookieJar("")
	f.Client.Transport = handler
	return f
}

func diskCacheText(t *testing.T, dir string) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.ktbc"))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(data)
	}
	return b.String()
}

// Cookie を送ったページが、Cookie のない別サイトへ meta refresh しても、Cookie の値や応答をディスクに書かない。
func TestCacheCookieNotOnDisk(t *testing.T) {
	dir := t.TempDir()
	f := newCacheFetcher(dir, func(r *http.Request) (*http.Response, error) {
		switch {
		case r.URL.Path == "/login":
			return cacheTestResponse(r, 200, "ok", "Set-Cookie: sid=TOPSECRET; Path=/", "Cache-Control: no-store"), nil
		case r.URL.Host == "h.test":
			return cacheTestResponse(r, 200, `<meta http-equiv="refresh" content="0;url=https://other.test/">`), nil
		}
		return cacheTestResponse(r, 200, "other", "Cache-Control: max-age=300"), nil
	})
	for _, u := range []string{"https://h.test/login", "https://h.test/page"} {
		if _, err := f.Fetch(u); err != nil {
			t.Fatal(err)
		}
	}
	if text := diskCacheText(t, dir); text != "" {
		t.Errorf("ディスクに書かれた: %q", text)
	}
}

// 認証情報を含む可能性を承知で送信した URL は、メモリにだけ置く。
func TestCacheApprovedURLNotOnDisk(t *testing.T) {
	dir := t.TempDir()
	f := newCacheFetcher(dir, func(r *http.Request) (*http.Response, error) {
		return cacheTestResponse(r, 200, "ok", "Cache-Control: max-age=300"), nil
	})
	if _, err := f.FetchApproved("https://h.test/bob:sec?ret@example.com"); err != nil {
		t.Fatal(err)
	}
	if text := diskCacheText(t, dir); text != "" {
		t.Errorf("ディスクに書かれた: %q", text)
	}
}

// 前回の起動で保存され、今回はまだメモリに読み込んでいないページも、POST の後は使わない。
func TestCachePostInvalidatesDisk(t *testing.T) {
	dir := t.TempDir()
	body := "before"
	handler := func(r *http.Request) (*http.Response, error) {
		return cacheTestResponse(r, 200, body, "Cache-Control: max-age=300"), nil
	}
	for _, u := range []string{"https://h.test/list", "https://other.test/"} {
		if _, err := newCacheFetcher(dir, handler).Fetch(u); err != nil {
			t.Fatal(err)
		}
	}
	body = "after"
	f := newCacheFetcher(dir, handler)
	if _, err := f.FetchPost("https://h.test/add", "a=1", "https://h.test"); err != nil {
		t.Fatal(err)
	}
	for u, want := range map[string]string{"https://h.test/list": "after", "https://other.test/": "before"} {
		if res, err := f.Fetch(u); err != nil || string(res.Body) != want {
			t.Errorf("%s = %q, %v, want %q", u, res.Body, err, want)
		}
	}
}

// 再読込の応答が保存できないものになったら、前の応答も使わない。
func TestCacheReloadDropsOldEntry(t *testing.T) {
	for name, reloaded := range map[string]func(r *http.Request) *http.Response{
		"404":  func(r *http.Request) *http.Response { return cacheTestResponse(r, 404, "new") },
		"Vary": func(r *http.Request) *http.Response { return cacheTestResponse(r, 200, "new", "Vary: *") },
		"期限切れ": func(r *http.Request) *http.Response {
			return cacheTestResponse(r, 200, "new", "Cache-Control: max-age=0")
		},
		"private": func(r *http.Request) *http.Response {
			return cacheTestResponse(r, 200, "new", "Cache-Control: private")
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			next := func(r *http.Request) *http.Response {
				return cacheTestResponse(r, 200, "old", "Cache-Control: max-age=300")
			}
			handler := func(r *http.Request) (*http.Response, error) { return next(r), nil }
			f := newCacheFetcher(dir, handler)
			if _, err := f.Fetch("https://h.test/"); err != nil {
				t.Fatal(err)
			}
			next = reloaded
			if _, err := f.FetchReload("https://h.test/"); err != nil {
				t.Fatal(err)
			}
			for when, f := range map[string]*Fetcher{"同じ起動": f, "次の起動": newCacheFetcher(dir, handler)} {
				if res, err := f.Fetch("https://h.test/"); err != nil || string(res.Body) != "new" {
					t.Errorf("%s: %q, %v", when, res.Body, err)
				}
			}
		})
	}
}

// meta refresh の先の Last-Modified を元の URL に送ると、元のページが変わっていないだけで、先のページの古い内容を使い続ける。
func TestCacheRefreshTargetNotRevalidated(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	body := "old"
	f := newCacheFetcher("", func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/" {
			if r.Header.Get("If-Modified-Since") != "" {
				return cacheTestResponse(r, 304, ""), nil
			}
			return cacheTestResponse(r, 200, `<meta http-equiv="refresh" content="0;url=/news">`), nil
		}
		return cacheTestResponse(r, 200, body, "Cache-Control: max-age=60", "Last-Modified: Thu, 31 Dec 2026 10:00:00 GMT"), nil
	})
	f.cache.now = func() time.Time { return now }
	if _, err := f.Fetch("https://h.test/"); err != nil {
		t.Fatal(err)
	}
	body, now = "new", now.Add(time.Hour)
	if res, err := f.Fetch("https://h.test/"); err != nil || string(res.Body) != "new" {
		t.Errorf("body = %q, %v", res.Body, err)
	}
}

// no-store のページは、「戻る」のためにも残さない。
func TestCacheNoStorePageHasNoSnapshot(t *testing.T) {
	a, _ := newTestApp(t, 80, 20)
	hits := 0
	a.fetcher.Client.Transport = roundTripFunc51(func(r *http.Request) (*http.Response, error) {
		hits++
		return cacheTestResponse(r, 200, "<p>x</p>", "Cache-Control: no-store"), nil
	})
	submitURL(a, "https://h.test/a")
	submitURL(a, "https://h.test/b")
	a.back()
	if hits != 3 || a.res.FinalURL != "https://h.test/a" {
		t.Errorf("hits = %d, url = %s", hits, a.res.FinalURL)
	}
}

// 開くたびに変わる画像（人間か確認する画面など）は、復号済みのものを使い回さない。
func TestDecodedImageFollowsHTTPCache(t *testing.T) {
	data := pngBytes(t, solid(100, 100, red))
	a, _ := newTestApp(t, 80, 24)
	a.gfx = &graphics{protocol: protocolKitty, cellW: 10, cellH: 20, out: &bytes.Buffer{}}
	t.Cleanup(a.resetImages)
	var hits atomic.Int32
	a.fetcher.Client.Transport = roundTripFunc51(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/captcha.png" {
			hits.Add(1)
			return cacheTestResponse(r, 200, string(data), "Content-Type: image/png", "Cache-Control: no-store"), nil
		}
		return cacheTestResponse(r, 200, `<p><img src="/captcha.png" alt="c"></p>`), nil
	})
	for i, u := range []string{"https://h.test/1", "https://h.test/2"} {
		a.open(u)
		waitImages(t, a, 1)
		if got := hits.Load(); got != int32(i+1) {
			t.Errorf("%s: 画像の取得 = %d 回, want %d", u, got, i+1)
		}
	}
}

// 開くたびに違うページへ転送する URL を、最初の転送先に固定しない。
func TestCacheRedirectNotPinned(t *testing.T) {
	n := 0
	f := newCacheFetcher("", func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/random" {
			n++
			return cacheTestResponse(r, 302, "", fmt.Sprintf("Location: /page%d", n)), nil
		}
		return cacheTestResponse(r, 200, r.URL.Path, "Cache-Control: max-age=300"), nil
	})
	for _, want := range []string{"/page1", "/page2"} {
		if res, err := f.Fetch("https://h.test/random"); err != nil || string(res.Body) != want {
			t.Errorf("body = %q, %v, want %q", res.Body, err, want)
		}
	}
}

// ":" を含む Cookie でも、値を索引に残さず、POST の後にページのキャッシュを消せること。
func TestCacheCookieScope(t *testing.T) {
	hits := 0
	f := newCacheFetcher("", func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/login" {
			return cacheTestResponse(r, 200, "ok", "Set-Cookie: sid=a:TOPSECRET:b; Path=/", "Cache-Control: no-store"), nil
		}
		hits++
		return cacheTestResponse(r, 200, "page", "Cache-Control: max-age=300"), nil
	})
	fetch := func(u string, want int) {
		t.Helper()
		if _, err := f.Fetch(u); err != nil || hits != want {
			t.Fatalf("%s: hits = %d, want %d, %v", u, hits, want, err)
		}
	}
	fetch("https://h.test/login", 0)
	fetch("https://h.test/page", 1)
	fetch("https://h.test/page#a", 1)
	for key := range f.cache.mem {
		if strings.Contains(key, "TOPSECRET") {
			t.Errorf("索引に Cookie の値がある: %s", key)
		}
	}
	f.cache.invalidateHost("https://h.test/post")
	fetch("https://h.test/page", 2)
}
