package app

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func response54(code int, contentType, body, location string) *http.Response {
	h := http.Header{"Content-Type": {contentType}}
	if location != "" {
		h.Set("Location", location)
	}
	return &http.Response{StatusCode: code, Header: h, Body: io.NopCloser(strings.NewReader(body))}
}

// 送信しないはずのフラグメントが、Referer でリダイレクト先に渡らないこと。
func TestReview54FragmentNotInReferer(t *testing.T) {
	a, _, sent := newConfirmApp(t, 80, 24, func(r *http.Request) *http.Response {
		if r.URL.Path == "/start" {
			return response54(302, "text/plain", "", "https://other.test/ok")
		}
		return nil
	})
	submitURL(a, "https://h.test/start#bob:secret@example.com")
	if len(*sent) != 2 || a.statusErr {
		t.Fatalf("sent = %d, status = %q", len(*sent), a.status)
	}
	if ref := (*sent)[1].Header.Get("Referer"); ref != "" {
		t.Errorf("Referer = %q", ref)
	}
}

func TestReview54RedactEncodedInput(t *testing.T) {
	for _, input := range []string{
		"bob%3A my secret %40example.com",
		"bob%253A my secret %2540example.com",
		"bob%25253A my secret %252540example.com",
		"bob: my secret @example.com",
	} {
		a, screen, sent := newConfirmApp(t, 160, 24, nil)
		submitURL(a, input)
		if a.mode != modeConfirm {
			t.Errorf("%q: 確認していない", input)
			continue
		}
		pressRune(a, 'y')
		a.draw()
		if row := rowText(screen, 0, 160); len(*sent) != 1 || strings.Contains(row, "secret") || !strings.Contains(row, "****") {
			t.Errorf("%q: sent = %d, 上部バー = %q", input, len(*sent), strings.TrimSpace(row))
		}
	}
	for _, unchanged := range []string{
		"https://example.test/a%2520b?q=100%2525",
		"https://example.test/?q=alice%2540example.com",
	} {
		if got := displayURL(unchanged); got != unchanged {
			t.Errorf("displayURL(%q) = %q", unchanged, got)
		}
	}
}

func TestReview54ConfirmKeyModifiers(t *testing.T) {
	for _, tc := range []struct {
		key  rune
		mod  tcell.ModMask
		want int
	}{{'y', tcell.ModNone, 1}, {'Y', tcell.ModShift, 1}, {'y', tcell.ModAlt, 0}, {'y', tcell.ModMeta, 0}, {'Y', tcell.ModShift | tcell.ModAlt, 0}} {
		a, _, sent := newConfirmApp(t, 80, 24, nil)
		submitURL(a, "bob: my secret @example.com")
		a.handleKey(tcell.NewEventKey(tcell.KeyRune, tc.key, tc.mod))
		if len(*sent) != tc.want || a.mode != modeView {
			t.Errorf("%c+%v: sent = %d, want %d", tc.key, tc.mod, len(*sent), tc.want)
		}
	}
}

// 画面が縮んだことを知らせるイベントより先に y が届いても、見えない確認で送信しないこと。
func TestReview54ConfirmHiddenByShrink(t *testing.T) {
	for _, size := range [][2]int{{80, 1}, {10, 24}} {
		a, screen, sent := newConfirmApp(t, 80, 24, nil)
		submitURL(a, "bob: my secret @example.com")
		screen.SetSize(size[0], size[1])
		pressRune(a, 'y')
		if len(*sent) != 0 || !a.statusErr || a.mode != modeView {
			t.Errorf("%v: sent = %d, status = %q", size, len(*sent), a.status)
		}
	}
}

// 承認は利用者の操作だけに効き、ページ内のリンクや転送で戻ってきた要求には効かないこと。
func TestReview54ApprovalOnlyForUserAction(t *testing.T) {
	const raw = "https://h.test/bob:sec?ret@example.com"
	a, _, sent := newConfirmApp(t, 80, 24, func(r *http.Request) *http.Response {
		if r.URL.Path == "/page" {
			return response54(200, "text/html", `<a href="`+raw+`">x</a>`, "")
		}
		return &http.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": {"text/plain"}, "Cache-Control": {"no-store"}},
			Body:       http.NoBody,
		}
	})
	a.noCache = true // 戻る・再入力が毎回通信して送信関門を通ることを確かめる
	a.fetcher.cache = nil
	submitURL(a, raw)
	pressRune(a, 'y')
	submitURL(a, "https://z.test/page")
	a.follow(1)
	if len(*sent) != 2 || !a.statusErr {
		t.Fatalf("リンクから送信した: sent = %d, status = %q", len(*sent), a.status)
	}
	// 戻る・再読込と、同じ URL の再入力は、聞き直さずに開ける
	a.back()
	a.reload()
	submitURL(a, raw)
	if len(*sent) != 5 || a.statusErr || a.mode != modeView {
		t.Fatalf("sent = %d, mode = %v, status = %q", len(*sent), a.mode, a.status)
	}

	for name, first := range map[string]*http.Response{
		"redirect": response54(302, "text/plain", "", "/next"),
		"refresh":  response54(200, "text/html", `<meta http-equiv="refresh" content="0;url=/next">`, ""),
	} {
		n := 0
		a, _, sent := newConfirmApp(t, 80, 24, func(r *http.Request) *http.Response {
			n++
			switch {
			case n == 1:
				return first
			case r.URL.Path == "/next":
				return response54(302, "text/plain", "", raw)
			}
			return nil
		})
		submitURL(a, raw)
		pressRune(a, 'y')
		if len(*sent) != 2 || !a.statusErr {
			t.Errorf("%s: 転送で戻った URL に送信した: sent = %d, status = %q", name, len(*sent), a.status)
		}
	}
}
