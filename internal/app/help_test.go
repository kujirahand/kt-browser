package app

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/i18n"
)

func TestHelpCommand(t *testing.T) {
	a, s, tr := newStartApp(t, 80, 24)
	a.enterURLMode()
	typeKeys(a, "https://h.test/")
	typeKeys(a, ":help")
	a.draw()
	if a.mode != modeView || a.statusErr || a.res.FinalURL != helpURL || len(tr.sent) != 1 {
		t.Fatalf("mode = %v, status = %q, url = %q, sent = %v", a.mode, a.status, a.res.FinalURL, tr.sent)
	}
	if got := rowText(s, 0, 80); !strings.HasPrefix(got, "kt-browser | ヘルプ") {
		t.Errorf("上部バー = %q", got)
	}
	text := bodyText(a)
	for _, c := range commandTable() {
		if !strings.Contains(text, c.usage) {
			t.Errorf("一覧に %s がない", c.usage)
		}
	}
	for _, key := range []string{"Ctrl+L", "b, ←, Ctrl+P", "n, →, Ctrl+N", "Ctrl+R", "Ctrl+T", "Ctrl+G", "Ctrl+Q", "Home / End", "Esc"} {
		if !strings.Contains(text, key) {
			t.Errorf("一覧に %s がない", key)
		}
	}
	a.back()
	if a.res.FinalURL != "https://h.test/" || a.statusErr {
		t.Errorf("戻った先 = %q, status = %q", a.res.FinalURL, a.status)
	}
}

// 狭い画面でも help の候補が切れず、クリックで開けること。
func TestHelpCandidate(t *testing.T) {
	a, s, tr := newStartApp(t, 20, 24)
	a.enterCommandMode()
	a.draw()
	if row := rowText(s, 14, 20); !strings.HasPrefix(row, " :help") {
		t.Fatalf("候補 = %q", row)
	}
	a.handleMouse(tcell.NewEventMouse(1, 14, tcell.Button1, 0))
	if a.mode != modeView || a.res.FinalURL != helpURL || len(tr.sent) != 0 {
		t.Errorf("mode = %v, url = %q, sent = %v", a.mode, a.res.FinalURL, tr.sent)
	}
}

func TestHelpLanguages(t *testing.T) {
	t.Cleanup(func() { i18n.Set("ja") })
	for lang, want := range map[string]string{"en": "Shortcut keys", "zh": "快捷键", "ko": "단축키", "ja": "ショートカットキー"} {
		i18n.Set(lang)
		a, _, _ := newStartApp(t, 80, 24)
		typeKeys(a, ":help")
		if text := bodyText(a); !strings.Contains(text, want) {
			t.Errorf("%s: %q がない:\n%s", lang, want, text)
		}
	}
}

// b と n で履歴を移動し、入力中は文字として、番号の入力中は取り消しとして扱うこと。
func TestBackForwardKeys(t *testing.T) {
	a, _, tr := newStartApp(t, 80, 24)
	press := func(r rune) { a.handleKey(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone)) }
	a.enterURLMode()
	typeKeys(a, "https://h.test/")
	typeKeys(a, ":help")

	press('0')
	press('b')
	if a.digits != "" || a.res.FinalURL != helpURL {
		t.Fatalf("番号の入力中の b: digits = %q, url = %q", a.digits, a.res.FinalURL)
	}
	press('b')
	if a.res.FinalURL != "https://h.test/" || a.statusErr {
		t.Fatalf("b: url = %q, status = %q", a.res.FinalURL, a.status)
	}
	a.enterURLMode()
	a.input, a.cursor = nil, 0
	press('b')
	press('n')
	if a.mode != modeURL || string(a.input) != "bn" || a.res.FinalURL != "https://h.test/" {
		t.Fatalf("入力中: mode = %v, input = %q, url = %q", a.mode, string(a.input), a.res.FinalURL)
	}
	a.leaveInput()
	press('n')
	if a.res.FinalURL != helpURL || a.statusErr {
		t.Fatalf("n: url = %q, status = %q", a.res.FinalURL, a.status)
	}
	press('n')
	if a.res.FinalURL != helpURL || a.status != "進めるページがありません" {
		t.Errorf("進めないときの n: url = %q, status = %q", a.res.FinalURL, a.status)
	}
	if len(tr.sent) != 1 {
		t.Errorf("sent = %v", tr.sent)
	}
}
