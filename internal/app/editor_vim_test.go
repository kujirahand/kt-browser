package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/testenv"
)

// openVim は、value の入った textarea を Vim 風の編集画面で開く。
func openVim(t *testing.T, value string) (*App, tcell.SimulationScreen, *[]string) {
	t.Helper()
	a, s, sent := newFormApp(t, "<form method=post><textarea name=q>\n"+value+"</textarea></form>", nil)
	a.vimEditor = true
	command(a, "F1")
	if a.mode != modeEditor || string(a.input) != value {
		t.Fatalf("mode = %v, input = %q", a.mode, string(a.input))
	}
	return a, s, sent
}

// vimType は keys を打つ。制御文字は、その文字を送るキーとして扱う（\x1b は Esc、\r は Enter）。
func vimType(a *App, keys string) {
	for _, r := range keys {
		if r < ' ' {
			pressKey(a, tcell.Key(r))
		} else {
			pressRune(a, r)
		}
		a.draw()
	}
}

func TestVimKeys(t *testing.T) {
	for _, tt := range []struct{ value, keys, want string }{
		// 移動
		{"abc\nde", "lll", "ab|c\nde"},
		{"abc\nde", "$j", "abc\nd|e"},
		{"abcd\ne\nfghi", "3ljj", "abcd\ne\nfgh|i"},
		{"a\nbcd\nef", "$jj", "a\nbcd\ne|f"},
		{"  ab", "$0", "|  ab"},
		{"  ab", "$^", "  |ab"},
		{"a\nb\nc", "Gk", "a\n|b\nc"},
		{"a\nb\nc", "2G", "a\n|b\nc"},
		{"a\nb\nc", "Ggg", "|a\nb\nc"},
		{"ab cd, ef", "www", "ab cd, |ef"},
		{"ab\n\ncd", "w", "ab\n|\ncd"},
		{"ab cd", "$bb", "|ab cd"},
		{"ab cd", "ee", "ab c|d"},
		{"漢字とカナ", "ww", "漢字と|カナ"},
		{"か\u3099く", "w", "か\u3099|く"},
		// 挿入
		{"ab", "iX\x1b", "|Xab"},
		{"ab", "aX\x1b", "a|Xb"},
		{" ab", "$IX\x1b", " |Xab"},
		{"ab", "AX\x1b", "ab|X"},
		{"ab\nc", "oX\x1b", "ab\n|X\nc"},
		{"ab\nc", "jOX\x1b", "ab\n|X\nc"},
		{"", "ia\rb\x1b", "a\n|b"},
		// 編集
		{"abcd", "x", "|bcd"},
		{"abcd", "$x", "ab|c"},
		{"abcd", "9x", "|"},
		{"a\nb\nc", "dd", "|b\nc"},
		{"a\nb\nc", "Gdd", "a\n|b"},
		{"a\nb\nc", "2dd", "|c"},
		{"a\nb\nc", "dj", "|c"},
		{"a\nb", "jdj", "a\n|b"},
		{"a\nb\nc", "jdG", "|a"},
		{"a\nb\nc", "Gdgg", "|"},
		{"ab cd ef", "dw", "|cd ef"},
		{"ab cd ef", "d2w", "|ef"},
		{"a b c d e f g", "2d3w", "|g"},
		{"ab cd\n ef", "wdw", "ab| \n ef"},
		{"ab cd ef", "de", "| cd ef"},
		{"ab cd", "wD", "ab| "},
		{"ab cd", "cwX\x1b", "|X cd"},
		{"ab cd ef", "c2wX\x1b", "|X ef"},
		{"ab\ncd", "ccX\x1b", "|X\ncd"},
		{"ab cd", "wCX\x1b", "ab |X"},
		{"abc", "lrX", "a|Xc"},
		{"abcd", "3rX", "XX|Xd"},
		{"abcd", "3rXu", "|abcd"},
		{"ab\ncd", "3rX", "|ab\ncd"}, // 行の残りが足りない
		{"か\u3099く", "2rX", "X|X"},
		{"abcd", "l2r\r", "a\n|d"},
		{"a\nb", "yyp", "a\n|a\nb"},
		{"a\nb", "jyyp", "a\nb\n|b"},
		{"a\nb", "jyyP", "a\n|b\nb"},
		{"a\nb", "yy2p", "a\n|a\na\nb"},
		{"ab", "xp", "b|a"},
		{"ab cd", "ywP", "ab| ab cd"},
		{"ab\n  cd\nef", "J", "ab| cd\nef"},
		{"ab\ncd\nef", "3J", "ab cd| ef"},
		{"ab\n\ncd", "3J", "ab| cd"},
		// 元に戻す・やり直す。1回の挿入は、改行をはさんでもまとめて戻る
		{"a", "ob\rc\x1bu", "|a"},
		{"a", "ob\rc\x1bu\x12", "a\nb\n|c"},
		{"abc", "xxu", "|bc"},
		{"abc", "xx2u\x12", "|bc"},
		{"abc", "xuiX\x1b\x12", "|Xabc"},
		{"ab cd", "cwX\x1bu", "|ab cd"},
		// 行番号
		{"a\nb\n  c\nd", ":3\r", "a\nb\n  |c\nd"},
		{"a\nb", "j:1\r", "|a\nb"},
		{"a\nb", "j:0\r", "|a\nb"},
		{"a\nb", ":99\r", "a\n|b"},
		{"a\nb", ":99999999999999999999999\r", "a\n|b"},
		{"a\nb\nc", ":$\r", "a\nb\n|c"},
		{"a\nb\nc", ":2\rdd", "a\n|c"},
		// 検索
		{"ab cd ab cd", "/cd\r", "ab |cd ab cd"},
		{"ab cd ab cd", "/cd\rn", "ab cd ab |cd"},
		{"ab cd ab cd", "/cd\rnn", "ab |cd ab cd"},
		{"ab cd ab cd", "/cd\rN", "ab cd ab |cd"},
		{"x x x x x", "/x\r2n", "x x x |x x"},
		{"x x x x x", "$/x\r$3N", "x |x x x x"},
		{"ab cd ab cd", "/cd\r/\r", "ab cd ab |cd"},
		{"ab\nCD 検索", "/cd 検\r", "ab\n|CD 検索"},
		{"ab cd", "/zz\r", "|ab cd"},
		{"ab cd", "n", "|ab cd"},
		{"ab cd", "/cd\x1bx", "|b cd"},
		{"aaaa", "/aa\rn", "aa|aa"},
		// 途中でやめた命令と、対応していないキー
		{"ab", "d\x1bx", "|b"},
		{"ab", "dz", "|ab"},
		{"ab", "99999p", "|ab"},
	} {
		a, _, _ := openVim(t, tt.value)
		vimType(a, tt.keys)
		if got := string(a.input[:a.cursor]) + "|" + string(a.input[a.cursor:]); got != tt.want {
			t.Errorf("%q に %q: %q, want %q", tt.value, tt.keys, got, tt.want)
		}
	}
}

