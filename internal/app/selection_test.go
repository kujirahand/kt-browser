package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
)

// newSelectApp は、コピーした文字を copied に記録するアプリを作る。
func newSelectApp(t *testing.T, body string) (a *App, s tcell.SimulationScreen, copied *string) {
	t.Helper()
	a, s = newFindApp(t, 40, 12, "<main>"+body+"</main>")
	copied = new(string)
	a.clipboard = func(text string) (bool, error) { *copied = text; return true, nil }
	return a, s, copied
}

func mouse(a *App, x, y int, b tcell.ButtonMask) {
	a.handleMouse(tcell.NewEventMouse(x, y, b, tcell.ModNone))
}

func TestSelectKeys(t *testing.T) {
	const body = "<p>abcde<br>あいう<br><br>xyz"
	for _, c := range []struct{ keys, want string }{
		{"vy", "a"},
		{"vlly", "abc"},
		{"vlljy", "abcde\nあい"},
		{"vllvly", "cd"},                // v で選び直す
		{"vllvhhy", "abc"},              // 後ろ向き
		{"v$y", "abcde"},                // 行末
		{"v$ly", "abcde\nあ"},            // 行の端で次の行へ
		{"vjhy", "abcde"},               // 行の先頭で前の行へ
		{"v$jjjy", "abcde\nあいう\n\nxyz"}, // 短い行を通っても桁を保つ
		{"Vy", "abcde"},
		{"Vjy", "abcde\nあいう"},
		{"jVy", "abcde"}, // 1画面に収まるのでスクロールしない
		{"vjVy", "abcde\nあいう"},
		{"VjVy", "あいう"},
		{"vllolly", "c"}, // o で反対の端を動かす
		{"vGy", "abcde\nあいう\n\nxyz"},
		{"vGvgy", "abcde\nあいう\n\nxyz"},
		{"v0hky", "a"}, // 端より先へは動かない
		{"vGllljy", "abcde\nあいう\n\nxyz"},
	} {
		a, _, copied := newSelectApp(t, body)
		for _, r := range c.keys {
			pressRune(a, r)
		}
		if *copied != c.want || a.sel != nil || a.statusErr || !strings.Contains(a.status, "コピーしました") {
			t.Errorf("%s: %q, want %q (status = %q)", c.keys, *copied, c.want, a.status)
		}
	}
}

func TestSelectScroll(t *testing.T) {
	a, _, copied := newSelectApp(t, numbered(50, 1))
	pressKey(a, tcell.KeyPgDn)
	top := a.page.Lines[a.scroll].Text
	pressRune(a, 'V')
	for range 30 {
		pressKey(a, tcell.KeyDown)
	}
	if row := a.rowOfLine(a.sel.cursor.Line); row < a.scroll || row >= a.scroll+a.bodyHeight() {
		t.Errorf("端が見えない: row = %d, scroll = %d", row, a.scroll)
	}
	pressRune(a, 'y')
	if !strings.HasPrefix(*copied, top) || strings.Count(*copied, "これは検索の行") < 15 {
		t.Errorf("copied = %q", *copied)
	}
}

func TestSelectStartsAtMatch(t *testing.T) {
	a, s, copied := newSelectApp(t, `<p>abc<p>read the <a href="/x">docs</a> now`)
	typeKeys(a, "/the docs")
	pressRune(a, 'v')
	for range 9 {
		pressRune(a, 'l')
	}
	a.draw()
	if got := strings.Join(marked(s, styleSelection), "|"); got != "the docs" { // 番号は選択しているように見せない
		t.Errorf("強調 = %q", got)
	}
	if x, y, visible := s.GetCursor(); !visible || y != 3 || x != 14 {
		t.Errorf("カーソル = %d, %d, %v", x, y, visible)
	}
	pressRune(a, 'y')
	if *copied != "the docs" || a.find.query == "" {
		t.Errorf("copied = %q", *copied)
	}
}

