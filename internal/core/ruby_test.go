package core

import (
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/kt-browser/internal/testenv"
)

func TestRuby(t *testing.T) {
	for _, c := range []struct{ html, show, hide string }{
		{"<ruby>漢字<rt>かんじ</rt></ruby>を", "漢字(かんじ)を", "漢字を"},
		{"<ruby><rb>漢字</rb><rp>（</rp><rt>かんじ</rt><rp>）</rp></ruby>を", "漢字(かんじ)を", "漢字を"},
		{"<ruby>漢<rt>かん</rt>字<rt>じ</rt></ruby>", "漢(かん)字(じ)", "漢字"},
		{"<ruby>漢<rp>(<rt>かん<rp>)<rb>字<rp>(<rt>じ<rp>)</ruby>を", "漢(かん)字(じ)を", "漢字を"}, // 終了タグの省略
		{"<ruby><rb>漢</rb><rb>字</rb><rt>かん</rt><rt>じ</rt></ruby>", "漢字(かんじ)", "漢字"},
		{"<ruby><rb>漢<rb>字<rp>(</rp><rt>かん<rp>)(</rp><rt>じ<rp>)</rp></ruby>", "漢字(かんじ)", "漢字"},
		{"<ruby>漢字<rt>かんじ</rt><rtc><rt>kan</rt><rt>ji</rt></rtc></ruby>", "漢字(かんじ)(kanji)", "漢字"},
		{"<ruby><ruby>漢<rt>かん</rt></ruby><rt>kan</rt></ruby>", "漢(かん)(kan)", "漢"},
		{"<ruby>を<rt></rt>読<rt>よ</rt>む<rt> </rt></ruby>", "を読(よ)む", "を読む"}, // 空のルビ
		{"これは<ruby>\n  漢字\n  <rp>(</rp>\n  <rt>\n かんじ\n </rt>\n  <rp>)</rp>\n</ruby>\nです", "これは漢字(かんじ) です", "これは漢字 です"},
		{"a <ruby>new<rt>x</rt> word<rt>y</rt></ruby> b", "a new(x) word(y) b", "a new word b"},
		{"a <ruby><rt>x</rt></ruby>b", "a(x)b", "a b"},
		{"<ruby>漢<rt><b>か</b>ん</rt></ruby>", "漢(かん)", "漢"},
		{"<ruby>漢<rt>かん</rt><br>字<rt>じ</rt></ruby>", "漢(かん)\n字(じ)", "漢\n字"},
		{"<p>文<ruby>字<rt>じ</ruby><p>次", "文字(じ)\n\n次", "文字\n\n次"},
		{"<table><tr><td><ruby>漢<rt>かん</ruby><td>b</table>", "漢(かん) │ b", "漢 │ b"},
		{"<p>a<ruby></ruby> b", "a b", "a b"},
		{"<ruby><b>漢<rt>かん</b>本文</ruby>。次", "漢(かん)本文。次", "漢本文。次"}, // 書式要素の中の閉じ忘れ
		{"<b><ruby>漢<rt>かん</b>本文<p>次の段落</p>", "漢(かん)本文\n\n次の段落", "漢本文\n\n次の段落"},
		{"<ruby><table><tr><td>漢<rt>かん</rt></td><td>b</td></tr></table></ruby>", "漢(かん) │ b", "漢 │ b"},
		{"<b><ruby>漢<rt>かん</rt></ruby><p><ruby>字<rt>じ</b>本文</p>後", "漢(かん)\n\n字(じ)本文\n\n後", "漢\n\n字本文\n\n後"},
		{"<ruby><pre>漢<rt>かん</rt></pre></ruby>後", "漢(かん)\n\n後", "漢\n\n後"},
		{"<ruby><i>漢<rp>(</i>本文</ruby>。次", "漢本文。次", "漢本文。次"},
		{"<ruby>漢<rt><b>か</b>ん</rt>字</ruby>", "漢(かん)字", "漢字"},
		{"<b><ruby>漢<rt>かん</ruby></b>次", "漢(かん)次", "漢次"},
		{"<ruby>漢<rt> かん </rt>字<rt> じ </rt></ruby>", "漢(かん)字(じ)", "漢字"},
		{"<ruby>を<rt> </rt>読<rt>よ</rt></ruby>む", "を読(よ)む", "を読む"},
		{"a<ruby>漢<rt>かん</rt><br>字 <rt>じ</rt>体</ruby>", "a漢(かん)\n字(じ)体", "a漢\n字体"},
	} {
		for _, hide := range []bool{false, true} {
			want := c.show
			if hide {
				want = c.hide
			}
			for name, src := range map[string]string{"通常": c.html, "簡易": c.html + tooDeep} {
				page, err := RenderPage(strings.NewReader(src), nil, RenderOptions{Width: 80, HideRuby: hide, plainTables: true})
				if err != nil {
					t.Fatal(err)
				}
				if got := strings.Join(lineTexts(page), "\n"); got != want || page.Simplified != (name == "簡易") {
					t.Errorf("%s %q（省く = %v）: %q, want %q", name, c.html, hide, got, want)
				}
			}
		}
	}
}

