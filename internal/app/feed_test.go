package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kujirahand/kt-browser/internal/core"
)

// dumpTyped は ct の本文 body を取得して表示した文字を返す。
func dumpTyped(t *testing.T, ct string, body []byte) (out, base string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", ct)
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	out, _, err := dumpURL(t, core.Target{URL: srv.URL + "/dir/feed"})
	if err != nil {
		t.Fatalf("%s: %v", ct, err)
	}
	return out, srv.URL
}

func TestShowJSON(t *testing.T) {
	for _, ct := range []string{"application/json", "application/ld+json; charset=utf-8", "text/json"} {
		if out, _ := dumpTyped(t, ct, []byte(`{"a":["\u65e5"]}`)); out != "{\n  \"a\": [\n    \"日\"\n  ]\n}\n" {
			t.Errorf("%s: %q", ct, out)
		}
	}
	if out, _ := dumpTyped(t, "application/json", []byte("{broken \x1b[31m")); out != "{broken [31m\n" {
		t.Errorf("壊れた JSON: %q", out)
	}
}

func TestShowFeed(t *testing.T) {
	src := `<?xml version="1.0" encoding="Shift_JIS"?><rss><channel><title>題名</title><link>https://h.test/</link>
<item><title>記事&lt;script&gt;x&lt;/script&gt;</title><link>/a?x=1&amp;y=2</link><pubDate>昨日</pubDate><description>概要</description></item>
<item><title>危険</title><link>javascript:alert(1)</link></item><item/></channel></rss>`
	out, base := dumpTyped(t, "application/rss+xml", sjis(t, src))
	want := "# 題名\n\n01サイトを開く\n\n## 02記事\n\n昨日\n概要\n\n## 危険\n\n## （題名なし）\n\nリンク一覧:\n01 https://h.test/\n02 " + base + "/a?x=1&y=2\n"
	if out != want {
		t.Errorf("\n got %q\nwant %q", out, want)
	}
}

func TestShowXMLAsText(t *testing.T) {
	for _, src := range []string{"<config><a>1</a></config>", "<rss><channel><title>途中"} {
		if out, _ := dumpTyped(t, "text/xml", []byte(src)); out != src+"\n" {
			t.Errorf("%q: %q", src, out)
		}
	}
}

// 画面に開いたフィードの題名を上部バーに出し、番号で記事へ移動できる。
func TestOpenFeedItem(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/a" {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<p>article</p>"))
			return
		}
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(`<feed xmlns="http://www.w3.org/2005/Atom"><title>News</title><entry><title>A</title><link href="a"/></entry></feed>`))
	}))
	defer srv.Close()
	a, _ := newTestApp(t, 80, 20)
	a.open(srv.URL + "/")
	if a.page == nil || a.page.Title != "News" || len(a.page.Links) != 1 {
		t.Fatalf("page=%+v status=%q", a.page, a.status)
	}
	a.open(a.page.Links[0].URL)
	if got := strings.Join(pageTexts(a.page), "\n"); got != "article" {
		t.Errorf("%q", got)
	}
}
