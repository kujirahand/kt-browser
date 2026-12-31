package app

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
)

func TestEditURL(t *testing.T) {
	for _, u := range []string{
		"https://h.test/wiki/Help:Contents?a=1&b=%E3%81%82#top",
		"http://[::1]:8080/a%20b",
		core.SearchURL("go 言語"),
	} {
		a, _, sent := newConfirmApp(t, 80, 24, nil)
		a.open(u)
		pressRune(a, 'u')
		if a.mode != modeURL || string(a.input) != u || a.cursor != len(a.input) {
			t.Errorf("mode = %v, input = %q, want %q", a.mode, string(a.input), u)
		}
		pressKey(a, tcell.KeyEnter) // 変えずに確定すると、同じ URL を開く
		if a.res.FinalURL != u || a.statusErr || a.mode != modeView {
			t.Errorf("%q: 開いた URL = %q, status = %q", u, a.res.FinalURL, a.status)
		}
		n := len(*sent)
		pressRune(a, 'u')
		a.handleKey(tcell.NewEventKey(tcell.KeyCtrlU, 0, tcell.ModCtrl))
		typeKeys(a, "https://h.test/e")
		if len(*sent) != n+1 || (*sent)[n].URL.Path != "/e" {
			t.Errorf("編集した URL を開けない: status = %q", a.status)
		}
	}
}

func TestEditURLWithoutPage(t *testing.T) {
	a, _, _ := newStartApp(t, 80, 24) // 起動画面の "https://ktb.invalid/" は見せない
	pressRune(a, 'u')
	if a.mode != modeURL || len(a.input) != 0 {
		t.Errorf("mode = %v, input = %q", a.mode, string(a.input))
	}
	b, _ := newTestApp(t, 80, 24)
	pressRune(b, 'u')
	if b.mode != modeURL || len(b.input) != 0 {
		t.Errorf("mode = %v, input = %q", b.mode, string(b.input))
	}
}

func TestEditURLCredentials(t *testing.T) {
	for _, u := range []string{
		"https://bob:secret@h.test/",
		"https://h.test/?next=https://bob:secret@b.test/",
	} {
		a, s, sent := newConfirmApp(t, 80, 24, func(*http.Request) *http.Response { return nil })
		a.open("https://h.test/")
		a.res.FinalURL = u
		n := len(*sent)
		pressRune(a, 'u')
		if a.mode != modeView || len(a.input) != 0 || !a.statusErr || len(*sent) != n {
			t.Errorf("%q: mode = %v, input = %q", u, a.mode, string(a.input))
		}
		a.draw()
		for y := range 24 {
			if row := rowText(s, y, 80); strings.Contains(row, "secret") {
				t.Errorf("パスワードが出ている: %q", row)
			}
		}
	}
}

func TestEditURLTooLong(t *testing.T) {
	a, _, _ := newConfirmApp(t, 80, 24, nil)
	a.open("https://h.test/")
	a.res.FinalURL = "https://h.test/" + strings.Repeat("a", maxInputRunes)
	pressRune(a, 'u')
	if a.mode != modeView || !a.statusErr {
		t.Errorf("途中で切れた URL を編集させた: mode = %v", a.mode)
	}
}

func TestPosition(t *testing.T) {
	bar := func(a *App, s tcell.Screen, w, h int) string {
		a.draw()
		return strings.TrimRight(rowText(s, h-1, w), " ")
	}
	a, s, _ := newStartApp(t, 80, 10)
	if got := bar(a, s, 80, 10); !strings.HasSuffix(got, " 0%") {
		t.Errorf("先頭 = %q", got)
	}
	pressKey(a, tcell.KeyDown)
	if got := bar(a, s, 80, 10); strings.HasSuffix(got, " 0%") || !strings.HasSuffix(got, "%") {
		t.Errorf("途中 = %q", got)
	}
	pressRune(a, 'G')
	if got := bar(a, s, 80, 10); !strings.HasSuffix(got, " 100%") {
		t.Errorf("末尾 = %q", got)
	}
	a.scrollBy(-1)
	if got := bar(a, s, 80, 10); strings.HasSuffix(got, "100%") {
		t.Errorf("末尾の1行前 = %q", got)
	}

	// 状態の表示を優先し、空きがあるときだけ並べる
	a.setStatus("短い")
	if got := bar(a, s, 80, 10); !strings.Contains(got, "短い") || !strings.HasSuffix(got, "%") {
		t.Errorf("短い状態 = %q", got)
	}
	a.setError(strings.Repeat("長", 60))
	for _, w := range []int{80, 40} {
		s.(tcell.SimulationScreen).SetSize(w, 10)
		if got := bar(a, s, w, 10); strings.Contains(got, "%") || !strings.Contains(got, "長長") {
			t.Errorf("幅 %d の長い状態 = %q", w, got)
		}
	}

	// 1画面に収まるページと、ページがないとき
	b, bs, _ := newStartApp(t, 80, 200)
	if got := bar(b, bs, 80, 200); strings.Contains(got, "%") {
		t.Errorf("収まるページ = %q", got)
	}
	c, cs := newTestApp(t, 80, 24)
	if got := bar(c, cs, 80, 24); strings.Contains(got, "%") {
		t.Errorf("ページなし = %q", got)
	}
}