func TestRubyInPre(t *testing.T) {
	src := "<pre>  <ruby>漢<rt>かん</rt></ruby>  字\n<ruby>次<rt>つぎ</rt>\n</ruby>行</pre>"
	for hide, want := range map[bool]string{false: "  漢(かん)  字\n次(つぎ)\n行", true: "  漢  字\n次\n行"} {
		for _, s := range []string{src, src + tooDeep} {
			page, err := RenderPage(strings.NewReader(s), nil, RenderOptions{Width: 80, HideRuby: hide})
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(lineTexts(page), "\n"); got != want {
				t.Errorf("省く = %v: %q", hide, got)
			}
		}
	}
}

// ルビを省くと、その中のリンクも番号で開けない。
func TestRubyLinks(t *testing.T) {
	src := "<a href=/a><ruby>漢<rt>かん</rt></ruby></a><ruby>字<rt><a href=/b>じ</a></rt></ruby><a href=/c id=c>次</a>"
	for hide, want := range map[bool]string{false: "01漢(かん)字(02じ)03次", true: "01漢字02次"} {
		page, err := RenderPage(strings.NewReader(src), mustURL(t, "https://h.test/"), RenderOptions{Width: 80, HideRuby: hide})
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(lineTexts(page), "\n"); got != want || strings.Count(want, "0") != len(page.Links) {
			t.Errorf("省く = %v: %q, %v", hide, got, page.Links)
		}
		if want := map[bool]string{false: "漢(かん)", true: "漢"}[hide]; page.Links[0].Text != want {
			t.Errorf("リンクの文字 = %q", page.Links[0].Text)
		}
	}
}

// ルビの中の移動先は、ルビを省いても残る。
func TestRubyAnchors(t *testing.T) {
	src := "<p>前<p><ruby id=r>漢<rt id=q><a name=z></a>かん</rt><rp id=p>)</rp></ruby><p>次<p>後"
	for _, hide := range []bool{false, true} {
		page, err := RenderPage(strings.NewReader(src), nil, RenderOptions{Width: 80, HideRuby: hide})
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"r", "q", "z", "p"} {
			if line, ok := page.Anchor(name); !ok || line != 2 {
				t.Errorf("省く = %v: %s = %d, %v", hide, name, line, ok)
			}
		}
	}
}

