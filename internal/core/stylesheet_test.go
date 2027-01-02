package core

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/kt-browser/internal/testenv"
)

func TestMatchMedia(t *testing.T) {
	for query, want := range map[string]bool{
		"":                                   true,
		"all":                                true,
		"only screen":                        true,
		"print":                              false,
		"not print":                          true,
		"not screen and (min-width: 1px)":    false,
		"print, screen":                      true,
		"only screen and (min-width: 960px)": true,
		"only screen and (max-width: 759px)": false,
		"(min-width: 760px)and (max-width:959px)":     false, // 空白を省いたもの
		"SCREEN AND (MIN-WIDTH: 48EM)":                true,
		"(max-width: 48rem)":                          false,
		"(width >= 600px)":                            true,
		"(400px <= width < 1280px)":                   false,
		"(600px<width)":                               true,
		"(width: 1280px)":                             true,
		"(orientation: portrait)":                     false,
		"(prefers-color-scheme: dark)":                false,
		"not (prefers-color-scheme: dark)":            true,
		"(max-width: 1px) or (min-width: 1px)":        true,
		"(min-width: 1px) and (not (max-width: 2px))": true,
		// 分からない条件は、裏返しても成り立たない
		"(unknown: 1)":                       false,
		"not (unknown: 1)":                   false,
		"(min-width: calc(1px + 1px))":       false,
		"(unknown: 1), (min-width: 1px)":     true,
		"screen and":                         false,
		"screen (min-width: 1px)":            false,
		"(":                                  false,
		"(min-width: 1px":                    true, // 閉じ忘れ
		"(not\t(min-width: 9999px))":         true,
		"(not\n(min-width: 1px))":            false,
		"(min-width: 1px) and (nothing)":     false,
		"not (min-width: nanpx)":             false,
		"(max-width: infpx)":                 false,
		"(max-width: +infinityem)":           false,
		"(min-width: .5e1px)":                true,
		"&":                                  false,
		strings.Repeat("(", 1000):            false,
		strings.Repeat("(not ", 500) + "(a)": false,
	} {
		if got := matchMedia(query); got != want {
			t.Errorf("%.60q = %v", query, got)
		}
	}
}

// jw.org のように、画面の幅ごとに切り抜きの違う同じ写真を並べたもの。
const billboard = `<div class="media lss"><div style="background-image:url(/lss.jpg)"></div></div>
<div class="media lsr"><div style="background-image:url(/lsr.jpg)"></div></div>
<div class="media pnr"><div style="background-image:url(/pnr.jpg)"></div></div>`

const billboardCSS = `@media only screen and (max-width: 759px){.media.lsr,.media.pnr{display:none}}
@media only screen and (min-width: 760px)and (max-width: 959px){.media.lss,.media.pnr{display:none}}
@media only screen and (min-width: 960px){.media.lss,.media.lsr{display:none}}`

func backgroundURLs(t *testing.T, src string, css map[string]string) string {
	t.Helper()
	base := mustParseURL(t, "https://e.x/dir/")
	links := StylesheetLinks([]byte(src), base)
	bodies := map[string][]byte{}
	for u, body := range css {
		bodies[u] = []byte(body)
	}
	page, err := RenderPage(strings.NewReader(src), base, RenderOptions{Images: true, Width: 80, Stylesheets: ParseStylesheets(links, bodies)})
	if err != nil {
		t.Fatal(err)
	}
	var urls []string
	for _, img := range page.Images {
		urls = append(urls, strings.TrimPrefix(img.URL, "https://e.x"))
	}
	return strings.Join(urls, " ")
}

