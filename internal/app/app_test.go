package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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

func TestTextPageWideRuneAtWidthOne(t *testing.T) {
	if got := pageTexts(textPage([]byte("A日\nB"), 1)); !reflect.DeepEqual(got, []string{"A", "B"}) {
		t.Fatalf("lines = %q, want [A B]", got)
	}
	page := textPage([]byte("日A"), 1)
	for _, line := range page.Lines {
		if core.DisplayWidth(line.Text) > 1 {
			t.Fatalf("line too wide: %q", line.Text)
		}
	}
	a, screen := newTestApp(t, 1, 1)
	for _, line := range page.Lines {
		a.drawText(0, 0, 1, line.Text, styleText)
	}
	checkCells(t, screen, 0, []wantCell{{0, 'A', nil}})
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

func prefixByWidth(s string, width int) string {
	var b strings.Builder
	for _, r := range s {
		w := core.RuneWidth(r)
		if w > width {
			break
		}
		b.WriteRune(r)
		width -= w
	}
	return b.String()
}

func TestTextPageResourceLimits(t *testing.T) {
	if n := len(textPage([]byte(strings.Repeat("\n", core.MaxLines*2)), 80).Lines); n > core.MaxLines {
		t.Fatalf("lines = %d, limit = %d", n, core.MaxLines)
	}
	comb := strings.Repeat("\u0301", core.MaxCombining)
	if got := pageTexts(textPage([]byte(comb+comb+"x\ny"), 80)); !reflect.DeepEqual(got, []string{comb + "x", "y"}) {
		t.Errorf("combining line = %q", got)
	}
	page := textPage([]byte(strings.Repeat("x", core.MaxCells+10)), 0)
	if got := core.DisplayWidth(page.Lines[0].Text); got != core.MaxCells {
		t.Errorf("cells = %d, want %d", got, core.MaxCells)
	}
}

func TestDrawTextWidthMatchesScreen(t *testing.T) {
	for _, sample := range []string{"[●] [←] [→]", "aか\u3099🚀z", "\u0301ab"} {
		t.Run(sample, func(t *testing.T) {
			want := 0
			for _, r := range sample {
				want += core.RuneWidth(r)
			}
			a, screen := newTestApp(t, want+2, 1)
			if got := a.drawText(0, 0, want+2, sample, styleText); got != want {
				t.Errorf("drawText = %d, want %d", got, want)
			}
			for x := 0; x < want; {
				main, _, _, width := screen.GetContent(x, 0)
				if main == 0 || width < 1 {
					t.Fatalf("empty cell at %d", x)
				}
				x += width
			}
			if main, _, _, _ := screen.GetContent(want, 0); main != 0 && main != ' ' {
				t.Errorf("unexpected cell after text: %q", main)
			}
		})
	}
}

func TestDrawTextCombining(t *testing.T) {
	a, s := newTestApp(t, 20, 5)

	// 結合濁点は直前のセルに結合文字として付く
	if x := a.drawText(0, 0, 20, "がa", styleText); x != 3 {
		t.Errorf("drawText の戻り値 = %d, want 3", x)
	}
	checkCells(t, s, 0, []wantCell{{0, 'か', []rune{'゙'}}, {2, 'a', nil}})

	// 行頭の結合文字は次の文字のセルに付け、桁を進めない（前の描画呼び出しのセルには付かない）
	if x := a.drawText(0, 1, 20, "゙b", styleText); x != 1 {
		t.Errorf("行頭: drawText の戻り値 = %d, want 1", x)
	}
	checkCells(t, s, 1, []wantCell{{0, 'b', []rune{'゙'}}})

	// 結合文字だけの行は空白を土台にして1桁で描く
	if x := a.drawText(0, 3, 20, "゙゚", styleText); x != 1 {
		t.Errorf("結合文字のみ: drawText の戻り値 = %d, want 1", x)
	}
	checkCells(t, s, 3, []wantCell{{0, ' ', []rune{'゙', '゚'}}})

	// 行頭の結合文字の後の文字が収まらなければ、結合文字も描かない
	if x := a.drawText(0, 4, 1, "゙あ", styleText); x != 0 {
		t.Errorf("収まらない: drawText の戻り値 = %d, want 0", x)
	}
	if _, comb, _, _ := s.GetContent(0, 4); len(comb) != 0 {
		t.Errorf("収まらない: 結合文字が描かれた: %q", comb)
	}

	// 右端に収まった文字には結合文字が付き、はみ出す文字は描かない
	if x := a.drawText(0, 2, 2, "ab゙c", styleText); x != 2 {
		t.Errorf("右端: drawText の戻り値 = %d, want 2", x)
	}
	checkCells(t, s, 2, []wantCell{{0, 'a', nil}, {1, 'b', []rune{'゙'}}})
}

func TestDrawTextManyCombining(t *testing.T) {
	// 結合文字が多いセルでも描画が終わり、セルの内容は主文字＋先頭から core.MaxCombining 個の結合文字になる
	const n = 2000
	comb := []rune(strings.Repeat("́", n))
	kept := comb[:core.MaxCombining]
	a, s := newTestApp(t, 20, 3)
	if x := a.drawText(0, 0, 20, "a"+string(comb)+"b", styleText); x != 2 {
		t.Errorf("drawText の戻り値 = %d, want 2", x)
	}
	checkCells(t, s, 0, []wantCell{{0, 'a', kept}, {1, 'b', nil}})

	// 行頭の結合文字だけの行も同じ
	if x := a.drawText(0, 1, 20, string(comb), styleText); x != 1 {
		t.Errorf("結合文字のみ: drawText の戻り値 = %d, want 1", x)
	}
	checkCells(t, s, 1, []wantCell{{0, ' ', kept}})

	// リンク内の文字でもスタイルを保ったまま付く
	line := core.Line{Text: "01x" + string(comb), Links: []core.LinkSpan{{Start: 0, End: 3, Index: 1, Label: 2}}}
	a.drawLine(2, 20, line)
	checkCells(t, s, 2, []wantCell{{0, '0', nil}, {2, 'x', kept}})
	if _, _, style, _ := s.GetContent(2, 2); style != styleLink {
		t.Errorf("結合文字を付けたリンク本文のスタイルが違う")
	}
}

func TestDrawLineClipsMultipleLinks(t *testing.T) {
	page, err := core.Render(strings.NewReader(`<pre><a href="https://example.com/a">A</a> text <a href="https://example.com/b">long link</a></pre>`), nil, false, 80)
	if err != nil || len(page.Lines) != 1 || len(page.Lines[0].Links) != 2 {
		t.Fatalf("page = %#v, err = %v", page, err)
	}
	line := page.Lines[0]
	width := line.Links[1].Start + 6
	a, screen := newTestApp(t, width, 1)
	a.drawLine(0, width, line)
	for x := 0; x < width; x++ {
		want := styleText
		for _, span := range line.Links {
			if x >= span.Start && x < span.End {
				want = styleLink
				if x < span.Start+2 {
					want = styleLinkLabel
				}
			}
		}
		if _, _, got, _ := screen.GetContent(x, 0); got != want {
			t.Errorf("column %d: style = %v, want %v", x, got, want)
		}
	}
	spans := a.drawnLinks[0]
	if len(spans) != 2 || spans[0] != line.Links[0] || spans[1].Start != line.Links[1].Start || spans[1].End != width || spans[1].Index != line.Links[1].Index {
		t.Fatalf("drawn links = %#v", spans)
	}
}

func TestDrawLineEmojiBeforeLink(t *testing.T) {
	// core の表示幅と tcell の描画位置が一致し、絵文字の直後のリンクの範囲が画面上のリンクと重なる
	page, err := core.Render(strings.NewReader(`<p>🚀<a href="https://e.x/">Go</a></p>`), nil, false, 80)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Lines) != 1 || len(page.Lines[0].Links) != 1 {
		t.Fatalf("Lines = %#v", page.Lines)
	}
	line := page.Lines[0]
	if span := line.Links[0]; span.Start != 2 || span.End != 6 {
		t.Fatalf("LinkSpan = %#v, want Start 2, End 6", span)
	}
	a, s := newTestApp(t, 20, 1)
	a.drawLine(0, 20, line)
	checkCells(t, s, 0, []wantCell{{0, '🚀', nil}, {2, '0', nil}, {4, 'G', nil}, {5, 'o', nil}})
	if _, _, style, _ := s.GetContent(2, 0); style != styleLinkLabel {
		t.Errorf("リンク番号のスタイルが違う")
	}
	if _, _, style, _ := s.GetContent(4, 0); style != styleLink {
		t.Errorf("リンク本文のスタイルが違う")
	}
}

