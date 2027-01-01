package app

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kujirahand/kt-browser/internal/core"
)

func dumpURL(t *testing.T, target core.Target) (out, warn string, err error) {
	t.Helper()
	var o, w strings.Builder
	err = dump(&o, &w, NewFetcher(), Options{Start: target})
	return o.String(), w.String(), err
}

func serveHTML(t *testing.T, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestDumpWritesTextAndLinks(t *testing.T) {
	long := strings.Repeat("長い文", 100)
	base := serveHTML(t, `<h1>題名</h1><p>`+long+`</p><p><a href="/a">甲</a>と<a href="https://example.com/b?x=1">乙</a></p>`)
	out, warn, err := dumpURL(t, core.Target{URL: base + "/"})
	want := "# 題名\n\n" + long + "\n\n01甲と02乙\n\nリンク一覧:\n01 " + base + "/a\n02 https://example.com/b?x=1\n"
	if err != nil || out != want || warn != "" {
		t.Errorf("err=%v warn=%q\n got %q\nwant %q", err, warn, out, want)
	}
}

// リンクが100個以上なら、本文の番号と同じ3桁で一覧にも出す。
func TestDumpLinkDigitsMatchBody(t *testing.T) {
	base := serveHTML(t, strings.Repeat(`<p><a href="/x">x</a></p>`, 100))
	out, _, err := dumpURL(t, core.Target{URL: base})
	if err != nil || !strings.HasPrefix(out, "001x\n") || !strings.Contains(out, "\n001 "+base+"/x\n") || !strings.HasSuffix(out, "\n100 "+base+"/x\n") {
		t.Errorf("err=%v out=%q", err, out)
	}
}

func TestDumpWithoutLinksHasNoList(t *testing.T) {
	out, _, err := dumpURL(t, core.Target{URL: serveHTML(t, "<p>本文</p>")})
	if err != nil || out != "本文\n" {
		t.Errorf("err=%v out=%q", err, out)
	}
}

func TestDumpRemovesControlsAndPasswords(t *testing.T) {
	base := serveHTML(t, "<p>a\x1b]52;c;eA==\x07b\u009bc\U0010EEEE</p><p><a href=\"https://user:secret@example.com/\">x</a></p>")
	out, _, err := dumpURL(t, core.Target{URL: base})
	if err != nil || strings.ContainsAny(out, "\x1b\x07\u009b\U0010EEEE") || strings.Contains(out, "secret") {
		t.Errorf("err=%v out=%q", err, out)
	}
}

func TestDumpErrorsWriteNothing(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path == "/bin" {
			w.Header().Set("Content-Type", "application/zip")
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, "<p>error page</p>")
	}))
	defer srv.Close()
	for path, want := range map[string]string{"/none": "HTTP 404 Not Found", "/bin": ErrUnsupportedType.Error()} {
		out, _, err := dumpURL(t, core.Target{URL: srv.URL + path})
		if err == nil || !strings.Contains(err.Error(), want) || out != "" {
			t.Errorf("%s: err=%v out=%q", path, err, out)
		}
	}
	// 確認が必要な URL は、確認できないので送信しない
	requests = 0
	out, _, err := dumpURL(t, core.Target{URL: srv.URL + "/none", Confirm: true})
	if err == nil || out != "" || requests != 0 {
		t.Errorf("confirm: err=%v out=%q requests=%d", err, out, requests)
	}
	// 接続できないときのエラーに、URL のパスワードを出さない
	srv.Close()
	_, _, err = dumpURL(t, core.Target{URL: strings.Replace(srv.URL, "://", "://user:secret@", 1)})
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("password: err=%v", err)
	}
}

func TestDumpWarnsSimplified(t *testing.T) {
	out, warn, err := dumpURL(t, core.Target{URL: serveHTML(t, "<p>本文</p>"+strings.Repeat("<div>", 600))})
	if err != nil || !strings.Contains(out, "本文") || !strings.Contains(warn, "簡易表示") {
		t.Errorf("err=%v out=%q warn=%q", err, out, warn)
	}
}

type failingWriter struct{}

var errDiskFull = errors.New("disk full")

func (failingWriter) Write([]byte) (int, error) { return 0, errDiskFull }

func TestDumpReportsWriteError(t *testing.T) {
	err := dump(failingWriter{}, failingWriter{}, NewFetcher(), Options{Start: core.Target{URL: serveHTML(t, "<p>x</p>")}})
	if !errors.Is(err, errDiskFull) {
		t.Errorf("err=%v", err)
	}
}