func TestVimLeave(t *testing.T) {
	for _, tt := range []struct {
		keys  string
		value string // 欄に残る値
		open  bool
	}{
		{"iX\x1b:wq\r", "X", false}, {"iX\x1b:x\r", "X", false}, {"iX\x1bZZ", "X", false}, {"iX\x13", "X", false},
		{"iX\x1b\x13", "X", false}, {"iX\x1b:q!\r", "", false}, {"iX\x1bZQ", "", false}, {"iX\x1b:w\r:q\r", "X", false},
		{"iX\x1b:w\rxZQ", "X", false}, {":q\r", "", false}, {"iX\x1b:w\r", "X", true}, {"iX\x1b:zz\r", "", true},
		{"iX\x1b:q\rn", "", true}, {"iX\x1b:q\ry", "", false}, {"iX\x1b\x1b\x1b", "", true}, {":wq\x1b", "", true},
		{"iX\x1b\x18y", "X", false},
	} {
		a, _, sent := openVim(t, "")
		vimType(a, tt.keys)
		if (a.mode == modeEditor) != tt.open || a.quit {
			t.Errorf("%q: mode = %v, quit = %v, status = %q", tt.keys, a.mode, a.quit, a.status)
		}
		if len(*sent) != 0 {
			t.Errorf("%q: 送信した", tt.keys)
		}
		a.leaveInput()
		command(a, "submit")
		if len(*sent) != 1 || !strings.HasSuffix((*sent)[0], " q="+tt.value) {
			t.Errorf("%q: sent = %q, want %q", tt.keys, *sent, tt.value)
		}
	}
}

// Esc のすぐ後に打った文字は、端末から Alt 付きで届く。
func TestVimEscapeAsAlt(t *testing.T) {
	a, _, _ := openVim(t, "")
	vimType(a, "iab")
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, 'x', tcell.ModAlt))
	if string(a.input) != "a" || a.editor.vim.mode != vimNormal {
		t.Errorf("input = %q, mode = %v", string(a.input), a.editor.vim.mode)
	}
}

func TestVimScreen(t *testing.T) {
	a, s, _ := openVim(t, "abc")
	for _, step := range []struct{ keys, want string }{
		{"", "[Ctrl+S]確定 -- ノーマル --"}, {"i", "[Ctrl+S]確定 -- 挿入 --"}, {"\x1b:wq", ":wq"}, {"\x1bv", "v には対応していません"},
	} {
		vimType(a, step.keys)
		if text := screenText(a, s); !strings.Contains(text, step.want) {
			t.Errorf("%q: screen = %q", step.keys, text)
		}
	}
	mouse(a, 40, 1, tcell.Button1) // 行末より右を押しても、最後の文字の上に止まる
	if a.cursor != 2 {
		t.Errorf("cursor = %d", a.cursor)
	}
	paste(a, "x\ny")
	if string(a.input) != "abx\nyc" {
		t.Errorf("paste: %q", string(a.input))
	}
}

