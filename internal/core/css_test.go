package core

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/kt-browser/internal/testenv"
)

func TestCSSBackground(t *testing.T) {
	for _, c := range []struct {
		decls string
		want  string // URL を空白でつないだもの
		ok    bool
	}{
		{"background-image: url(a.png)", "a.png", true},
		{"BACKGROUND:#fff URL( 'a b.png' ) no-repeat", "a b.png", true},
		{`background: url("a;b}.png"); color: red`, "a;b}.png", true},
		{"background: url(//h.test/a;b.png?x=/*y)", "//h.test/a;b.png?x=/*y", true},
		{`background: url(a\(1\).png)`, "a(1).png", true},
		{`background: url("\61 b\.png")`, "ab.png", true},
		{"background-image: linear-gradient(red, blue), url(a.png), url(b.png)", "a.png b.png", true},
		{"background-image: image-set(url(a.png) 1x, url(a2.png) 2x)", "a.png", true},
		{"background: url(a.png); background: none", "", true},
		{"background-image: url(/a.png); background-image: image-set('/a.webp' type('image/webp'), '/a.png' 1x)", "/a.webp", true},
		{`background: -webkit-image-set( "a.png" 1x)`, "a.png", true},
		{"&:hover{color: red; background: url(b.png)} background: url(a.png); --x: {a:b}; color: red", "a.png", true},
		{"background-image: url(a.png); background-color: red", "a.png", true},
		{"/* background: url(x.png); */ background /**/ : /* url(y.png) */ url(a.png)", "a.png", true},
		{"background: url(#mask)", "", true},
		{"background: url()", "", true},
		{"background: my-url(a.png)", "", true},
		{"content: 'background: url(a.png)'", "", false},
		{"--background: url(a.png); mask: url(b.png)", "", false},
		{"background", "", false},
		{"background: url(a.png", "a.png", true}, // 閉じ忘れ
		{"background: url('a.png", "a.png", true},
		{`background: url('a.png\`, "a.png", true},
	} {
		urls, ok := cssBackground(c.decls)
		if got := strings.Join(urls, " "); got != c.want || ok != c.ok {
			t.Errorf("%q: %q, %v", c.decls, got, ok)
		}
	}
}

func TestBackgroundImages(t *testing.T) {
	for _, c := range []struct {
		name, src string
		lines     []string
		urls      string
	}{
		{"style 属性", `<div style="background-image: url(&quot;i.png&quot;)">本文</div>`, []string{"[背景画像] 本文"}, "/dir/i.png"},
		{"空の要素", `<div style="background:url(/i.png)"></div><p>次`, []string{"[背景画像]", "", "次"}, "/i.png"},
		{"説明", `<div role=img aria-label=" 山 と川" style="background:url(/i.png)"></div>`, []string{"[背景画像: 山 と川]"}, "/i.png"},
		{"リンク", `<a href=/x style="background:url(/i.png)"></a>`, []string{"01[背景画像]"}, "/i.png"},
		{"セル", `<table><tr><td style="background:url(/i.png)">a<td>b</table>`, []string{"[背景画像] a │ b"}, "/i.png"},
		{"リスト", `<ul><li style="background:url(/i.png)">a</ul>`, []string{"- [背景画像] a"}, "/i.png"},
		{"pre は崩さない", `<pre>a <b style="background:url(/i.png)">b</b></pre>`, []string{"a b"}, ""},
		{"取得できない", `<p style="background:url(data:image/png;base64,AA)">a<p style="background:url(javascript:x)">b`, []string{"a", "", "b"}, ""},
		{"認証情報", `<p style="background:url(/user:secret@host/i.png)">a`, []string{"a"}, ""},
		{"同じ画像は1回", `<p><img src=/i.png alt=x><p style="background:url(/i.png)">a<p style="background:url(/j.png)">b<p style="background:url(/j.png)">c`,
			[]string{"[画像: x]", "", "a", "", "[背景画像] b", "", "c"}, "/i.png /j.png"},
		{"クラス", `<style>.a{background:url(/1.png)} .c.d{background:url(/2.png)}</style><p class="x a">a<p class="c">c<p class="d c">d`,
			[]string{"[背景画像] a", "", "c", "", "[背景画像] d"}, "/1.png /2.png"},
		{"id とタグ", `<style>p#x, h2 {background:url(/1.png)}</style><p>a<p id=x>b<h2>c</h2>`, []string{"a", "", "[背景画像] b", "", "## c"}, "/1.png"},
		{"子孫", `<style>#m .b p{background:url(/1.png)}</style><p class=b>a<div id=m><div class=b><span><p>c</div></div>`, []string{"a", "", "[背景画像] c"}, "/1.png"},
		{"後の指定を使う", `<style>.a{background:url(/1.png)} .b{background:url(/2.png)}</style><p class="b a">a<p class="a" style="background:none">b`,
			[]string{"[背景画像] a", "", "b"}, "/2.png"},
		{"消す指定", `<style>p{background:url(/1.png)} .n{background:none}</style><p class=n>a`, []string{"a"}, ""},
		{"使わない規則", `<style>@import "x.css"; @media print{p{background:url(/1.png)}} p:hover,p::before,div>p,*{background:url(/2.png)}</style>
<style media=print>p{background:url(/3.png)}</style><div><p>a</div>`, []string{"a"}, ""},
		{"セレクターの中のコメント", `<style>.a /* c, d */ .b/**/, h2 /*{*/ {background:url(/1.png)}</style><div class=a><p class=b>x</div>`, []string{"[背景画像] x"}, "/1.png"},
		{"template の中の指定", `<template><style>p{background:url(/1.png)}</style></template><p>a`, []string{"a"}, ""},
		{"表と行", `<p>前<table style="background:url(/1.png)"><tr style="background:url(/2.png)"><td>x<td>y<tbody style="background:url(/3.png)"><tr><td>z</table>`,
			[]string{"前", "[背景画像] [背景画像] [背景画像]", "", "x │ y", "z"}, "/1.png /2.png /3.png"},
		{"壊れた規則の後", `<style><!-- } p{color:red;} ;/*{*/ .a{x:"}"; background:url(/1.png)} --></style><p class=a>a`, []string{"[背景画像] a"}, "/1.png"},
		{"入れ子の規則", `<style>.a{color:red; &:hover{background:url(/2.png)}} .b{background:url(/1.png)}</style><p class=a>a<p class=b>b`, []string{"a", "", "[背景画像] b"}, "/1.png"},
	} {
		t.Run(c.name, func(t *testing.T) {
			page := renderImages(t, c.src, 80)
			if got := lineTexts(page); !reflect.DeepEqual(got, c.lines) {
				t.Errorf("lines = %q, want %q", got, c.lines)
			}
			var urls []string
			for _, img := range page.Images {
				urls = append(urls, strings.TrimPrefix(img.URL, "https://e.x"))
			}
			if got := strings.Join(urls, " "); got != c.urls {
				t.Errorf("urls = %q, want %q", got, c.urls)
			}
			// 画像を使わない描画は変えない
			if page := renderString(t, c.src, mustParseURL(t, "https://e.x/"), false, 80); strings.Contains(strings.Join(lineTexts(page), ""), "背景") {
				t.Errorf("画像 OFF: %q", lineTexts(page))
			}
		})
	}
}

func TestBackgroundImageNumbers(t *testing.T) {
	src := `<img src=/a.png alt=a><div style="background:url(/b.png)">b</div>`
	page, err := RenderPage(strings.NewReader(src), mustParseURL(t, "https://e.x/"), RenderOptions{Images: true, ImageNumbers: true, Width: 80})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(lineTexts(page), "|"); got != "m1[画像: a]|m2[背景画像] b" {
		t.Errorf("lines = %q", got)
	}
	if img, ok := page.NumberedImage(2); !ok || img.URL != "https://e.x/b.png" {
		t.Errorf("m2 = %+v, %v", img, ok)
	}
}

func TestBackgroundMarkdown(t *testing.T) {
	src := `<style>.a{background:url("a(1).png")}</style><p class=a aria-label="図[1]">本文<p class=a>次<h2 style="background:url(/b.png)">題</h2><p style="background:url(data:x)">後`
	if got, want := toMarkdown(t, src, false), "![図\\[1\\]](https://h.test/dir/a%281%29.png) 本文\n\n次\n\n## ![](https://h.test/b.png) 題\n\n後\n"; got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestBackgroundMarkdownOnce(t *testing.T) {
	src := `<img src=/a.png alt=x><p style="background:url(/a.png)">b<p style="background:url(../a.png)">c<ul style="background:url(/b.png)"><li>d</ul><table style="background:url(/c.png)"><tr><th>e<th>f</table>`
	if got, want := toMarkdown(t, src, false), "![x](https://h.test/a.png)\n\nb\n\nc\n\n![](https://h.test/b.png)\n\n- d\n\n![](https://h.test/c.png)\n\n| e | f |\n| --- | --- |\n"; got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// 飾りの背景画像が多くても、<img> の画像とリンクは使える。
func TestBackgroundLimits(t *testing.T) {
	var b strings.Builder
	for i := range 900 {
		fmt.Fprintf(&b, `<i style="background:url(/bg%d.png)"></i>`, i)
	}
	for i := range MaxImages {
		fmt.Fprintf(&b, `<img src="/%d.png" alt=x>`, i)
	}
	b.WriteString("<a href=/x>l</a>")
	base := mustParseURL(t, "https://e.x/?"+strings.Repeat("q", 5000))
	page, err := RenderWithImages(strings.NewReader(b.String()), base, false, 80)
	if err != nil {
		t.Fatal(err)
	}
	backgrounds := 0
	for _, img := range page.Images {
		if strings.Contains(img.URL, "/bg") {
			backgrounds++
		}
	}
	if backgrounds != maxBackgrounds || len(page.Images) != MaxPageImages || len(page.Links) != 1 {
		t.Errorf("背景 = %d, 画像 = %d, リンク = %d", backgrounds, len(page.Images), len(page.Links))
	}
}

// ".icon.名前" の規則が多くても、後ろの要素まで調べられる。
func TestBackgroundIconSet(t *testing.T) {
	var b strings.Builder
	b.WriteString("<style>")
	for i := range 300 {
		fmt.Fprintf(&b, ".icon.i%d{background:url(/%d.png)}", i, i)
	}
	b.WriteString("</style>")
	for i := range 3000 {
		fmt.Fprintf(&b, `<i class="icon x%d"></i>`, i)
	}
	b.WriteString(`<p class="icon i5">a<p class="icon i0">b`)
	if page := renderImages(t, b.String(), 80); len(page.Images) != 2 || page.Images[0].URL != "https://e.x/5.png" {
		t.Errorf("images = %+v", page.Images)
	}
}

// 細工した CSS でも、時間がかからず、リンクが無効にならない。
func TestBackgroundTime(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	var many strings.Builder
	for i := range 20000 {
		fmt.Fprintf(&many, ".x .y%d .a{background:url(/%d.png)}", i, i)
	}
	var attrs strings.Builder
	for i := range 50000 {
		fmt.Fprintf(&attrs, " a%d", i)
	}
	for name, src := range map[string]string{
		"属性の多い祖先":   "<style>" + strings.Repeat(".b .a{background:url(x)}", 5000) + "</style><div" + attrs.String() + ">" + strings.Repeat("<p class=a>a", 3000),
		"規則と要素":     "<style>" + many.String() + "</style>" + strings.Repeat("<p class=a>a", 3000),
		"開き括弧":      "<style>" + strings.Repeat("a{", 500000) + "</style>",
		"url":       "<style>p{background:" + strings.Repeat("url(", 400000) + "</style><p>a",
		"コメント":      "<style>" + strings.Repeat("/*", 500000) + "</style>",
		"コメントの並び":   "<style>" + strings.Repeat("/**/", 400000) + "p{background:url(/x.png)}</style><p>a",
		"入れ子":       "<style>p{" + strings.Repeat("{}a{", 400000) + "background:url(/x.png)}</style><p>a",
		"image-set": "<style>p{background:" + strings.Repeat("image-set(", 180000) + "}</style><p>a",
		"カンマ":       "<style>p{background:" + strings.Repeat(",", 1500000) + "}" + strings.Repeat(",", 400000) + "</style><p>a",
		"宣言":        "<style>p{" + strings.Repeat("background:url(a);", 100000) + "}</style><p>a",
		"同じ画像":      strings.Repeat(`<p style="background:url(/x.png)">a`, 30000),
	} {
		start := time.Now()
		page := renderImages(t, `<a href="/l">l</a>`+src, 80)
		if d := time.Since(start); d > 3*time.Second {
			t.Errorf("%s: %v", name, d)
		}
		if len(page.Links) != 1 {
			t.Errorf("%s: リンクが無効になった", name)
		}
	}
}
