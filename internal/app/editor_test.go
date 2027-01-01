package app

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// openTestEditor は value の入った textarea の編集画面を開く。
func openTestEditor(t *testing.T, value string) (*App, tcell.SimulationScreen, *[]string) {
	t.Helper()
	a, s, sent := newFormApp(t, "<form method=post><textarea name=q>\n"+value+"</textarea></form>", nil)
	command(a, "F1")
	if a.mode != modeEditor || string(a.input) != value {
		t.Fatalf("mode = %v, input = %q, status = %q", a.mode, string(a.input), a.status)
	}
	return a, s, sent
}

func TestEditorCommit(t *testing.T) {
	a, s, sent := openTestEditor(t, "")
	typeText(a, "1行目")
	pressKey(a, tcell.KeyEnter)
	typeText(a, "q2") // q で終了しない
	if text := screenText(a, s); !strings.Contains(text, "[Ctrl+S]確定") || !strings.Contains(text, "q2") {
		t.Errorf("screen = %q", text)
	}
	if x, y, visible := s.GetCursor(); x != 2 || y != 2 || !visible {
		t.Errorf("cursor = %d, %d, %v", x, y, visible)
	}
	pressKey(a, tcell.KeyCtrlS)
	if a.mode != modeView || a.quit || len(*sent) != 0 {
		t.Fatalf("mode = %v, quit = %v, sent = %q", a.mode, a.quit, *sent)
	}
	command(a, "submit")
	if len(*sent) != 1 || !strings.HasSuffix((*sent)[0], "q=1%E8%A1%8C%E7%9B%AE%0D%0Aq2") {
		t.Errorf("sent = %q", *sent)
	}
}

func TestEditorDiscard(t *testing.T) {
	a, s, _ := openTestEditor(t, "abc")
	pressKey(a, tcell.KeyEscape) // 変更がなければ確認しない
	if a.mode != modeView {
		t.Fatalf("mode = %v", a.mode)
	}
	for _, k := range []tcell.Key{tcell.KeyEscape, tcell.KeyCtrlQ} {
		command(a, "F1")
		typeText(a, "x")
		for _, answer := range []func(){
			func() { pressRune(a, 'n') },
			func() { paste(a, "y") },
			func() { a.handleKey(tcell.NewEventKey(tcell.KeyRune, 'y', tcell.ModAlt)) },
		} {
			pressKey(a, k)
			if !strings.Contains(screenText(a, s), "変更を破棄しますか？") {
				t.Fatal("確認が表示されない")
			}
			answer()
			if a.mode != modeEditor || a.quit || string(a.input) != "abcx" || a.editor.ask != askNone {
				t.Fatalf("mode = %v, quit = %v, input = %q", a.mode, a.quit, string(a.input))
			}
		}
		pressKey(a, k)
		pressRune(a, 'y')
		if a.mode != modeView || a.formValues != nil || a.quit != (k == tcell.KeyCtrlQ) {
			t.Errorf("mode = %v, values = %v, quit = %v", a.mode, a.formValues, a.quit)
		}
	}
}

// 共通のキーで別のページに移ると、書きかけの文章が消える。
func TestEditorIgnoresGlobalKeys(t *testing.T) {
	a, _, sent := openTestEditor(t, "abc")
	for _, k := range []tcell.Key{tcell.KeyCtrlL, tcell.KeyCtrlR, tcell.KeyCtrlT, tcell.KeyCtrlG} {
		pressKey(a, k)
		if a.mode != modeEditor || string(a.input) != "abc" || len(*sent) != 0 {
			t.Errorf("%v: mode = %v, input = %q", k, a.mode, string(a.input))
		}
	}
}

