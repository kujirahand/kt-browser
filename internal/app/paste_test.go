package app

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
)

// pasteKeys は text を、端末から貼り付けたときに届くキー入力として渡す。
func pasteKeys(a *App, text string) {
	for _, r := range text {
		key := tcell.KeyRune
		if r < ' ' {
			key = tcell.Key(r)
		}
		a.handleKey(tcell.NewEventKey(key, r, tcell.ModNone))
	}
}

func paste(a *App, text string) {
	a.handlePaste(tcell.NewEventPaste(true))
	pasteKeys(a, text)
	a.handlePaste(tcell.NewEventPaste(false))
}

func TestPasteInView(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"https://example.com/q?a=01", "https://example.com/q?a=01"},
		{"q", "q"},
		{":q\r", ":q"},
		{"01\n", "01"},
		{"go\r\n言語\rｑ\nf1\tb", "go 言語 ｑ f1 b"},
		{"a\x11b\x1bc", "abc"}, // Ctrl+Q と Esc は働かない
		{"\r\n", ""},
		{"", ""},
	} {
		a, _, tr := newStartApp(t, 80, 40)
		paste(a, c.text)
		if a.quit || !a.onStartPage() || len(tr.sent) != 0 || a.digits != "" {
			t.Errorf("%q: 貼り付けがキー操作として働いた: quit = %v, sent = %v", c.text, a.quit, tr.sent)
		}
		wantMode := modeURL
		if c.want == "" {
			wantMode = modeView
		}
		if a.mode != wantMode || string(a.input) != c.want || a.cursor != len(a.input) {
			t.Errorf("%q: mode = %v, input = %q, cursor = %d", c.text, a.mode, string(a.input), a.cursor)
		}
	}
}

// 貼り付けた後は、普通のキー操作に戻る
func TestPasteThenKeys(t *testing.T) {
	a, _, tr := newStartApp(t, 80, 40)
	pressRune(a, '0') // 入力途中のリンク番号は取り消す
	paste(a, "https://h.test/\n")
	if len(tr.sent) != 0 {
		t.Fatalf("sent = %v", tr.sent)
	}
	pressKey(a, tcell.KeyEnter)
	if len(tr.sent) != 1 || a.mode != modeView {
		t.Fatalf("sent = %v, mode = %v", tr.sent, a.mode)
	}
	pressRune(a, 'q')
	if !a.quit {
		t.Error("q で終了しない")
	}
}

func TestPasteIntoInput(t *testing.T) {
	a, _, tr := newStartApp(t, 80, 40)
	a.enterCommandMode()
	pasteKeys(a, "oX")
	pressKey(a, tcell.KeyLeft)
	paste(a, " a\nb ")
	if a.mode != modeCommand || string(a.input) != "o a b X" || a.cursor != 6 || len(tr.sent) != 0 {
		t.Errorf("mode = %v, input = %q, cursor = %d", a.mode, string(a.input), a.cursor)
	}

	a.leaveInput()
	a.activateField(1) // 検索ボックス
	paste(a, "go\nq\n")
	if a.mode != modeField || string(a.input) != "go q" || len(tr.sent) != 0 {
		t.Errorf("mode = %v, input = %q, sent = %v", a.mode, string(a.input), tr.sent)
	}
}

func TestPasteIsNotApproval(t *testing.T) {
	for _, text := range []string{"y", "y\n", "yes", ""} {
		a, _, sent := newConfirmApp(t, 80, 24, nil)
		submitURL(a, "bob: my secret @example.com")
		if a.mode != modeConfirm {
			t.Fatalf("mode = %v", a.mode)
		}
		paste(a, text)
		if len(*sent) != 0 || a.mode != modeView || len(a.approved) != 0 {
			t.Errorf("%q: sent = %d, mode = %v", text, len(*sent), a.mode)
		}
	}
}

func TestPasteLimit(t *testing.T) {
	a, _, tr := newStartApp(t, 80, 40)
	paste(a, strings.Repeat("x", maxInputRunes))
	if a.inputTruncated || len(a.input) != maxInputRunes {
		t.Fatalf("上限ちょうど: truncated = %v, len = %d", a.inputTruncated, len(a.input))
	}
	a.leaveInput()
	paste(a, strings.Repeat("x", maxFieldRunes+10))
	if !a.inputTruncated || len(a.input) != maxInputRunes || !a.statusErr {
		t.Fatalf("truncated = %v, len = %d", a.inputTruncated, len(a.input))
	}
	pressKey(a, tcell.KeyEnter)
	if len(tr.sent) != 0 {
		t.Error("途中で切れた内容を送信した")
	}
}

