package app

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/testenv"
)

func TestSource(t *testing.T) {
	body := "<!DOCTYPE html>\r\n<html>\n\t<main>" + numbered(40, 2) + "\n<b>Last</b>\n</html>"
	a, s := newFindApp(t, 60, 12, body)
	for range 20 {
		pressRune(a, 'j')
	}
	scroll, page, res := a.scroll, a.page, a.res
	command(a, "source")
	a.draw()
	if a.mode != modeEditor || a.statusErr {
		t.Fatalf("mode = %v, status = %q", a.mode, a.status)
	}
	if got := rowText(s, 0, 60); !strings.HasPrefix(got, "ソース: https://h.test/") || !strings.Contains(got, " 1/5") {
		t.Errorf("上部バー = %q", got)
	}
	for y, want := range []string{"<!DOCTYPE html>", "<html>", "    <main><main><p>これは"} { // タグ・改行・タブを保つ
		if got := rowText(s, y+1, 60); !strings.HasPrefix(got, want) {
			t.Errorf("%d 行目 = %q, want %q", y+1, got, want)
		}
	}
	if got := rowText(s, 11, 60); !strings.HasPrefix(got, "[Esc]閉じる [/]検索") || strings.Contains(got, "確定") {
		t.Errorf("下部バー = %q", got)
	}
	// 画面の幅を変えても、閉じると元の場所に戻る
	s.SetSize(40, 12)
	a.resize()
	a.draw()
	s.SetSize(60, 12)
	a.resize()
	pressRune(a, 'G')
	pressRune(a, 'q')
	if a.mode != modeView || a.scroll != scroll || a.res != res || len(a.input) != 0 || a.page.Lines[a.scroll].Text != page.Lines[scroll].Text {
		t.Errorf("mode = %v, scroll = %d, want %d", a.mode, a.scroll, scroll)
	}
	for _, key := range []tcell.Key{tcell.KeyEscape, tcell.KeyCtrlQ} {
		command(a, "source")
		pressKey(a, key)
		if (a.mode != modeView || a.scroll != scroll) && !a.quit {
			t.Errorf("%v: mode = %v, scroll = %d", key, a.mode, a.scroll)
		}
	}
	if !a.quit {
		t.Error("Ctrl+Q で終了しない")
	}
}

// どのキーでも、貼り付けても、文章は変わらず、フォームの欄にも入らない。
func TestSourceReadOnly(t *testing.T) {
	a, _ := newFindApp(t, 60, 12, "<form><textarea name=t>x</textarea></form>\n<p>abc")
	for _, vim := range []bool{false, true} {
		a.vimEditor = vim
		for key := tcell.Key(0); key < 300; key++ {
			if key == tcell.KeyCtrlQ {
				continue
			}
			command(a, "source")
			want := string(a.input)
			pressRune(a, 'l')
			pressKey(a, key)
			if a.mode == modeEditor && string(a.input) != want {
				t.Fatalf("キー %v で変わった: %q", key, string(a.input))
			}
			a.leaveInput()
		}
		for r := rune(' '); r < 127; r++ {
			command(a, "source")
			want := string(a.input)
			pressRune(a, r)
			pressRune(a, r)
			if a.mode == modeEditor && string(a.input) != want {
				t.Fatalf("%q で変わった: %q", r, string(a.input))
			}
			a.leaveInput()
		}
		command(a, "source")
		want := string(a.input)
		for _, c := range []string{"w", "x", "wq", "d"} {
			typeKeys(a, ":"+c)
			if a.mode != modeEditor || !a.statusErr {
				t.Errorf(":%s: mode = %v, status = %q", c, a.mode, a.status)
			}
		}
		a.pasteEditor([]rune("qdd\nnew"))
		if a.mode != modeEditor || string(a.input) != want || a.vimEditor != vim || len(a.formValues) != 0 {
			t.Errorf("mode = %v, input = %q, 欄 = %v", a.mode, string(a.input), a.formValues)
		}
		a.leaveInput()
	}
}