func TestEditorKeys(t *testing.T) {
	const up, down, left, right = tcell.KeyUp, tcell.KeyDown, tcell.KeyLeft, tcell.KeyRight
	const home, end, cut, put, undo = tcell.KeyHome, tcell.KeyEnd, tcell.KeyCtrlK, tcell.KeyCtrlU, tcell.KeyCtrlZ
	for _, tt := range []struct {
		name, value string
		keys        []tcell.Key
		want        string // | はカーソル
	}{
		{"短い行を通っても桁を保つ", "abcd\ne\nfghi", []tcell.Key{up, up}, "abcd|\ne\nfghi"},
		{"全角の桁", "あいう\nabcd", []tcell.Key{up}, "あい|う\nabcd"},
		{"行頭と行末", "ab\ncd", []tcell.Key{home, left, home, end}, "ab|\ncd"},
		{"結合文字をまたぐ", "xか\u3099", []tcell.Key{left}, "x|か\u3099"},
		{"結合文字ごと消す", "xか\u3099y", []tcell.Key{home, right, tcell.KeyDelete}, "x|y"},
		{"改行を消してつなぐ", "ab\ncd", []tcell.Key{home, tcell.KeyBackspace2}, "ab|cd"},
		{"続けて切り取ってまとめて貼る", "a\nb\nc", []tcell.Key{up, up, cut, cut, end, tcell.KeyEnter, put}, "c\na\nb\n|"},
		{"離れて切り取ると置き換わる", "a\nb\nc", []tcell.Key{up, up, cut, down, cut, put}, "b\nc|"},
		{"切り取りを戻す", "a\nb", []tcell.Key{up, cut, undo}, "a|\nb"},
		{"戻すものがない", "a", []tcell.Key{undo}, "a|"},
		{"端を越えない", "a\nb", []tcell.Key{tcell.KeyPgUp, up, left, left, tcell.KeyBackspace2}, "|a\nb"},
		{"Tab", "a", []tcell.Key{tcell.KeyTab}, "a\t|"},
	} {
		a, _, _ := openTestEditor(t, tt.value)
		for _, k := range tt.keys {
			pressKey(a, k)
			a.draw()
		}
		if got := string(a.input[:a.cursor]) + "|" + string(a.input[a.cursor:]); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestEditorUndoTyping(t *testing.T) {
	a, _, _ := openTestEditor(t, "")
	typeText(a, "abc")
	pressKey(a, tcell.KeyLeft)
	typeText(a, "xy")
	for _, want := range []string{"abxyc", "abc", "", ""} {
		if string(a.input) != want {
			t.Errorf("input = %q, want %q", string(a.input), want)
		}
		pressKey(a, tcell.KeyCtrlZ)
	}
	for range maxEditorUndo + 10 {
		pressKey(a, tcell.KeyEnter)
	}
	if len(a.editor.undo) != maxEditorUndo {
		t.Errorf("undo = %d", len(a.editor.undo))
	}
}

func TestEditorPaste(t *testing.T) {
	a, _, _ := openTestEditor(t, "")
	paste(a, "a\r\n\tb\rc\n")
	if string(a.input) != "a\n\tb\nc\n" {
		t.Errorf("input = %q", string(a.input))
	}
	// 途中で切れた文章は入れない。CRLF は1文字になるので、上限の判定は変換の前にする
	for _, text := range []string{strings.Repeat("x", maxFieldRunes), strings.Repeat("\r\n", maxFieldRunes)} {
		paste(a, text)
		if string(a.input) != "a\n\tb\nc\n" || !a.statusErr {
			t.Errorf("len = %d, status = %q", len(a.input), a.status)
		}
	}
	pressKey(a, tcell.KeyCtrlS) // 入れなかっただけなので、確定できる
	if a.mode != modeView {
		t.Errorf("mode = %v", a.mode)
	}
}

func TestEditorWrapAndScroll(t *testing.T) {
	a, s, _ := openTestEditor(t, strings.Repeat("あ", 45)+"\n"+strings.Repeat("x\n", 50))
	a.draw()
	if _, y, visible := s.GetCursor(); y != 22 || !visible {
		t.Errorf("末尾の行が見えない: y = %d, %v", y, visible)
	}
	mouse(a, 0, 5, tcell.WheelUp)
	if a.draw(); a.editor.top == 0 {
		t.Error("top = 0")
	}
	if _, _, visible := s.GetCursor(); visible {
		t.Error("画面外のカーソルを表示した")
	}
	for range 30 {
		mouse(a, 0, 5, tcell.WheelUp)
	}
	a.draw()
	// 79桁に全角は39文字まで
	if got := strings.Count(rowText(s, 1, 80), "あ"); got != 39 {
		t.Errorf("1行目 = %d 文字", got)
	}
	mouse(a, 5, 2, tcell.Button1)
	mouse(a, 5, 2, tcell.ButtonNone)
	if a.cursor != 41 {
		t.Errorf("クリック: cursor = %d", a.cursor)
	}
	mouse(a, 79, 1, tcell.Button1) // 折り返した行の右端を押しても、次の行に移らない
	mouse(a, 79, 1, tcell.ButtonNone)
	if a.cursor != 38 {
		t.Errorf("行の右: cursor = %d", a.cursor)
	}
	a.draw()
	mouse(a, 1, 23, tcell.Button1)
	if a.mode != modeView {
		t.Errorf("案内のクリックで確定しない: mode = %v", a.mode)
	}
}

// 画面が縮んでも、書きかけの文章を失わず、見えないまま変えもしない。
func TestEditorResize(t *testing.T) {
	a, s, _ := openTestEditor(t, "")
	typeText(a, "abc")
	for _, size := range [][2]int{{1, 1}, {10, 24}, {80, 2}} {
		s.SetSize(size[0], size[1])
		a.resize()
		a.draw()
		typeText(a, "z")
		paste(a, "z")
		pressKey(a, tcell.KeyCtrlS)
		pressKey(a, tcell.KeyEscape)
		if a.mode != modeEditor || string(a.input) != "abc" {
			t.Fatalf("%v: mode = %v, input = %q", size, a.mode, string(a.input))
		}
	}
	s.SetSize(minEditorWidth, 3)
	a.resize()
	if text := screenText(a, s); !strings.Contains(text, "[Ctrl+S]確定") || !strings.Contains(text, "abc") {
		t.Errorf("screen = %q", text)
	}
}

// nano に慣れた人の使うキー
func TestEditorNanoKeys(t *testing.T) {
	a, _, _ := openTestEditor(t, "ab\ncd")
	for _, tt := range []struct {
		key    tcell.Key
		cursor int
	}{{tcell.KeyCtrlB, 4}, {tcell.KeyCtrlP, 1}, {tcell.KeyCtrlF, 2}, {tcell.KeyCtrlN, 5}, {tcell.KeyCtrlY, 2}, {tcell.KeyCtrlV, 5}} {
		if pressKey(a, tt.key); a.cursor != tt.cursor {
			t.Errorf("%v: cursor = %d, want %d", tt.key, a.cursor, tt.cursor)
		}
	}
	pressRune(a, 'u')
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, 'u', tcell.ModAlt))
	if string(a.input) != "ab\ncd" {
		t.Errorf("Alt+U: input = %q", string(a.input))
	}
}

