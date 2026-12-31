package core

import "testing"

func TestSelectedText(t *testing.T) {
	const link = `<a href="https://h.test/x">docs</a>`
	for _, c := range []struct {
		name, src string
		width     int
		from, to  TextPos
		want      string
	}{
		{"1文字", "<p>abc", 80, TextPos{0, 1}, TextPos{0, 1}, "b"},
		{"行の途中から次の段落の途中まで", "<p>abc</p><p>def", 80, TextPos{0, 1}, TextPos{2, 1}, "bc\n\nde"},
		{"全角", "<p>あいう", 80, TextPos{0, 2}, TextPos{0, 4}, "いう"},
		{"折り返しはつなげる", "<p>あいうえお", 4, TextPos{0, 2}, TextPos{2, LineEnd}, "いうえお"},
		{"折り返しで省いた空白を戻す", "<p>hello big world", 6, TextPos{0, 0}, TextPos{2, LineEnd}, "hello big world"},
		{"<br> は改行", "<p>a<br>b", 80, TextPos{0, 0}, TextPos{1, LineEnd}, "a\nb"},
		{"箇条書きの続きの字下げを除く", "<ul><li>あいうえお</ul>", 6, TextPos{0, 0}, TextPos{2, LineEnd}, "- あいうえお"},
		{"リンク番号を除く", "<p>the " + link + " now", 80, TextPos{0, 0}, TextPos{0, LineEnd}, "the docs now"},
		{"番号の途中から", "<p>" + link, 80, TextPos{0, 1}, TextPos{0, 3}, "do"},
		{"番号だけ", "<p>" + link, 80, TextPos{0, 0}, TextPos{0, 1}, ""},
		{"結合文字は前の文字と一緒", "<p>か\u3099き", 80, TextPos{0, 0}, TextPos{0, 0}, "か\u3099"},
		{"結合文字を残さない", "<p>か\u3099き", 80, TextPos{0, 2}, TextPos{0, 2}, "き"},
		{"範囲外の行", "<p>a", 80, TextPos{0, 0}, TextPos{9, 0}, "a"},
	} {
		if got := SelectedText(findPage(t, c.src, c.width).Lines, c.from, c.to); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// 貼り付けた先で動く命令を仕込めない
	if got := SelectedText([]Line{{Text: "a\x1b[31m\r\nb\x07\u0085c"}}, TextPos{}, TextPos{0, LineEnd}); got != "a[31mbc" {
		t.Errorf("制御文字: %q", got)
	}
}

func TestCellAt(t *testing.T) {
	for _, c := range []struct{ col, start, width int }{{0, 0, 1}, {1, 1, 2}, {2, 1, 2}, {3, 3, 1}, {99, 3, 1}} {
		if start, width := CellAt("aあ\u3099b", c.col); start != c.start || width != c.width {
			t.Errorf("%d: %d, %d", c.col, start, width)
		}
	}
	if start, width := CellAt("", 5); start != 0 || width != 0 {
		t.Errorf("空行: %d, %d", start, width)
	}
}
