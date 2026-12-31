package app

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestHTTPCacheFreshAndConditional は、有効期限内のキャッシュヒットと、期限切れ後の ETag / Last-Modified による
// 304 Not Modified の再検証、および Ctrl+R（FetchReload）による強制再取得を確かめる。
func TestHTTPCacheFreshAndConditional(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	version := 1
	etag := `"v1"`
	lastMod := "Thu, 31 Dec 2026 10:00:00 GMT"
	var hits int
	var lastIfNoneMatch, lastIfModSince string

	f := NewFetcher()
	f.cache = newHTTPCache("")
	f.cache.now = func() time.Time { return now }
	f.Client.Transport = roundTripFunc51(func(r *http.Request) (*http.Response, error) {
		hits++
		lastIfNoneMatch = r.Header.Get("If-None-Match")
		lastIfModSince = r.Header.Get("If-Modified-Since")
		hdr := make(http.Header)
		hdr.Set("Content-Type", "text/html; charset=utf-8")
		hdr.Set("Cache-Control", "max-age=60")
		hdr.Set("ETag", etag)
		hdr.Set("Last-Modified", lastMod)
		if lastIfNoneMatch == etag {
			return &http.Response{StatusCode: http.StatusNotModified, Header: hdr, Body: http.NoBody, Request: r}, nil
		}
		body := fmt.Sprintf("<p>ver-%d</p>", version)
		return &http.Response{StatusCode: http.StatusOK, Header: hdr, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})

	// 1回目: サーバーから取得
	res, err := f.Fetch("https://example.test/doc")
	if err != nil || hits != 1 || string(res.Body) != "<p>ver-1</p>" {
		t.Fatalf("1回目: hits=%d body=%q err=%v", hits, res.Body, err)
	}

	// 2回目（30秒後）: 有効期限内なので通信しない。フラグメント付きの URL でも同じキャッシュを使いフラグメントを引き継ぐ
	now = now.Add(30 * time.Second)
	res, err = f.Fetch("https://example.test/doc#sec")
	if err != nil || hits != 1 || res.FinalURL != "https://example.test/doc#sec" || string(res.Body) != "<p>ver-1</p>" {
		t.Fatalf("2回目（fresh）: hits=%d url=%q body=%q err=%v", hits, res.FinalURL, res.Body, err)
	}

	// 3回目（さらに40秒後＝70秒経過）: 期限切れなので If-None-Match / If-Modified-Since を送り、304 で本文を使い回す
	now = now.Add(40 * time.Second)
	res, err = f.Fetch("https://example.test/doc")
	if err != nil || hits != 2 || lastIfNoneMatch != `"v1"` || lastIfModSince != lastMod || string(res.Body) != "<p>ver-1</p>" {
		t.Fatalf("3回目（304）: hits=%d inm=%q ims=%q body=%q err=%v", hits, lastIfNoneMatch, lastIfModSince, res.Body, err)
	}

	// 304 で期限が更新されたので、直後の取得は再び通信しない
	now = now.Add(10 * time.Second)
	if _, err := f.Fetch("https://example.test/doc"); err != nil || hits != 2 {
		t.Fatalf("304 後の再取得: hits=%d err=%v", hits, err)
	}

	// サーバー側で更新された後の期限切れ再検証では 200 の新しい本文を受け取る
	version, etag = 2, `"v2"`
	now = now.Add(120 * time.Second)
	res, err = f.Fetch("https://example.test/doc")
	if err != nil || hits != 3 || string(res.Body) != "<p>ver-2</p>" {
		t.Fatalf("更新後: hits=%d body=%q err=%v", hits, res.Body, err)
	}

	// FetchReload は有効期限内でも条件付きヘッダーを付けずに最新を取得し、キャッシュも更新する
	version, etag = 3, `"v3"`
	res, err = f.FetchReload("https://example.test/doc")
	if err != nil || hits != 4 || lastIfNoneMatch != "" || string(res.Body) != "<p>ver-3</p>" {
		t.Fatalf("FetchReload: hits=%d inm=%q body=%q err=%v", hits, lastIfNoneMatch, res.Body, err)
	}
	res, err = f.Fetch("https://example.test/doc")
	if err != nil || hits != 4 || string(res.Body) != "<p>ver-3</p>" {
		t.Fatalf("FetchReload 後のキャッシュ: hits=%d body=%q err=%v", hits, res.Body, err)
	}
}

// TestHTTPCacheDiskPersistenceAndPrivacy は、ディスクキャッシュが再起動（別の httpCache）後も読めることと、
// no-store・private・Cookie 付き・認証付き・404 応答がディスクに残らないことを確かめる。
func TestHTTPCacheDiskPersistenceAndPrivacy(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

	makeFetcher := func() (*Fetcher, *int) {
		hits := new(int)
		f := NewFetcher()
		f.cache = newHTTPCache(dir)
		f.cache.now = func() time.Time { return now }
		f.Client.Transport = roundTripFunc51(func(r *http.Request) (*http.Response, error) {
			*hits++
			hdr := http.Header{"Content-Type": {"text/html; charset=utf-8"}}
			switch r.URL.Path {
			case "/public":
				hdr.Set("Cache-Control", "max-age=300")
				return &http.Response{StatusCode: 200, Header: hdr, Body: io.NopCloser(strings.NewReader("public-body")), Request: r}, nil
			case "/nostore":
				hdr.Set("Cache-Control", "no-store, max-age=300")
				return &http.Response{StatusCode: 200, Header: hdr, Body: io.NopCloser(strings.NewReader("secret-nostore")), Request: r}, nil
			case "/private":
				hdr.Set("Cache-Control", "private, max-age=300")
				return &http.Response{StatusCode: 200, Header: hdr, Body: io.NopCloser(strings.NewReader("private-body")), Request: r}, nil
			case "/setcookie":
				hdr.Set("Cache-Control", "max-age=300")
				hdr.Set("Set-Cookie", "sid=xyz; Path=/; Secure")
				return &http.Response{StatusCode: 200, Header: hdr, Body: io.NopCloser(strings.NewReader("cookie-body")), Request: r}, nil
			case "/notfound":
				hdr.Set("Cache-Control", "max-age=300")
				return &http.Response{StatusCode: 404, Header: hdr, Body: io.NopCloser(strings.NewReader("missing")), Request: r}, nil
			}
			return &http.Response{StatusCode: 200, Header: hdr, Body: io.NopCloser(strings.NewReader("auth-body")), Request: r}, nil
		})
		return f, hits
	}

	f1, hits1 := makeFetcher()
	for _, u := range []string{
		"https://h.test/public",
		"https://h.test/nostore",
		"https://h.test/private",
		"https://h.test/setcookie",
		"https://h.test/notfound",
		"https://user:pw@h.test/basic",
	} {
		if _, err := f1.Fetch(u); err != nil {
			t.Fatalf("%s: %v", u, err)
		}
	}
	if *hits1 != 6 {
		t.Fatalf("hits1 = %d, want 6", *hits1)
	}

	// no-store と 404 と Basic 認証は同一セッション内でもキャッシュしない
	for _, u := range []string{"https://h.test/nostore", "https://h.test/notfound", "https://user:pw@h.test/basic"} {
		before := *hits1
		_, _ = f1.Fetch(u)
		if *hits1 != before+1 {
			t.Errorf("%s がキャッシュされた", u)
		}
	}
	// private は同一セッションのメモリ内では使える（/setcookie で受け取った Cookie を含む状態でも一致する）
	before := *hits1
	_, _ = f1.Fetch("https://h.test/private")
	before = *hits1
	if res, err := f1.Fetch("https://h.test/private"); err != nil || *hits1 != before || string(res.Body) != "private-body" {
		t.Errorf("private のメモリキャッシュが効かない: hits=%d err=%v", *hits1-before, err)
	}

	// ディスクに書かれたのは /public の1ファイルだけで、権限は 0600（Windows を除く）
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var files []os.DirEntry
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".ktbc") {
			files = append(files, e)
		}
	}
	if len(files) != 1 {
		t.Fatalf("ディスク上のキャッシュ数 = %d, want 1", len(files))
	}
	if runtime.GOOS != "windows" {
		info, err := files[0].Info()
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Errorf("ファイルの権限 = %o, want 0600", perm)
		}
	}

	// 新しい起動（別の Fetcher / httpCache）では、/public はディスクから即座に読め、/private と /setcookie は再取得する
	f2, hits2 := makeFetcher()
	res, err := f2.Fetch("https://h.test/public")
	if err != nil || *hits2 != 0 || string(res.Body) != "public-body" {
		t.Fatalf("再起動後の /public: hits=%d body=%q err=%v", *hits2, res.Body, err)
	}
	if _, err := f2.Fetch("https://h.test/private"); err != nil || *hits2 != 1 {
		t.Errorf("再起動後の /private がディスクから返った: hits=%d", *hits2)
	}
}