func TestDrawLineCombiningBeforeLink(t *testing.T) {
	a, s := newTestApp(t, 20, 1)
	line := core.Line{
		Text:  "が01x",
		Links: []core.LinkSpan{{Start: 2, End: 5, Index: 1, Label: 2}},
	}
	a.drawLine(0, 20, line)
	checkCells(t, s, 0, []wantCell{{0, 'か', []rune{'゙'}}, {2, '0', nil}, {4, 'x', nil}})
	if _, _, style, _ := s.GetContent(2, 0); style != styleLinkLabel {
		t.Errorf("リンク番号のスタイルが違う")
	}
	if _, _, style, _ := s.GetContent(4, 0); style != styleLink {
		t.Errorf("リンク本文のスタイルが違う")
	}
}

func TestDrawLineLeadingCombiningLink(t *testing.T) {
	// core は行頭の結合文字を幅0として数えるので、リンク範囲は桁0から始まる
	line := core.Line{
		Text:  "゙01xy",
		Links: []core.LinkSpan{{Start: 0, End: 4, Index: 1, Label: 2}},
	}
	if w := core.DisplayWidth(line.Text); w != 4 {
		t.Fatalf("DisplayWidth = %d, want 4", w)
	}
	a, s := newTestApp(t, 20, 1)
	a.drawLine(0, 20, line)
	checkCells(t, s, 0, []wantCell{{0, '0', []rune{'゙'}}, {1, '1', nil}, {2, 'x', nil}, {3, 'y', nil}})
	for x := 0; x < 2; x++ {
		if _, _, style, _ := s.GetContent(x, 0); style != styleLinkLabel {
			t.Errorf("桁 %d: リンク番号のスタイルが違う", x)
		}
	}
	for x := 2; x < 4; x++ {
		if _, _, style, _ := s.GetContent(x, 0); style != styleLink {
			t.Errorf("桁 %d: リンク本文のスタイルが違う", x)
		}
	}
	if _, _, style, _ := s.GetContent(4, 0); style == styleLink {
		t.Errorf("リンク範囲の外までリンクのスタイルになった")
	}
}

// rowText は y 行目の画面の文字列を返す。描画側と同じく core.RuneWidth で全角文字の2桁目を飛ばす。
func rowText(s tcell.Screen, y, w int) string {
	var b strings.Builder
	for x := 0; x < w; {
		main, comb, _, _ := s.GetContent(x, y)
		b.WriteRune(main)
		b.WriteString(string(comb))
		x += max(core.RuneWidth(main), 1)
	}
	return b.String()
}

func TestDrawBottomBarNarrow(t *testing.T) {
	const msg = "読み込み失敗: Get \"https://example.com/\": dial tcp: lookup example.com: no such host"
	a, s := newTestApp(t, 80, 24)
	a.setError(msg)
	a.draw()
	bar := rowText(s, 23, 80)
	if !strings.HasPrefix(bar, "[←] [i] [a] [:] [q] [本文のみ] ") {
		t.Errorf("短縮形のボタンになっていない: %q", bar)
	}
	// 状態メッセージは右端で切れるが、先頭から表示される
	i := strings.Index(bar, "読み込み失敗: Get")
	if i < 0 {
		t.Fatalf("状態メッセージの先頭が描画されていない: %q", bar)
	}
	x := core.DisplayWidth(bar[:i])
	if _, _, style, _ := s.GetContent(x, 23); style != styleBarError {
		t.Errorf("状態メッセージのスタイルが違う")
	}

	// ボタンのクリック範囲も短縮形に合わせる
	a.click(core.DisplayWidth("[←] [i] [a] [:] ")+1, 23)
	if !a.quit {
		t.Errorf("[q] のクリックで終了しない")
	}

	// 幅56はまだ短縮形のボタンを描く
	a, s = newTestApp(t, 56, 24)
	a.setError(msg)
	a.draw()
	if bar := rowText(s, 23, 56); !strings.HasPrefix(bar, "[←] [i] [a] [:] [q] [本文のみ] "+prefixByWidth(msg, 56-core.DisplayWidth("[←] [i] [a] [:] [q] [本文のみ] "))) {
		t.Errorf("幅56: %q", bar)
	}

	// 幅110以上は従来どおり
	a, s = newTestApp(t, 110, 24)
	a.draw()
	if bar := rowText(s, 23, 110); !strings.HasPrefix(bar, "[←] 戻る  [i] URL入力  [a] カーソル  [:] コマンド  [q] 終了 [本文のみ]") {
		t.Errorf("幅110: %q", bar)
	}
}

