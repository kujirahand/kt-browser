package app

import (
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
)

// newReadingApp は、path の閲覧履歴を使う、幅 w の画面を作る。body は取得するたびに読む。
func newReadingApp(t *testing.T, w int, path string, contentType string) *App {
	t.Helper()
	a, _, _ := newConfirmApp(t, w, 12, func(r *http.Request) *http.Response {
		var b strings.Builder
		if contentType != "text/plain" {
			b.WriteString("<title>T</title><nav>menu<br>menu</nav><main>")
		}
		for i := range 60 {
			line := "段落" + strconv.Itoa(i) + " " + strings.Repeat("abc ", 12)
			if contentType != "text/plain" {
				line = "<p id=p" + strconv.Itoa(i) + ">" + line
			}
			b.WriteString(line + "\n")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {contentType}}, Body: io.NopCloser(strings.NewReader(b.String()))}
	})
	a.visits.path = path
	return a
}

// topText は画面の先頭の行の文字を返す。
func topText(a *App) string {
	line, _, _ := a.rowAt(a.scroll)
	return a.page.Lines[line].Text
}

// scrollToText は word で始まる行を画面の先頭にする。
func scrollToText(t *testing.T, a *App, word string) {
	t.Helper()
	for i, l := range a.page.Lines {
		if strings.HasPrefix(l.Text, word) {
			a.scroll = a.rowOfLine(i)
			return
		}
	}
	t.Fatalf("%q の行がない", word)
}

func TestReadingPosition(t *testing.T) {
	for _, contentType := range []string{"text/html", "text/plain"} {
		t.Run(contentType, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "history.jsonl")
			a := newReadingApp(t, 80, path, contentType)
			a.open("https://h.test/a")
			scrollToText(t, a, "段落30 ")
			a.open("https://h.test/b") // 離れるときに保存する
			// ページを移らずに終了しても保存する。見つからないページ内の場所を指定すると、移動せずに終了できる
			a.open("https://h.test/q")
			scrollToText(t, a, "段落7 ")
			if got := readFile(t, path); strings.Count(got, `"position"`) != 1 {
				t.Fatalf("終了の前のファイル = %q", got)
			}
			a.screen.(tcell.SimulationScreen).InjectKey(tcell.KeyCtrlQ, 0, tcell.ModCtrl)
			a.run(core.Target{URL: "https://h.test/q#none"})

			// 再起動して、幅の違う画面で開き直す
			b := newReadingApp(t, 33, path, contentType)
			for _, c := range [][2]string{{"https://h.test/a", "段落30 "}, {"https://h.test/q", "段落7 "}} {
				url, want := c[0], c[1]
				b.open(url)
				if !strings.HasPrefix(topText(b), want) || b.statusErr || !strings.Contains(b.status, "続きから表示") {
					t.Errorf("%s: 先頭 = %q, status = %q", url, topText(b), b.status)
				}
			}
			// 先頭まで戻して離れたら、先頭から開く
			pressRune(b, 'g')
			b.open("https://h.test/c")
			b.open("https://h.test/q")
			if b.scroll != 0 || b.status != "" {
				t.Errorf("scroll = %d, status = %q", b.scroll, b.status)
			}
		})
	}
}

func TestReadingPositionAnchorAndView(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	a := newReadingApp(t, 80, path, "text/html")
	a.open("https://h.test/a")
	a.toggle() // ページ全体の表示で読んでいた
	scrollToText(t, a, "段落30 ")
	a.open("https://h.test/b")

	for _, target := range []string{"https://h.test/a#p5", "https://h.test/a#none", "https://h.test/a#"} {
		b := newReadingApp(t, 80, path, "text/html")
		b.open(target)
		if got := topText(b); strings.HasPrefix(got, "段落30 ") || target == "https://h.test/a#p5" && !strings.HasPrefix(got, "段落5 ") {
			t.Errorf("%s: 先頭 = %q", target, got)
		}
	}
	// "#..." で開いて読み進めた位置も残る
	c := newReadingApp(t, 80, path, "text/html")
	c.open("https://h.test/a#p5")
	scrollToText(t, c, "段落40 ")
	c.open("https://h.test/b")
	c.contentOnly = true
	c.defaultCursorMode = true
	c.open("https://h.test/a")
	if !strings.HasPrefix(topText(c), "段落40 ") || !strings.Contains(c.status, "続きから表示") {
		t.Errorf("先頭 = %q, status = %q", topText(c), c.status)
	}
	if line, _, _ := c.rowAt(c.scroll); c.sel == nil || c.sel.cursor.Line < line {
		t.Errorf("カーソル = %+v, 画面の先頭 = %d", c.sel, line)
	}
}

// 記録しないページや、消去した後の履歴には、位置を保存しない
func TestReadingPositionFollowsHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	a := newReadingApp(t, 80, path, "text/html")
	a.open("https://h.test/a?token=x")
	scrollToText(t, a, "段落30 ")
	a.open("https://h.test/a")
	if got := readFile(t, path); strings.Contains(got, "token") || strings.Contains(got, "position") {
		t.Errorf("ファイル = %q", got)
	}
	scrollToText(t, a, "段落30 ")
	command(a, "clear-history")
	a.open("https://h.test/b")
	if got := readFile(t, path); strings.Contains(got, "https://h.test/a\"") {
		t.Errorf("ファイル = %q", got)
	}
	a.open("https://h.test/a")
	if a.scroll != 0 {
		t.Errorf("scroll = %d", a.scroll)
	}

	// 書き換えられた大きな値
	writeFile(t, path, `{"time":"2027-01-01T00:00:00Z","url":"https://h.test/a","title":"","position":{"line":1000000000,"chars":1000000000,"width":1}}`+"\n")
	a.open("https://h.test/a")
	a.draw()
	if a.scroll < 0 || a.scroll >= a.rowCount() {
		t.Errorf("scroll = %d", a.scroll)
	}

	// ファイルに残さない設定では、起動中だけ覚える
	b := newReadingApp(t, 80, "", "text/html")
	b.open("https://h.test/a")
	scrollToText(t, b, "段落30 ")
	b.open("https://h.test/b")
	b.open("https://h.test/a")
	if !strings.HasPrefix(topText(b), "段落30 ") {
		t.Errorf("先頭 = %q", topText(b))
	}
	b.handleKey(tcell.NewEventKey(tcell.KeyCtrlR, 0, tcell.ModNone)) // 再読込は今の位置に関係しない
	if b.statusErr {
		t.Errorf("status = %q", b.status)
	}
}
