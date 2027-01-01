package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kujirahand/kt-browser/internal/core"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/unicode"
)

// sjis は s を Shift_JIS のバイト列に変換する。
func sjis(t *testing.T, s string) []byte {
	t.Helper()
	b, err := japanese.ShiftJIS.NewEncoder().Bytes([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestFetchHTML(t *testing.T) {
	var gotUA atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA.Store(r.UserAgent())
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
	if got := gotUA.Load(); got != UserAgent {
		t.Errorf("User-Agent = %q", got)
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

func TestFetchHTTPRedirectEscapedSpace(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/old" {
			http.Redirect(w, r, "/My%20File", http.StatusFound)
			return
		}
		fmt.Fprint(w, "reached")
	}))
	defer srv.Close()

	res, err := NewFetcher().Fetch(srv.URL + "/old")
	if err != nil {
		t.Fatal(err)
	}
	if res.FinalURL != srv.URL+"/My%20File" || string(res.Body) != "reached" {
		t.Fatalf("redirect result: URL = %q, body = %q", res.FinalURL, res.Body)
	}
}

func TestRefreshTargetPreservesIPv6ZoneCase(t *testing.T) {
	for _, tc := range []struct {
		name, target string
		wantOK       bool
	}{
		{"異なるゾーン", "http://[fe80::1%25eth0]/", true},
		{"同じゾーン", "http://[fe80::1%25Eth0]/", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := &Result{FinalURL: "http://[fe80::1%25Eth0]/", ContentType: "text/html", Body: []byte(`<meta http-equiv="refresh" content="0;url=` + tc.target + `">`)}
			got, ok, err := NewFetcher().refreshTarget(context.Background(), res)
			if err != nil || ok != tc.wantOK || (ok && got != tc.target) || (!ok && got != "") {
				t.Fatalf("refreshTarget = %q, %v, %v; want target %q, followed %v", got, ok, err, tc.target, tc.wantOK)
			}
		})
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
		{"template内", `<template><meta http-equiv="refresh" content="0;url=/other"></template>`},
		{"入れ子のtemplate内", `<template><template></template><meta http-equiv="refresh" content="0;url=/other"></template>`},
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

func TestRefreshTargetSamePageWithCurrentFragment(t *testing.T) {
	res := &Result{FinalURL: "https://example.com/self#top", ContentType: "text/html", Body: []byte(`<meta http-equiv="refresh" content="0;url=/self">`)}
	if target, ok, _ := NewFetcher().refreshTarget(context.Background(), res); ok {
		t.Errorf("refreshTarget = %q, want suppressed", target)
	}
}

func TestFindMetaRefresh(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		want   string
		wantOK bool
	}{
		{"SVG の自己終了 template の後", `<svg><template/></svg><meta http-equiv="refresh" content="0;url=/a">`, "0;url=/a", true},
		{"foreignObject 内の HTML", `<svg><foreignObject><meta http-equiv="refresh" content="0;url=/a"></foreignObject></svg>`, "0;url=/a", true},
		{"foreignObject 内の template", `<svg><foreignObject><template><meta http-equiv="refresh" content="0;url=/a"></template></foreignObject></svg>`, "", false},
		{"通常", `<meta http-equiv="refresh" content="0;url=/a">`, "0;url=/a", true},
		{"template内は無視", `<template><meta http-equiv="refresh" content="0;url=/t"></template>`, "", false},
		{"template の後は有効", `<template><meta http-equiv="refresh" content="0;url=/t"></template><meta http-equiv="refresh" content="0;url=/a">`, "0;url=/a", true},
		{"入れ子の template を閉じても外側の中は無視", `<template><template></template><meta http-equiv="refresh" content="0;url=/t"></template><meta http-equiv="refresh" content="0;url=/a">`, "0;url=/a", true},
		{"対応しない閉じタグで深さが負にならない", `</template><meta http-equiv="refresh" content="0;url=/a">`, "0;url=/a", true},
		{"自己終了形式の template も開いたまま扱う", `<template/><meta http-equiv="refresh" content="0;url=/a">`, "", false},
		{"重複した http-equiv は最初の値を使う", `<meta http-equiv="x" http-equiv="refresh" content="0;url=/next">`, "", false},
		{"重複した content は最初の値を使う", `<meta content="0;url=/first" content="0;url=/second" http-equiv="refresh">`, "0;url=/first", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := findMetaRefresh([]byte(tt.body))
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("findMetaRefresh = (%q, %v), want (%q, %v)", got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestFindMetaRefreshDeepNesting(t *testing.T) {
	// パーサーの深さ上限内で深い位置にある refresh も見つける
	body := strings.Repeat("<div>", 500) + `<meta http-equiv="refresh" content="0;url=/deep">`
	if got, ok := findMetaRefresh([]byte(body)); !ok || got != "0;url=/deep" {
		t.Errorf("findMetaRefresh = (%q, %v), want (%q, true)", got, ok, "0;url=/deep")
	}
	// 本文の上限（5MB）近くまで入れ子にしても落ちないこと。パーサーが深すぎる文書をエラーにする場合も許容する
	for _, tag := range []string{"div", "span", "b"} {
		open := "<" + tag + ">"
		body := strings.Repeat(open, (5<<20)/len(open)-100) + `<meta http-equiv="refresh" content="0;url=/x">`
		findMetaRefresh([]byte(body))
	}
}

func TestFetchOverallTimeout(t *testing.T) {
	// 1回ごとのリクエストは期限より短いが、meta refresh の追従を含めた全体では期限を超える
	const step = 100 * time.Millisecond
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		select {
		case <-time.After(step):
		case <-r.Context().Done():
			return
		}
		n, _ := strconv.Atoi(r.URL.Query().Get("n"))
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, `<meta http-equiv="refresh" content="0;url=/?n=%d">`, n+1)
	}))
	defer srv.Close()

	f := NewFetcher()
	f.Timeout = 3 * step / 2
	start := time.Now()
	_, err := f.Fetch(srv.URL + "/?n=0")
	elapsed := time.Since(start)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
	if got := count.Load(); got >= DefaultMaxRefresh+1 {
		t.Errorf("リクエスト回数 = %d: 期限切れ後も追従を続けた", got)
	}
	if elapsed > 2*time.Second {
		t.Errorf("期限切れまで %v かかった", elapsed)
	}
}

func TestFetchSingleRequestTimeout(t *testing.T) {
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-done:
		}
	}))
	defer srv.Close()
	defer close(done)

	f := NewFetcher()
	f.Timeout = 50 * time.Millisecond
	if _, err := f.Fetch(srv.URL); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
}