// TestHTTPCacheSecurityGate は、利用者が一度承認してキャッシュに入った URL でも、承認なしの Fetch（リンクからの遷移など）では
// キャッシュを返さずに送信関門で拒否することを確かめる。
func TestHTTPCacheSecurityGate(t *testing.T) {
	const raw = "https://h.test/bob:sec?ret@example.com"
	f := NewFetcher()
	f.cache = newHTTPCache("")
	f.Client.Transport = roundTripFunc51(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": {"text/plain"}, "Cache-Control": {"max-age=300"}},
			Body:       io.NopCloser(strings.NewReader("ok")),
			Request:    r,
		}, nil
	})

	if _, err := f.FetchApproved(raw); err != nil {
		t.Fatalf("FetchApproved: %v", err)
	}
	if _, err := f.Fetch(raw); err == nil {
		t.Fatal("承認なしの Fetch がキャッシュから返った")
	}
}

// TestAppBackForwardSnapAndFormValues は、戻る・進む（bfcache）で再通信せずにスクロール位置と
// パスワード以外のフォーム入力値が復元されること、および POST 送信で古いキャッシュが破棄されることを確かめる。
func TestAppBackForwardSnapAndFormValues(t *testing.T) {
	var hits int
	pageA := `<main><form action=/s><input name=user><input type=password name=pw></form>` +
		strings.Repeat("<p>line</p>", 60) + `<p><a href="https://h.test/b">to-b</a></p></main>`
	pageB := `<main><p>page-b</p><form method=post action="https://h.test/post"><button>Send</button></form></main>`

	a, screen := newTestApp(t, 80, 20)
	a.fetcher.Client.Transport = roundTripFunc51(func(r *http.Request) (*http.Response, error) {
		hits++
		body := pageA
		switch r.URL.Path {
		case "/b":
			body = pageB
		case "/post":
			body = `<main><p>posted</p></main>`
		}
		return &http.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": {"text/html; charset=utf-8"}},
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    r,
		}, nil
	})

	submitURL(a, "https://h.test/a")
	if hits != 1 {
		t.Fatalf("hits = %d", hits)
	}
	// フォームにユーザー名とパスワードを入れ、スクロールしてからリンクで /b へ移動する
	a.execCommand("fill F1 alice")
	a.activateField(2)
	for _, r := range "secretpw" {
		pressRune(a, r)
	}
	a.submitInput()
	a.scroll = 25
	savedScroll := a.scroll

	a.open("https://h.test/b")
	if hits != 2 {
		t.Fatalf("open /b: hits = %d", hits)
	}

	// 戻る: 通信 0 回で /a に戻り、スクロール位置と F1(alice) は残り、パスワード(F2) は残らない
	a.back()
	if hits != 2 || a.res.FinalURL != "https://h.test/a" || a.scroll != savedScroll {
		t.Fatalf("back: hits=%d url=%s scroll=%d (want %d)", hits, a.res.FinalURL, a.scroll, savedScroll)
	}
	a.scroll = 0
	a.draw()
	topRow := rowText(screen, 1, 80)
	if !strings.Contains(topRow, "alice") || strings.Contains(topRow, "●") {
		t.Errorf("復元後のフォーム行 = %q（alice が残り、パスワードの伏字は消えているべき）", topRow)
	}

	// 進む: 通信 0 回で /b に進む
	a.forward()
	if hits != 2 || a.res.FinalURL != "https://h.test/b" {
		t.Fatalf("forward: hits=%d url=%s", hits, a.res.FinalURL)
	}

	// 同じ URL /a をリンクや URL 入力で新しく開いても、HTTP キャッシュが有効なので通信しない
	submitURL(a, "https://h.test/a")
	if hits != 2 {
		t.Errorf("再訪問で通信した: hits = %d", hits)
	}

	// /b から POST を送ると、同じオリジン h.test のページキャッシュと bfcache が無効化される
	a.back()
	a.execCommand("submit")
	afterPost := hits
	a.back() // bfcache が消えているのでサーバーへ取りに行く
	if hits != afterPost+1 {
		t.Errorf("POST 後の戻るで古いキャッシュを使った: hits=%d, want %d", hits, afterPost+1)
	}
}

