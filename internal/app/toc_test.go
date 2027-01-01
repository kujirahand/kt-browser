package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// 5つの節があるページ。最後の節は短く、見出しを画面の先頭まで上げられない。
func sections() string {
	var b strings.Builder
	b.WriteString("<nav><h2>menu</h2></nav><main><p>intro</p>")
	for i := 1; i <= 5; i++ {
		fmt.Fprintf(&b, "<h%d>sec%d</h%d>", min(i, 3), i, min(i, 3))
		if i < 4 {
			b.WriteString(numbered(20, 1))
		}
	}
	b.WriteString("</main>")
	return b.String()
}

func TestMoveHeading(t *testing.T) {
	a, _ := newFindApp(t, 40, 12, sections())
	expect := func(want string) {
		t.Helper()
		if a.status != want || a.statusErr {
			t.Fatalf("status = %q, want %q（scroll %d）", a.status, want, a.scroll)
		}
	}
	top := func(want string) {
		t.Helper()
		if got := a.page.Lines[a.scroll].Text; got != want {
			t.Fatalf("先頭の行 = %q, want %q", got, want)
		}
	}
	pressRune(a, '[')
	expect("前の見出しはありません")
	for i := 1; i <= 5; i++ {
		pressRune(a, ']')
		expect(fmt.Sprintf("見出し %d/5: sec%d", i, i))
		if i < 4 {
			top(strings.Repeat("#", i) + fmt.Sprintf(" sec%d", i))
		}
	}
	pressRune(a, ']') // 末尾では、画面が動かなくても最後まで進んでいる
	expect("次の見出しはありません")
	pressRune(a, '[')
	expect("見出し 4/5: sec4")
	pressRune(a, '[')
	top("### sec3")
	pressRune(a, 'j')
	pressRune(a, 'j')
	pressRune(a, '[') // 節の途中なら、その節の見出し
	expect("見出し 3/5: sec3")
	pressRune(a, 'g')
	pressRune(a, ']')
	expect("見出し 1/5: sec1")

	// カーソルモードではカーソルが動き、選択中は範囲が広がる
	pressRune(a, 'a')
	pressRune(a, ']')
	expect("見出し 2/5: sec2")
	if s := a.selecting(); s == nil || s.active || a.page.Lines[s.cursor.Line].Text != "## sec2" {
		t.Fatalf("sel = %+v", s)
	}
	pressRune(a, 'v')
	pressRune(a, '[')
	if s := a.selecting(); s == nil || !s.active || a.page.Lines[s.anchor.Line].Text != "## sec2" || a.page.Lines[s.cursor.Line].Text != "# sec1" {
		t.Fatalf("sel = %+v", s)
	}

	b, _ := newFindApp(t, 40, 12, "<p>none")
	pressRune(b, ']')
	if b.status != "見出しがありません" {
		t.Errorf("status = %q", b.status)
	}
	command(b, "toc")
	if b.status != "見出しがありません" || b.mode != modeView {
		t.Errorf("mode = %v, status = %q", b.mode, b.status)
	}
}

func TestTOC(t *testing.T) {
	a, s := newFindApp(t, 40, 12, sections())
	rows := func() string {
		a.draw()
		_, top, bottom := a.layout()
		var list []string
		for y := top; y < bottom; y++ {
			if row := strings.TrimRight(rowText(s, y, 40), " "); row != "" {
				list = append(list, row)
			}
		}
		return strings.Join(list, "\n")
	}
	selected := func() string {
		t.Helper()
		a.draw()
		for y := 1; y < 11; y++ {
			if _, _, style, _ := s.GetContent(39, y); style == a.theme.selection {
				return strings.TrimSpace(rowText(s, y, 40))
			}
		}
		return ""
	}
	before := a.res
	pressRune(a, ']')
	pressRune(a, ']')
	command(a, "toc")
	if got, want := rows(), "# sec1\n  ## sec2\n    ### sec3\n    ### sec4\n    ### sec5"; a.mode != modeTOC || got != want {
		t.Fatalf("mode = %v, 目次 =\n%s", a.mode, got)
	}
	if got := selected(); got != "## sec2" { // 今読んでいる節
		t.Errorf("選んだ項目 = %q", got)
	}
	pressRune(a, 'j')
	pressKey(a, tcell.KeyEnter)
	if a.mode != modeView || a.page.Lines[a.scroll].Text != "### sec3" || a.res != before {
		t.Errorf("mode = %v, scroll = %d", a.mode, a.scroll)
	}

	command(a, "toc")
	rows()
	mouse(a, 5, 1, tcell.Button1)
	mouse(a, 5, 1, tcell.ButtonNone)
	if a.mode != modeView || a.page.Lines[a.scroll].Text != "# sec1" {
		t.Errorf("クリック: mode = %v, scroll = %d", a.mode, a.scroll)
	}

	scroll := a.scroll
	command(a, "toc")
	pressRune(a, 'G')
	pressKey(a, tcell.KeyEscape)
	if a.mode != modeView || a.scroll != scroll || a.status != "目次を閉じました" {
		t.Errorf("Esc: mode = %v, scroll = %d, status = %q", a.mode, a.scroll, a.status)
	}

	// 表示の範囲を切り替えると、対象の見出しも変わる。幅だけなら選んだ項目を保つ
	command(a, "toc")
	pressRune(a, 'G')
	s.SetSize(30, 12)
	a.resize()
	if a.draw(); a.toc.items[a.toc.index].Text != "sec5" {
		t.Errorf("幅を変えた後 = %q", a.toc.items[a.toc.index].Text)
	}
	s.SetSize(40, 12)
	a.resize()
	pressKey(a, tcell.KeyCtrlT)
	if got := rows(); a.mode != modeTOC || !strings.HasPrefix(got, "  ## menu\n# sec1") {
		t.Errorf("ページ全体: mode = %v, 目次 =\n%s", a.mode, got)
	}
}