func TestPasteTooSmallScreen(t *testing.T) {
	a, _, sent := newConfirmApp(t, 5, 10, nil)
	paste(a, "q")
	if a.quit || a.mode != modeView || len(a.input) != 0 || !a.statusErr || len(*sent) != 0 {
		t.Errorf("mode = %v, input = %q, status = %q", a.mode, string(a.input), a.status)
	}
}

// 終了の知らせが届かなくても、Esc と Ctrl+Q で抜けられる
func TestPasteWithoutEnd(t *testing.T) {
	for _, key := range []tcell.Key{tcell.KeyEscape, tcell.KeyCtrlQ} {
		a, _, _ := newStartApp(t, 80, 40)
		a.handlePaste(tcell.NewEventPaste(true))
		pasteKeys(a, "abc")
		a.paste.last = time.Now().Add(-2 * pasteStall)
		pressKey(a, key)
		if a.paste.active || string(a.input) != "abc" || a.quit != (key == tcell.KeyCtrlQ) {
			t.Errorf("%v: active = %v, input = %q, quit = %v", key, a.paste.active, string(a.input), a.quit)
		}
	}
}

// 操作を捨てる間に貼り付けの前半だけが届いても、後半をキー操作として扱わない
func TestDiscardInputDuringPaste(t *testing.T) {
	a, s, _ := newStartApp(t, 80, 40)
	for s.HasPendingEvent() {
		s.PollEvent()
	}
	_ = s.PostEvent(tcell.NewEventPaste(true))
	s.InjectKey(tcell.KeyRune, 'a', tcell.ModNone)
	a.discardInput()
	pasteKeys(a, "q01")
	a.handlePaste(tcell.NewEventPaste(false))
	if a.quit || a.mode != modeView || !a.onStartPage() || a.paste.active {
		t.Errorf("quit = %v, mode = %v, active = %v", a.quit, a.mode, a.paste.active)
	}
	pressRune(a, 'q')
	if !a.quit {
		t.Error("貼り付けの後にキー操作が戻らない")
	}
}

func TestMouseIgnoredDuringPaste(t *testing.T) {
	a, _, _ := newStartApp(t, 80, 10)
	a.handlePaste(tcell.NewEventPaste(true))
	a.handleMouse(tcell.NewEventMouse(0, 5, tcell.WheelDown, tcell.ModNone))
	if a.scroll != 0 {
		t.Errorf("scroll = %d", a.scroll)
	}
}

func TestOpenCommandSearch(t *testing.T) {
	for _, cmd := range []string{"open go 言語", ":o go 言語"} {
		a, _, sent := newConfirmApp(t, 80, 24, nil)
		a.enterCommandMode()
		typeKeys(a, cmd)
		if len(*sent) != 1 || (*sent)[0].URL.String() != core.SearchURL("go 言語") || a.statusErr {
			t.Errorf("%q: sent = %d, status = %q", cmd, len(*sent), a.status)
		}
	}

	// URL の入力欄と同じく、認証情報らしいものは確認し、明らかなものは送らない
	a, _, sent := newConfirmApp(t, 80, 24, func(*http.Request) *http.Response { return nil })
	a.enterCommandMode()
	typeKeys(a, "open bob: my secret @example.com")
	if a.mode != modeConfirm || len(*sent) != 0 {
		t.Errorf("mode = %v, sent = %d", a.mode, len(*sent))
	}
	pressRune(a, 'n')
	a.enterCommandMode()
	typeKeys(a, "open lookup user:secret@example.com")
	if a.mode != modeView || len(*sent) != 0 || !a.statusErr || strings.Contains(a.status, "secret") {
		t.Errorf("mode = %v, sent = %d, status = %q", a.mode, len(*sent), a.status)
	}
}

func TestScrollKeys(t *testing.T) {
	a, _, _ := newStartApp(t, 80, 10)
	pressRune(a, ' ')
	if want := a.bodyHeight() - 1; a.scroll != want { // 前の画面の1行を残す（#111）
		t.Errorf("Space: scroll = %d, want %d", a.scroll, want)
	}
	pressRune(a, 'G')
	bottom := a.scroll
	pressRune(a, 'g')
	top := a.scroll
	pressKey(a, tcell.KeyEnd)
	if a.scroll != bottom || bottom <= a.bodyHeight() || top != 0 {
		t.Errorf("G = %d, End = %d, g = %d", bottom, a.scroll, top)
	}
	pressKey(a, tcell.KeyHome)
	a.enterURLMode()
	pasteKeys(a, "g G")
	if string(a.input) != "g G" || a.scroll != 0 {
		t.Errorf("input = %q, scroll = %d", string(a.input), a.scroll)
	}
}
