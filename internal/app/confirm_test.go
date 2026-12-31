package app

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
)

// newConfirmApp は送信された URL を記録するアプリを作る。handler が nil なら常に空のテキストを返す。
func newConfirmApp(t *testing.T, w, h int, handler func(*http.Request) *http.Response) (*App, tcell.SimulationScreen, *[]*http.Request) {
	t.Helper()
	a, screen := newTestApp(t, w, h)
	sent := &[]*http.Request{}
	a.fetcher.Client.Transport = roundTripFunc51(func(r *http.Request) (*http.Response, error) {
		*sent = append(*sent, r)
		if handler != nil {
			if resp := handler(r); resp != nil {
				resp.Request = r
				return resp, nil
			}
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/plain"}}, Body: http.NoBody, Request: r}, nil
	})
	return a, screen, sent
}

func submitURL(a *App, text string) {
	a.enterURLMode()
	a.input = []rune(text)
	a.cursor = len(a.input)
	a.submitInput()
}

func pressRune(a *App, r rune) { a.handleKey(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone)) }

func TestConfirmApprove(t *testing.T) {
	const input = "bob: my secret @example.com"
	for _, key := range []rune{'y', 'Y', 'ｙ'} {
		a, screen, sent := newConfirmApp(t, 80, 24, nil)
		submitURL(a, input)
		if a.mode != modeConfirm || len(*sent) != 0 {
			t.Fatalf("確認の前に送信した: mode = %v, sent = %d", a.mode, len(*sent))
		}
		a.draw()
		if row := rowText(screen, 1, 80); !strings.Contains(row, "検索サービスへ送信しますか") || !strings.Contains(row, "(y/N)") {
			t.Fatalf("prompt = %q", row)
		}
		for y := range 24 {
			if row := rowText(screen, y, 80); strings.Contains(row, "secret") {
				t.Fatalf("確認画面に秘密が出ている: %q", row)
			}
		}
		pressRune(a, key)
		if len(*sent) != 1 || (*sent)[0].URL.String() != core.SearchURL(input) || a.mode != modeView || a.statusErr {
			t.Fatalf("%c: sent = %d, mode = %v, status = %q", key, len(*sent), a.mode, a.status)
		}
		// 再読込では聞き直さず、同じ URL を取得する
		a.reload()
		if len(*sent) != 2 || a.statusErr {
			t.Fatalf("reload: sent = %d, status = %q", len(*sent), a.status)
		}
		a.draw()
		if row := rowText(screen, 0, 80); strings.Contains(row, "secret") {
			t.Fatalf("上部バーに秘密が出ている: %q", row)
		}
	}
}

func TestConfirmCancel(t *testing.T) {
	for _, ev := range []*tcell.EventKey{
		tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone),
		tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone),
		tcell.NewEventKey(tcell.KeyRune, 'n', tcell.ModNone),
		tcell.NewEventKey(tcell.KeyRune, 'q', tcell.ModNone),
		tcell.NewEventKey(tcell.KeyCtrlR, 0, tcell.ModCtrl),
	} {
		a, _, sent := newConfirmApp(t, 80, 24, nil)
		submitURL(a, "bob::secret @intranet")
		a.handleKey(ev)
		if a.mode != modeView || a.pending.URL != "" || a.quit || !strings.Contains(a.status, "取り消しました") {
			t.Errorf("%v: mode = %v, pending = %v, status = %q", ev.Name(), a.mode, a.pending, a.status)
		}
		pressRune(a, 'y') // 取り消した後の y で送信しない
		if len(*sent) != 0 {
			t.Errorf("%v: 取り消したのに送信した", ev.Name())
		}
	}
	// 確認中に別の入力へ移ったら、確認は取り消しになる
	a, _, sent := newConfirmApp(t, 80, 24, nil)
	submitURL(a, "bob::secret @intranet")
	a.enterURLMode()
	pressRune(a, 'y')
	if a.pending.URL != "" || a.mode != modeURL || len(*sent) != 0 {
		t.Errorf("mode = %v, pending = %v, sent = %d", a.mode, a.pending, len(*sent))
	}
}

