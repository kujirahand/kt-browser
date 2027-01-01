package core

import (
	"strings"
	"testing"
)

func TestHorizontalRule(t *testing.T) {
	_, ch, _ := tableLines()
	line := func(n int) string { return strings.Repeat(ch, n) }
	for _, tt := range []struct {
		name, src string
		width     int
		want      string
	}{
		{"段落の間", "<p>a</p><hr><p>b</p>", 20, "a\n\n" + line(20) + "\n\nb"},
		{"文字の間", "a<hr/>b", 20, "a\n" + line(20) + "\nb"},
		{"箇条書き", "<ul><li>a<hr>b</li><li><hr>c</li></ul>", 20, "- a\n  " + line(18) + "\n  b\n  " + line(18) + "\n- c"},
		{"狭い画面", "<ul><li>a<hr></li></ul>", 2, "a\n" + line(2)},
		{"幅なし", "a<hr>b", 0, "a\n" + line(maxRuleWidth) + "\nb"},
		{"pre の中", "<pre>a<hr>b</pre>", 20, "ab"},
		{"表の中", "<table><tr><th>x</th><td>a<hr>b</td></tr></table>", 20, "x" + columnSeparator() + "a b"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			page, err := Render(strings.NewReader(tt.src), nil, false, tt.width)
			if err != nil {
				t.Fatal(err)
			}
			simple, err := renderTokensFallback(strings.NewReader(tt.src), false, tt.width, maxRenderWork)
			if err != nil {
				t.Fatal(err)
			}
			for name, p := range map[string]*Page{"通常": page, "簡易": simple} {
				var got []string
				for _, l := range p.Lines {
					got = append(got, l.Text)
				}
				if s := strings.Join(got, "\n"); s != tt.want {
					t.Errorf("%s: %q, want %q", name, s, tt.want)
				}
			}
		})
	}
}

// 罫線で、リンク番号と本文が分かれたり、見出しの行や本文の文字数が増えたりしない
func TestHorizontalRuleKeepsPage(t *testing.T) {
	page := mustRenderRule(t, `<a href="https://h.test/"><hr>link</a><h2>a<hr>b</h2>`, 20)
	if len(page.Links) != 1 || page.Lines[0].Text != "01link" {
		t.Errorf("リンク = %v, 1行目 = %q", page.Links, page.Lines[0].Text)
	}
	rules := 0
	for i, l := range page.Lines {
		if strings.Contains(l.Text, strings.Repeat("─", 3)) || strings.Contains(l.Text, "---") {
			rules++
			if l.Heading != 0 || page.Chars[i] != 0 {
				t.Errorf("罫線の行 = %+v, 文字数 = %d", l, page.Chars[i])
			}
		}
	}
	if rules != 1 {
		t.Errorf("罫線 = %d 本", rules)
	}
}

// 大量の <hr> でも、表示幅の合計の上限を守る
func TestHorizontalRuleLimit(t *testing.T) {
	src := strings.Repeat("<hr>", MaxLines)
	total := 0
	for _, l := range mustRenderRule(t, src, 300).Lines {
		total += DisplayWidth(l.Text)
	}
	if total == 0 || total > MaxCells {
		t.Errorf("表示幅の合計 = %d", total)
	}
}

func mustRenderRule(t *testing.T, src string, width int) *Page {
	t.Helper()
	page, err := Render(strings.NewReader(src), nil, false, width)
	if err != nil {
		t.Fatal(err)
	}
	return page
}