// lateTransport は slow に含まれるパスへのリクエストだけ、期限が切れるまで待ってから
// 完全な応答を返す（応答本文はメモリ上にあるので、期限切れでも読み込みは成功する）。
type lateTransport struct {
	slow  map[string]bool
	count atomic.Int32
}

func (lt *lateTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	lt.count.Add(1)
	if lt.slow[req.URL.Path] {
		<-req.Context().Done()
	}
	body := "done"
	if req.URL.Path == "/a" {
		body = `<meta http-equiv="refresh" content="0;url=/b">`
	}
	return &http.Response{
		StatusCode:    http.StatusOK,
		Header:        http.Header{"Content-Type": {"text/html"}},
		Body:          io.NopCloser(strings.NewReader(body)),
		ContentLength: int64(len(body)),
		Request:       req,
	}, nil
}

func TestFetchDeadlineAfterSuccessfulGet(t *testing.T) {
	tests := []struct {
		name      string
		slow      string
		wantCount int32
	}{
		{"最初の取得で期限切れ", "/a", 1},
		{"meta refresh の追従先で期限切れ", "/b", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lt := &lateTransport{slow: map[string]bool{tt.slow: true}}
			f := NewFetcher()
			f.Client = &http.Client{Transport: lt}
			f.Timeout = 50 * time.Millisecond
			res, err := f.Fetch("http://example.test/a")
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("err = %v, res = %#v, want context.DeadlineExceeded", err, res)
			}
			if got := lt.count.Load(); got != tt.wantCount {
				t.Errorf("リクエスト回数 = %d, want %d", got, tt.wantCount)
			}
		})
	}
}

type deadlineBody struct {
	io.Reader
	ctx context.Context
}

func (b *deadlineBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	if err == io.EOF {
		<-b.ctx.Done()
	}
	return n, err
}

func (b *deadlineBody) Close() error { return nil }

type immediateRefreshTransport struct{ count atomic.Int32 }

