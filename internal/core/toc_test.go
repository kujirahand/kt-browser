package core

import (
	"reflect"
	"strings"
	"testing"
)

func TestHeadings(t *testing.T) {
	type h struct {
		level int
		text  string
	}
	for _, tt := range []struct {
		name, src string
		content   bool
		width     int
		want      []h
	}{
		{"レベルと順番", `<h2>b</h2><h1 id=x>a</h1><p>x</p><h6>f</h6>`, false, 80, []h{{2, "b"}, {1, "a"}, {6, "f"}}},
		{"折り返し", `<h1>aaaa bbbb cccc</h1><h1>日本語の見出し</h1>`, false, 8, []h{{1, "aaaa bbbb cccc"}, {1, "日本語の見出し"}}},
		{"改行", `<h2>a<br>b</h2><h2>c</h2>`, false, 80, []h{{2, "a b"}, {2, "c"}}},
		{"途中の空行", `<h2>First<br><br>Second</h2><p>x</p><h2>c<hr>d</h2>`, false, 80, []h{{2, "First Second"}, {2, "c d"}}},
		{"短縮された記号", `<h6>Target</h6><h6>次の節</h6>`, false, 8, []h{{6, "Target"}, {6, "次の節"}}},
		{"さらに狭い幅", `<h6>Target</h6><h1># a</h1>`, false, 4, []h{{6, "Target"}, {1, "# a"}}},
		{"見出しの中のpre", "<h2><pre>## a\nb</pre></h2>", false, 80, []h{{2, "## a b"}}},
		{"リンクの番号は除く", `<h2><a href="/a">go</a> x</h2>`, false, 80, []h{{2, "go x"}}},
		{"題名の記号は残す", `<h1># a</h1>`, false, 80, []h{{1, "# a"}}},
		{"空の見出しと、見出しに見える本文", `<h1></h1><p># a</p><h2> </h2>b`, false, 80, nil},
		{"空の見出しの後の見出し", `<h1></h1><p>x</p><h3>c</h3>`, false, 80, []h{{3, "c"}}},
		{"リストの中", `<ul><li><h3>a</h3>b</li></ul>`, false, 80, []h{{3, "a"}}},
		{"本文のみ", `<nav><h2>n</h2></nav><main><h1>m</h1></main><footer><h2>f</h2></footer>`, true, 80, []h{{1, "m"}}},
		{"ページ全体", `<nav><h2>n</h2></nav><main><h1>m</h1></main><footer><h2>f</h2></footer>`, false, 80, []h{{2, "n"}, {1, "m"}, {2, "f"}}},
	} {
		for _, deep := range []string{"", tooDeep} {
			if deep != "" && tt.content {
				continue
			}
			page, err := Render(strings.NewReader(tt.src+deep), nil, tt.content, tt.width)
			if err != nil {
				t.Fatal(err)
			}
			var got []h
			for _, head := range page.Headings() {
				got = append(got, h{head.Level, head.Text})
				if line := page.Lines[head.Line]; line.Heading != head.Level || !strings.HasPrefix(line.Text, "#") {
					t.Errorf("%s: %d 行目 = %q", tt.name, head.Line, line.Text)
				}
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("%s（簡易描画 %v）= %v, want %v", tt.name, deep != "", got, tt.want)
			}
		}
	}
}
