package core

import (
	"reflect"
	"strings"
	"testing"
)

// 見出しの行だけにレベルが付き、通常の描画と簡易描画で一致すること。
func TestHeadingLevel(t *testing.T) {
	tests := []struct {
		name, src string
		width     int
		want      []int // 行ごとのレベル
	}{
		{"レベル", `<h1>a</h1><h2>b</h2><h3>c</h3><h4>d</h4><h5>e</h5><h6>f</h6><p>g</p>`, 80, []int{1, 0, 2, 0, 3, 0, 4, 0, 5, 0, 6, 0, 0}},
		{"折り返し", `<p>x</p><h1>aaaa bbbb cccc</h1><p>y</p>`, 6, []int{0, 0, 1, 1, 1, 0, 0}},
		{"見出しに見える本文", `<p># a</p><pre># b</pre>`, 80, []int{0, 0, 0}},
		{"見出しの前後の文字", `x<h2>a</h2>y`, 80, []int{0, 0, 2, 0, 0}},
		{"リストの中の見出し", `<ul><li><h3>a</h3>b</li><li>c</li></ul>`, 80, []int{3, 0, 0}},
		{"見出しの中のリスト", `<h2>a<ul><li>b</li></ul>c</h2><p>d</p>`, 80, []int{2, 0, 2, 0, 2, 0, 0}},
		{"見出しの中のpre", "<h2><pre>a\nb</pre></h2><p>c</p>", 80, []int{2, 2, 0, 0}},
		{"見出しの中の表", `<h2><table><tr><td>a</td></tr></table></h2><p>b</p>`, 80, []int{2, 0, 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page, err := Render(strings.NewReader(tt.src), nil, false, tt.width)
			if err != nil {
				t.Fatal(err)
			}
			fallback, err := Render(strings.NewReader(tt.src+tooDeep), nil, false, tt.width)
			if err != nil {
				t.Fatal(err)
			}
			if !fallback.Simplified {
				t.Fatal("簡易描画になっていない")
			}
			for name, p := range map[string]*Page{"通常": page, "簡易": fallback} {
				var got []int
				for _, line := range p.Lines {
					got = append(got, line.Heading)
				}
				if !reflect.DeepEqual(got, tt.want) {
					t.Errorf("%s: レベル = %v, want %v（%q）", name, got, tt.want, lineTexts(p))
				}
			}
		})
	}
}