func TestDrawBottomBarTiny(t *testing.T) {
	const msg = "読み込み失敗: Get \"https://example.com/\": dial tcp: lookup example.com: no such host"
	a, s := newTestApp(t, 32, 10)
	a.setError(msg)
	a.draw()
	// ボタン列を描かず、状態メッセージを先頭から描く
	bar := rowText(s, 9, 32)
	const head = "読み込み失敗"
	if !strings.HasPrefix(bar, head) {
		t.Fatalf("状態メッセージの先頭が見えない: %q", bar)
	}
	if _, _, style, _ := s.GetContent(0, 9); style != styleBarError {
		t.Errorf("状態メッセージのスタイルが違う")
	}
	// 下部バーをクリックすると状態が消え、ボタンから URL 入力に移れる。
	a.handleMouse(tcell.NewEventMouse(0, 9, tcell.Button1, 0))
	a.handleMouse(tcell.NewEventMouse(0, 9, tcell.ButtonNone, 0))
	a.draw()
	if bar := rowText(s, 9, 32); !strings.HasPrefix(bar, "[←] [i]") {
		t.Fatalf("状態消去後のボタン列: %q", bar)
	}
	a.handleMouse(tcell.NewEventMouse(core.DisplayWidth("[←] ")+1, 9, tcell.Button1, 0))
	a.draw()
	if a.mode != modeURL || !strings.HasPrefix(rowText(s, 1, 32), "URL> ") {
		t.Errorf("URL 入力に移行しない: mode = %v, row = %q", a.mode, rowText(s, 1, 32))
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
		// 逆向きにたどると開始位置が "か" の直後の結合濁点になる。濁点を読み飛ばして "x" から描く
		{"開始位置が結合文字", "が" + strings.Repeat("x", 14), 16, []wantCell{{5, 'x', nil}, {18, 'x', nil}}},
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
	a.noCache = true // 戻る・進むでサーバーから再取得したときのリダイレクト追従を確かめる
	a.fetcher.cache = nil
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

func TestResizeCancelsLinkNumber(t *testing.T) {
	var mu sync.Mutex
	var requests []string
	getRequests := func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), requests...) }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<pre>xxxx<a href="/hidden">long link</a></pre>`)
		for i := 0; i < 12; i++ {
			fmt.Fprintf(w, `<p><a href="/link%d">link</a></p>`, i)
		}
	}))
	defer srv.Close()
	a, screen := newTestApp(t, 80, 24)
	a.wrapPre = false // 狭くすると <pre> の右端のリンクが見えなくなる表示で試す
	a.open(srv.URL + "/page")
	if len(a.page.Links) < 2 || !strings.HasSuffix(a.page.Links[0].URL, "/hidden") {
		t.Fatalf("initial links = %v", a.page.Links)
	}
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, '1', 0))
	screen.SetSize(5, 24)
	a.resize()
	if len(a.page.Links) == 0 || !strings.HasSuffix(a.page.Links[0].URL, "/link0") {
		t.Fatalf("resized links = %v", a.page.Links)
	}
	if a.digits != "" || !strings.Contains(a.status, "取り消し") {
		t.Fatalf("digit = %q, status = %q", a.digits, a.status)
	}
	a.draw()
	ch, _, _, _ := screen.GetContent(0, 23)
	if ch != []rune(a.status)[0] {
		t.Fatalf("status first cell = %q, status = %q", ch, a.status)
	}
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, '2', 0))
	snapshot := getRequests()
	if len(snapshot) != 1 {
		t.Fatalf("unexpected navigation: %v", snapshot)
	}
}

func TestClickOnlyDrawnLinkCells(t *testing.T) {
	var mu sync.Mutex
	var requests []string
	getRequests := func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), requests...) }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<pre><a href="/next">あ</a></pre>`)
	}))
	defer srv.Close()
	a, screen := newTestApp(t, 5, 10)
	a.open(srv.URL + "/page")
	a.draw()
	_, top, _ := a.layout()
	main, _, _, _ := screen.GetContent(4, top)
	if main != ' ' && main != 0 {
		t.Fatalf("rightmost cell = %q", main)
	}
	a.click(4, top)
	snapshot := getRequests()
	if len(snapshot) != 1 {
		t.Fatalf("blank cell navigated: %v", snapshot)
	}
	a.click(0, top)
	snapshot = getRequests()
	if len(snapshot) != 2 || snapshot[1] != "/next" {
		t.Fatalf("label did not navigate: %v", snapshot)
	}
}

func TestClickModeCancelsLinkNumber(t *testing.T) {
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		fmt.Fprint(w, `<nav><a href="/hidden">hidden</a></nav><main>`)
		for i := 0; i < 12; i++ {
			fmt.Fprintf(w, `<a href="/link%d">link</a> `, i)
		}
		fmt.Fprint(w, `</main>`)
	}))
	defer srv.Close()
	a, _ := newTestApp(t, 120, 24)
	a.open(srv.URL + "/page")
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, '1', 0))
	a.draw()
	var hit *hitArea
	for i := range a.hits {
		h := &a.hits[i]
		if h.y == 23 && h.x0 > 0 && h.fn != nil {
			hit = h
		}
	}
	if hit == nil {
		t.Fatal("mode label not drawn")
	}
	a.click(hit.x0, hit.y)
	if a.digits != "" {
		t.Fatalf("digit = %q", a.digits)
	}
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, '2', 0))
	if count.Load() != 1 {
		t.Fatalf("unexpected navigation: %d requests", count.Load())
	}
}

func TestTinyBarStatusAndModeClicks(t *testing.T) {
	a, _ := newTestApp(t, 32, 10)
	a.setError("error")
	a.draw()
	before := a.contentOnly
	a.click(len("error ")+1, 9)
	if a.contentOnly == before || a.status == "" {
		t.Fatalf("mode=%v status=%q", a.contentOnly, a.status)
	}
	a.draw()
	a.click(1, 9)
	if a.status != "" {
		t.Fatalf("status=%q", a.status)
	}
}