func TestSelectEnds(t *testing.T) {
	a, s, copied := newSelectApp(t, "<p>abc<p>def")
	for name, end := range map[string]func(){
		"Esc":     func() { pressKey(a, tcell.KeyEscape) },
		"q":       func() { pressRune(a, 'q') },
		"URL入力":   func() { a.enterURLMode(); a.leaveInput() },
		"再読込":     a.reload,
		"表示の切り替え": a.toggle,
		"画面の幅":    func() { s.SetSize(30, 12); a.resize() },
	} {
		pressRune(a, 'v')
		if a.selecting() == nil {
			t.Fatalf("%s: 選択を始められない", name)
		}
		end()
		a.draw()
		if a.selecting() != nil || a.quit {
			t.Errorf("%s: 選択が残る", name)
		}
	}
	pressRune(a, 'y')
	if *copied != "" {
		t.Errorf("選択していないのにコピーした: %q", *copied)
	}
	b, _ := newTestApp(t, 40, 12) // ページがないとき
	pressRune(b, 'v')
	mouse(b, 1, 1, tcell.Button1)
	mouse(b, 3, 1, tcell.Button1)
	mouse(b, 3, 1, tcell.ButtonNone)
	if b.sel != nil {
		t.Error("ページがないのに選択した")
	}
}

func TestSelectMouse(t *testing.T) {
	a, _, copied := newSelectApp(t, `<p><a href="/x">docs</a> abc<p>def`)
	url := a.res.FinalURL
	// リンクの文字からドラッグしても、リンクを開かない
	mouse(a, 2, 1, tcell.Button1)
	mouse(a, 3, 1, tcell.Button1)
	mouse(a, 1, 3, tcell.Button1)
	mouse(a, 1, 3, tcell.ButtonNone)
	if a.res.FinalURL != url || a.selecting() == nil {
		t.Fatalf("url = %q, status = %q", a.res.FinalURL, a.status)
	}
	pressRune(a, 'y')
	if *copied != "docs abc\n\nde" {
		t.Errorf("copied = %q", *copied)
	}

	// 選択中のクリックは、選択をやめるだけ
	mouse(a, 8, 1, tcell.Button1)
	mouse(a, 9, 1, tcell.Button1)
	mouse(a, 9, 1, tcell.ButtonNone)
	mouse(a, 3, 1, tcell.Button1)
	mouse(a, 3, 1, tcell.ButtonNone)
	if a.selecting() != nil || a.res.FinalURL != url {
		t.Errorf("url = %q", a.res.FinalURL)
	}

	// 動かさずに離したら、リンクを開く。押しただけでは開かない
	mouse(a, 3, 1, tcell.Button1)
	mouse(a, 3, 1, tcell.Button1)
	if a.res.FinalURL != url {
		t.Error("押しただけで開いた")
	}
	mouse(a, 3, 1, tcell.ButtonNone)
	if a.res.FinalURL != "https://h.test/x" {
		t.Errorf("url = %q", a.res.FinalURL)
	}
}

// ドラッグ中に端まで動かすかホイールを回すと、見えていなかった行まで選べる
func TestSelectMouseScroll(t *testing.T) {
	a, _, copied := newSelectApp(t, numbered(50, 1))
	mouse(a, 0, 1, tcell.Button1)
	for range 5 {
		mouse(a, 5, 11, tcell.Button1)
	}
	if a.scroll != 5 {
		t.Errorf("scroll = %d", a.scroll)
	}
	mouse(a, 5, 5, tcell.WheelDown)
	mouse(a, 5, 9, tcell.Button1)
	mouse(a, 5, 9, tcell.ButtonNone)
	if a.scroll != 8 || a.selecting() == nil || a.sel.anchor.Line != 0 {
		t.Fatalf("scroll = %d, sel = %+v", a.scroll, a.sel)
	}
	pressRune(a, 'y')
	if strings.Count(*copied, "これは検索の行") != 8 {
		t.Errorf("copied = %q", *copied)
	}
}

