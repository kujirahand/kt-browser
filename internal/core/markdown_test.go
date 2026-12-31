package core

import "testing"

func TestMarkdownToHTML(t *testing.T) {
	for _, tt := range []struct{ name, src, want string }{
		{"見出しのid", "## Main content & tables", "<h2 id=\"main-content--tables\">Main content &amp; tables</h2>\n"},
		{"日本語の改行は詰める", "日本語の\n文章と\nEnglish\ntext", "<p>日本語の文章と English text</p>\n"},
		{"箇条書きの続きの行", "- a\n  b\n- c\n\nend", "<ul>\n<li>a b</li>\n<li>c</li>\n</ul>\n<p>end</p>\n"},
		{"番号付き", "1. a\n2. b", "<ol>\n<li>1. a</li>\n<li>2. b</li>\n</ol>\n"},
		{"コードはそのまま", "```sh\n# <a> **b**\r\n\n  c\n```\nx", "<pre># &lt;a&gt; **b**\n\n  c\n</pre>\n<p>x</p>\n"},
		{"表", "| a | b |\n| --- | :-: |\n| `x` | y \\| z |\nend", "<table><tr><th>a</th><th>b</th></tr>\n<tr><td><code>x</code></td><td>y | z</td></tr>\n</table>\n<p>end</p>\n"},
		{"文中の記法", "**b `c`** `[x](y) **` [`l`](/u?a&b) <i>", "<p><strong>b <code>c</code></strong> <code>[x](y) **</code> <a href=\"L/u?a&amp;b\"><code>l</code></a> &lt;i&gt;</p>\n"},
	} {
		if got := MarkdownToHTML(tt.src, func(s string) string { return "L" + s }); got != tt.want {
			t.Errorf("%s:\n got %q\nwant %q", tt.name, got, tt.want)
		}
	}
}

func TestMarkdownTemplateToHTML(t *testing.T) {
	vars := map[string]func() string{"box": func() string { return "<hr>" }}
	for _, tt := range []struct{ name, src, want string }{
		{"段落の次の行", "a\n{{$box}}\nb", "<p>a</p>\n<hr>\n<p>b</p>\n"},
		{"箇条書きの次の行", "- a\n {{ $box }} \n", "<ul>\n<li>a</li>\n</ul>\n<hr>\n"},
		{"文の途中・知らない名前・コードの中は、そのまま", "a {{$box}}\n\n{{$x}}\n```\n{{$box}}\n```", "<p>a {{$box}}</p>\n<p>{{$x}}</p>\n<pre>{{$box}}\n</pre>\n"},
	} {
		if got := MarkdownTemplateToHTML(tt.src, nil, vars); got != tt.want {
			t.Errorf("%s:\n got %q\nwant %q", tt.name, got, tt.want)
		}
	}
}
