package app

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
)

func pressTab(a *App, back bool) {
	key := tcell.KeyTab
	if back {
		key = tcell.KeyBacktab
	}
	a.handleKey(tcell.NewEventKey(key, 0, tcell.ModNone))
}

// typeCommand は Enter を押さずにコマンドを入力する。
func typeCommand(a *App, text string) {
	a.leaveInput()
	a.enterCommandMode()
	for _, r := range text {
		a.handleKey(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
	}
}

func TestCompleteCommand(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want []string // Tab を押すごとの入力
	}{
		{"his", []string{"history", "history"}},
		{":his", []string{":history"}},
		{"op", []string{"open "}},
		{"o", []string{"open "}},
		{"fil", []string{"fill F"}},
		{"ur", []string{"url "}},
		{"qu", []string{"quit"}},
		{"clear", []string{"clear-", "clear-history", "clear-cache", "clear-history"}},
		{"bo", []string{"bookmark", "bookmarks", "bookmark", "bookmarks"}},
		{"the", []string{"theme", "theme-list", "theme ", "theme-list"}},
		{"theme ", []string{"theme default", "theme light"}},
		{"theme se", []string{"theme sepia", "theme sepia"}},
		{"image o", []string{"image on", "image off", "image on"}},
		{"12", []string{"12"}},
		{"F1", []string{"F1"}},
		{"open exa", []string{"open exa"}},
		{"history his", []string{"history his"}},
	} {
		a, _ := newTestApp(t, 80, 24)
		typeCommand(a, tc.in)
		for i, want := range tc.want {
			pressTab(a, false)
			if string(a.input) != want || a.cursor != len(a.input) || a.mode != modeCommand || a.statusErr {
				t.Errorf("%q の %d 回目 = %q（status %q）, want %q", tc.in, i+1, string(a.input), a.status, want)
				break
			}
		}
	}
	for _, in := range []string{"xyz", "theme x", "xyz 1"} {
		a, _ := newTestApp(t, 80, 24)
		typeCommand(a, in)
		pressTab(a, false)
		if string(a.input) != in || !a.statusErr {
			t.Errorf("%q = %q, status = %q", in, string(a.input), a.status)
		}
	}
}

// 表にあるコマンドは、どれも解析でき、補完した入力からも同じコマンドになる。
func TestCommandTableIsValid(t *testing.T) {
	for _, c := range commandTable() {
		for _, usage := range strings.Split(c.usage, ", ") {
			if _, err := core.ParseCommand(strings.Replace(usage, "URL", "example.com", 1)); err != nil {
				t.Errorf("%s: %v", usage, err)
			}
		}
		for _, name := range c.names {
			if _, err := core.ParseCommand(name); (err != nil) != (c.prefix != "") {
				t.Errorf("%s: prefix = %q, err = %v", name, c.prefix, err)
			}
		}
		for _, v := range c.values {
			if _, err := core.ParseCommand(c.names[0] + " " + v); err != nil {
				t.Errorf("%s %s: %v", c.names[0], v, err)
			}
		}
	}
}

func TestCommandList(t *testing.T) {
	a, s := newTestApp(t, 80, 24)
	list := func() string {
		a.draw()
		_, _, bottom := a.layout()
		var rows []string
		for y := bottom; y < 22; y++ {
			rows = append(rows, strings.TrimRight(rowText(s, y, 80), " "))
		}
		return strings.Join(rows, "\n")
	}
	typeCommand(a, "")
	if got := list(); strings.Count(got, "\n") != maxCandidateRows || !strings.Contains(got, ":help") || !strings.Contains(got, "1-8/28") {
		t.Errorf("一覧 =\n%s", got)
	}
	pressTab(a, true) // 逆順なので、最後のコマンドが見えるところまで送る
	if got := list(); string(a.input) != "q" || !strings.Contains(got, ":q, :quit") || !strings.Contains(got, "21-28/28") {
		t.Errorf("input = %q, 一覧 =\n%s", string(a.input), got)
	}
	if _, _, style, _ := s.GetContent(1, 21); style != a.theme.selection {
		t.Errorf("選んだ候補のスタイル = %v", style)
	}
	typeCommand(a, "h")
	if got := list(); strings.Count(got, "\n") != 2 || !strings.Contains(got, ":history") || !strings.Contains(got, "閲覧履歴の一覧") {
		t.Errorf("絞り込んだ一覧 =\n%s", got)
	}
	typeCommand(a, "fill F1 secret")
	if got := list(); strings.Count(got, "\n") != 1 || !strings.Contains(got, ":fill F1 python") {
		t.Errorf("引数の入力中の一覧 =\n%s", got)
	}
	a.handleMouse(tcell.NewEventMouse(3, 21, tcell.Button1, 0)) // 書いた引数を捨てない
	if string(a.input) != "fill F1 secret" {
		t.Errorf("input = %q", string(a.input))
	}
	typeCommand(a, "zzz")
	if got := list(); !strings.Contains(got, "一致する候補はありません") {
		t.Errorf("一覧 =\n%s", got)
	}
	for h := 4; h <= 30; h++ { // どの高さでも、上部バーと入力欄に重ならない
		for _, w := range []int{4, 20, 80} {
			s.SetSize(w, h)
			typeCommand(a, "")
			a.draw()
			if _, top, bottom := a.layout(); bottom < top || h > 8 && bottom-top < 2 {
				t.Errorf("%dx%d: 本文 = %d〜%d", w, h, top, bottom)
			}
			if !strings.HasPrefix(rowText(s, h-2, w), ":") {
				t.Errorf("%dx%d: 入力欄 = %q", w, h, rowText(s, h-2, w))
			}
		}
	}
}