// 項目が多いときも、選んだものが見える。
func TestTOCScroll(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 40; i++ {
		fmt.Fprintf(&b, "<h2>item%02d</h2>", i)
	}
	a, s := newFindApp(t, 20, 8, b.String())
	command(a, "toc")
	visible := func(text string) bool {
		a.draw()
		for y := 1; y < 7; y++ {
			if strings.Contains(rowText(s, y, 20), text) {
				return true
			}
		}
		return false
	}
	for i, key := range []rune{'G', 'g', 'l', 'h'} {
		pressRune(a, key)
		if want := []string{"item40", "item01", "item07", "item01"}[i]; !visible(want) || a.toc.items[a.toc.index].Text != want {
			t.Errorf("%c: 選んだ項目 = %q", key, a.toc.items[a.toc.index].Text)
		}
	}
	for range 20 {
		mouse(a, 1, 1, tcell.WheelDown)
	}
	if !visible("item40") {
		t.Error("ホイールで末尾まで動かない")
	}
	for h := 1; h < 8; h++ { // 小さくしても落ちない
		s.SetSize(6, h)
		a.resize()
		a.draw()
	}
	if a.mode != modeView {
		t.Errorf("mode = %v", a.mode)
	}
}

// 見出しの間に画像の行があっても、見出しの行が先頭に来る。
func TestHeadingRowsWithImages(t *testing.T) {
	a, _ := newFindApp(t, 40, 8, `<main><h1>one</h1>`+numbered(10, 1)+`<h2>two</h2>`+numbered(20, 1)+`</main>`)
	items := a.page.Headings()
	a.places = []imagePlace{{line: 0, cols: 4, rows: 5, end: 6}}
	pressRune(a, ']')
	if line, place, _ := a.rowAt(a.scroll); line != items[1].Line || place >= 0 {
		t.Errorf("先頭の行 = %d（画像 %d）, want %d", line, place, items[1].Line)
	}
}

// 画面に収まるページでは、どの操作でもスクロールの位置が 0 のままなので、先頭へ戻したことを覚えておく。
func TestMoveHeadingShortPage(t *testing.T) {
	for name, home := range map[string]func(a *App){
		"g":      func(a *App) { pressRune(a, 'g') },
		"Home":   func(a *App) { pressKey(a, tcell.KeyHome) },
		"PageUp": func(a *App) { pressKey(a, tcell.KeyPgUp) },
	} {
		a, _ := newFindApp(t, 40, 20, "<p>intro<h1>one</h1><h2>two</h2><h2>three</h2>")
		pressRune(a, ']')
		pressRune(a, ']')
		if a.scroll != 0 || a.status != "見出し 2/3: two" {
			t.Fatalf("scroll = %d, status = %q", a.scroll, a.status)
		}
		home(a)
		pressRune(a, ']')
		if a.status != "見出し 1/3: one" {
			t.Errorf("%s の後: status = %q", name, a.status)
		}
	}
}

// 狭い画面でも、どの項目にもレベルと題名が見える。
func TestTOCNarrow(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 6; i++ {
		fmt.Fprintf(&b, "<h%d>題%d名前</h%d>", i, i, i)
	}
	a, s := newFindApp(t, 40, 12, b.String())
	for w := 8; w <= 40; w++ {
		s.SetSize(w, 12)
		a.resize()
		command(a, "toc")
		if a.mode != modeTOC {
			t.Fatalf("幅 %d: 目次を開けない: %q", w, a.status)
		}
		a.draw()
		for i := 1; i <= 6; i++ {
			row := rowText(s, i, w)
			level := strings.Contains(row, strings.Repeat("#", i)+" ") || strings.Contains(row, fmt.Sprintf("h%d ", i))
			if !level || !strings.Contains(row, "題") || !strings.Contains(row, fmt.Sprint(i)) {
				t.Errorf("幅 %d: h%d の行 = %q", w, i, row)
			}
		}
		a.leaveInput()
	}
	s.SetSize(7, 12)
	a.resize()
	if command(a, "toc"); a.mode != modeView || !strings.Contains(a.status, "幅") {
		t.Errorf("幅 7: mode = %v, status = %q", a.mode, a.status)
	}
}
