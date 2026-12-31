package core

import (
	"fmt"
	"math/rand/v2"
	"net/url"
	"strings"
	"testing"
)

func renderPre(t *testing.T, src string, width int, wrap bool) *Page {
	t.Helper()
	base, _ := url.Parse("https://h.test/")
	page, err := RenderPage(strings.NewReader(src), base, RenderOptions{Width: width, WrapPre: wrap})
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func preText(p *Page) string {
	var b []string
	for _, l := range p.Lines {
		b = append(b, l.Text)
	}
	return strings.Join(b, "\n")
}

func TestWrapPre(t *testing.T) {
	for _, c := range []struct {
		name, src string
		width     int
		want      string
	}{
		{"短い行はそのまま", "<pre>  ab  c\n\nd</pre>", 8, "  ab  c\n\nd"},
		{"端まで詰める", "<pre>ab cd ef gh</pre>", 4, "ab c\nd ef\n gh"},
		{"続きの印", "<pre>0123456789abcdefghijklmnopqrstuvwxyz\nx</pre>", 16, "0123456789abcdef\n↳ ghijklmnopqrst\n↳ uvwxyz\nx"},
		{"全角は半分にしない", "<pre>aあいう</pre>", 4, "aあ\nいう"},
		{"結合文字は離さない", "<pre>abcか\u3099</pre>", 5, "abcか\u3099"},
		{"結合文字は離さない（改行の位置）", "<pre>abcdか\u3099x</pre>", 5, "abcd\nか\u3099x"},
		{"行末の空白で行を増やさない", "<pre>ab" + strings.Repeat(" ", 50) + "\nc</pre>", 8, "ab\nc"},
		{"空白だけの長い行", "<pre>a\n" + strings.Repeat(" ", 50) + "\nc</pre>", 8, "a\n\nc"},
		{"リンク番号を分けない", `<pre>abcdefg<a href="/x">docs</a></pre>`, 8, "abcdefg\n01docs"},
		{"幅1", "<pre>abあc</pre>", 1, "a\nb\nあ\nc"},
		{"段落には影響しない", "<p>aa bb cc</p>", 5, "aa bb\ncc"},
	} {
		if got := preText(renderPre(t, c.src, c.width, true)); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
	if got := preText(renderPre(t, "<pre>abcdefghij</pre>", 4, false)); got != "abcdefghij" {
		t.Errorf("折り返さない設定: %q", got)
	}
	// 入れ子が深いページの簡易表示でも折り返す
	deep := strings.Repeat("<div>", 600) + strings.Repeat("</div>", 600) + "<pre>abcdefghij</pre>"
	if page := renderPre(t, deep, 4, true); !page.Simplified || !strings.Contains(preText(page), "abcd\nefgh\nij") {
		t.Errorf("簡易表示: %v, %q", page.Simplified, preText(page))
	}
}

// 折り返した先のリンクと欄も、番号が付いて、クリックできる範囲が正しいこと
func TestWrapPreLinks(t *testing.T) {
	src := `<form><pre>` + strings.Repeat("あ", 9) + `<a href="/a">リンクの長い文字列です</a> <input name=q> <a href="/b">b</a></pre></form>`
	page := renderPre(t, src, 20, true)
	if len(page.Links) != 2 {
		t.Fatalf("links = %v\n%s", page.Links, preText(page))
	}
	var link string
	fields := 0
	for _, l := range page.Lines {
		if w := DisplayWidth(l.Text); w > 20 {
			t.Errorf("幅を超えた: %q", l.Text)
		}
		for _, sp := range l.Links {
			if sp.Index == 1 {
				link += cut(l.Text, sp.Start, sp.End)
			}
		}
		fields += len(l.Fields)
	}
	if link != "01リンクの長い文字列です" || fields == 0 {
		t.Errorf("link = %q, fields = %d\n%s", link, fields, preText(page))
	}
}

// cut は表示桁 [start, end) の文字を返す。
func cut(s string, start, end int) string {
	var b strings.Builder
	col := 0
	for _, r := range s {
		if col >= start && col < end {
			b.WriteRune(r)
		}
		col += RuneWidth(r)
	}
	return b.String()
}

// 折り返しても、コピーと検索では元の行と同じに扱う
func TestWrapPreCopyAndFind(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	letters := []rune("ab  \tあいか\u3099#|")
	for range 300 {
		var b strings.Builder
		b.WriteString("x")
		for range rng.IntN(120) {
			b.WriteRune(letters[rng.IntN(len(letters))])
			if rng.IntN(25) == 0 {
				b.WriteString("\ny")
			}
		}
		b.WriteString("z")
		src := "<pre>" + b.String() + "</pre>"
		width := 2 + rng.IntN(40)
		plain, wrapped := renderPre(t, src, width, false), renderPre(t, src, width, true)
		all := func(p *Page) string {
			var lines []string
			for _, l := range strings.Split(SelectedText(p.Lines, TextPos{}, TextPos{Line: len(p.Lines) - 1, Col: LineEnd}), "\n") {
				lines = append(lines, strings.TrimRight(l, " "))
			}
			return strings.Join(lines, "\n")
		}
		if got, want := all(wrapped), all(plain); got != want {
			t.Fatalf("幅 %d:\n got %q\nwant %q", width, got, want)
		}
		for _, l := range wrapped.Lines {
			if DisplayWidth(l.Text) > width {
				t.Fatalf("幅 %d を超えた: %q", width, l.Text)
			}
		}
		if sum(plain.Chars) != sum(wrapped.Chars) {
			t.Fatalf("文字数が違う: %v, %v", plain.Chars, wrapped.Chars)
		}
	}
}

func sum(list []int) (n int) {
	for _, v := range list {
		n += v
	}
	return n
}

// 折り返しても、行数とセル数の上限を超えない
func TestWrapPreLimits(t *testing.T) {
	for _, c := range []struct{ rows, cols, width int }{{200, maxPreCells, 1}, {3000, 200, 1}, {MaxLines, 40, 20}} {
		src := "<pre>" + strings.Repeat(strings.Repeat("x", c.cols)+"\n", c.rows) + "</pre><p>after</p>"
		page := renderPre(t, src, c.width, true)
		cells := 0
		for _, l := range page.Lines {
			cells += DisplayWidth(l.Text)
		}
		if len(page.Lines) > MaxLines || cells > MaxCells {
			t.Errorf("%s: %d 行, %d セル", fmt.Sprint(c), len(page.Lines), cells)
		}
	}
}