func TestHiddenBackgrounds(t *testing.T) {
	const link = `<link rel=stylesheet href="a.css">`
	const p = `<p class="a b" id=i style="background:url(/1.png)">x`
	for _, c := range []struct{ name, src, css, want string }{
		{"外部 CSS", link + billboard, billboardCSS, "/pnr.jpg"},
		{"取得できない", link + billboard, "", "/lss.jpg /lsr.jpg /pnr.jpg"},
		{"style 要素", "<style>" + billboardCSS + "</style>" + billboard, "", "/pnr.jpg"},
		{"style 属性", `<div style="display: none"><p style="background:url(/1.png)">x</div>`, "", ""},
		{"印刷用", `<link rel=stylesheet media=print href=a.css>` + p, ".a{display:none}", "/1.png"},
		{"条件付きの link", `<link rel=stylesheet media="(min-width:900px)" href=a.css>` + p, ".a{display:none}", ""},
		{"後のものが強い", link + p, ".a{display:none} .b{display:block}", "/1.png"},
		{"詳細度", link + p, ".a.b{display:none} .b{display:block} p{display:block}", ""},
		{"id", link + p, "#i{display:block} .a.b{display:none}", "/1.png"},
		{"important", link + p, ".a{display:none!important} #i{display:block}", ""},
		{"important の後", link + p, ".a{display:none ! important; display:block}", ""},
		{"無効な宣言", link + p, ".a{display:none !foo} .b{display:none!} #i{display:none ! important x}", "/1.png"},
		{"無効な宣言の前", link + p, ".a{display:none; display:block !foo}", ""},
		{"style で隠して外部で見せる", "<style>.a{display:none}</style>" + link + p, "@media (min-width:900px){.a{display:block}}", "/1.png"},
		{"style 属性で隠して外部で見せる", link + `<p class=a style="display:none;background:url(/1.png)">x`, ".a{display:block!important}", "/1.png"},
		{"書き方の違う同じ CSS", `<link rel=stylesheet href=./a.css><style>.a{display:block}</style>` + link + p, ".a{display:none}", ""},
		{"後の style が強い", link + "<style>.a{display:block}</style>" + p, ".a{display:none}", "/1.png"},
		{"前の style は弱い", "<style>.a{display:block}</style>" + link + p, ".a{display:none}", ""},
		{"style 属性が強い", link + `<p class=a style="display:block;background:url(/1.png)">x`, ".a{display:none}", "/1.png"},
		{"important は style 属性より強い", link + `<p class=a style="display:block;background:url(/1.png)">x`, ".a{display:none!important}", ""},
		{"body は隠さない", link + p, "html,body{display:none}", "/1.png"},
		{"layer", link + p, "@layer x; @layer u{.a{display:none}}", ""},
		{"分からないセレクター", link + p, ".a:hover,.a::before,div>.a{display:none}", "/1.png"},
		{"似た名前", link + p, ".a{x-display:none; --display:none; content:'display:none'}", "/1.png"},
		{"外部 CSS の背景は出さない", link + p, ".a{background:url(/2.png)} p{background:none}", "/1.png"},
		{"条件の合う style の背景", `<style>.a{background:url(/s.png)} @media (min-width:900px){.a{background:url(/l.png)}} @media (max-width:900px){.a{background:url(/m.png)}}</style><p class=a>x`, "", "/l.png"},
	} {
		css := map[string]string{}
		if c.css != "" {
			css["https://e.x/dir/a.css"] = c.css
		}
		if got := backgroundURLs(t, c.src, css); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestStylesheetLinks(t *testing.T) {
	const bg = `<p style="background:url(/1.png)">x`
	for _, c := range []struct{ name, src, want string }{
		{"順番と重複", `<link rel=stylesheet href=" b.css "><link rel="StyleSheet" type="text/css" href=//c.test/a.css><link rel=stylesheet href=b.css>` + bg,
			"https://e.x/dir/b.css https://c.test/a.css"},
		{"base", `<base href=/z/><link rel=stylesheet href=b.css>` + bg, "https://e.x/z/b.css"},
		{"使わないもの", `<link rel="alternate stylesheet" href=1.css><link rel=preload href=2.css><link rel=stylesheet disabled href=3.css><link rel=stylesheet media=print href=4.css>
<link rel=stylesheet type=text/less href=5.css><link rel=stylesheet href="javascript:x"><link rel=stylesheet><template><link rel=stylesheet href=6.css></template>` + bg, ""},
		{"認証情報", `<link rel=stylesheet href="/user:secret@host/a.css">` + bg, ""},
		{"背景画像がない", `<link rel=stylesheet href=a.css><p>background`, ""},
		{"data だけ", `<link rel=stylesheet href=a.css><p style="background:url(data:x)">x`, ""},
		{"隠れていても外部で見せることがある", `<link rel=stylesheet href=a.css><p style="display:none;background:url(/1.png)">x`, "https://e.x/dir/a.css"},
	} {
		var urls []string
		for _, link := range StylesheetLinks([]byte(c.src), mustParseURL(t, "https://e.x/dir/")) {
			urls = append(urls, link.URL)
		}
		if got := strings.Join(urls, " "); got != c.want {
			t.Errorf("%s: %q", c.name, got)
		}
	}
	var many strings.Builder
	for i := range 50 { // 取得できないものは、数に入れない
		fmt.Fprintf(&many, "<link rel=stylesheet href='javascript:%d'><link rel=stylesheet href='/user:secret%d@host/a.css'>", i, i)
	}
	for i := range 100 {
		fmt.Fprintf(&many, "<link rel=stylesheet href=%d.css>", i)
	}
	if n := len(StylesheetLinks([]byte(many.String()+bg), mustParseURL(t, "https://e.x/"))); n != maxStylesheets {
		t.Errorf("%d 件", n)
	}
}

// 同じ CSS を何度も指定しても、時間がかからない。
func TestRepeatedStylesheetTime(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	var same, dots strings.Builder
	for i := range 2000 {
		same.WriteString("<link rel=stylesheet href=/a.css>")
		fmt.Fprintf(&dots, "<link rel=stylesheet href=/%sa.css>", strings.Repeat("./", i%1000))
	}
	elements := strings.Repeat(`<p class=a style="background:url(/x.png)">a`, 20000)
	css := map[string]string{"https://e.x/a.css": strings.Repeat(".other{color:red}\n", 200000) + ".b{display:none}"}
	for name, links := range map[string]string{"同じ href": strings.Repeat(same.String(), 20), "違う href": dots.String()} {
		start := time.Now()
		backgroundURLs(t, links+elements, css)
		if d := time.Since(start); d > 4*time.Second {
			t.Errorf("%s: %v", name, d)
		}
	}
}

// 2MB を超える CSS の終わりの規則も使う。
func TestLargeStylesheet(t *testing.T) {
	css := strings.Repeat(".other{color:red}\n", 200000) + billboardCSS
	if got := backgroundURLs(t, `<link rel=stylesheet href=/a.css>`+billboard, map[string]string{"https://e.x/a.css": css}); got != "/pnr.jpg" {
		t.Errorf("%q", got)
	}
}

func TestStylesheetTime(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	const size = 16 << 20
	elements := strings.Repeat(`<p class="a b" style="background:url(/x.png)">a`, 20000)
	var rules strings.Builder
	for i := range 100000 {
		fmt.Fprintf(&rules, ".x%d .a{display:none}", i)
	}
	for name, css := range map[string]string{
		"規則と要素":   rules.String(),
		"入れ子":     strings.Repeat("@media all{", size/11),
		"開き括弧":    strings.Repeat("a{", size/2),
		"display": ".a{" + strings.Repeat("display:none;", size/13) + "}",
		"長い値":     ".a{display:" + strings.Repeat("/**/", size/4) + "}",
		"カンマ":     strings.Repeat(",", size) + "{display:none}",
		"条件":      strings.Repeat("@media (((a))),not (b){.a{display:none}}", size/40),
	} {
		start := time.Now()
		backgroundURLs(t, `<link rel=stylesheet href=/a.css>`+elements, map[string]string{"https://e.x/a.css": css})
		if d := time.Since(start); d > 4*time.Second {
			t.Errorf("%s: %v", name, d)
		} else {
			t.Logf("%s: %v", name, d)
		}
	}
}