func TestTinyBarStatusClickCancelsLinkNumber(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		for i := 1; i <= 12; i++ {
			fmt.Fprintf(w, `<a href="/link%d">link</a> `, i)
		}
	}))
	defer srv.Close()
	a, screen := newTestApp(t, 32, 24)
	a.open(srv.URL + "/page")
	if len(a.page.Links) < 12 {
		t.Fatalf("links = %d, want at least 12", len(a.page.Links))
	}
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, '1', 0))
	a.draw()
	if got := rowText(screen, 23, 32); !strings.Contains(got, "リンク番号: 1_") {
		t.Fatalf("status row = %q", got)
	}
	a.click(1, 23)
	if a.digits != "" || a.status != "" {
		t.Fatalf("digit = %q, status = %q", a.digits, a.status)
	}
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, '2', 0))
	if requests.Load() != 1 || a.digits != "2" || a.status != "リンク番号: 2_" {
		t.Fatalf("requests = %d, digit = %q, status = %q", requests.Load(), a.digits, a.status)
	}
}

// bottomButtonX は幅 narrowBarWidth 以上の下部バーで、ボタン label の左端の桁を返す。
func bottomButtonX(label string) int {
	x := 0
	for _, b := range []string{"[←] 戻る", "[i] URL入力", "[a] カーソル", "[:] コマンド"} {
		if b == label {
			return x
		}
		x += core.DisplayWidth(b + "  ")
	}
	panic("unknown button: " + label)
}

func TestEnterInputClearsLinkNumberStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for i := 1; i <= 12; i++ {
			fmt.Fprintf(w, `<a href="/link%d">link</a> `, i)
		}
	}))
	defer srv.Close()
	tests := []struct {
		name  string
		enter func(a *App)
		want  mode
	}{
		{"Ctrl+L", func(a *App) { a.handleKey(tcell.NewEventKey(tcell.KeyCtrlL, 0, 0)) }, modeURL},
		{"[i] クリック", func(a *App) { a.click(bottomButtonX("[i] URL入力"), 23) }, modeURL},
		{"[:] クリック", func(a *App) { a.click(bottomButtonX("[:] コマンド"), 23) }, modeCommand},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, screen := newTestApp(t, 120, 24)
			a.open(srv.URL + "/page")
			a.handleKey(tcell.NewEventKey(tcell.KeyRune, '1', 0))
			a.draw()
			if got := rowText(screen, 23, 120); !strings.Contains(got, "リンク番号: 1_") {
				t.Fatalf("status row = %q", got)
			}
			tt.enter(a)
			if a.mode != tt.want || a.digits != "" || a.status != "リンク番号の入力を取り消しました" {
				t.Fatalf("mode = %v, digit = %q, status = %q", a.mode, a.digits, a.status)
			}
			a.draw()
			if got := rowText(screen, 23, 120); strings.Contains(got, "リンク番号: 1_") {
				t.Fatalf("stale status row = %q", got)
			}
		})
	}
}

func TestReenterInputModePreservesInput(t *testing.T) {
	tests := []struct {
		name    string
		mode    mode
		reenter []func(a *App)
	}{
		{"URL", modeURL, []func(a *App){
			func(a *App) { a.handleKey(tcell.NewEventKey(tcell.KeyCtrlL, 0, 0)) },
			func(a *App) { a.click(bottomButtonX("[i] URL入力"), 23) },
		}},
		{"コマンド", modeCommand, []func(a *App){
			func(a *App) { a.click(bottomButtonX("[:] コマンド"), 23) },
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, _ := newTestApp(t, 120, 24)
			a.enterInput(tt.mode)
			for _, r := range "example" {
				a.handleKey(tcell.NewEventKey(tcell.KeyRune, r, 0))
			}
			a.handleKey(tcell.NewEventKey(tcell.KeyLeft, 0, 0))
			for i, reenter := range tt.reenter {
				a.draw()
				reenter(a)
				if a.mode != tt.mode || string(a.input) != "example" || a.cursor != 6 {
					t.Fatalf("reenter %d: mode = %v, input = %q, cursor = %d", i, a.mode, string(a.input), a.cursor)
				}
			}
		})
	}
}

