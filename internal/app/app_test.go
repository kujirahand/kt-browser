package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
)

func pageTexts(page *core.Page) []string {
	texts := make([]string, len(page.Lines))
	for i, l := range page.Lines {
		texts[i] = l.Text
	}
	return texts
}

// newTestApp は端末の代わりに tcell のシミュレーション画面を使う App を作る。
func newTestApp(t *testing.T, w, h int) (*App, tcell.SimulationScreen) {
	t.Helper()
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Fini)
	s.SetSize(w, h)
	return newApp(s, Options{}), s
}

type wantCell struct {
	x    int
	main rune
	comb []rune
}

func checkCells(t *testing.T, s tcell.Screen, y int, want []wantCell) {
	t.Helper()
	for _, c := range want {
		main, comb, _, _ := s.GetContent(c.x, y)
		if main != c.main || string(comb) != string(c.comb) { // nil と空スライスを区別しない
			t.Errorf("(%d, %d) = %q %q, want %q %q", c.x, y, main, comb, c.main, c.comb)
		}
	}
}

func TestTextPage(t *testing.T) {
	page := textPage([]byte("\ufeffa\tb\r\nあいう\rxyz\n\n"), 4)
	want := []string{"a   ", "    ", "b", "あい", "う", "xyz"}
	if got := pageTexts(page); !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
}

func TestTextPageLineLimit(t *testing.T) {
	tests := []struct {
		name  string
		body  string
		width int
	}{
		{"改行が多い", strings.Repeat("x\n", core.MaxLines+10), 80},
		{"折り返しで行が多い", strings.Repeat("a", core.MaxLines+10), 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if n := len(textPage([]byte(tt.body), tt.width).Lines); n != core.MaxLines {
				t.Errorf("len(Lines) = %d, want %d", n, core.MaxLines)
			}
		})
	}
}

func TestDrawTextCombining(t *testing.T) {
	a, s := newTestApp(t, 20, 3)

	// 結合濁点は直前のセルに結合文字として付く
	if x := a.drawText(0, 0, 20, "がa", styleText); x != 3 {
		t.Errorf("drawText の戻り値 = %d, want 3", x)
	}
	checkCells(t, s, 0, []wantCell{{0, 'か', []rune{'゙'}}, {2, 'a', nil}})

	// 行頭の結合文字は空白を土台にして1桁で描く（前の描画呼び出しのセルには付かない）
	if x := a.drawText(0, 1, 20, "゙b", styleText); x != 2 {
		t.Errorf("行頭: drawText の戻り値 = %d, want 2", x)
	}
	checkCells(t, s, 1, []wantCell{{0, ' ', []rune{'゙'}}, {1, 'b', nil}})

	// 右端に収まった文字には結合文字が付き、はみ出す文字は描かない
	if x := a.drawText(0, 2, 2, "ab゙c", styleText); x != 2 {
		t.Errorf("右端: drawText の戻り値 = %d, want 2", x)
	}
	checkCells(t, s, 2, []wantCell{{0, 'a', nil}, {1, 'b', []rune{'゙'}}})
}

func TestDrawLineCombiningBeforeLink(t *testing.T) {
	a, s := newTestApp(t, 20, 1)
	line := core.Line{
		Text:  "が[01]x",
		Links: []core.LinkSpan{{Start: 2, End: 7, Index: 1}},
	}
	a.drawLine(0, 20, line)
	checkCells(t, s, 0, []wantCell{{0, 'か', []rune{'゙'}}, {2, '[', nil}, {6, 'x', nil}})
	if _, _, style, _ := s.GetContent(2, 0); style != styleLinkLabel {
		t.Errorf("リンク番号のスタイルが違う")
	}
	if _, _, style, _ := s.GetContent(6, 0); style != styleLink {
		t.Errorf("リンク本文のスタイルが違う")
	}
}

func TestDrawInputScroll(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		cursor int
		want   []wantCell
	}{
		// 幅20、プロンプト5桁、末尾1桁はカーソル用なので14桁ぶん表示する
		{"末尾にカーソル", "abcdefghijklmnopqrstuvwxyz", 26, []wantCell{{5, 'm', nil}, {18, 'z', nil}}},
		{"先頭付近にカーソル", "abcdefghijklmnopqrstuvwxyz", 3, []wantCell{{5, 'a', nil}, {19, 'o', nil}}},
		{"全角", strings.Repeat("あいうえお", 4), 20, []wantCell{{5, 'え', nil}, {17, 'お', nil}}},
		{"結合文字", "が", 2, []wantCell{{5, 'か', []rune{'゙'}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, s := newTestApp(t, 20, 3)
			a.input, a.cursor = []rune(tt.input), tt.cursor
			a.drawInput(1, 20, "URL> ")
			checkCells(t, s, 1, tt.want)
		})
	}
}

func TestInputLengthLimit(t *testing.T) {
	a, _ := newTestApp(t, 20, 3)
	a.enterURLMode()
	for i := 0; i < maxInputRunes+10; i++ {
		a.handleInputKey(tcell.NewEventKey(tcell.KeyRune, 'a', tcell.ModNone))
	}
	if len(a.input) != maxInputRunes || a.cursor != maxInputRunes {
		t.Errorf("len(input) = %d, cursor = %d, want %d", len(a.input), a.cursor, maxInputRunes)
	}
	if !a.statusErr {
		t.Errorf("上限超過の通知がない")
	}

	// 削除すれば再び入力できる
	a.handleInputKey(tcell.NewEventKey(tcell.KeyBackspace2, 0, tcell.ModNone))
	a.handleInputKey(tcell.NewEventKey(tcell.KeyRune, 'b', tcell.ModNone))
	if len(a.input) != maxInputRunes || a.input[len(a.input)-1] != 'b' {
		t.Errorf("削除後の入力が受け付けられない")
	}
}

func TestHistoryFollowsFinalURL(t *testing.T) {
	var mu sync.Mutex
	redirects := map[string]string{}
	setRedirect := func(from, to string) {
		mu.Lock()
		defer mu.Unlock()
		redirects[from] = to
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		to, ok := redirects[r.URL.Path]
		mu.Unlock()
		if ok {
			http.Redirect(w, r, to, http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, "<p>%s</p>", r.URL.Path)
	}))
	defer srv.Close()

	a, _ := newTestApp(t, 80, 24)
	current := func() string {
		u, _ := a.history.Current()
		return strings.TrimPrefix(u, srv.URL)
	}
	check := func(step, want string, wantLen int) {
		t.Helper()
		if got := current(); got != want || a.history.Len() != wantLen {
			t.Errorf("%s: Current = %q, Len = %d, want %q, %d（状態: %s）", step, got, a.history.Len(), want, wantLen, a.status)
		}
	}

	// 新規の読み込みはリダイレクト後のURLを記録する（従来どおり）
	setRedirect("/start", "/a")
	a.open(srv.URL + "/start")
	check("open /start", "/a", 1)
	a.open(srv.URL + "/b")
	check("open /b", "/b", 2)

	setRedirect("/a", "/a2")
	a.back()
	check("back", "/a2", 2)

	setRedirect("/b", "/b2")
	a.forward()
	check("forward", "/b2", 2)

	setRedirect("/b2", "/b3")
	a.reload()
	check("reload", "/b3", 2)

	// 置き換えた後も前後の履歴は保たれる
	a.back()
	check("back again", "/a2", 2)
	if !a.history.CanForward() {
		t.Errorf("進む履歴が消えた")
	}
}