// TestClearCacheCommandAndNoCacheOption は :clear-cache コマンドと Options.NoCache の動作を確かめる。
func TestClearCacheCommandAndNoCacheOption(t *testing.T) {
	dir := t.TempDir()
	var hits int
	transport := roundTripFunc51(func(r *http.Request) (*http.Response, error) {
		hits++
		return &http.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": {"text/html"}, "Cache-Control": {"max-age=300"}},
			Body:       io.NopCloser(strings.NewReader("<p>hello</p>")),
			Request:    r,
		}, nil
	})

	a, _ := newTestApp(t, 80, 20)
	a.fetcher.cache = newHTTPCache(dir)
	a.fetcher.Client.Transport = transport

	submitURL(a, "https://h.test/one")
	submitURL(a, "https://h.test/one")
	if hits != 1 {
		t.Fatalf("キャッシュヒットしていない: hits=%d", hits)
	}

	a.execCommand("clear-cache")
	if a.statusErr || !strings.Contains(a.status, "キャッシュを消去しました") {
		t.Fatalf("clear-cache status = %q (err=%v)", a.status, a.statusErr)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".ktbc") {
			t.Errorf("ディスクキャッシュが残っている: %s", e.Name())
		}
	}
	submitURL(a, "https://h.test/one")
	if hits != 2 {
		t.Errorf("clear-cache 後に再取得していない: hits=%d", hits)
	}

	// NoCache: true で作った App は毎回通信する
	s2 := a.screen
	aNoCache := newApp(s2, Options{NoCache: true})
	aNoCache.fetcher.Client.Transport = transport
	before := hits
	submitURL(aNoCache, "https://h.test/one")
	submitURL(aNoCache, "https://h.test/one")
	if hits != before+2 {
		t.Errorf("NoCache なのにキャッシュした: hits=%d, want %d", hits, before+2)
	}
}