func TestInputModeRequiresHeight(t *testing.T) {
	tests := []struct {
		name  string
		h     int
		enter func(a *App)
	}{
		{"URL 高さ2 enterURLMode", 2, (*App).enterURLMode},
		{"URL 高さ1 Ctrl+L", 1, func(a *App) { a.handleKey(tcell.NewEventKey(tcell.KeyCtrlL, 0, 0)) }},
		{"URL 高さ2 i キー", 2, func(a *App) { a.handleKey(tcell.NewEventKey(tcell.KeyRune, 'i', 0)) }},
		{"コマンド 高さ3 enterCommandMode", 3, (*App).enterCommandMode},
		{"コマンド 高さ3 : キー", 3, func(a *App) { a.handleKey(tcell.NewEventKey(tcell.KeyRune, ':', 0)) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, _ := newTestApp(t, 80, tt.h)
			tt.enter(a)
			if a.mode != modeView || !a.statusErr || !strings.Contains(a.status, "高さ") {
				t.Fatalf("mode = %v, status = %q (err %v)", a.mode, a.status, a.statusErr)
			}
			for _, r := range "example.com" {
				a.handleKey(tcell.NewEventKey(tcell.KeyRune, r, 0))
			}
			a.handleKey(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
			if len(a.input) != 0 || a.history.Len() != 0 || a.res != nil {
				t.Fatalf("input accepted while hidden: input = %q, history = %d", string(a.input), a.history.Len())
			}
		})
	}

	// 入力欄を描ける最小の高さなら入力モードに入れる
	for _, tt := range []struct {
		m mode
		h int
	}{{modeURL, 3}, {modeCommand, 4}} {
		a, _ := newTestApp(t, 80, tt.h)
		a.enterInput(tt.m)
		if a.mode != tt.m {
			t.Errorf("height %d: mode = %v, want %v", tt.h, a.mode, tt.m)
		}
	}

	// 入力中に高さが足りなくなったら入力を取り消す
	a, screen := newTestApp(t, 80, 24)
	a.enterURLMode()
	for _, r := range "example" {
		a.handleKey(tcell.NewEventKey(tcell.KeyRune, r, 0))
	}
	screen.SetSize(80, 2)
	a.resize()
	if a.mode != modeView || len(a.input) != 0 || !strings.Contains(a.status, "高さ") {
		t.Fatalf("after resize: mode = %v, input = %q, status = %q", a.mode, string(a.input), a.status)
	}
}

func TestInvalidURLShowsError(t *testing.T) {
	a, screen := newTestApp(t, 80, 24)
	a.enterURLMode()
	a.input = []rune("https://user:my secret@example.com/")
	a.submitInput()
	if !a.statusErr || a.status == "" || strings.Contains(a.status, "secret") {
		t.Fatalf("error status: %q", a.status)
	}
	if a.history.Len() != 0 {
		t.Fatalf("unexpected navigation")
	}
	a.draw()
	for y := 0; y < 24; y++ {
		if row := rowText(screen, y, 80); strings.Contains(row, "secret") {
			t.Fatalf("password exposed on screen: %q", row)
		}
	}
	if len(a.input) != 0 || a.cursor != 0 || !strings.Contains(a.status, "入力し直して") {
		t.Fatalf("input was not cleared: %q, cursor %d, status %q", string(a.input), a.cursor, a.status)
	}
	a.submitInput()
	if a.history.Len() != 0 || a.mode != modeView {
		t.Fatal("empty resubmission must not navigate")
	}
}

func TestInvalidURLWithFullwidthAtClearsInput(t *testing.T) {
	a, screen := newTestApp(t, 80, 24)
	a.enterURLMode()
	a.input = []rune("user：secret＠example.com") // 全角コロン・全角アット
	a.submitInput()
	if !a.statusErr {
		t.Fatalf("expected error, status = %q", a.status)
	}
	if len(a.input) != 0 || a.cursor != 0 {
		t.Fatalf("input was not cleared: %q, cursor %d", string(a.input), a.cursor)
	}
	a.draw()
	for y := 0; y < 24; y++ {
		if row := rowText(screen, y, 80); strings.Contains(row, "secret") {
			t.Fatalf("password exposed on screen: %q", row)
		}
	}
}

func TestEscapeInURLModeClearsError(t *testing.T) {
	a, screen := newTestApp(t, 80, 24)
	a.enterURLMode()
	a.input = []rune("https://user:my secret@example.com/")
	a.submitInput()
	if !a.statusErr || a.mode != modeURL {
		t.Fatalf("expected error in URL mode: mode = %v, status = %q", a.mode, a.status)
	}
	a.handleKey(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone))
	if a.mode != modeView || a.statusErr || strings.Contains(a.status, "入力し直して") {
		t.Fatalf("after Esc: mode = %v, status = %q (err %v)", a.mode, a.status, a.statusErr)
	}
	a.draw()
	if row := rowText(screen, 23, 80); strings.Contains(row, "入力し直して") {
		t.Fatalf("error still shown: %q", row)
	}
}

func TestDisplayURLRedactsEmbeddedCredentials(t *testing.T) {
	const raw = "https://u1:p1@a.example/go?next=https://u2:p2@b.example/"
	for name, got := range map[string]string{
		"displayURL":         displayURL(raw),
		"redactURLPasswords": redactURLPasswords(raw),
	} {
		if strings.Contains(got, "p1") || strings.Contains(got, "p2") {
			t.Errorf("%s = %q, password exposed", name, got)
		}
		if !strings.HasPrefix(got, "https://u1:****@a.example/go?next=") || !strings.Contains(got, "b.example/") {
			t.Errorf("%s = %q, unexpected form", name, got)
		}
	}
	// 先頭の URL にパスワードがなくても、埋め込まれた URL のパスワードは伏せる
	if got := displayURL("https://a.example/go?next=https://u2:p2@b.example/"); strings.Contains(got, "p2") {
		t.Errorf("displayURL = %q, password exposed", got)
	}
	if got := displayURL("https://u1@a.example/"); got != "https://u1@a.example/" {
		t.Errorf("displayURL = %q, want unchanged", got)
	}
}

func TestRedactCredentialsRegardlessOfDelimiters(t *testing.T) {
	for _, raw := range []string{
		"https://a.example///user:secret@b.example/",
		"https://a.example/go?next=///user:secret@b.example/",
		`https://a.example/go?next=https://user:sec\ret@b.example/`,
		`https://a.example/go?next=https://user:sec"ret@b.example/`,
		"https://a.example/go?next=https://user:sec<ret>@b.example/",
		"https://a.example/go?next=https://user:sec@ret@b.example/",
		"https://a.example/go?next=user:secret@b.example/",
		"https://a.example/go?next=https://user:secret@b.example/&x=" + string(rune(0x3000)) + "user:secret@c.example/",
		`Get "https://a.example///user:secret@b.example/": dial tcp: no such host`,
		"//user:secret@b.example/",
	} {
		for name, got := range map[string]string{
			"displayURL":         displayURL(raw),
			"redactURLPasswords": redactURLPasswords(raw),
		} {
			if strings.Contains(got, "sec") || strings.Contains(got, "ret") {
				t.Errorf("%s(%q) = %q, password exposed", name, raw, got)
			}
			if !strings.Contains(got, "b.example/") {
				t.Errorf("%s(%q) = %q, host lost", name, raw, got)
			}
		}
	}
	for _, tc := range []struct{ raw, want string }{
		{"https://a.example///user:secret@b.example/", "https://a.example///user:****@b.example/"},
		{`Get "//user:sec"ret@b.example/": no such host`, `Get "//user:****@b.example/": no such host`},
		{"dial tcp: lookup admin@example.test", "dial tcp: lookup admin@example.test"},
		{"https://a.example/go?next=https://u2@b.example/", "https://a.example/go?next=https://u2@b.example/"},
	} {
		if got := redactURLPasswords(tc.raw); got != tc.want {
			t.Errorf("redactURLPasswords(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

// TestRedactPasswordWithDelimiterAndColon はレビュー46回目の指摘の回帰テスト。パスワードに区切り文字と
// 2つ目の ":" が両方含まれても、最初の ":" から "@" までをすべて伏せる。
func TestRedactPasswordWithDelimiterAndColon(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"https://a.example/go?next=https://user:a=b:c@b.example/", "https://a.example/go?next=https://user:****@b.example/"},
		{`Get "https://user:s1's2:s3@example.test/": dial tcp: no such host`, `Get "https://user:****@example.test/": dial tcp: no such host`},
		{`Get "https://user:a&b;c,d(e):f@example.test/": failed`, `Get "https://user:****@example.test/": failed`},
		{`Get "https://user:a"b:c@example.test/": failed`, `Get "https://user:****@example.test/": failed`},
		{"https://a.example/go?next=user:x=y:z@b.example/", "https://a.example/go?next=user:****@b.example/"},
		{`see x="user:secret@b.example/"`, `see x="user:****@b.example/"`},
		// スキームのコロンは伏字の起点にしない
		{"https://admin@example.test/", "https://admin@example.test/"},
		{"dial tcp: lookup admin@example.test", "dial tcp: lookup admin@example.test"},
	} {
		for name, got := range map[string]string{
			"displayURL":         displayURL(tc.raw),
			"redactURLPasswords": redactURLPasswords(tc.raw),
		} {
			if got != tc.want {
				t.Errorf("%s(%q) = %q, want %q", name, tc.raw, got, tc.want)
			}
		}
	}
	// "@" や ":" が多くても線形時間で終わる
	long := strings.Repeat("user:a=b:", 1<<15) + strings.Repeat("@", 1<<15)
	if got := redactAuthorities(long); strings.Contains(got, "a=b") {
		t.Errorf("redactAuthorities(long) exposed password")
	}
}

func TestAnchorNoticeRedactsPassword(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "hello")
	}))
	defer srv.Close()
	a, screen := newTestApp(t, 120, 24)
	a.open(srv.URL + "/page")
	a.open(srv.URL + "/page#https://user:secret@b.example/")
	if !strings.Contains(a.status, "見つかりません") || strings.Contains(a.status, "secret") {
		t.Fatalf("status = %q", a.status)
	}
	a.draw()
	if row := rowText(screen, 23, 120); strings.Contains(row, "secret") {
		t.Fatalf("password exposed on screen: %q", row)
	}
}