func TestCopyFailure(t *testing.T) {
	a, s, _ := newSelectApp(t, "<p>abc")
	a.clipboard = func(string) (bool, error) { return false, errors.New("x") }
	pressRune(a, 'v')
	pressRune(a, 'y')
	if !a.statusErr || a.selecting() == nil { // 選び直さずに、やり直せる
		t.Errorf("status = %q", a.status)
	}
	a.clipboard = terminalClipboard(s)
	pressRune(a, 'y')
	if a.statusErr || !strings.Contains(a.status, "頼みました") || string(s.GetClipboardData()) != "a" {
		t.Errorf("status = %q, clipboard = %q", a.status, s.GetClipboardData())
	}
	a.copyText(strings.Repeat("x", maxTerminalClipboard+1), "", "")
	if !a.statusErr || string(s.GetClipboardData()) != "a" {
		t.Errorf("status = %q", a.status)
	}
}

func TestClipboardCommand(t *testing.T) {
	for _, c := range []struct {
		goos, env, installed string
		want                 string
	}{
		{"darwin", "", "pbcopy", "pbcopy"},
		{"darwin", "SSH_CONNECTION", "pbcopy", ""},
		{"linux", "WAYLAND_DISPLAY DISPLAY", "wl-copy xclip", "wl-copy"},
		{"linux", "WAYLAND_DISPLAY DISPLAY", "xclip", "xclip"},
		{"linux", "DISPLAY", "wl-copy xsel", "xsel"},
		{"linux", "", "wl-copy xclip", ""},
		{"linux", "DISPLAY SSH_TTY", "xclip", ""},
		{"windows", "", "", "powershell.exe"},
	} {
		has := func(list, s string) bool { return strings.Contains(" "+list+" ", " "+s+" ") }
		args := clipboardCommand(c.goos, func(k string) string {
			if has(c.env, k) {
				return "x"
			}
			return ""
		}, func(s string) bool { return has(c.installed, s) })
		got := ""
		if args != nil {
			got = args[0]
		}
		if got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
}

// 環境変数の文字コードが UTF-8 でなくても、日本語が壊れないこと。利用者のクリップボードを変えないよう、別の領域を使う。
func TestPbcopyJapanese(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS だけ")
	}
	for _, name := range []string{"LANG", "LC_CTYPE", "LC_ALL"} {
		t.Setenv(name, "C")
	}
	const text = "日本語 😀\n2行目"
	if err := runClipboardCommand([]string{"pbcopy", "-pboard", "ruler"}, text); err != nil {
		t.Skip("クリップボードを使えない環境: ", err)
	}
	cmd := exec.Command("pbpaste", "-pboard", "ruler")
	cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8")
	if got, err := cmd.Output(); err != nil || !reflect.DeepEqual(string(got), text) {
		t.Errorf("%q (%v)", got, err)
	}
}

func TestCursorMode(t *testing.T) {
	const body = "<p>abcde<br>あいう<br><br>xyz"
	for _, c := range []struct{ keys, want string }{
		{"allvly", "cd"}, // カーソルを動かしてから選ぶ
		{"ajlvly", "いう"},
		{"ajVy", "あいう"},
		{"allVvy", "c"},
		{"alovly", "bc"}, // 選択していないときの o は、何もしない
		{"ay", ""},
	} {
		a, _, copied := newSelectApp(t, body)
		for _, r := range c.keys {
			pressRune(a, r)
		}
		if *copied != c.want || (a.sel == nil) != (c.want != "") {
			t.Errorf("%s: %q, want %q (status = %q)", c.keys, *copied, c.want, a.status)
		}
	}
}