func TestSourceSearch(t *testing.T) {
	a, s := newFindApp(t, 40, 8, "<title>t</title>\n"+strings.Repeat("<p>x</p>\n", 30)+"<P CLASS=a>\n"+strings.Repeat("<p>y</p>\n", 30)+"<p class=b>")
	command(a, "source")
	at := func(line int, status string) {
		t.Helper()
		a.draw()
		if got := 1 + strings.Count(string(a.input[:a.cursor]), "\n"); got != line || a.status != status {
			t.Errorf("行 = %d, status = %q, want %d, %q", got, a.status, line, status)
		}
	}
	typeKeys(a, "/class")
	at(32, "検索 1/2（n 次 / N 前）")
	_, y, visible := s.GetCursor()
	if _, _, style, _ := s.GetContent(3, y); !visible || style != a.theme.currentMatch {
		t.Errorf("今の候補が強調されていない: y = %d, style = %v", y, style)
	}
	pressRune(a, 'n')
	at(63, "検索 2/2（n 次 / N 前）")
	pressRune(a, 'n')
	at(32, "検索 1/2（n 次 / N 前）")
	pressRune(a, 'N')
	at(63, "検索 2/2（n 次 / N 前）")
	typeKeys(a, "/none")
	at(63, "見つかりません")
	typeKeys(a, ":3")
	at(3, "")
	typeKeys(a, ":9999")
	at(63, "")
	pressRune(a, '/')
	pressRune(a, 'q') // 検索の入力中は、閉じずに語句に入る
	if pressKey(a, tcell.KeyEscape); a.mode != modeEditor || a.editor.vim.mode == vimCommand {
		t.Errorf("mode = %v, 入力 = %v", a.mode, a.editor.vim.mode)
	}
	typeKeys(a, ":q")
	if a.mode != modeView {
		t.Errorf("mode = %v", a.mode)
	}
}

func TestSourceScroll(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 100; i++ {
		fmt.Fprintf(&b, "<p>%03d</p>\n", i)
	}
	a, s := newFindApp(t, 40, 12, b.String())
	command(a, "source")
	top := func(want string) {
		t.Helper()
		a.draw()
		if got := strings.TrimSpace(rowText(s, 1, 40)); got != want {
			t.Errorf("先頭の行 = %q, want %q", got, want)
		}
	}
	pressRune(a, ' ')
	top("<p>011</p>")
	pressKey(a, tcell.KeyPgDn)
	top("<p>021</p>")
	pressKey(a, tcell.KeyPgUp)
	top("<p>011</p>")
	mouse(a, 1, 3, tcell.WheelDown)
	top("<p>014</p>")
	pressRune(a, 'j') // ホイールで動かした場所から続く
	top("<p>014</p>")
	mouse(a, 1, 3, tcell.WheelUp)
	top("<p>011</p>")
	pressRune(a, 'g')
	top("<p>001</p>")
	a.draw()
	mouse(a, 1, 11, tcell.Button1) // [Esc]閉じる
	if a.mode != modeView {
		t.Errorf("mode = %v", a.mode)
	}
}

func TestSourceUnavailable(t *testing.T) {
	a, _, _ := newConfirmApp(t, 60, 12, func(*http.Request) *http.Response {
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/plain"}}, Body: io.NopCloser(strings.NewReader("<p>text"))}
	})
	a.open("https://h.test/")
	if command(a, "source"); a.mode != modeView || !a.statusErr {
		t.Errorf("テキスト: mode = %v, status = %q", a.mode, a.status)
	}
	a.res = htmlResult("https://user:secret@h.test/", "<p>x")
	if command(a, "source"); strings.Contains(a.editLabel, "secret") || a.mode != modeEditor {
		t.Errorf("mode = %v, title = %q", a.mode, a.editLabel)
	}
}

// 上限の大きさのソースでも、キーを押すたびに全体を折り返し直さない。
func TestSourceLarge(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	a, _ := newTestApp(t, 80, 24)
	for name, line := range map[string]string{"1行だけ": "<b>a</b>", "短い行": "<b>\n"} {
		a.res = htmlResult("https://h.test/", strings.Repeat(line, DefaultMaxBodySize/len(line)))
		start := time.Now()
		command(a, "source")
		for range 100 {
			pressRune(a, 'j')
			pressRune(a, ' ')
			a.draw()
		}
		if d := time.Since(start); d > 3*time.Second {
			t.Errorf("%s: %v かかった", name, d)
		} else {
			t.Logf("%s: %v", name, d)
		}
		a.leaveInput()
	}
}

// JSON とフィードでは、整形した表示ではなく、受け取ったままの内容を出す。
func TestSourceOfJSONAndFeed(t *testing.T) {
	for ct, src := range map[string]string{
		"application/json":    `{"a":"\u65e5"}`,
		"application/rss+xml": "<rss><channel><title>t</title></channel></rss>",
		"text/xml":            "<config/>",
	} {
		a, _ := newTestApp(t, 80, 10)
		a.res = &Result{FinalURL: "https://h.test/", ContentType: ct, StatusCode: 200, Body: []byte(src)}
		a.rerender()
		if command(a, "source"); a.mode != modeEditor || !a.editor.readOnly || string(a.input) != src {
			t.Errorf("%s: mode = %v, 内容 = %q, status = %q", ct, a.mode, string(a.input), a.status)
		}
	}
}
