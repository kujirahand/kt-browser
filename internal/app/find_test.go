package app

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// newFindApp は、body を本文とするページを開いたアプリを作る。
func newFindApp(t *testing.T, w, h int, body string) (*App, tcell.SimulationScreen) {
	t.Helper()
	a, s, _ := newConfirmApp(t, w, h, func(*http.Request) *http.Response {
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html; charset=utf-8"}}, Body: io.NopCloser(strings.NewReader(body))}
	})
	a.open("https://h.test/")
	a.draw()
	return a, s
}

// marked は画面で style の付いた文字を、行ごとに返す。
func marked(s tcell.SimulationScreen, style tcell.Style) []string {
	w, h := s.Size()
	var rows []string
	for y := range h {
		var b strings.Builder
		for x := 0; x < w; {
			r, _, st, cw := s.GetContent(x, y)
			if st == style {
				b.WriteRune(r)
			}
			x += max(cw, 1)
		}
		if b.Len() > 0 {
			rows = append(rows, b.String())
		}
	}
	return rows
}

func numbered(n int, every int) string {
	var b strings.Builder
	b.WriteString("<main>")
	for i := range n {
		if i%every == 0 {
			b.WriteString("<p>これは検索の行")
		} else {
			b.WriteString("<p>ほかの行")
		}
	}
	return b.String() + "</main>"
}

func TestFindKeys(t *testing.T) {
	a, s := newFindApp(t, 80, 24, numbered(100, 40)) // 0, 40, 80 番目
	pressRune(a, '/')
	if a.mode != modeFind {
		t.Fatalf("mode = %v", a.mode)
	}
	a.draw()
	typeKeys(a, "検索")
	check := func(step, status string) {
		t.Helper()
		a.draw()
		if a.mode != modeView || !strings.HasPrefix(a.status, status) {
			t.Errorf("%s: status = %q, want %q", step, a.status, status)
		}
		if got := marked(s, styleCurrentMatch); len(got) != 1 || got[0] != "検索" {
			t.Errorf("%s: 強調 = %q", step, got)
		}
	}
	check("最初", "検索 1/3")
	pressRune(a, 'n')
	check("n", "検索 2/3")
	pressRune(a, 'n')
	pressRune(a, 'n')
	check("末尾の次", "検索 1/3")
	pressRune(a, 'N')
	check("先頭の前", "検索 3/3")

	// 画面より後ろの最初の候補から始める
	a.scroll = 20
	pressRune(a, '/')
	typeKeys(a, "検索")
	check("途中から", "検索 2/3")

	pressKey(a, tcell.KeyEscape)
	a.draw()
	if a.find.query != "" || len(marked(s, styleCurrentMatch)) != 0 {
		t.Error("Esc で終わらない")
	}
	pressRune(a, 'n') // 「進む」に戻る
	if a.status != "進めるページがありません" {
		t.Errorf("status = %q", a.status)
	}
}

func TestFindCancelAndNotFound(t *testing.T) {
	a, _ := newFindApp(t, 80, 24, numbered(3, 1))
	pressRune(a, '/')
	pressKey(a, tcell.KeyEnter) // 空の語句
	if a.mode != modeView || a.statusErr || a.find.query != "" {
		t.Errorf("mode = %v, status = %q", a.mode, a.status)
	}
	typeKeys(a, "/検索")
	pressRune(a, '/')
	pasteKeys(a, "x")
	pressKey(a, tcell.KeyEscape) // 入力だけをやめ、前の検索は残す
	if a.mode != modeView || a.find.query != "検索" {
		t.Errorf("mode = %v, query = %q", a.mode, a.find.query)
	}
	a.enterCommandMode()
	typeKeys(a, "find ない語")
	if !a.statusErr || !strings.Contains(a.status, "見つかりません") || strings.Contains(a.status, "ない語") || a.find.query != "" {
		t.Errorf("status = %q", a.status)
	}
	a.enterCommandMode()
	typeKeys(a, "find の行")
	if !strings.HasPrefix(a.status, "検索 1/3") {
		t.Errorf("status = %q", a.status)
	}
}

// 折り返しをまたぐ語句は両方の行を強調し、幅を変えても同じ候補を指す
func TestFindResize(t *testing.T) {
	a, s := newFindApp(t, 10, 24, "<main><p>あ検索い検索う検索")
	typeKeys(a, "/検索")
	pressRune(a, 'n')
	a.draw()
	if got := marked(s, styleCurrentMatch); strings.Join(got, "|") != "検|索" {
		t.Errorf("強調 = %q", got)
	}
	s.SetSize(80, 24)
	a.resize()
	a.draw()
	if got := marked(s, styleCurrentMatch); a.find.current != 1 || strings.Join(got, "|") != "検索" {
		t.Errorf("current = %d, 強調 = %q", a.find.current, got)
	}
	if got := marked(s, styleMatch); strings.Join(got, "|") != "検索検索" {
		t.Errorf("ほかの候補 = %q", got)
	}
}

// 表示モードを切り替えると、その範囲で探し直す
func TestFindToggle(t *testing.T) {
	a, _ := newFindApp(t, 80, 24, "<nav>検索</nav><main><p>検索</main>")
	typeKeys(a, "/検索")
	if !strings.HasPrefix(a.status, "検索 1/1") {
		t.Errorf("status = %q", a.status)
	}
	a.toggle()
	a.draw()
	pressRune(a, 'n')
	if !strings.HasPrefix(a.status, "検索 2/2") {
		t.Errorf("status = %q", a.status)
	}

	b, _ := newFindApp(t, 80, 24, "<nav>検索</nav><main><p>本文</main>")
	b.toggle()
	typeKeys(b, "/検索")
	b.toggle()
	b.draw()
	pressRune(b, 'n') // 候補がなくなっても落ちない
	if !b.statusErr {
		t.Errorf("status = %q", b.status)
	}
}

func TestFindEndsOnNavigation(t *testing.T) {
	a, _ := newFindApp(t, 80, 24, numbered(3, 1))
	a.open("https://h.test/2")
	typeKeys(a, "/検索")
	a.back()
	if a.find.query != "" {
		t.Error("戻っても検索が残る")
	}
	typeKeys(a, "/検索")
	a.open("https://h.test/3")
	if a.find.query != "" {
		t.Error("別のページを開いても検索が残る")
	}
}

func TestFindLinkMark(t *testing.T) {
	a, s := newFindApp(t, 80, 24, `<main><h2>見出し</h2><p>read the <a href="/x">docs</a>`)
	typeKeys(a, "/THE docs")
	a.draw()
	if got := marked(s, styleCurrentMatch); len(got) != 1 || got[0] != "the 01docs" {
		t.Errorf("強調 = %q", got)
	}
	typeKeys(a, "/出し")
	a.draw()
	if got := marked(s, styleCurrentMatch); len(got) != 1 || got[0] != "出し" {
		t.Errorf("見出しの強調 = %q", got)
	}
	b, _ := newTestApp(t, 80, 24) // ページがないとき
	typeKeys(b, "/x")
	if b.mode != modeView {
		t.Errorf("mode = %v", b.mode)
	}
}