func TestEditorCtrlX(t *testing.T) {
	a, s, sent := openTestEditor(t, "abc")
	pressKey(a, tcell.KeyCtrlX) // 変更がなければ確認しない
	if a.mode != modeView {
		t.Fatalf("mode = %v", a.mode)
	}
	command(a, "F1")
	typeText(a, "x")
	for _, answer := range []func(){
		func() { pressKey(a, tcell.KeyEscape) },
		func() { pressRune(a, 'z') },
		func() { paste(a, "y") },
		func() { paste(a, "n") },
	} {
		pressKey(a, tcell.KeyCtrlX)
		if !strings.Contains(screenText(a, s), "変更を確定しますか？") {
			t.Fatal("確認が表示されない")
		}
		answer()
		if a.mode != modeEditor || string(a.input) != "abcx" || a.editor.ask != askNone {
			t.Fatalf("mode = %v, input = %q", a.mode, string(a.input))
		}
	}
	pressKey(a, tcell.KeyCtrlX)
	pressKey(a, tcell.KeyCtrlQ) // 破棄の確認に変わる
	if a.quit || a.editor.ask != askQuit {
		t.Fatalf("quit = %v, ask = %v", a.quit, a.editor.ask)
	}
	pressRune(a, 'n')
	pressKey(a, tcell.KeyCtrlX)
	pressRune(a, 'n')
	if a.mode != modeView || a.formValues != nil {
		t.Fatalf("破棄: mode = %v, values = %v", a.mode, a.formValues)
	}
	command(a, "F1")
	typeText(a, "x")
	pressKey(a, tcell.KeyCtrlX)
	pressRune(a, 'y')
	if a.mode != modeView || len(*sent) != 0 || !strings.Contains(bodyText(a), "abcx") {
		t.Errorf("確定: mode = %v, body = %q", a.mode, bodyText(a))
	}
}