// TestAnchorNoticeRedactsEscapedPassword は、エスケープされた空白・"/"・"?" を含むパスワードが
// デコード形でもエスケープ形でも状態欄に出ないことを確かめる（レビュー47回目）。
func TestAnchorNoticeRedactsEscapedPassword(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "hello")
	}))
	defer srv.Close()
	a, _ := newTestApp(t, 120, 24)
	a.open(srv.URL + "/page")
	for _, tc := range []struct{ escaped, decoded string }{
		{"sec%20ret", "sec ret"},
		{"sec%2Fret", "sec/ret"},
		{"sec%3Fret", "sec?ret"},
	} {
		a.open(srv.URL + "/page#https://user:" + tc.escaped + "@b.example/")
		if !strings.Contains(a.status, "#https://user:****@b.example/") || strings.Contains(a.status, tc.decoded) || strings.Contains(a.status, tc.escaped) {
			t.Errorf("%s: status = %q", tc.escaped, a.status)
		}
	}
}

func TestCredentialsHiddenInDisplay(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "hello")
	}))
	defer server.Close()
	a, _ := newTestApp(t, 120, 24)
	target := strings.Replace(server.URL, "http://", "http://user:secret@", 1)
	if !a.load(target) {
		t.Fatal(a.status)
	}
	if strings.Contains(a.topBarText(), "secret") || strings.Contains(a.status, "secret") {
		t.Fatal("password exposed")
	}
	if a.res.FinalURL != target {
		t.Fatalf("URL changed: %q", a.res.FinalURL)
	}
	server.Close()
	if a.load(target) {
		t.Fatal("expected failure")
	}
	if strings.Contains(a.status, "secret") {
		t.Fatalf("password exposed in error: %s", a.status)
	}
	if got := redactURLPasswords(`Get "http://user:secret@example.com/": failed`); strings.Contains(got, "secret") {
		t.Fatal(got)
	}
}

func TestInvalidRedirectDoesNotExposePassword(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "http://:secret@example.test/%zz")
		w.WriteHeader(http.StatusFound)
	}))
	defer server.Close()
	a, screen := newTestApp(t, 120, 24)
	if a.load(server.URL) || !a.statusErr {
		t.Fatalf("expected failure, status: %q", a.status)
	}
	if strings.Contains(a.status, "secret") {
		t.Fatalf("password exposed in status: %q", a.status)
	}
	a.draw()
	var row strings.Builder
	for x := 0; x < 120; x++ {
		ch, _, _, _ := screen.GetContent(x, 23)
		row.WriteRune(ch)
	}
	if strings.Contains(row.String(), "secret") {
		t.Fatalf("password exposed on screen: %q", row.String())
	}
	if got := redactURLPasswords("http://:secret@example.test/%zz"); strings.Contains(got, "secret") {
		t.Fatalf("password exposed after redaction: %q", got)
	}
}

func TestSchemeRelativeRedirectDoesNotExposePassword(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "//:secret@"+r.Host+"/next")
		w.WriteHeader(http.StatusFound)
	}))
	defer server.Close()
	_, err := NewFetcher().Fetch(server.URL)
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("Fetcher error = %v", err)
	}
	a, screen := newTestApp(t, 120, 24)
	if a.load(server.URL) || !a.statusErr || strings.Contains(a.status, "secret") {
		t.Fatalf("status = %q", a.status)
	}
	a.draw()
	var row strings.Builder
	for x := 0; x < 120; x++ {
		ch, _, _, _ := screen.GetContent(x, 23)
		row.WriteRune(ch)
	}
	if strings.Contains(row.String(), "secret") {
		t.Fatalf("password exposed on screen: %q", row.String())
	}
}

func TestSchemeRelativeRedirectWithApostropheDoesNotExposePassword(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "//user:sec'ret@"+r.Host+"/next")
		w.WriteHeader(http.StatusFound)
	}))
	defer server.Close()
	_, err := NewFetcher().Fetch(server.URL)
	if err == nil || strings.Contains(err.Error(), "sec'ret") {
		t.Fatalf("Fetcher error = %v", err)
	}
	a, screen := newTestApp(t, 120, 24)
	if a.load(server.URL) || !a.statusErr || strings.Contains(a.status, "sec'ret") {
		t.Fatalf("status = %q", a.status)
	}
	a.draw()
	for y := 0; y < 24; y++ {
		if row := rowText(screen, y, 120); strings.Contains(row, "sec'ret") {
			t.Fatalf("password exposed on screen: %q", row)
		}
	}
	if got := redactURLPasswords(`error: //user:sec'ret@example.test/next`); strings.Contains(got, "sec'ret") {
		t.Fatalf("password exposed in embedded URL: %q", got)
	}
}

