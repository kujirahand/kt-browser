package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// recalled は、入力欄を enter で開いて ↑ を押していき、出てきた入力を新しい順に返す。
func recalled(a *App, enter func()) string {
	enter()
	defer a.leaveInput()
	var list []string
	for {
		pressKey(a, tcell.KeyUp)
		s := string(a.input)
		if s == "" || len(list) > 0 && s == list[len(list)-1] {
			return strings.Join(list, "|")
		}
		list = append(list, s)
	}
}

func enterAndType(a *App, enter func(), text string) {
	enter()
	typeKeys(a, text)
	a.leaveInput()
}

func TestInputHistory(t *testing.T) {
	a, _, _ := newStartApp(t, 80, 24)
	find := func() { a.enterInput(modeFind) }
	if got := recalled(a, a.enterURLMode); got != "" {
		t.Errorf("最初の履歴 = %q", got)
	}
	for _, text := range []string{"h.test/1", "go 言語", "h.test/1", "alice@example.com"} {
		enterAndType(a, a.enterURLMode, text)
	}
	for _, text := range []string{"find abc", "open h.test/2", "nosuch", "copy 99"} {
		enterAndType(a, a.enterCommandMode, text)
	}
	enterAndType(a, find, "result")
	a.endFind()
	if got := recalled(a, a.enterURLMode); got != "alice@example.com|h.test/1|go 言語" { // 同じ入力は1件にまとめる
		t.Errorf("URL = %q", got)
	}
	if got := recalled(a, a.enterCommandMode); got != "copy 99|open h.test/2|find abc" {
		t.Errorf("コマンド = %q", got)
	}
	if got := recalled(a, find); got != "result" {
		t.Errorf("ページ内検索 = %q", got)
	}
}

// 書きかけの入力に ↓ で戻れる。呼び出した入力は、直してから確定できる
func TestInputHistoryDraft(t *testing.T) {
	a, _, tr := newStartApp(t, 80, 24)
	for i := range 2 {
		enterAndType(a, a.enterURLMode, fmt.Sprintf("h.test/%d", i))
	}
	a.enterURLMode()
	for _, r := range "書きかけ" {
		pressRune(a, r)
	}
	for _, c := range []struct {
		key  tcell.Key
		want string
	}{{tcell.KeyDown, "書きかけ"}, {tcell.KeyUp, "h.test/1"}, {tcell.KeyUp, "h.test/0"}, {tcell.KeyUp, "h.test/0"},
		{tcell.KeyDown, "h.test/1"}, {tcell.KeyDown, "書きかけ"}, {tcell.KeyDown, "書きかけ"}, {tcell.KeyUp, "h.test/1"}} {
		pressKey(a, c.key)
		if string(a.input) != c.want || a.cursor != len([]rune(c.want)) {
			t.Fatalf("%v: %q (%d), want %q", c.key, string(a.input), a.cursor, c.want)
		}
	}
	pressKey(a, tcell.KeyBackspace2)
	typeKeys(a, "9")
	if got := tr.sent[len(tr.sent)-1]; got != "https://h.test/9" {
		t.Errorf("sent = %q", got)
	}
	if got := recalled(a, a.enterURLMode); got != "h.test/9|h.test/1|h.test/0" { // 直しても、元の履歴は変わらない
		t.Errorf("履歴 = %q", got)
	}

	// 上限を超えた書きかけは、履歴を見て戻っても確定できない
	a.enterURLMode()
	a.input, a.cursor, a.inputTruncated = []rune("h.test/cut"), 10, true
	pressKey(a, tcell.KeyUp)
	pressKey(a, tcell.KeyDown)
	n := len(tr.sent)
	pressKey(a, tcell.KeyEnter)
	if len(tr.sent) != n || !a.statusErr {
		t.Errorf("途中で切れた入力を送信した: %v", tr.sent[n:])
	}

	// 取り消したら、書きかけを残さない
	pressKey(a, tcell.KeyUp)
	a.leaveInput()
	if a.inputs.draft != nil {
		t.Errorf("draft = %q", string(a.inputs.draft))
	}
}

func TestInputHistoryLimit(t *testing.T) {
	a, _, _ := newStartApp(t, 80, 24)
	for i := range maxInputHistory + 5 {
		a.remember(modeFind, fmt.Sprint(i))
	}
	if list := a.inputs.items[modeFind]; len(list) != maxInputHistory || list[0] != "5" {
		t.Errorf("%d 件, 先頭 = %q", len(list), list[0])
	}
}

// パスワードを含みうる入力は、どの入力欄からも覚えない
func TestInputHistoryForgetsSecrets(t *testing.T) {
	a, _, _ := newConfirmApp(t, 80, 24, nil)
	answer := func(r rune) {
		if a.mode == modeConfirm {
			pressRune(a, r)
		}
		a.leaveInput()
	}
	for _, text := range []string{
		"bob: my secret @example.com", "lookup user:secret@example.com", "https://user:secret@h.test/", "user:secret@h.test",
		"bob::secret @intranet", "/bob:sec?r=et@h.test", "https://h.test/?u=https://user:secret@x.test/", "user：secret＠h.test",
	} {
		for _, r := range "ny" { // 承認しても覚えない
			a.enterURLMode()
			typeKeys(a, text)
			answer(r)
			a.enterCommandMode()
			typeKeys(a, "open "+text)
			answer(r)
		}
		for _, c := range []string{"find ", "bookmark ", "opne "} {
			enterAndType(a, a.enterCommandMode, c+text)
		}
		enterAndType(a, func() { a.enterInput(modeFind) }, text)
	}
	for _, c := range []string{"fill F1 secret", "fill secret", "F1 secret"} {
		enterAndType(a, a.enterCommandMode, c)
	}
	for m, list := range a.inputs.items {
		t.Errorf("モード %v に残った: %q", m, list)
	}
}

// フォームの欄では呼び出せず、覚えもしない
func TestInputHistoryNotInFields(t *testing.T) {
	a, _, _ := newStartApp(t, 80, 24)
	enterAndType(a, a.enterURLMode, "h.test/1")
	a.back()
	a.activateField(1)
	pressKey(a, tcell.KeyUp)
	if len(a.input) != 0 || a.mode != modeField {
		t.Errorf("mode = %v, input = %q", a.mode, string(a.input))
	}
	typeKeys(a, "abc")
	if got := recalled(a, a.enterURLMode); got != "h.test/1" {
		t.Errorf("履歴 = %q", got)
	}
}