func TestCursorModeDisplay(t *testing.T) {
	a, s, _ := newSelectApp(t, "<p>abcde<p>xyz")
	pressRune(a, 'a')
	pressRune(a, 'l')
	a.draw()
	if x, y, visible := s.GetCursor(); !visible || x != 1 || y != 1 || len(marked(s, styleSelection)) != 0 {
		t.Errorf("カーソル = %d, %d, %v, 強調 = %q", x, y, visible, marked(s, styleSelection))
	}
	pressRune(a, 'v')
	pressRune(a, 'l')
	a.draw()
	if got := strings.Join(marked(s, styleSelection), "|"); got != "bc" {
		t.Errorf("強調 = %q", got)
	}
	// Esc で、選択、カーソルモードの順に終わる。q でも同じで、KTB は終了しない
	for _, end := range []func(){func() { pressKey(a, tcell.KeyEscape) }, func() { pressRune(a, 'q') }} {
		a.sel = nil
		pressRune(a, 'a')
		pressRune(a, 'V')
		end()
		a.draw()
		if a.selecting() == nil || a.sel.active || len(marked(s, styleSelection)) != 0 || !strings.Contains(a.status, "カーソルモード（") {
			t.Errorf("カーソルモードに戻らない: status = %q", a.status)
		}
		end()
		a.draw()
		if _, _, visible := s.GetCursor(); a.selecting() != nil || visible || a.quit {
			t.Errorf("終わらない: status = %q", a.status)
		}
	}
}

// カーソルモードのクリックは、リンクを開かずにカーソルを動かす
func TestCursorModeMouse(t *testing.T) {
	a, _, copied := newSelectApp(t, `<p><a href="/x">docs</a> abc`)
	url := a.res.FinalURL
	pressRune(a, 'a')
	mouse(a, 3, 1, tcell.Button1)
	mouse(a, 3, 1, tcell.ButtonNone)
	pressRune(a, 'v')
	pressRune(a, 'l')
	pressRune(a, 'y')
	if *copied != "oc" || a.res.FinalURL != url {
		t.Errorf("copied = %q, url = %q", *copied, a.res.FinalURL)
	}
	// ドラッグで選び、やめたらカーソルモードに戻る
	pressRune(a, 'a')
	mouse(a, 2, 1, tcell.Button1)
	mouse(a, 5, 1, tcell.Button1)
	mouse(a, 5, 1, tcell.ButtonNone)
	if !a.sel.active {
		t.Error("ドラッグで選択できない")
	}
	pressKey(a, tcell.KeyEscape)
	if a.selecting() == nil || a.sel.active {
		t.Error("カーソルモードに戻らない")
	}
}