func (tr *immediateRefreshTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	tr.count.Add(1)
	body := `<meta http-equiv="refresh" content="0;url=/next">`
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"text/html; charset=utf-8"}},
		Body:       &deadlineBody{Reader: strings.NewReader(body), ctx: req.Context()},
		Request:    req,
	}, nil
}

func TestFetchDeadlineBeforeRefreshParsing(t *testing.T) {
	tr := &immediateRefreshTransport{}
	f := NewFetcher()
	f.Client = &http.Client{Transport: tr}
	f.Timeout = 50 * time.Millisecond
	res, err := f.Fetch("http://example.test/")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, res = %#v, want context.DeadlineExceeded", err, res)
	}
	if got := tr.count.Load(); got != 1 {
		t.Errorf("リクエスト回数 = %d, want 1", got)
	}
}

func TestNewFetcherDefaults(t *testing.T) {
	f := NewFetcher()
	if f.Timeout != DefaultTimeout {
		t.Errorf("Timeout = %v, want %v", f.Timeout, DefaultTimeout)
	}
	if DefaultTimeout != 15*time.Second {
		t.Errorf("DefaultTimeout = %v, want 15s", DefaultTimeout)
	}
	if f.Client == nil || f.Client.Timeout != 0 {
		t.Errorf("Client にリクエスト毎のタイムアウトを設定しない: %#v", f.Client)
	}
}

func TestFetchShiftJIS(t *testing.T) {
	const page = `<html><head><title>日本語のページ</title></head><body><p>こんにちは、世界</p></body></html>`
	const metaPage = `<html><head><meta charset="Shift_JIS"><title>日本語のページ</title></head><body><p>こんにちは、世界</p></body></html>`
	tests := []struct {
		name   string
		ct     string
		body   string
		isHTML bool
	}{
		{"HTML（Content-Type の charset）", "text/html; charset=Shift_JIS", page, true},
		{"HTML（meta charset）", "text/html", metaPage, true},
		{"テキスト（Content-Type の charset）", "text/plain; charset=shift_jis", "こんにちは、世界\n二行目", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw := sjis(t, tt.body)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tt.ct)
				w.Write(raw)
			}))
			defer srv.Close()

			res, err := NewFetcher().Fetch(srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			if string(res.Body) != tt.body {
				t.Errorf("Body = %q, want %q", res.Body, tt.body)
			}
			if res.IsHTML() != tt.isHTML {
				t.Errorf("IsHTML() = %v", res.IsHTML())
			}
			p, err := renderResult(res, core.RenderOptions{ContentOnly: true, Width: 80})
			if err != nil {
				t.Fatal(err)
			}
			text := strings.Join(pageTexts(p), "\n")
			if !strings.Contains(text, "こんにちは、世界") {
				t.Errorf("表示行 = %q", text)
			}
			if tt.isHTML && p.Title != "日本語のページ" {
				t.Errorf("Title = %q", p.Title)
			}
		})
	}
}

func TestFetchPlainTextCharset(t *testing.T) {
	// charset のないテキストは本文中の meta タグ風の文字列で推定せず、BOM がなければ UTF-8 として読む
	const text = "<meta charset=windows-1252>\n日本語のテキスト"
	utf16, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewEncoder().String(text)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		ct   string
		raw  []byte
	}{
		{"charset なし", "text/plain", []byte(text)},
		{"charset なし（UTF-8 の BOM）", "text/plain", []byte("\xef\xbb\xbf" + text)},
		{"charset なし（UTF-16LE の BOM）", "text/plain", []byte(utf16)},
		{"未知の charset", "text/plain; charset=x-unknown", []byte(text)},
		{"charset=Shift_JIS", "text/plain; charset=Shift_JIS", sjis(t, text)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tt.ct)
				w.Write(tt.raw)
			}))
			defer srv.Close()

			res, err := NewFetcher().Fetch(srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			if string(res.Body) != text {
				t.Errorf("Body = %q, want %q", res.Body, text)
			}
		})
	}
}