func TestLoadEditor(t *testing.T) {
	a, _ := newTestApp(t, 80, 24)
	a.bookmarks.path = filepath.Join(t.TempDir(), "config.toml")
	for _, tt := range []struct {
		src  string
		want bool
	}{{"[ui]\neditor = \"vim\"\n", true}, {"[ui]\neditor = \"nano\"\n", false}, {"[ui]\neditor = \"emacs\"\n", false}} {
		if err := os.WriteFile(a.bookmarks.path, []byte(tt.src), 0o600); err != nil {
			t.Fatal(err)
		}
		a.vimEditor = false
		if a.loadEditor(); a.vimEditor != tt.want {
			t.Errorf("%q: vim = %v", tt.src, a.vimEditor)
		}
	}
}

// Ctrl+T で、書きかけの文章を保ったまま nano 風と切り替える。
func TestVimToggle(t *testing.T) {
	a, s, _ := openTestEditor(t, "ab")
	pressRune(a, 'c')
	if text := screenText(a, s); !strings.Contains(text, "[Ctrl+T]viモード") {
		t.Errorf("screen = %q", text)
	}
	vimType(a, "\x14x")
	if text := screenText(a, s); string(a.input) != "ab" || !strings.Contains(text, "[Ctrl+T]nanoモード") {
		t.Errorf("input = %q, screen = %q", string(a.input), text)
	}
	vimType(a, "u\x14x") // nano 風に戻ると、x は文字として入る
	if string(a.input) != "abxc" || a.mode != modeEditor {
		t.Errorf("input = %q, mode = %v", string(a.input), a.mode)
	}
	vimType(a, "\x14:wq\r")
	if command(a, "F1"); !a.editor.vim.on || string(a.input) != "abxc" {
		t.Errorf("次の編集に引き継がない: %q", string(a.input))
	}
	vimType(a, "ix\ry") // Enter（Ctrl+M）では切り替わらない
	if !a.editor.vim.on || string(a.input) != "x\nyabxc" {
		t.Errorf("input = %q", string(a.input))
	}
}

// 大きな回数を付けても、長い文章で固まらない。
func TestVimLargeCount(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	for _, text := range []string{strings.Repeat("a", 60000), strings.Repeat("\n", 60000), strings.Repeat("か\u3099 ", 20000), "a" + strings.Repeat("\u3099", 59999)} {
		a, _, _ := openVim(t, "")
		a.input = []rune(text)
		a.editor.search = []rune(strings.Repeat("a", maxVimCommand-1) + "b") // ほとんど一致する語句
		start := time.Now()
		for _, keys := range []string{"99999$", "99999w", "99999b", "99999e", "99999j", "99999k", "99999yy", "99999J", "u", "99999dd", "u", "n", "99999n"} {
			typeText(a, keys) // vimType は1文字ごとに描き直すので、命令より描画の時間を測ってしまう
		}
		if d := time.Since(start); d > 5*time.Second || string(a.input) != text {
			t.Errorf("%v, len = %d", d, len(a.input))
		}
	}
}

func TestVimSearchScreen(t *testing.T) {
	a, s, _ := openVim(t, strings.Repeat("あ", 100)+"\nbc\nbd")
	vimType(a, "/b")
	if text := screenText(a, s); !strings.Contains(text, "\n/b") {
		t.Errorf("screen = %q", text)
	}
	paste(a, "d\n") // 貼り付けただけでは検索しない
	if a.cursor != 0 || a.editor.vim.mode != vimCommand {
		t.Errorf("cursor = %d, mode = %v", a.cursor, a.editor.vim.mode)
	}
	paste(a, strings.Repeat("x", maxVimCommand))
	if string(a.editor.vim.command) != "bd" || !a.statusErr {
		t.Errorf("command = %q", string(a.editor.vim.command))
	}
	vimType(a, "\r") // 折り返した行は1行と数える
	if text := screenText(a, s); !strings.Contains(strings.SplitN(text, "\n", 2)[0], " 3/3") {
		t.Errorf("screen = %q", text)
	}
	vimType(a, "/zz\r")
	if !a.statusErr || a.status != "見つかりません" {
		t.Errorf("status = %q", a.status)
	}
}

// 画面の幅を超えて入力しても、末尾とカーソルが見える。
func TestVimLongCommand(t *testing.T) {
	a, s, _ := openVim(t, "")
	s.SetSize(20, 5)
	a.resize()
	vimType(a, "/"+strings.Repeat("あ", 20)+"end")
	a.draw()
	if row := rowText(s, 4, 20); !strings.HasPrefix(row, "/") || !strings.HasSuffix(strings.TrimRight(row, " "), "あend") {
		t.Errorf("row = %q", row)
	}
	if x, y, visible := s.GetCursor(); x < 17 || x > 19 || y != 4 || !visible {
		t.Errorf("cursor = %d, %d, %v", x, y, visible)
	}
	if got := string(tailFitting([]rune("aか\u3099b"), 1)); got != "b" {
		t.Errorf("tailFitting = %q", got)
	}
}