// カーソルモードでリンクの上にあるとき Enter を押すとリンクへ移動し、リンク以外では移動しない。
func TestCursorModeEnterLink(t *testing.T) {
	const body = `<p>abc <a href="/first">日本語リンク</a> <a href="/second">second</a>` +
		`<p><a href="#target">jump</a>` +
		`<p>1<br>2<br>3<br>4<br>5<br>6<br>7<br>8<br>9<br>10<br>11<br>12<p id="target">end`

	// リンク以外の文字の上で Enter を押しても移動せず、カーソルモードのまま
	a, _, copied := newSelectApp(t, body)
	startURL := a.res.FinalURL
	pressRune(a, 'a')
	pressKey(a, tcell.KeyEnter)
	if a.res.FinalURL != startURL || a.selecting() == nil || a.sel.active || *copied != "" {
		t.Fatalf("リンク外で Enter: url = %q, sel = %+v, copied = %q", a.res.FinalURL, a.sel, *copied)
	}

	// 全角文字を含むリンクのテキストの上で Enter を押すと移動し、カーソルモードを終える
	a, _, _ = newSelectApp(t, body)
	pressRune(a, 'a')
	for range 7 { // "abc 01日" の「本」の位置
		pressRune(a, 'l')
	}
	pressKey(a, tcell.KeyEnter)
	if a.res.FinalURL != "https://h.test/first" || a.selecting() != nil {
		t.Errorf("リンク上で Enter: url = %q, sel = %+v", a.res.FinalURL, a.sel)
	}

	// リンク番号の上で Enter を押しても移動する（同じ行の2つ目のリンク）
	a, _, _ = newSelectApp(t, body)
	pressRune(a, 'a')
	for range 13 { // "abc 01日本語リンク 0" の位置
		pressRune(a, 'l')
	}
	pressKey(a, tcell.KeyEnter)
	if a.res.FinalURL != "https://h.test/second" || a.selecting() != nil {
		t.Errorf("リンク番号上で Enter: url = %q, sel = %+v", a.res.FinalURL, a.sel)
	}

	// 選択中（v の後）にリンクの上で Enter を押したときは、移動せずにコピーする
	a, _, copied = newSelectApp(t, body)
	pressRune(a, 'a')
	for range 6 { // "abc 01" の次の「日」
		pressRune(a, 'l')
	}
	pressRune(a, 'v')
	pressRune(a, 'l')
	pressKey(a, tcell.KeyEnter)
	if a.res.FinalURL != startURL || *copied != "日本" || a.selecting() != nil {
		t.Errorf("選択中に Enter: url = %q, copied = %q, sel = %+v", a.res.FinalURL, *copied, a.sel)
	}

	// 選択を Esc でやめてカーソルモードに戻った後、リンクの上で Enter を押すと移動する
	a, _, _ = newSelectApp(t, body)
	pressRune(a, 'a')
	for range 6 {
		pressRune(a, 'l')
	}
	pressRune(a, 'v')
	pressKey(a, tcell.KeyEscape)
	pressKey(a, tcell.KeyEnter)
	if a.res.FinalURL != "https://h.test/first" || a.selecting() != nil {
		t.Errorf("選択解除後に Enter: url = %q, sel = %+v", a.res.FinalURL, a.sel)
	}

	// ページ内リンク（#target）の上で Enter を押すとアンカーへ移動し、カーソルモードを終える
	a, _, _ = newSelectApp(t, body)
	pressRune(a, 'a')
	pressRune(a, 'j')
	pressRune(a, 'j') // "<p><a href="#target">jump</a>" の行
	pressKey(a, tcell.KeyEnter)
	if !strings.HasSuffix(a.res.FinalURL, "#target") || a.selecting() != nil || a.scroll == 0 {
		t.Errorf("ページ内リンクで Enter: url = %q, scroll = %d, sel = %+v", a.res.FinalURL, a.scroll, a.sel)
	}

	// カーソルの行をマウスホイールで画面外へ送ると、カーソルが見えないので Enter で開かない
	a, s, _ := newSelectApp(t, `<p><a href="/top">top</a>`+numbered(30, 1))
	startURL = a.res.FinalURL
	pressRune(a, 'a')
	mouse(a, 0, 1, tcell.WheelDown)
	a.draw()
	if _, _, visible := s.GetCursor(); visible {
		t.Fatal("画面外のカーソルが表示されている")
	}
	pressKey(a, tcell.KeyEnter)
	if a.res.FinalURL != startURL || a.selecting() == nil {
		t.Errorf("画面外のリンクを開いた: url = %q, sel = %+v", a.res.FinalURL, a.sel)
	}

	// <pre> の折り返しを無効にし、リンク末尾の全角文字が画面幅（40桁）で切れて右端が空白になった位置では開かない
	// "01"(2桁) + "a"×37(37桁) = 39桁。続く "あ"(2桁) は描かれず、右端の39桁目は空白になる
	a, s, _ = newSelectApp(t, `<pre><a href="/clipped">`+strings.Repeat("a", 37)+`あ</a></pre>`)
	startURL = a.res.FinalURL
	pressRune(a, 'w')
	pressRune(a, 'a')
	pressKey(a, tcell.KeyEnd)
	a.draw()
	if x, _, visible := s.GetCursor(); !visible || x != 39 {
		t.Fatalf("カーソル位置 = %d, visible = %v", x, visible)
	}
	pressKey(a, tcell.KeyEnter)
	if a.res.FinalURL != startURL || a.selecting() == nil {
		t.Errorf("画面端で切れたリンクを開いた: url = %q, sel = %+v", a.res.FinalURL, a.sel)
	}
}

