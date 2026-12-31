package core

import (
	"strings"
	"testing"
	"time"
)

// 512段を超える部分。これを足すとパーサーが失敗し、簡易描画になる。
var tooDeep = strings.Repeat("<div>", 600) + "TOO_DEEP" + strings.Repeat("</div>", 600)

func renderFallback(t *testing.T, src string, contentOnly bool) *Page {
	t.Helper()
	page, err := Render(strings.NewReader(src), nil, contentOnly, 80)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !page.Simplified {
		t.Fatal("簡易描画になっていない")
	}
	return page
}

// 簡易描画の結果が、深い部分を除いた通常描画と同じ行になること。
func TestFallbackMatchesNormal(t *testing.T) {
	tests := []struct{ name, src string }{
		{"noscript", `<p>before</p><noscript><p>please <b>enable</b> <img src="https://e.com/?u=1"></p></noscript><p>after</p>`},
		{"head内のnoscript", `<head><noscript><link rel=stylesheet href=a.css></noscript></head><p>after</p>`},
		{"自己終了のscript", `<script src="a.js"/>var secret=1;</script><p>after</p>`},
		{"自己終了のstyle", `<style/>.a{color:red}</style><p>after</p>`},
		{"自己終了のtitle", `<title/>name</title><p>after</p>`},
		{"SVG内の自己終了script", `<svg><script/></svg><p>after</p>`},
		{"SVGのtitle", `<svg><title>icon</title></svg><p>after</p>`},
		{"閉じ忘れのSVG", `<svg><g><p>after</p><script src=a />secret</script><p>end</p>`},
		{"head内のtemplate", `<head><title>t</title><template><div>TMPL</div></template></head><p>after</p>`},
		{"head直下の文字", `<head><title>t</title>text<p>after</p>`},
		{"pre", "<pre>\na\n  b\n\n    c</pre><p>after</p>"},
		{"mainへの絞り込み", `<div>out</div><main><p>in</p></main><div>out2</div>`},
		{"nav内のmainは対象外", `<nav><main>menu</main></nav><p>after</p>`},
		{"表の中のmain", `<table><tr><td>out<main><p>in</main>x</table>`},
		{"交差した書式要素", `<b><nav>menu</b>more</nav><p>after</p>`},
		{"交差したspan", `<span><nav>menu</span>more</nav><p>after</p>`},
		{"交差した独自要素", `<my-a><nav>menu</my-b>more</nav></my-a><p>after</p>`},
		{"セル内のブロック", `<table><tr><td><p>a</p></td><td><div>b</div></td></tr><tr><td>c<td>d</table>`},
		{"入れ子の表", `<table><tr><td>a</td><td><table><tr><td>b<td>c</table></td><td>d</table>`},
		{"表の直下のform", `<table><form><tr><td>a<td>b</tr></form></table><form>f</form><p>after</p>`},
		{"trの省略", `<table><td>a<td>b<tr><td>c</table>`},
		{"閉じ忘れのp", strings.Repeat("<p><span>item", 600) + "<p>end</p>"},
		{"閉じ忘れの書式要素", strings.Repeat("<font>w ", 400) + "<p>end</p>"},
		{"閉じ忘れの行", "<table>" + strings.Repeat("<tr><td><p><span>c", 600) + "</table><p>end</p>"},
		{"閉じ忘れのoption", "<select>" + strings.Repeat("<option>o", 600) + "</select><p>end</p>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, contentOnly := range []bool{false, true} {
				want, err := Render(strings.NewReader(tt.src), nil, contentOnly, 80)
				if err != nil {
					t.Fatal(err)
				}
				if want.Simplified {
					t.Fatal("比較対象が簡易描画になっている")
				}
				got := renderFallback(t, tt.src+tooDeep, contentOnly)
				if g, w := strings.Join(lineTexts(got), "\n"), strings.Join(lineTexts(want), "\n"); g != w {
					t.Errorf("contentOnly=%v:\n got %q\nwant %q", contentOnly, g, w)
				}
				if got.Title != want.Title {
					t.Errorf("contentOnly=%v: Title = %q, want %q", contentOnly, got.Title, want.Title)
				}
			}
		})
	}
}

// 閉じ忘れの li が残り続けて、深くないリストの途中から先が消えないこと。
func TestFallbackLongUnclosedList(t *testing.T) {
	src := tooDeep + "<ul>" + strings.Repeat("<li><p><span>item", 600) + "</ul><p>end</p>"
	text := strings.Join(lineTexts(renderFallback(t, src, false)), "\n")
	if n := strings.Count(text, "item"); n != 600 {
		t.Errorf("項目数 = %d, want 600", n)
	}
	if !strings.Contains(text, "end") {
		t.Error("リストの後の本文が表示されない")
	}
}

func TestFallbackImageLinkAlt(t *testing.T) {
	src := `<a href=/x><img alt=ALT src=i></a><img alt=PLAIN src=i><a href=/y><img alt="ALT2"/></a>` + tooDeep
	text := strings.Join(lineTexts(renderFallback(t, src, false)), "\n")
	if text != "ALTALT2" {
		t.Errorf("text = %q, want リンク内の画像の alt だけ", text)
	}
}

// 終了タグごとに開いている要素を走査し直すと、入力長の2乗かかる。
func TestFallbackLinearTime(t *testing.T) {
	const n = 300000
	for _, src := range []string{
		"<span><div>" + strings.Repeat("<label>", n) + strings.Repeat("</span>", n),
		"<p>" + strings.Repeat("<label>", n) + strings.Repeat("<hr>", n),
		"<li><ul>" + strings.Repeat("<div>", n) + strings.Repeat("</li>", n),
		"<table>" + strings.Repeat("<tr><td>", n),
		strings.Repeat("<svg>", n) + strings.Repeat("<path/>", n),
	} {
		start := time.Now()
		renderFallback(t, tooDeep+src, false)
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("%.20q…: %v かかった", src, d)
		}
	}
}
