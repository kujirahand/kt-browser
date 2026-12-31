package app

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
)

func bottomRow(a *App, s tcell.SimulationScreen) string {
	a.draw()
	w, h := s.Size()
	return rowText(s, h-1, w)
}

func TestHoverShowsURL(t *testing.T) {
	a, s := newFindApp(t, 80, 12, `<p><a href="/a">AAA</a> text<p><a href="/b">BBB</a>`)
	a.setStatus("元の表示")
	url := a.res.FinalURL
	for _, c := range []struct {
		x, y int
		want string
	}{{3, 1, "https://h.test/a"}, {1, 3, "https://h.test/b"}, {8, 1, "元の表示"}, {3, 1, "https://h.test/a"}, {3, 0, "元の表示"}} {
		mouse(a, c.x, c.y, tcell.ButtonNone)
		if got := bottomRow(a, s); !strings.Contains(got, c.want) || a.res.FinalURL != url {
			t.Errorf("(%d, %d): %q, want %q", c.x, c.y, got, c.want)
		}
	}
	// キー操作・スクロール・入力中・選択中は表示しない
	for name, f := range map[string]func(){
		"キー":    func() { pressRune(a, 'j') },
		"ホイール":  func() { mouse(a, 3, 1, tcell.WheelDown) },
		"入力中":   func() { a.enterURLMode(); mouse(a, 1, 3, tcell.ButtonNone) },
		"選択中":   func() { a.leaveInput(); pressRune(a, 'v'); mouse(a, 1, 3, tcell.ButtonNone) },
		"描き直した": func() { a.sel = nil; mouse(a, 3, 1, tcell.ButtonNone); a.rerender() },
	} {
		a.leaveInput()
		mouse(a, 8, 1, tcell.ButtonNone)
		mouse(a, 3, 1, tcell.ButtonNone)
		f()
		if got := bottomRow(a, s); strings.Contains(got, "https://h.test/") {
			t.Errorf("%s: %q", name, got)
		}
		a.sel = nil
	}
}

// クリックして開けなかった理由を、ポインターが少し動いただけで隠さない
func TestHoverKeepsError(t *testing.T) {
	a, s := newFindApp(t, 80, 12, `<p><a href="/a">AAA</a>`)
	a.fetcher.Client.Transport = roundTripFunc51(func(*http.Request) (*http.Response, error) { return nil, errors.New("offline") })
	mouse(a, 3, 1, tcell.ButtonNone)
	mouse(a, 3, 1, tcell.Button1)
	mouse(a, 3, 1, tcell.ButtonNone)
	mouse(a, 4, 1, tcell.ButtonNone)
	if got := bottomRow(a, s); !strings.Contains(got, "読み込み失敗") {
		t.Errorf("%q", got)
	}
	mouse(a, 20, 1, tcell.ButtonNone)
	mouse(a, 4, 1, tcell.ButtonNone)
	if got := bottomRow(a, s); !strings.Contains(got, "https://h.test/a") {
		t.Errorf("%q", got)
	}
}

func TestURLCommand(t *testing.T) {
	a, s := newFindApp(t, 80, 12, `<p><a href="/a">AAA</a> text <a href="https://ktb.invalid/README.md">R</a>`)
	url := a.res.FinalURL
	command(a, "url 1")
	mouse(a, 30, 5, tcell.ButtonNone) // ポインターが動いても消えない
	if got := bottomRow(a, s); !strings.Contains(got, "https://h.test/a") || a.res.FinalURL != url {
		t.Errorf("%q", got)
	}
	command(a, "url 2")
	if got := bottomRow(a, s); !strings.Contains(got, "kt-browser: README.md") {
		t.Errorf("%q", got)
	}
	command(a, "url 3")
	if got := bottomRow(a, s); !strings.Contains(got, "リンク番号 03 はありません") || !a.statusErr {
		t.Errorf("%q", got)
	}
	b, _ := newTestApp(t, 80, 12)
	command(b, "url 1") // ページがない
	if !b.statusErr {
		t.Errorf("status = %q", b.status)
	}
}

// 幅が足りなくても、移動先のホストの末尾が見えること
func TestLinkTextShowsHost(t *testing.T) {
	a := &App{page: &core.Page{Links: []core.Link{
		{URL: "https://example.com.login.account.evil.test/path?q=1"},
		{URL: "https://h.test/" + strings.Repeat("a", 100)},
		{URL: "https://h.test/?u=https://bob:secret@x.test/"},
		{URL: "https://日本語日本語日本語.test/"},
		{URL: "https://h.test/\u202egnp"},
	}}}
	for _, c := range []struct {
		link, room int
		want       string
	}{
		{1, 80, "https://example.com.login.account.evil.test/path?q=1"},
		{1, 20, "….account.evil.test…"},
		{2, 30, "https://h.test/" + strings.Repeat("a", 100)}, // 後ろは描くときに省く
		{3, 80, "https://h.test/?u=https://bob:****@x.test/"},
		{4, 14, "…日本語.test…"},
		{5, 80, "https://h.test/%E2%80%AEgnp"},
	} {
		if got := a.linkText(c.link, c.room); got != c.want {
			t.Errorf("%d, %d: %q, want %q", c.link, c.room, got, c.want)
		}
	}
	for room := range 40 { // 狭くても止まらない
		for n := range a.page.Links {
			a.linkText(n+1, room)
		}
	}
	// 実際の画面でも、狭い幅で末尾が見える
	b, s := newFindApp(t, 40, 12, `<p><a href="https://example.com.login.account.long.sub.domain.evil.test/x">A</a>`)
	command(b, "url 1")
	if got := bottomRow(b, s); !strings.Contains(got, "evil.test") {
		t.Errorf("%q", got)
	}
}