// a キーでカーソルモードとページモードを切り替えられること（選択中の a は無視する）。
func TestCursorModeToggle(t *testing.T) {
	a, _, _ := newSelectApp(t, "<p>abcde")
	pressRune(a, 'a')
	if a.selecting() == nil || a.sel.active {
		t.Fatalf("カーソルモードに入れない: sel = %+v", a.sel)
	}
	pressRune(a, 'a')
	if a.selecting() != nil {
		t.Errorf("a キーでページモードに戻らない: sel = %+v", a.sel)
	}
	// 選択中の a は何もしない
	pressRune(a, 'a')
	pressRune(a, 'v')
	pressRune(a, 'a')
	if a.selecting() == nil || !a.sel.active {
		t.Errorf("選択中の a で状態が変わった: sel = %+v", a.sel)
	}

	// 下部バーの [a] ボタンクリックでも切り替えられ、カーソルモード中は [a]カーソルON と表示する
	a, s := newFindApp(t, 110, 12, "<main><p>abcde</main>")
	a.draw()
	if bar := rowText(s, 11, 110); !strings.HasPrefix(bar, "[←]戻る [i]URL [a]カーソル [:]コマンド [q]終了 ") {
		t.Fatalf("通常時の下部バー: %q", bar)
	}
	a.click(bottomButtonX("[a]カーソル"), 11)
	a.draw()
	if a.selecting() == nil || a.sel.active {
		t.Fatalf("[a] クリックでカーソルモードに入れない: sel = %+v", a.sel)
	}
	if bar := rowText(s, 11, 110); !strings.HasPrefix(bar, "[←]戻る [i]URL [a]カーソルON [:]コマンド [q]終了 ") {
		t.Errorf("カーソルモード時の下部バー: %q", bar)
	}
	a.click(bottomButtonX("[a]カーソル"), 11)
	a.draw()
	if a.selecting() != nil {
		t.Errorf("[a] クリックでページモードに戻らない: sel = %+v", a.sel)
	}
	if bar := rowText(s, 11, 110); !strings.HasPrefix(bar, "[←]戻る [i]URL [a]カーソル [:]コマンド [q]終了 ") {
		t.Errorf("終了後の下部バー: %q", bar)
	}
}

// カーソルモードでフォームの欄の上にあるとき Enter を押すと、その欄を操作できる。
func TestCursorModeEnterField(t *testing.T) {
	const body = `<form action="/search"><p><input name="q"><p><input type="checkbox" name="ok" value="1">同意<p><select name="s"><option value="a">A</option><option value="b">B</option></select><p><button type="submit">検索</button></form>`

	// テキスト入力欄の上で Enter → 編集モード（modeField）に入る
	a, s, _ := newSelectApp(t, body)
	pressRune(a, 'a')
	a.draw()
	pressKey(a, tcell.KeyEnter)
	if a.mode != modeField || a.selecting() != nil {
		t.Fatalf("テキスト欄で Enter: mode = %v, sel = %+v", a.mode, a.sel)
	}
	typeKeys(a, "golang")
	if a.mode != modeView || !strings.Contains(bodyText(a), "F1q: golang") {
		t.Errorf("入力後: mode = %v, body = %q", a.mode, bodyText(a))
	}

	// チェックボックスと select の上で Enter → 値を切り替え、カーソルモードを保つ
	pressRune(a, 'a')
	pressRune(a, 'j')
	pressRune(a, 'j') // F2[ ] ok の行
	a.draw()
	pressKey(a, tcell.KeyEnter)
	if a.mode != modeView || a.selecting() == nil || a.sel.active || !strings.Contains(bodyText(a), "F2[x]") {
		t.Errorf("チェックボックスで Enter: mode = %v, sel = %+v, body = %q", a.mode, a.sel, bodyText(a))
	}
	pressRune(a, 'j')
	pressRune(a, 'j') // F3s: A の行
	a.draw()
	pressKey(a, tcell.KeyEnter)
	if a.mode != modeView || a.selecting() == nil || a.sel.active || !strings.Contains(bodyText(a), "F3s: B") {
		t.Errorf("select で Enter: mode = %v, sel = %+v, body = %q", a.mode, a.sel, bodyText(a))
	}

	// 送信ボタンの上で Enter → フォームを送信して移動し、カーソルモードを終える
	pressRune(a, 'j')
	pressRune(a, 'j') // F4[検索] の行
	a.draw()
	pressKey(a, tcell.KeyEnter)
	if a.res.FinalURL != "https://h.test/search?q=golang&ok=1&s=b" || a.selecting() != nil {
		t.Errorf("送信ボタンで Enter: url = %q, sel = %+v", a.res.FinalURL, a.sel)
	}

	// カーソルの行をマウスホイールで画面外へ送ると、欄の上でも Enter で操作しない
	a, s, _ = newSelectApp(t, `<form><p><input name="q"></form>`+numbered(30, 1))
	pressRune(a, 'a')
	mouse(a, 0, 1, tcell.WheelDown)
	a.draw()
	if _, _, visible := s.GetCursor(); visible {
		t.Fatal("画面外のカーソルが表示されている")
	}
	pressKey(a, tcell.KeyEnter)
	if a.mode != modeView || a.selecting() == nil {
		t.Errorf("画面外の欄を操作した: mode = %v, sel = %+v", a.mode, a.sel)
	}
}

