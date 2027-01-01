package core

import (
	"math/rand/v2"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/kt-browser/internal/testenv"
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
		{"見出し", `<h1>a</h1><h2>b</h2><h3>c</h3><h4>d</h4><h5>e</h5><h6>f</h6><p>after</p>`},
		{"見出しの折り返し", `<h2>` + strings.Repeat("word ", 40) + `</h2><p>after</p>`},
		{"見出しの終了タグの不一致", `<h1>a</h3>b<h2>c<h3>d</h3><p>after</p>`},
		{"リスト", `<p>before</p><ul><li>a</li><li>b</li></ul><ol><li>c</ol><p>after</p>`},
		{"入れ子のリスト", `<ul><li>a<ul><li>b<ol><li>c</ol><li>d</ul>x<li>e</ul><p>after</p>`},
		{"リストの折り返し", `<ul><li>` + strings.Repeat("word ", 40) + `<ul><li>` + strings.Repeat("word ", 40) + `</ul></ul>`},
		{"リスト内のブロック", `<ul><li><p>a</p><p>b</p><h3>c</h3><pre>d` + "\n" + `  e</pre>f</ul><p>after</p>`},
		{"ulのないli", `<li>a<li>b</li><p>after</p>`},
		{"リスト内の表", `<ul><li><table><tr><td>a<td>b</table><li>x<table><tr><td>c</table>y</ul>`},
		{"リスト内の表の外に出る文字", `<ul><li><table><tr><td>a</td></tr>out</table></ul>`},
		{"セル内の見出しとリスト", `<table><tr><td><h2>a</h2><td><ul><li>b<li>c</ul></table>`},
		{"captionの見出し", `<table><caption><h2>cap</h2></caption><tr><td>a</table>`},
		{"formと交差したdiv", `<form>in<div>x</form>y</div><p>after</p>`},
		{"formと交差したnav", `<form>in<nav>x</form>y</nav><p>after</p>`},
		{"formの中の閉じ忘れ", `<form>in<p>x<ul><li>y</form>z</ul><p>after</p>`},
		{"formの後の要素", `<form>in<div>x</form><p>y</p></div><div>z</div><p>after</p>`},
		{"formの中のform", `<form>a<form>b</form>c</form>d<form>e</form><p>after</p>`},
		{"先に閉じたform", `<div><form>a</div>b<form>c</form>d<p>after</p>`},
		{"先頭のnoscript", `<noscript>lead</noscript><p>after</p>`},
		{"先頭のnoscriptのタグ", `<noscript><link rel=stylesheet href=a.css><p>lead</p></noscript><p>after</p>`},
		{"先頭のscript", `<script>secret()</script><noscript>lead</noscript><p>after</p>`},
		{"先頭のtemplate", `<template>TMPL</br></head>TMPL2<div>x</div></template><p>after</p>`},
		{"行の間の要素", `<table><tr><td>a</td></tr><main>m</main><tr><td>b</td></tr></table>`},
		{"表の直下の文字", `<p>p</p>before<table>x<tr>y<td>a</td>z</tr><div>d</div></table>after`},
		{"行の間の書式要素", `<table><tr><td>a</td></tr><b>x</b><br><b>y</b><tr><td>b</table>`},
		{"入れ子の表の外に出る文字", `<table><tr><td>a<table>x<tr><td>b</table></td>y</tr></table>`},
		{"表の中の閉じ忘れ", `<table><div>x<tr><td>a<div>b<td>c<tr><td>d</table><p>after</p>`},
		{"セルの外の表", `<table><tr><td>a</td><table><tr><td>b</table><p>after</p>`},
		{"SVG内のtr", `<svg><tr>x</svg><p>after</p>`},
		{"template内の崩れたform", `<template><form><form><p><span></form></span></form></template><p>after</p>`},
		{"SVGのdesc内のscript", `<svg><desc><script>const s = "<p>SECRET</p>";</script></desc></svg><p>after</p>`},
		{"SVGのdesc内のHTML", `<svg><desc><p>a</p><div>b</div></desc><g><p>after</p>`},
		{"foreignObject内のstyle", `<svg><foreignObject><style>.a>b{}</style><p>a</p></foreignObject></svg><p>after</p>`},
		{"MathMLのmtext内のscript", `<math><mtext><script>const s = "<p>SECRET</p>";</script>x</mtext></math><p>after</p>`},
		{"SVG内のCDATA", `<svg><text><![CDATA[Revenue & <b>costs]]></text></svg><p>after</p>`},
		{"SVGの外のCDATA", `<div>a<![CDATA[x]]>b</div><svg><desc><p><![CDATA[y]]>z</p></desc></svg><p>after</p>`},
		{"SVG内の終了タグp", `<svg><g></p>a<![CDATA[x]]><p>after</p>`},
		{"入れ子のSVG内のp", `<svg><svg><p>a</p><![CDATA[x]]></svg><p>after</p>`},
		{"SVG内のmain", `<p>before</p><svg><main>x</main></svg><p>after</p>`},
		{"template内の閉じ忘れのa", `<template><a href=/x>hidden</template><img alt=DECORATIVE><p>after</p>`},
		{"相手のない終了タグ", `<div>a</p>b</br>c</h2>d</div>`},
		{"閉じ忘れのp", strings.Repeat("<p><span>item", 600) + "<p>end</p>"},
		{"閉じ忘れの書式要素", strings.Repeat("<font>w ", 400) + "<p>end</p>"},
		{"閉じ忘れの行", "<table>" + strings.Repeat("<tr><td><p><span>c", 600) + "</table><p>end</p>"},
		{"閉じ忘れのoption", "<select>" + strings.Repeat("<option>o", 600) + "</select><p>end</p>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, contentOnly := range []bool{false, true} {
				// 簡易描画は表の列をそろえないので、そろえない描画と比べる
				want, err := RenderPage(strings.NewReader(tt.src), nil, RenderOptions{ContentOnly: contentOnly, Width: 80, plainTables: true})
				if err != nil {
					t.Fatal(err)
				}
				if want.Simplified {
					t.Fatal("比較対象が簡易描画になっている")
				}
				got := renderFallback(t, tt.src+tooDeep, contentOnly)
				g, w := strings.Join(lineTexts(got), "\n"), strings.Join(lineTexts(want), "\n")
				if g != w {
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
	testenv.SkipTimingUnderRace(t)
	const n = 300000
	// 開いた ul の中に項目が続く形。深さの上限ぎりぎりにして、接頭辞を最も長くする
	uls := strings.Repeat("<ul>", 505)
	cell := strings.Repeat("<table><tr><td>", 165)
	for _, src := range []string{
		uls + strings.Repeat("<li>", n),
		uls + strings.Repeat("<li>x", n),
		uls + strings.Repeat("<h2>", n),
		"<form>" + strings.Repeat("<div></form><form>", n),
		"<form>" + strings.Repeat("<div>", n) + strings.Repeat("</form></div>", n),
		cell + strings.Repeat("x ", 500000) + strings.Repeat("</table>", 165),
		cell + strings.Repeat("x ", 500000) + strings.Repeat("</table>y", 165),
		strings.Repeat("<table>x<tr><td>", n),
		strings.Repeat("<table>x</table>", n),
		"<table>" + strings.Repeat("<tr><td>a</td></tr>x<div>y</div>", n),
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

// 表の途中で上限に達しても、それまでの行を表示し、上限も超えないこと。
func TestFallbackLimitsInTable(t *testing.T) {
	src := tooDeep + "<p>top</p><table>" + strings.Repeat("<tr><td>a</td></tr>x<br>", MaxLines)
	if n := len(renderFallback(t, src, false).Lines); n != MaxLines {
		t.Errorf("行数 = %d, want %d", n, MaxLines)
	}

	src = "<p>top</p><table>out<tr><td>cell<tr><td>" + strings.Repeat("x", 1000)
	page, err := renderTokensFallback(strings.NewReader(src), false, 80, 80)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(lineTexts(page), "\n"); got != "top\n\nout\n\ncell" {
		t.Errorf("処理量の上限で打ち切った表示 = %q", got)
	}
}

// セルの中で閉じ忘れた <a> は、次のセルの画像をリンク内の画像にしないこと。
func TestFallbackAnchorDoesNotLeakFromCell(t *testing.T) {
	src := `<table><tr><td><a href=/x>a<td><img alt=PLAIN src=i>b</table>` + tooDeep
	if text := strings.Join(lineTexts(renderFallback(t, src, false)), "\n"); text != "a │ b" {
		t.Errorf("text = %q", text)
	}
}

// <main> より前の行だけで行数の上限に達しても、通常描画と同じく <main> の中身を表示すること。
func TestFallbackMainAfterManyLines(t *testing.T) {
	src := tooDeep + strings.Repeat("<p>intro</p>", MaxLines/2+1)
	if got := strings.Join(lineTexts(renderFallback(t, src+"<main>target</main><p>x</p>", true)), "\n"); got != "target" {
		t.Errorf("text = %.80q, want target", got)
	}
	// <main> がなければ、上限までの行をそのまま表示する
	if n := len(renderFallback(t, src, true).Lines); n < MaxLines-2 || n > MaxLines {
		t.Errorf("行数 = %d", n)
	}
}

// 入れ子の表を閉じるたびに行の配列を残すと、約400KBの入力で1GB近く使う。
func TestFallbackNestedTableMemory(t *testing.T) {
	const depth = 240
	src := tooDeep + strings.Repeat("<table><caption>x<br>", depth) + "a" + strings.Repeat("<br>", 98000) + "z" + strings.Repeat("</caption></table>", depth)
	peak := make(chan uint64)
	stop := make(chan struct{})
	go func() {
		var top uint64
		tick := time.NewTicker(2 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				peak <- top
				return
			case <-tick.C:
				var m runtime.MemStats
				runtime.ReadMemStats(&m)
				top = max(top, m.HeapAlloc)
			}
		}
	}()
	runtime.GC()
	renderFallback(t, src, false)
	close(stop)
	if got := <-peak; got > 200<<20 {
		t.Errorf("使用メモリの最大 = %d MB", got>>20)
	}
}

// 崩れた HTML をどう並べても panic しないこと。
func TestFallbackRandomMarkup(t *testing.T) {
	names := strings.Fields("form p span div li ul table tr td caption template a svg desc title math mtext foreignObject script main h1 select option object pre head")
	rng := rand.New(rand.NewPCG(1, 2))
	for range 20000 {
		var b strings.Builder
		for range 4 + rng.IntN(20) {
			b.WriteByte('<')
			if rng.IntN(2) == 0 {
				b.WriteByte('/')
			}
			b.WriteString(names[rng.IntN(len(names))])
			b.WriteString(">")
			if rng.IntN(3) == 0 {
				b.WriteString("x")
			}
		}
		func() {
			defer func() {
				if e := recover(); e != nil {
					t.Fatalf("%q: panic: %v", b.String(), e)
				}
			}()
			if _, err := renderTokensFallback(strings.NewReader(b.String()), rng.IntN(2) == 0, 80, maxRenderWork); err != nil {
				t.Fatal(err)
			}
		}()
	}
}