func TestUnknownCommandDoesNotExposePassword(t *testing.T) {
	a, screen := newTestApp(t, 120, 24)
	a.execCommand(":https://user:secret@example.test/")
	if !a.statusErr || strings.Contains(a.status, "secret") {
		t.Fatalf("status = %q", a.status)
	}
	a.draw()
	for y := 0; y < 24; y++ {
		if row := rowText(screen, y, 120); strings.Contains(row, "secret") {
			t.Fatalf("password exposed on screen: %q", row)
		}
	}
}

func TestRelativeQueryWithSpaces(t *testing.T) {
	queries := make(chan string, 3)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries <- r.URL.Query().Get("q")
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<p>page</p>")
	}))
	defer srv.Close()

	a, _ := newTestApp(t, 80, 24)
	a.open(srv.URL + "/page")
	select {
	case <-queries:
	case <-time.After(time.Second):
		t.Fatalf("request not received: %s", a.status)
	}
	a.enterURLMode()
	a.input = []rune("?q=hello world")
	a.submitInput()
	select {
	case got := <-queries:
		if got != "hello world" {
			t.Fatalf("q = %q, want hello world", got)
		}
	case <-time.After(time.Second):
		t.Fatalf("request not received: %s", a.status)
	}
	a.enterURLMode()
	a.input = []rune("?q=東京\u3000駅")
	a.submitInput()
	select {
	case got := <-queries:
		if got != "東京\u3000駅" {
			t.Fatalf("q = %q, want 東京\u3000駅", got)
		}
	case <-time.After(time.Second):
		t.Fatalf("request not received: %s", a.status)
	}

}

func TestNarrowWideTextIsVisible(t *testing.T) {
	for _, src := range []string{`<h6>日本語</h6>`, `<ul><li><ul><li><ul><li>日本語</li></ul></li></ul></li></ul>`} {
		t.Run(src, func(t *testing.T) {
			page, err := core.Render(strings.NewReader(src), nil, false, 6)
			if err != nil {
				t.Fatal(err)
			}
			a, screen := newTestApp(t, 6, len(page.Lines)+1)
			var visible strings.Builder
			for y, line := range page.Lines {
				if w := core.DisplayWidth(line.Text); w > 6 {
					t.Fatalf("line %q width = %d", line.Text, w)
				}
				a.drawLine(y, 6, line)
				for x := 0; x < 6; x++ {
					r, _, _, _ := screen.GetContent(x, y)
					if strings.ContainsRune("日本語", r) {
						visible.WriteRune(r)
					}
				}
			}
			if got := visible.String(); got != "日本語" {
				t.Errorf("visible = %q, want 日本語", got)
			}
		})
	}
}

func TestUnavailableHistoryShortcutsPreserveURLInput(t *testing.T) {
	for _, key := range []tcell.Key{tcell.KeyCtrlP, tcell.KeyCtrlN, tcell.KeyCtrlR} {
		t.Run(fmt.Sprint(key), func(t *testing.T) {
			a, _ := newTestApp(t, 80, 24)
			a.enterURLMode()
			for _, r := range "example" {
				a.handleKey(tcell.NewEventKey(tcell.KeyRune, r, 0))
			}
			a.handleKey(tcell.NewEventKey(tcell.KeyLeft, 0, 0))
			a.handleKey(tcell.NewEventKey(key, 0, 0))
			if a.mode != modeURL || string(a.input) != "example" || a.cursor != 6 {
				t.Fatalf("mode = %v, input = %q, cursor = %d", a.mode, string(a.input), a.cursor)
			}
		})
	}
}

func TestUnavailableBackCancelsLinkNumber(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		fmt.Fprint(w, `<a href="/next">next</a>`)
	}))
	defer srv.Close()
	a, _ := newTestApp(t, 80, 24)
	a.open(srv.URL)
	if len(a.page.Links) != 1 {
		t.Fatalf("links = %v", a.page.Links)
	}
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, '0', 0))
	a.handleKey(tcell.NewEventKey(tcell.KeyCtrlP, 0, 0))
	if requests.Load() != 1 || a.status != "戻れるページがありません" {
		t.Fatalf("requests = %d, status = %q", requests.Load(), a.status)
	}
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, '1', 0))
	if requests.Load() != 1 || a.status != "リンク番号: 1_" {
		t.Fatalf("requests = %d, status = %q", requests.Load(), a.status)
	}
}

func TestLinkNumberAfterUnavailableBack(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		for i := 1; i <= 12; i++ {
			fmt.Fprintf(w, `<a href="/link%d">link</a>`, i)
		}
	}))
	defer srv.Close()
	a, screen := newTestApp(t, 80, 24)
	a.open(srv.URL + "/page")
	if len(a.page.Links) != 12 {
		t.Fatalf("links = %v", a.page.Links)
	}
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, '0', 0))
	a.handleKey(tcell.NewEventKey(tcell.KeyCtrlP, 0, 0))
	if requests.Load() != 1 {
		t.Fatalf("unexpected request after cancellation: %d", requests.Load())
	}
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, '1', 0))
	a.draw()
	if got := rowText(screen, 23, 80); !strings.Contains(got, "リンク番号: 1_") {
		t.Fatalf("status row = %q", got)
	}
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, '2', 0))
	if requests.Load() != 2 || a.res.FinalURL != srv.URL+"/link12" {
		t.Fatalf("requests = %d, URL = %q", requests.Load(), a.res.FinalURL)
	}
}

func TestDisabledBottomButtonsPreserveURLInput(t *testing.T) {
	a, screen := newTestApp(t, 110, 24)
	a.enterURLMode()
	for _, r := range "example" {
		a.handleKey(tcell.NewEventKey(tcell.KeyRune, r, 0))
	}
	a.draw()
	for _, x := range []int{0} {
		a.handleMouse(tcell.NewEventMouse(x, 23, tcell.Button1, 0))
		a.handleMouse(tcell.NewEventMouse(x, 23, tcell.ButtonNone, 0))
		if a.mode != modeURL || string(a.input) != "example" {
			t.Fatalf("click at %d: mode = %v, input = %q", x, a.mode, string(a.input))
		}
		a.draw()
		if got := rowText(screen, 1, 110); !strings.HasPrefix(got, "URL> example") {
			t.Fatalf("input row after click at %d: %q", x, got)
		}
	}
}