// Tab は補完だけに使い、画像は切り替えない。
func TestImageCommand(t *testing.T) {
	a, _ := newTestApp(t, 80, 24)
	command(a, "image off")
	if !a.statusErr {
		t.Errorf("画像に対応していない端末: status = %q", a.status)
	}
	a.gfx = &graphics{}
	for _, tc := range []struct {
		cmd string
		off bool
	}{{"image off", true}, {"image off", true}, {"image on", false}, {"image on", false}} {
		command(a, tc.cmd)
		if a.noImages != tc.off || a.statusErr {
			t.Errorf("%s: noImages = %v, status = %q", tc.cmd, a.noImages, a.status)
		}
	}
	for _, m := range []mode{modeView, modeURL, modeCommand} {
		a.leaveInput()
		if m != modeView {
			a.enterInput(m)
		}
		pressTab(a, false)
		if a.noImages || a.mode != m {
			t.Errorf("Tab: noImages = %v, mode = %v", a.noImages, a.mode)
		}
	}
}

// 引数を補っている間に候補の行をクリックしても、引数を捨てて実行しない（PR #116 の指摘）。
func TestClickKeepsCompletedArgument(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		tabs     int
	}{{"theme ", "theme default", 1}, {"theme se", "theme sepia", 1}, {"image o", "image off", 2}} {
		a, _ := newTestApp(t, 80, 24)
		typeCommand(a, tc.in)
		for range tc.tabs {
			pressTab(a, false)
		}
		a.draw()
		a.handleMouse(tcell.NewEventMouse(3, 21, tcell.Button1, 0))
		if a.mode != modeCommand || string(a.input) != tc.want || a.themeName != "default" {
			t.Errorf("%q: mode = %v, input = %q, テーマ = %q", tc.in, a.mode, string(a.input), a.themeName)
		}
	}

	// コマンドの名前を選んでいる間は、"fill F" のように空白を含んでいても、クリックしたものを選べる
	a, s := newTestApp(t, 80, 24)
	typeCommand(a, "fi")
	pressTab(a, false)
	pressTab(a, false)
	if string(a.input) != "fill F" {
		t.Fatalf("input = %q", string(a.input))
	}
	a.draw()
	if !strings.HasPrefix(rowText(s, 20, 80), " :find") {
		t.Fatalf("候補 = %q", rowText(s, 20, 80))
	}
	a.handleMouse(tcell.NewEventMouse(3, 20, tcell.Button1, 0))
	if string(a.input) != "find " {
		t.Errorf("input = %q", string(a.input))
	}
}

// 補完でも、入力の文字数の上限を超えない（PR #116 の指摘）。
func TestCompleteKeepsInputLimit(t *testing.T) {
	for _, tc := range []struct {
		word, want string
		pad        int
	}{
		{"his", "his", maxInputRunes - 3},
		{"his", "history", maxInputRunes - 7},
		{"his", "his", maxInputRunes - 6},
		{"theme se", "theme se", maxInputRunes - 8},
		{"clear-", "clear-", maxInputRunes - 6}, // 順に選ぶとき
	} {
		a, _ := newTestApp(t, 80, 24)
		a.enterCommandMode()
		pad := strings.Repeat(" ", tc.pad)
		a.insertInput([]rune(pad + tc.word))
		pressTab(a, false)
		if got := string(a.input); got != pad+tc.want || a.cursor != len(a.input) || a.inputTruncated {
			t.Errorf("%q（空白 %d）: %d 文字, 末尾 %q", tc.word, tc.pad, len(a.input), strings.TrimLeft(got, " "))
		}
		if a.statusErr != (tc.word == tc.want) {
			t.Errorf("%q（空白 %d）: status = %q", tc.word, tc.pad, a.status)
		}
	}
}

// 上限を超える候補は飛ばし、収まる候補を選べるようにする（PR #116 の指摘）。
func TestCompleteSkipsTooLongCandidates(t *testing.T) {
	for _, tc := range []struct {
		pad  int
		in   string
		want []string // Tab を押すごとの入力
	}{
		{4085, "clear-", []string{"clear-cache", "clear-cache"}},              // clear-history は4,098文字になる
		{4088, "b", []string{"back", "bookmark", "browser", "back"}},          // bookmarks は4,097文字
		{4085, "theme ", []string{"theme light", "theme dark", "theme soft"}}, // default は4,098文字
	} {
		a, _ := newTestApp(t, 80, 24)
		a.enterCommandMode()
		a.insertInput([]rune(strings.Repeat(" ", tc.pad) + tc.in))
		for i, want := range tc.want {
			pressTab(a, false)
			if got := strings.TrimLeft(string(a.input), " "); got != want || a.statusErr || len(a.input) > maxInputRunes {
				t.Errorf("%q の %d 回目 = %q（%d 文字, status %q）, want %q", tc.in, i+1, got, len(a.input), a.status, want)
			}
		}
	}
}