// 設定ファイルの [ui] cursor_mode = true で、ページを開いたときにカーソルモードで始まる。
func TestDefaultCursorMode(t *testing.T) {
	a, _, _ := newSelectApp(t, `<p><a href="/next">next</a>`)
	cfg := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, cfg, "[ui]\ncursor_mode = true\n")
	a.bookmarks.path = cfg
	a.loadCursorMode()
	if !a.defaultCursorMode {
		t.Fatal("cursor_mode = true を読み込めない")
	}
	// 別のページへ移動するとカーソルモードで始まる
	a.open("https://h.test/next")
	if a.selecting() == nil || a.sel.active {
		t.Fatalf("遷移後にカーソルモードにならない: sel = %+v", a.sel)
	}
	// a キーでページモードに切り替えられる
	pressRune(a, 'a')
	if a.selecting() != nil {
		t.Fatalf("ページモードに切り替えられない: sel = %+v", a.sel)
	}
	// 戻る（スナップショット復元）でもカーソルモードで始まる
	a.back()
	if a.selecting() == nil || a.sel.active {
		t.Fatalf("戻るでカーソルモードにならない: sel = %+v", a.sel)
	}
	// 不正な値では既定の false のままにする
	a.defaultCursorMode = false
	writeFile(t, cfg, "[ui]\ncursor_mode = 1\n")
	a.loadCursorMode()
	if a.defaultCursorMode {
		t.Error("不正な cursor_mode を true にした")
	}
}

// ^ は 0 と同じく行頭へ動かす。選択中も使え、選択は続く（Issue #118）。
func TestCursorLineStart(t *testing.T) {
	a, _, _ := newSelectApp(t, "<p>first<pre>  indented</pre>")
	line := -1
	for i, l := range a.page.Lines {
		if strings.HasPrefix(l.Text, "  indented") {
			line = i
		}
	}
	if line < 0 {
		t.Fatalf("字下げした行がない: %q", pageTexts(a.page))
	}
	for _, key := range []rune{'^', '0'} {
		for _, active := range []bool{false, true} {
			a.sel = nil
			pressRune(a, 'a')
			a.moveCursorTo(core.TextPos{Line: line, Col: 5})
			if active {
				pressRune(a, 'v')
			}
			pressRune(a, key)
			if s := a.selecting(); s == nil || s.cursor != (core.TextPos{Line: line}) || s.active != active {
				t.Errorf("%c（選択中 %v）: sel = %+v", key, active, s)
			} else if active && s.anchor != (core.TextPos{Line: line, Col: 5}) {
				t.Errorf("%c: 選択の始点 = %v", key, s.anchor)
			}
		}
	}
}