// 段落の上限で捨てた文字ではなく、次に出た文字を移動先にする。
func TestAnchorAfterParagraphLimit(t *testing.T) {
	src := "<p>" + strings.Repeat("a", maxParagraphCells) + "<span id=x>b</span><p>NEXT<p>後"
	page, err := RenderPage(strings.NewReader(src), nil, RenderOptions{Width: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if line, _ := page.Anchor("x"); page.Lines[line].Text != "NEXT" {
		t.Errorf("移動先 = %q", page.Lines[line].Text)
	}
}

// 閉じ忘れた書式要素を、終了タグのたびに調べ直さない。
func TestRubyFallbackTime(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	const n = 300000
	for _, src := range []string{
		"<ruby>" + strings.Repeat("<b>", n) + "</ruby>" + strings.Repeat("</b>", n),
		"<table><tr>" + strings.Repeat("<b>", n) + "<td>" + strings.Repeat("</b>", n),
	} {
		start := time.Now()
		if _, err := RenderPage(strings.NewReader(src+tooDeep), nil, RenderOptions{Width: 80, HideRuby: true}); err != nil {
			t.Fatal(err)
		}
		if d := time.Since(start); d > 3*time.Second {
			t.Errorf("%q…: %v", src[:12], d)
		}
	}
}

func TestRubyMarkdown(t *testing.T) {
	for _, c := range []struct{ html, show, hide string }{
		{"<ruby>漢字<rp>（</rp><rt>かんじ</rt><rp>）</rp></ruby>を", "漢字(かんじ)を", "漢字を"},
		{"<ruby>漢<rt><b>かん</b></rt>字<rt>じ</rt></ruby>", "漢(**かん**)字(じ)", "漢字"},
		{"<ruby><rb>漢<rb>字<rt>かん<rt>じ<rt></ruby>", "漢字(かんじ)", "漢字"},
		{"<ruby>漢字<rt>かんじ</rt><rtc><rt>kan<rt>ji</rtc></ruby>", "漢字(かんじ)(kanji)", "漢字"},
		{"<ruby><ruby>漢<rt>かん</rt></ruby><rt>kan</rt></ruby>", "漢(かん)(kan)", "漢"},
		{"これは<ruby>\n 漢字\n <rt>\nかんじ</rt>\n</ruby>\nです", "これは漢字(かんじ) です", "これは漢字 です"},
		{"a <ruby>new<rt>x</rt> word<rt>y</rt></ruby> b", "a new(x) word(y) b", "a new word b"},
		{"<ruby>aa<rt>b</rt><br><br>hello<rt>x</rt></ruby>", "aa(b)\n\nhello(x)", "aa\n\nhello"},
		{"<ruby>漢<rt> かん </rt>字<rt> じ </rt></ruby>", "漢(かん)字(じ)", "漢字"},
		{"これは<ruby><!--x--> <rb> 漢</rb><rt>かん</rt></ruby>", "これは漢(かん)", "これは漢"},
		{"a <ruby>\n<b>\n漢</b><rt>かん</rt></ruby> b", "a **漢**(かん) b", "a **漢** b"},
		{"<code><ruby>漢字<rt>かんじ</rt><rtc><rt>kan</rt><rt>ji</rt></rtc></ruby></code>", "`漢字(かんじ)(kanji)`", "`漢字`"},
		{"<b><ruby>漢<rt>かん</rt></ruby></b>", "**漢(かん)**", "**漢**"},
		{"<code><ruby>漢<rp>(</rp><rt>か</rt><rt>ん</rt><rt></rt></ruby></code>", "`漢(かん)`", "`漢`"},
		{"<pre>a <ruby>漢<rt></rt><rt>かん</rt></ruby></pre>", "```\na 漢(かん)\n```", "```\na 漢\n```"},
	} {
		for hide, want := range map[bool]string{false: c.show, true: c.hide} {
			got, err := HTMLToMarkdown([]byte(c.html), nil, RenderOptions{HideRuby: hide}, func(s string) string { return s })
			if err != nil || got != want+"\n" {
				t.Errorf("%q（省く = %v）: %q, %v", c.html, hide, got, err)
			}
		}
	}
}

func TestParseShowRuby(t *testing.T) {
	for _, c := range []struct {
		src       string
		want, bad bool
	}{
		{"", true, false},
		{"[ui]\nshow_ruby = false # ルビ\n", false, false},
		{"ui.show_ruby = true\n", true, false},
		{"[http]\nshow_ruby = false\n", true, false},
		{"[ui]\nshow_ruby = \"no\"\n", true, true},
	} {
		if got, err := ParseShowRuby(c.src); got != c.want || (err != nil) != c.bad {
			t.Errorf("%q: %v, %v", c.src, got, err)
		}
	}
}