func TestConfirmCommandAndStart(t *testing.T) {
	const raw = "https://h.test/bob:sec?ret@example.com"
	a, screen, sent := newConfirmApp(t, 80, 24, nil)
	a.execCommand("open " + raw)
	a.draw()
	if row := rowText(screen, 1, 80); a.mode != modeConfirm || !strings.Contains(row, "h.test") || strings.Contains(row, "bob") {
		t.Fatalf("mode = %v, prompt = %q", a.mode, row)
	}
	pressRune(a, 'y')
	if len(*sent) != 1 || (*sent)[0].URL.String() != raw {
		t.Fatalf("sent = %d, status = %q", len(*sent), a.status)
	}

	// 起動引数でも、イベントを受け付けるまで送信しない
	start, err := core.ResolveInput("bob: my secret @example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	a, _, sent = newConfirmApp(t, 80, 24, nil)
	a.visit(start)
	if a.mode != modeConfirm || len(*sent) != 0 {
		t.Fatalf("start: mode = %v, sent = %d", a.mode, len(*sent))
	}
}

func TestConfirmSmallScreen(t *testing.T) {
	for _, tc := range []struct {
		w, h int
		ok   bool
	}{{16, 3, true}, {15, 3, false}, {80, 2, false}, {45, 24, true}} {
		a, screen, sent := newConfirmApp(t, tc.w, tc.h, nil)
		_ = a.openInput("bob::secret @intranet")
		a.draw()
		if got := a.mode == modeConfirm; got != tc.ok {
			t.Errorf("%dx%d: confirm = %v, want %v", tc.w, tc.h, got, tc.ok)
		}
		if tc.ok && !strings.Contains(rowText(screen, 1, tc.w), "(y/N)") {
			t.Errorf("%dx%d: prompt = %q", tc.w, tc.h, rowText(screen, 1, tc.w))
		}
		if tc.ok {
			screen.SetSize(tc.w, 2)
			a.resize()
		}
		pressRune(a, 'y')
		if len(*sent) != 0 {
			t.Errorf("%dx%d: 見えない確認で送信した", tc.w, tc.h)
		}
	}
}

// TestConfirmApprovalScope は、承認が承認した URL だけに効き、リダイレクト先には及ばないことを確かめる。
func TestConfirmApprovalScope(t *testing.T) {
	const raw = "https://h.test/bob:sec?ret@example.com"
	redirect := func(to string) func(*http.Request) *http.Response {
		return func(r *http.Request) *http.Response {
			if r.URL.String() != raw {
				return nil
			}
			return &http.Response{StatusCode: 302, Header: http.Header{"Location": {to}}, Body: http.NoBody}
		}
	}
	a, _, sent := newConfirmApp(t, 80, 24, redirect("https://other.test/bob:sec?ret@example.com"))
	submitURL(a, raw)
	pressRune(a, 'y')
	if len(*sent) != 1 || !a.statusErr || strings.Contains(a.status, "ret@") {
		t.Fatalf("別サイトへ転送した: sent = %d, status = %q", len(*sent), a.status)
	}

	a, _, sent = newConfirmApp(t, 80, 24, redirect("https://other.test/ok"))
	submitURL(a, raw)
	pressRune(a, 'y')
	if len(*sent) != 2 || a.statusErr {
		t.Fatalf("sent = %d, status = %q", len(*sent), a.status)
	}
	if ref := (*sent)[1].Header.Get("Referer"); ref != "" {
		t.Fatalf("Referer = %q; 承認した URL をリダイレクト先に渡さない", ref)
	}

	// 承認していない URL は、ほかを承認した後も送信関門で止まる
	a.open("https://h.test/alice:sec?ret@example.com")
	if len(*sent) != 2 || !a.statusErr {
		t.Fatalf("未承認の URL を送信した: sent = %d", len(*sent))
	}
}