// TestImageCacheAndDecodedReuse は、一度表示した画像がページ移動後や戻る操作で再通信・再復号なしに即座に配置されることと、
// FetchImage の 304 再検証を確かめる。
func TestImageCacheAndDecodedReuse(t *testing.T) {
	pngData := pngBytes(t, solid(100, 100, red))
	var imgHits atomic.Int32

	a, _ := newTestApp(t, 80, 24)
	var out bytes.Buffer
	a.gfx = &graphics{protocol: protocolKitty, cellW: 10, cellH: 20, out: &out}
	t.Cleanup(a.resetImages)

	a.fetcher.Client.Transport = roundTripFunc51(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, ".png") {
			imgHits.Add(1)
			if r.Header.Get("If-None-Match") == `"img1"` {
				hdr := make(http.Header)
				hdr.Set("ETag", `"img1"`)
				hdr.Set("Cache-Control", "max-age=60")
				return &http.Response{
					StatusCode: http.StatusNotModified,
					Header:     hdr,
					Body:       http.NoBody,
					Request:    r,
				}, nil
			}
			hdr := make(http.Header)
			hdr.Set("Content-Type", "image/png")
			hdr.Set("ETag", `"img1"`)
			hdr.Set("Cache-Control", "max-age=60")
			return &http.Response{
				StatusCode: 200,
				Header:     hdr,
				Body:       io.NopCloser(bytes.NewReader(pngData)),
				Request:    r,
			}, nil
		}
		body := `<p><img src="https://img.test/1.png" alt="one"></p><p><a href="https://h.test/two">two</a></p>`
		if r.URL.Path == "/two" {
			body = `<p>second</p><p><img src="https://img.test/1.png" alt="one-again"></p>`
		}
		return &http.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": {"text/html"}},
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    r,
		}, nil
	})

	a.open("https://h.test/one")
	waitImages(t, a, 1)
	if imgHits.Load() != 1 || len(a.places) != 1 {
		t.Fatalf("初回画像: hits=%d places=%d", imgHits.Load(), len(a.places))
	}

	// 同じ画像を含む別ページを開くと、非同期の待ち時間なしで open 直後に places が決まり、通信も増えない
	a.open("https://h.test/two")
	if imgHits.Load() != 1 || len(a.places) != 1 || a.loader != nil {
		t.Fatalf("2ページ目で復号済みキャッシュが即座に使われていない: hits=%d places=%d loader=%v", imgHits.Load(), len(a.places), a.loader)
	}

	// HTTP 画像キャッシュの 304 再検証も確かめる
	now := time.Now().Add(2 * time.Hour)
	a.fetcher.cache.now = func() time.Time { return now }
	got, err := a.fetcher.FetchImage(context.Background(), "https://img.test/1.png", parseURLOr("https://h.test/two", &url.URL{}))
	if err != nil || imgHits.Load() != 2 || !bytes.Equal(got, pngData) {
		t.Fatalf("画像 304 再検証: hits=%d len=%d err=%v", imgHits.Load(), len(got), err)
	}
}

// TestDiskCachePruning はディスクキャッシュの上限を超えたときに古いファイルから削除されることを確かめる。
func TestDiskCachePruning(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range maxDiskCacheEntries + 5 {
		path := filepath.Join(dir, fmt.Sprintf("%04d.ktbc", i))
		e := &cacheEntry{URL: fmt.Sprintf("page:https://h.test/%d", i), ContentType: "text/plain", StatusCode: 200, FreshUntil: base.Unix() + 100, Body: []byte("x")}
		if err := writeDiskCache(path, e); err != nil {
			t.Fatal(err)
		}
		mt := base.Add(time.Duration(i) * time.Second)
		_ = os.Chtimes(path, mt, mt)
	}
	pruneDiskCache(dir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != maxDiskCacheEntries {
		t.Fatalf("prune 後の件数 = %d, want %d", len(entries), maxDiskCacheEntries)
	}
	if _, err := os.Stat(filepath.Join(dir, "0000.ktbc")); !os.IsNotExist(err) {
		t.Error("一番古いファイルが消えていない")
	}
}
