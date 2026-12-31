package app

import (
	"net/url"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
)

// 見出しの行はレベルごとの背景色を右端まで付け、番号は見分けられるようにする。
func TestDrawHeading(t *testing.T) {
	base, err := url.Parse("https://example.com/")
	if err != nil {
		t.Fatal(err)
	}
	src := `<h1>a</h1><h2>ab<a href="/x">cd</a></h2><h3>日本語日本語日本</h3><p># e</p><form><h2><input name=q></h2></form>`
	page, err := core.Render(strings.NewReader(src), base, false, 19)
	if err != nil {
		t.Fatal(err)
	}
	const width = 19
	a, s := newTestApp(t, width, len(page.Lines)+1)
	styles := map[string][]tcell.Style{}
	for y, line := range page.Lines {
		a.drawLine(y, width, line)
		var row []tcell.Style
		for x := 0; x < width; {
			_, _, style, w := s.GetContent(x, y)
			for range max(w, 1) {
				row = append(row, style)
			}
			x += max(w, 1)
		}
		styles[line.Text] = row
	}
	check := func(text string, from, to int, want tcell.Style) {
		t.Helper()
		row, ok := styles[text]
		if !ok {
			t.Fatalf("行 %q がない: %q", text, pageTexts(page))
		}
		for x := from; x < to; x++ {
			if row[x] != want {
				t.Errorf("%q の %d 桁 = %v, want %v", text, x, row[x], want)
			}
		}
	}
	h2 := headingStyle(2)
	check("# a", 0, width, headingStyle(1))
	check("## ab01cd", 0, 5, h2)
	check("## ab01cd", 5, 7, styleLinkLabel)
	check("## ab01cd", 7, 9, h2.Foreground(tcell.PaletteColor(159)).Underline(true))
	check("## ab01cd", 9, width, h2)
	check("### 日本語日本語日", 0, width, headingStyle(3)) // 全角文字が入らずに余った右端の1桁も塗る
	check("    本", 0, width, headingStyle(3))       // 折り返した行
	check("# e", 0, width, styleText)               // 本文の "#" は見出しにしない
	for text := range styles {
		if strings.HasPrefix(text, "## [F1]") {
			check(text, 3, 7, styleFieldLabel.Reverse(true))
			return
		}
	}
	t.Errorf("見出しの中の欄がない: %q", pageTexts(page))
}
