package core

import (
	"strings"
	"testing"

	"github.com/kujirahand/kt-browser/internal/testenv"
	"time"
)

func toMarkdown(t *testing.T, src string, contentOnly bool) string {
	t.Helper()
	md, err := HTMLToMarkdown([]byte(src), mustURL(t, "https://h.test/dir/p"), RenderOptions{ContentOnly: contentOnly}, func(s string) string { return s })
	if err != nil {
		t.Fatalf("%.80s: %v", src, err)
	}
	return md
}

func TestHTMLToMarkdown(t *testing.T) {
	for _, c := range []struct{ html, want string }{
		{"<h1> 題 <b>名</b></h1>文<p>次の\n 段落</p>", "# 題 **名**\n\n文\n\n次の 段落\n"},
		{"<h2>C #</h2>", "## C \\#\n"},
		{"a<br>b<br><br>c", "a  \nb\n\nc\n"},
		{"<p>a <b> b </b>c<i>d</i></p>", "a **b** c*d*\n"},
		{"<b>a</b><strong>b</strong><del>c</del><b></b>", "**ab**~~c~~\n"},
		{"<b><p>a</p><p>b</p></b>", "a\n\nb\n"},
		{"<ul><li>a<li><p>b</p><ul><li>c</ul>d<li></ul>e", "- a\n- b\n\n  - c\n\n  d\n\ne\n"},
		{"<ul><li>a<ul><li>b</ul><li>c</ul>", "- a\n  - b\n- c\n"},
		{"<ol start=9><li>a<li>b<pre>x\n\ny</pre></ol>", "9. a\n10. b\n\n    ```\n    x\n\n    y\n    ```\n"},
		{"<p>a</p><blockquote><p>b</p><p>c</p><blockquote>d</blockquote></blockquote>e", "a\n\n> b\n>\n> c\n>\n> > d\n\ne\n"},
		{"<a href='q(1)?a=1&b=2'>x [y]</a>と<a href=' '>z</a>", "[x \\[y\\]](https://h.test/dir/q%281%29?a=1&b=2)とz\n"},
		{"<a href=/a><h3>題</h3><p>文</p></a>", "[題 文](https://h.test/a)\n"},
		{"<a href=/a></a>", "[https://h.test/a](https://h.test/a)\n"},
		{"<a href=javascript:alert(1)>x</a>", "x\n"},
		{"<a href=https://u:p@h.test/>x</a>", "[x](https://h.test/)\n"},
		{"<a href=/a><ul><li>x</ul></a>", "- x\n\n<https://h.test/a>\n"},
		{"<img src=a.png alt='図 1'><img src=b.png alt=''><img alt=c>", "![図 1](https://h.test/dir/a.png)c\n"},
		{"<code>a`b</code> <code>x <a href=/y>y</a></code>", "``a`b`` x [y](https://h.test/y)\n"},
		{"<pre><code class='hl language-go'>a\n```\n\tb\n</code></pre>", "````go\na\n```\n\tb\n````\n"},
		{"1 * 2 snake_case _x_ &amp;lt; a & b &lt;b> ~~a~~ ~/x", "1 \\* 2 snake_case \\_x\\_ \\&lt; a & b \\<b> \\~\\~a\\~\\~ ~/x\n"},
		{"<p># a</p><p>#a</p><p>- a</p><p>-a</p><p>1. a</p><p>1.5</p><p>> a</p><p>---</p><p>a<br>===</p>",
			"\\# a\n\n#a\n\n\\- a\n\n-a\n\n1\\. a\n\n1.5\n\n\\> a\n\n\\---\n\na  \n\\===\n"},
		{"<table><caption>表</caption><tr><th>a<th>b<tr><td>1|2<td><code>x|y</code><br>z</table>", "表\n\n| a | b |\n| --- | --- |\n| 1\\|2 | `x\\|y` z |\n"},
		{"<table><tr><td rowspan=2>a<td>b<tr><td>c<tr><td colspan=2>d</table>", "|  |  |\n| --- | --- |\n| a | b |\n|  | c |\n| d |  |\n"},
		{"<table><tr><td>a</td></tr><tr><td>b</td></tr></table>", "a\n\nb\n"},
		{"a<hr>b", "a\n\n---\n\nb\n"},
		{"<script>x</script><style>y</style><p>\x01a\x1b[31m</p>", "a\\[31m\n"},
		{"<form>名前 <input name=q value=secret> <button>送信</button></form>", "名前\n"},
		{"", ""},
	} {
		if got := toMarkdown(t, c.html, false); got != c.want {
			t.Errorf("%s\n got %q\nwant %q", c.html, got, c.want)
		}
	}
}

func TestHTMLToMarkdownRange(t *testing.T) {
	src := "<header><h1>題</h1>宣伝</header><nav>案内</nav><main><p>本文</p></main><footer>下</footer>"
	if got := toMarkdown(t, src, true); got != "本文\n" {
		t.Errorf("本文のみ = %q", got)
	}
	if got := toMarkdown(t, src, false); got != "# 題\n\n宣伝\n\n案内\n\n本文\n\n下\n" {
		t.Errorf("ページ全体 = %q", got)
	}
	if got := toMarkdown(t, strings.NewReplacer("<main>", "", "</main>", "").Replace(src), true); got != "# 題\n\n本文\n" {
		t.Errorf("header の見出し = %q", got)
	}
}

func TestHTMLToMarkdownLimits(t *testing.T) {
	id := func(s string) string { return s }
	if md, err := HTMLToMarkdown([]byte(strings.Repeat("<div>", 600)+"x"), nil, RenderOptions{}, id); err == nil {
		t.Errorf("深い入れ子 = %q", md)
	}
	if md, err := htmlToMarkdown([]byte(strings.Repeat("<p>abc", 100)), nil, RenderOptions{}, id, 200); err == nil {
		t.Errorf("処理量の上限 = %d バイト", len(md))
	}
	// 深い引用の中の行は、行頭の記号で何百倍にも増える
	if md, err := HTMLToMarkdown([]byte(strings.Repeat("<blockquote>", 400)+strings.Repeat("<p>a", 100000)), nil, RenderOptions{}, id); err == nil {
		t.Errorf("出力の上限 = %d バイト", len(md))
	}
}

func TestHTMLToMarkdownPerformance(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	for name, src := range map[string]string{
		"段落":  strings.Repeat("<p>a <b>b</b> <a href=x>c</a>", 50000),
		"強調":  strings.Repeat("<i>a</i>", 200000),
		"入れ子": strings.Repeat("<b><i><code>", 100) + strings.Repeat("a ", 200000),
		"表":   "<table>" + strings.Repeat("<tr><th rowspan=9 colspan=50>a<td>b", 30000) + "</table>",
		"記号":  strings.Repeat("`_*", 300000),
		"リスト": strings.Repeat("<ul><li>", 200) + strings.Repeat("<li>a", 50000),
	} {
		start := time.Now()
		_, _ = HTMLToMarkdown([]byte(src), mustURL(t, "https://h.test/"), RenderOptions{}, func(s string) string { return s })
		if d := time.Since(start); d > 3*time.Second {
			t.Errorf("%s: %v", name, d)
		}
	}
}