func TestFetchShiftJISMetaRefresh(t *testing.T) {
	// meta refresh の移動先もデコード済みの本文から取り出す
	start := sjis(t, `<meta http-equiv="refresh" content="0;url=/日本">`)
	arrived := sjis(t, "到着")
	var gotPath atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=Shift_JIS")
		if r.URL.Path == "/start" {
			w.Write(start)
			return
		}
		gotPath.Store(r.URL.Path)
		w.Write(arrived)
	}))
	defer srv.Close()

	res, err := NewFetcher().Fetch(srv.URL + "/start")
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := gotPath.Load().(string); p != "/日本" {
		t.Errorf("移動先のパス = %q, want %q", p, "/日本")
	}
	if want := srv.URL + "/%E6%97%A5%E6%9C%AC"; res.FinalURL != want {
		t.Errorf("FinalURL = %q, want %q", res.FinalURL, want)
	}
	if string(res.Body) != "到着" {
		t.Errorf("Body = %q", res.Body)
	}
}

func TestFetchWithoutContentType(t *testing.T) {
	htmlBody := `<html><head><meta charset="Shift_JIS"><title>題名</title></head><body>本文</body></html>`
	tests := []struct {
		name     string
		raw      []byte
		wantErr  error
		wantBody string
	}{
		{"meta charset の HTML", sjis(t, htmlBody), nil, htmlBody},
		// デコード後ではなく元のバイト列で判定するので、バイナリはテキスト扱いにならない
		{"PNG", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), ErrUnsupportedType, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header()["Content-Type"] = nil // net/http による自動判定を止める
				w.Write(tt.raw)
			}))
			defer srv.Close()

			res, err := NewFetcher().Fetch(srv.URL)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !res.IsHTML() {
				t.Errorf("IsHTML() = false, ContentType = %q", res.ContentType)
			}
			if string(res.Body) != tt.wantBody {
				t.Errorf("Body = %q, want %q", res.Body, tt.wantBody)
			}
		})
	}
}

func TestFetchEmptyBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
	}))
	defer srv.Close()

	res, err := NewFetcher().Fetch(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Body) != 0 {
		t.Errorf("Body = %q", res.Body)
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

func TestFetchRawBodySizeLimit(t *testing.T) {
	// デコード後はほとんど空になる ISO-2022-JP の状態切り替えエスケープ列だけを、Content-Length なしの
	// chunked で送る。デコード後の大きさによらず、受信した生のバイト数が上限を超えたら ErrTooLarge にする
	const limit = 60000
	esc := "\x1b$B\x1b(B" // JIS X 0208 へ切り替えて ASCII に戻す（出力は空）
	if limit%len(esc) != 0 {
		t.Fatal("limit はエスケープ列の長さの倍数にする")
	}
	tests := []struct {
		name    string
		ct      string
		size    int
		wantErr bool
	}{
		{"テキスト 上限ちょうど", "text/plain; charset=iso-2022-jp", limit, false},
		{"テキスト 上限超過", "text/plain; charset=iso-2022-jp", limit + len(esc), true},
		{"HTML 上限超過", "text/html; charset=iso-2022-jp", limit + len(esc), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tt.ct)
				chunk := []byte(strings.Repeat(esc, 1000))
				for rest := tt.size; rest > 0; {
					n := min(rest, len(chunk))
					if _, err := w.Write(chunk[:n]); err != nil {
						return
					}
					w.(http.Flusher).Flush() // Content-Length を付けずに chunked で送る
					rest -= n
				}
			}))
			defer srv.Close()

			f := NewFetcher()
			f.MaxBodySize = limit
			res, err := f.Fetch(srv.URL)
			if tt.wantErr {
				if !errors.Is(err, ErrTooLarge) {
					t.Fatalf("err = %v, want ErrTooLarge", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Body) != 0 {
				t.Errorf("len(Body) = %d, want 0", len(res.Body))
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

func TestFetchMetaRefreshEmptyPathSamePage(t *testing.T) {
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<meta http-equiv="refresh" content="0;url=/#top">`)
	}))
	defer srv.Close()
	res, err := NewFetcher().Fetch(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if count.Load() != 1 || res.FinalURL != srv.URL {
		t.Fatalf("requests=%d final URL=%q", count.Load(), res.FinalURL)
	}
	example := &Result{FinalURL: "https://example.com", ContentType: "text/html", Body: res.Body}
	if target, ok, _ := NewFetcher().refreshTarget(context.Background(), example); ok {
		t.Fatalf("unexpected refresh: %q", target)
	}
}

func TestRefreshTargetNormalizesHost(t *testing.T) {
	for _, target := range []string{"https://EXAMPLE.COM:443/#top", "https://EXAMPLE.COM/#top"} {
		t.Run(target, func(t *testing.T) {
			res := &Result{FinalURL: "https://example.com/", ContentType: "text/html", Body: []byte(`<meta http-equiv="refresh" content="0;url=` + target + `">`)}
			if got, ok, _ := NewFetcher().refreshTarget(context.Background(), res); ok {
				t.Errorf("refreshTarget = %q, want suppressed", got)
			}
		})
	}
}

func TestRefreshTargetNormalizesZeroPaddedDefaultPorts(t *testing.T) {
	for _, tc := range []struct{ base, target string }{
		{"http://example.com/", "http://example.com:080/#top"},
		{"https://example.com/", "https://example.com:0443/#top"},
	} {
		t.Run(tc.target, func(t *testing.T) {
			res := &Result{FinalURL: tc.base, ContentType: "text/html", Body: []byte(`<meta http-equiv="refresh" content="0;url=` + tc.target + `">`)}
			if got, ok, _ := NewFetcher().refreshTarget(context.Background(), res); ok {
				t.Errorf("refreshTarget = %q, want suppressed", got)
			}
		})
	}
}

func TestFetchMetaRefreshUsesBase(t *testing.T) {
	for _, tt := range []struct{ base, want string }{{"/other/", "/other/next"}, {"../relative/", "/relative/next"}} {
		t.Run(tt.base, func(t *testing.T) {
			var mu sync.Mutex
			var paths []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				paths = append(paths, r.URL.Path)
				mu.Unlock()
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				if r.URL.Path == "/dir/page" {
					fmt.Fprintf(w, `<base href="%s"><meta http-equiv="refresh" content="0;url=next">`, tt.base)
				}
			}))
			defer srv.Close()
			res, err := NewFetcher().Fetch(srv.URL + "/dir/page")
			if err != nil {
				t.Fatal(err)
			}
			mu.Lock()
			defer mu.Unlock()
			if res.FinalURL != srv.URL+tt.want || len(paths) != 2 || paths[1] != tt.want {
				t.Fatalf("FinalURL = %q, paths = %v; want %s", res.FinalURL, paths, tt.want)
			}
		})
	}
}

func TestFetchMetaRefreshDocumentBase(t *testing.T) {
	for _, tc := range []struct{ name, start, page, base, want string }{
		{"malformed", "/page", "/page", `<nav><aside></nav><base href="/assets/">`, "/assets/next"},
		{"header", "/page", "/page", `<header><base href="/assets/"></header>`, "/assets/next"},
		{"deep first base", "/page", "/page", strings.Repeat("<div>", 509) + `<base href="/first/">` + strings.Repeat("</div>", 509) + `<base href="/later/">`, "/first/next"},
		{"absolute", "/page", "/page", "absolute", "/assets/next"},
		{"uppercase", "/page", "/page", `<BASE href="/assets/">`, "/assets/next"},
		{"redirect", "/start", "/dir/page", `<base href="../assets/">`, "/assets/next"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var paths []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				paths = append(paths, r.URL.Path)
				mu.Unlock()
				if tc.start != tc.page && r.URL.Path == tc.start {
					http.Redirect(w, r, tc.page, http.StatusFound)
					return
				}
				if r.URL.Path == tc.page {
					base := tc.base
					if base == "absolute" {
						base = `<base href="http://` + r.Host + `/assets/">`
					}
					w.Header().Set("Content-Type", "text/html")
					fmt.Fprint(w, base+`<meta http-equiv="refresh" content="0;url=next"><a href="next">next</a>`)
				}
			}))
			defer srv.Close()
			res, err := NewFetcher().Fetch(srv.URL + tc.start)
			if err != nil {
				t.Fatal(err)
			}
			mu.Lock()
			got := append([]string(nil), paths...)
			mu.Unlock()
			if res.FinalURL != srv.URL+tc.want || got[len(got)-1] != tc.want {
				t.Fatalf("FinalURL = %q, paths = %v", res.FinalURL, got)
			}
		})
	}
}

func TestRefreshTargetContextAndAbsolute(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res := &Result{FinalURL: "https://example.com/", ContentType: "text/html", Body: []byte(`<base href="/other/"><meta http-equiv="refresh" content="0;url=next">`)}
	if got, ok, err := NewFetcher().refreshTarget(ctx, res); got != "" || ok || !errors.Is(err, context.Canceled) {
		t.Fatalf("relative: %q %v %v", got, ok, err)
	}
	res.Body = []byte(`<base href="/other/"><meta http-equiv="refresh" content="0;url=https://other.example/next">`)
	if got, ok, err := NewFetcher().refreshTarget(context.Background(), res); got != "https://other.example/next" || !ok || err != nil {
		t.Fatalf("absolute: %q %v %v", got, ok, err)
	}
}

func TestFetchTimeoutDuringRefreshParsing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<html></html>")
	}))
	defer server.Close()
	started, release, done, finished := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	f := NewFetcher()
	f.parseRefreshTarget = func(*Result) (string, bool) {
		close(started)
		<-release
		close(done)
		return "", false
	}
	defer func() {
		close(release)
		select {
		case <-started:
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Error("parse did not finish")
			}
		default:
		}
		select {
		case <-finished:
		case <-time.After(2 * time.Second):
			t.Error("Fetch did not finish")
		}
	}()
	f.Timeout = time.Second
	result := make(chan error, 1)
	go func() { defer close(finished); _, err := f.Fetch(server.URL); result <- err }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("parse did not start")
	}
	select {
	case err := <-result:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Fetch did not return after deadline")
	}
}

func TestFetchMetaRefreshInsideHeadNoscript(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Path == "/" {
			fmt.Fprint(w, `<html><head><noscript><meta http-equiv="refresh" content="0;url=/next"></noscript></head></html>`)
			return
		}
		fmt.Fprint(w, "done")
	}))
	defer server.Close()
	res, err := NewFetcher().Fetch(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if res.FinalURL != server.URL+"/next" {
		t.Fatalf("FinalURL = %q", res.FinalURL)
	}
}

type responseWithoutRequestTransport struct {
	request *http.Request
}

func (tr responseWithoutRequestTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/plain"}},
		Body:       io.NopCloser(strings.NewReader("hello")),
		Request:    tr.request,
	}, nil
}

func TestFetchResponseWithoutRequestURL(t *testing.T) {
	for _, tc := range []struct {
		name    string
		request *http.Request
	}{
		{"nil request", nil},
		{"nil URL", &http.Request{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fetcher := NewFetcher()
			fetcher.Client = &http.Client{Transport: responseWithoutRequestTransport{request: tc.request}}
			const target = "https://example.test/page"
			res, err := fetcher.Fetch(target)
			if err != nil {
				t.Fatal(err)
			}
			if res.FinalURL != target {
				t.Fatalf("FinalURL = %q, want %q", res.FinalURL, target)
			}
		})
	}
}

type nilURLErrorTransport struct{}

func (nilURLErrorTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return nil, &url.Error{Op: "Get", URL: req.URL.String()}
}

func TestFetchURLErrorWithoutCause(t *testing.T) {
	fetcher := NewFetcher()
	fetcher.Client = &http.Client{Transport: nilURLErrorTransport{}}
	res, err := fetcher.Fetch("https://user:secret@example.test/page")
	if err == nil || res != nil {
		t.Fatalf("res = %v, err = %v", res, err)
	}
	if msg := err.Error(); strings.Contains(msg, "secret") || !strings.Contains(msg, "通信に失敗しました") {
		t.Fatalf("err = %q", msg)
	}
}

type redirectWithoutRequestTransport struct{}

func (redirectWithoutRequestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Path == "/old" {
		return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{"/dir/new"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/plain"}}, Body: io.NopCloser(strings.NewReader("hello"))}, nil
}

func TestFetchRedirectWithoutResponseRequest(t *testing.T) {
	transport := redirectWithoutRequestTransport{}
	client := &http.Client{Transport: transport}
	fetcher := NewFetcher()
	fetcher.Client = client
	res, err := fetcher.Fetch("https://example.test/old")
	if err != nil {
		t.Fatal(err)
	}
	if want := "https://example.test/dir/new"; res.FinalURL != want {
		t.Fatalf("FinalURL = %q, want %q", res.FinalURL, want)
	}
	if client.Transport != transport {
		t.Fatal("original client transport changed")
	}
}

func TestInvalidNavigationTargets(t *testing.T) {
	res := &Result{FinalURL: "https://example.com/", ContentType: "text/html", Body: []byte(`<meta http-equiv="refresh" content="0;url=https://example.com:/">`)}
	if target, ok := refreshTargetParsed(res); ok {
		t.Fatalf("invalid refresh followed: %q", target)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "https://example.com:/")
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()
	if _, err := NewFetcher().Fetch(srv.URL); err == nil {
		t.Fatal("invalid redirect accepted")
	}
}

// TestParseURLOr はレビュー46回目の指摘の回帰テスト。解析に失敗した URL では nil でなく fallback を返す。
func TestParseURLOr(t *testing.T) {
	fallback, err := url.Parse("https://example.com/dir/page")
	if err != nil {
		t.Fatal(err)
	}
	if got := parseURLOr("https://example.com/%zz", fallback); got != fallback {
		t.Fatalf("parseURLOr(invalid) = %v, want fallback", got)
	}
	if got := parseURLOr("https://example.com/assets/", fallback); got == nil || got.String() != "https://example.com/assets/" {
		t.Fatalf("parseURLOr(valid) = %v", got)
	}
	res := &Result{FinalURL: "https://example.com/dir/page", ContentType: "text/html", Body: []byte(`<base href="/assets/"><meta http-equiv="refresh" content="0;url=next">`)}
	if target, ok := refreshTargetParsed(res); !ok || target != "https://example.com/assets/next" {
		t.Fatalf("refreshTargetParsed = %q, %v", target, ok)
	}
}

func TestLateBaseAfterMillionNodes(t *testing.T) {
	body := `<a href="next">next</a><meta http-equiv="refresh" content="0;url=next">` + strings.Repeat("<br>", (1<<20)+1) + `<base href="/assets/">`
	if len(body) > DefaultMaxBodySize {
		t.Fatalf("body size = %d", len(body))
	}
	page, err := core.Render(strings.NewReader(body), func() *url.URL { u, _ := url.Parse("https://example.com/dir/page"); return u }(), false, 80)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Links) != 1 || page.Links[0].URL != "https://example.com/assets/next" {
		t.Fatalf("links = %+v", page.Links)
	}
	res := &Result{FinalURL: "https://example.com/dir/page", ContentType: "text/html", Body: []byte(body)}
	got, ok, err := NewFetcher().refreshTarget(context.Background(), res)
	if err != nil || !ok || got != "https://example.com/assets/next" {
		t.Fatalf("refreshTarget = %q, %v, %v", got, ok, err)
	}
}

func TestCustomUserAgent(t *testing.T) {
	var got []string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = append(got, r.Header.Get("User-Agent"))
		mu.Unlock()
		switch r.URL.Path {
		case "/img.png":
			w.Header().Set("Content-Type", "image/png")
			w.Write([]byte("\x89PNG\r\n\x1a\n"))
		case "/a.zip":
			w.Header().Set("Content-Type", "application/zip")
			w.Write([]byte("zip"))
		default:
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("<p>ok</p>"))
		}
	}))
	defer srv.Close()

	a, _ := newTestApp(t, 40, 10)
	cfg := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, cfg, "[http]\nuser_agent = \"CustomKTB/9.9\"\n")
	a.bookmarks.path = cfg
	a.loadHTTPConfig()
	if a.fetcher.UserAgent != "CustomKTB/9.9" {
		t.Fatalf("UserAgent = %q, want %q", a.fetcher.UserAgent, "CustomKTB/9.9")
	}

	if _, err := a.fetcher.Fetch(srv.URL + "/"); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	pageURL, _ := url.Parse(srv.URL + "/")
	if _, err := a.fetcher.FetchImage(context.Background(), srv.URL+"/img.png", pageURL); err != nil {
		t.Fatalf("FetchImage: %v", err)
	}
	if _, err := a.fetcher.Download(context.Background(), srv.URL+"/a.zip", t.TempDir()); err != nil {
		t.Fatalf("Download: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 3 {
		t.Fatalf("requests = %v", got)
	}
	for i, ua := range got {
		if ua != "CustomKTB/9.9" {
			t.Errorf("request %d User-Agent = %q, want %q", i, ua, "CustomKTB/9.9")
		}
	}

	// 不正な値（制御文字など）では既存の設定を上書きしない
	writeFile(t, cfg, "[http]\nuser_agent = \"bad\\r\\nX: 1\"\n")
	a.loadHTTPConfig()
	if a.fetcher.UserAgent != "CustomKTB/9.9" {
		t.Errorf("不正な user_agent で上書きされた: %q", a.fetcher.UserAgent)
	}
}