func TestWrappedLinkLabelNavigates(t *testing.T) {
	var mu sync.Mutex
	var requests []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, `<p>%s<a href="/next">link</a></p>`, strings.Repeat("a", 78))
	}))
	defer srv.Close()
	a, _ := newTestApp(t, 80, 24)
	a.open(srv.URL + "/page")
	a.draw()
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, '0', 0))
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, '1', 0))
	mu.Lock()
	defer mu.Unlock()
	if !reflect.DeepEqual(requests, []string{"/page", "/next"}) {
		t.Fatalf("requests = %v, want [/page /next]", requests)
	}
}

func TestBackCommandPreservesInputWhenUnavailable(t *testing.T) {
	for _, method := range []string{"enter", "candidate"} {
		t.Run(method, func(t *testing.T) {
			a, s := newTestApp(t, 80, 24)
			a.enterCommandMode()
			a.input, a.cursor = []rune(":back"), 3
			if method == "enter" {
				a.handleKey(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
			} else {
				a.draw()
				a.handleMouse(tcell.NewEventMouse(strings.Index(rowText(s, 21, 80), "[back]")+1, 21, tcell.Button1, 0))
			}
			if a.mode != modeCommand || string(a.input) != ":back" || a.cursor != 3 {
				t.Fatalf("mode = %v, input = %q, cursor = %d", a.mode, string(a.input), a.cursor)
			}
		})
	}
}

func TestBackCommandWithHistoryClosesInput(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<p>page</p>")
	}))
	defer srv.Close()
	a, _ := newTestApp(t, 80, 24)
	a.open(srv.URL + "/first")
	a.open(srv.URL + "/second")
	a.enterCommandMode()
	a.input, a.cursor = []rune(":back"), 5
	a.handleKey(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
	if a.mode != modeView || len(a.input) != 0 || a.cursor != 0 {
		t.Fatalf("mode = %v, input = %q, cursor = %d", a.mode, string(a.input), a.cursor)
	}
	if got, ok := a.history.Current(); !ok || got != srv.URL+"/first" {
		t.Fatalf("history current = %q, %v", got, ok)
	}
}

func TestTruncatedInputCannotSubmit(t *testing.T) {
	for _, m := range []mode{modeURL, modeCommand} {
		a, _ := newTestApp(t, 80, 24)
		a.enterInput(m)
		input := strings.Repeat("x", maxInputRunes) + "@example.com"
		for _, r := range input {
			a.handleInputKey(tcell.NewEventKey(tcell.KeyRune, r, 0))
		}
		a.handleInputKey(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
		if a.mode != m || !a.statusErr || a.res != nil || !a.inputTruncated {
			t.Fatalf("mode=%v status=%q result=%v", a.mode, a.status, a.res)
		}
		a.handleInputKey(tcell.NewEventKey(tcell.KeyBackspace2, 0, 0))
		if !a.inputTruncated {
			t.Fatal("deletion cleared truncation")
		}
		a.handleInputKey(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
		if a.mode != m {
			t.Fatal("truncated input submitted after deletion")
		}
		a.handleInputKey(tcell.NewEventKey(tcell.KeyCtrlU, 0, 0))
		if a.inputTruncated {
			t.Fatal("empty input did not clear truncation")
		}
	}
}

func TestRedactPasswordContainingSlashAndFullwidth(t *testing.T) {
	for _, tc := range []struct{ raw, secret string }{
		{"https://a.example/?next=https://user:sec/ret@b.example/", "sec/ret"},
		{"#https://user:sec/ret@b.example/", "sec/ret"},
		{"#user\uFF1Asecret\uFF20b.example", "secret"},
	} {
		for _, got := range []string{displayURL(tc.raw), redactURLPasswords(tc.raw)} {
			if strings.Contains(got, tc.secret) || !strings.Contains(got, "****") {
				t.Errorf("redaction of %q = %q", tc.raw, got)
			}
		}
	}
	a, _ := newTestApp(t, 80, 24)
	a.open("#https://user:sec/ret@b.example/")
	if strings.Contains(a.status, "sec/ret") {
		t.Fatalf("anchor status: %q", a.status)
	}
}

func TestInputWidthTooSmall(t *testing.T) {
	for _, tc := range []struct {
		mode  mode
		width int
	}{{modeURL, 6}, {modeCommand, 2}} {
		a, s := newTestApp(t, tc.width, 24)
		a.enterInput(tc.mode)
		if a.mode != modeView || !a.statusErr || !strings.Contains(a.status, "幅") {
			t.Fatalf("mode=%v status=%q", a.mode, a.status)
		}
		s.SetSize(80, 24)
		a.enterInput(tc.mode)
		a.handleInputKey(tcell.NewEventKey(tcell.KeyRune, 'x', 0))
		s.SetSize(tc.width, 24)
		a.resize()
		if a.mode != modeView || len(a.input) != 0 || !strings.Contains(a.status, "幅") {
			t.Fatalf("resize mode=%v status=%q", a.mode, a.status)
		}
	}
}

// 折り返した2行目が番号と同じ数字で始まっても、番号の表示にしない。
func TestDrawLineWrappedDigitsAreNotLabel(t *testing.T) {
	page, err := core.Render(strings.NewReader(`<a href="https://e.x/">hello 01234</a>`), nil, false, 8)
	if err != nil || len(page.Lines) != 2 || page.Lines[1].Text != "01234" {
		t.Fatalf("page = %#v, err = %v", page, err)
	}
	a, s := newTestApp(t, 8, 1)
	a.drawLine(0, 8, page.Lines[1])
	if _, _, style, _ := s.GetContent(0, 0); style != styleLink {
		t.Errorf("本文の数字が番号のスタイルになった")
	}
}

// リンクが100個以上あるページでは、画面の番号のとおり3桁で入力する。
func TestThreeDigitLinkNumber(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		for i := 1; i <= 120; i++ {
			fmt.Fprintf(w, `<p><a href="/link%d">link</a></p>`, i)
		}
	}))
	defer srv.Close()
	for keys, want := range map[string]string{"012": "/link12", "115": "/link115"} {
		a, _ := newTestApp(t, 80, 24)
		a.open(srv.URL + "/page")
		for i, r := range keys {
			a.handleKey(tcell.NewEventKey(tcell.KeyRune, r, 0))
			if i == 1 && a.status != "リンク番号: "+keys[:2]+"_" {
				t.Errorf("%s: 2桁目の後の status = %q", keys, a.status)
			}
		}
		if a.digits != "" || !strings.HasSuffix(a.res.FinalURL, want) {
			t.Errorf("%s: digits = %q, URL = %s", keys, a.digits, a.res.FinalURL)
		}
	}
}
