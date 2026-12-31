package core

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/mattn/go-runewidth"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

func mustParseURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func renderString(t *testing.T, src string, base *url.URL, contentOnly bool, width int) *Page {
	t.Helper()
	page, err := Render(strings.NewReader(src), base, contentOnly, width)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	return page
}

func lineTexts(page *Page) []string {
	texts := make([]string, len(page.Lines))
	for i, l := range page.Lines {
		texts[i] = l.Text
	}
	return texts
}

func TestRenderLines(t *testing.T) {
	tests := []struct {
		name        string
		src         string
		contentOnly bool
		width       int
		want        []string
	}{
		{
			name: "見出し",
			src:  "<h1>Top</h1><p>Body</p><h3>Sub</h3>",
			want: []string{"# Top", "", "Body", "", "### Sub"},
		},
		{
			name: "div と br",
			src:  "<div>A</div><div>B<br>C</div>",
			want: []string{"A", "B", "C"},
		},
		{
			name: "br 連続で空行",
			src:  "<p>x<br><br>y</p>",
			want: []string{"x", "", "y"},
		},
		{
			name: "空白の正規化",
			src:  "<p>  hello \n\t world  </p>",
			want: []string{"hello world"},
		},
		{
			name: "リスト",
			src:  "<ul>\n<li>One</li>\n<li>Two<ul><li>Inner</li></ul></li>\n</ul><p>After</p>",
			want: []string{"- One", "- Two", "  - Inner", "", "After"},
		},
		{
			name: "pre は整形済み",
			src:  "<p>before</p><pre>  line1\n    x  y\n\tTab</pre><p>after</p>",
			want: []string{"before", "", "  line1", "    x  y", "        Tab", "", "after"},
		},
		{
			name:  "pre は折り返さない",
			src:   "<pre>abcdefghij</pre>",
			width: 4,
			want:  []string{"abcdefghij"},
		},
		{
			name: "表",
			src:  "<table><tr><th>Name</th><th>Age</th></tr><tr><td> Alice </td><td>30</td></tr></table>",
			want: []string{"Name  │ Age", "──────┼────", "Alice │ 30"},
		},
		{
			name:  "英語の折り返し",
			src:   "<p>aaaa bbbb cccc</p>",
			width: 10,
			want:  []string{"aaaa bbbb", "cccc"},
		},
		{
			name:  "長い語は強制分割",
			src:   "<p>abcdefgh</p>",
			width: 4,
			want:  []string{"abcd", "efgh"},
		},
		{
			name:  "全角は幅2",
			src:   "<p>あいうえお</p>",
			width: 6,
			want:  []string{"あいう", "えお"},
		},
		{
			name:  "半角と全角の混在",
			src:   "<p>abc 日本語テキスト</p>",
			width: 8,
			want:  []string{"abc 日本", "語テキス", "ト"},
		},
		{
			name:  "見出しの折り返しは字下げ",
			src:   "<h1>aaaa bbbb cccc</h1>",
			width: 10,
			want:  []string{"# aaaa", "  bbbb", "  cccc"},
		},
		{
			name:  "width 0 は折り返さない",
			src:   "<p>aaaa bbbb cccc</p>",
			width: 0,
			want:  []string{"aaaa bbbb cccc"},
		},
		{
			name: "script と style は常に除去",
			src:  "<head><style>.x{}</style></head><body><p>A</p><script>var x = 1;</script><p>B</p></body>",
			want: []string{"A", "", "B"},
		},
		{
			name:        "contentOnly は main を優先して不要要素を除去",
			src:         "<header>Head</header><nav>Menu</nav><main><h2>Main</h2><p>Text</p><aside>Side</aside><form>F</form><noscript>NS</noscript><template>T</template></main><footer>Foot</footer>",
			contentOnly: true,
			want:        []string{"## Main", "", "Text", "", "F"},
		},
		{
			name:        "contentOnly では除外要素内の main を本文候補にしない",
			src:         "<aside><main>広告</main></aside><main>本文</main>",
			contentOnly: true,
			want:        []string{"本文"},
		},
		{
			name:        "contentOnly で除外要素内の main しかなければ本文全体",
			src:         "<nav><main>Menu</main></nav><div>Body</div>",
			contentOnly: true,
			want:        []string{"Body"},
		},
		{
			name:        "contentOnly で main がなければ article だけに絞らない",
			src:         "<div>Outside</div><article><p>In</p></article>",
			contentOnly: true,
			want:        []string{"Outside", "", "In"},
		},
		{
			name:        "contentOnly で main がなく article が複数なら全部残す",
			src:         "<nav>Menu</nav><article><h2>A</h2><p>a</p></article><article><h2>B</h2><p>b</p></article><footer>Foot</footer>",
			contentOnly: true,
			want:        []string{"## A", "", "a", "", "## B", "", "b"},
		},
		{
			name:        "contentOnly では aside 内の article を出さない",
			src:         "<aside><article><p>Ad</p></article></aside><div>Body</div><aside><article><p>Related</p></article></aside>",
			contentOnly: true,
			want:        []string{"Body"},
		},
		{
			name: "contentOnly=false なら aside 内の article も表示",
			src:  "<aside><article><p>Ad</p></article></aside><div>Body</div>",
			want: []string{"Ad", "", "Body"},
		},
		{
			name:        "contentOnly で main も article もなければ本文全体",
			src:         "<nav>Menu</nav><div>Body</div><footer>Foot</footer>",
			contentOnly: true,
			want:        []string{"Body"},
		},
		{
			name: "contentOnly=false なら nav なども表示",
			src:  "<header>Head</header><nav>Menu</nav><main><p>Text</p></main><noscript>NS</noscript><footer>Foot</footer>",
			want: []string{"Head", "Menu", "", "Text", "", "NS", "Foot"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page := renderString(t, tt.src, nil, tt.contentOnly, tt.width)
			if got := lineTexts(page); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("lines = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRenderTitle(t *testing.T) {
	tests := []struct {
		src  string
		want string
	}{
		{"<html><head><title>  Hello \n  World </title></head><body>x</body></html>", "Hello World"},
		{"<title>日本語 タイトル</title>", "日本語 タイトル"},
		{"<head><template><title>下書き</title></template><title>公開ページ</title></head>", "公開ページ"},
		{"<p>no title</p>", ""},
	}
	for _, tt := range tests {
		page := renderString(t, tt.src, nil, false, 80)
		if page.Title != tt.want {
			t.Errorf("Title = %q, want %q", page.Title, tt.want)
		}
		for _, l := range page.Lines {
			if tt.want != "" && strings.Contains(l.Text, tt.want) {
				t.Errorf("title appears in body: %q", l.Text)
			}
		}
	}
}

func TestRenderLinks(t *testing.T) {
	base := mustParseURL(t, "https://example.com/dir/page.html")
	tests := []struct {
		name      string
		src       string
		width     int
		wantLines []Line
		wantLinks []Link
	}{
		{
			name:      "エスケープされた空白を含むリンク",
			src:       `<a href="https://example.com/My%20File">File</a>`,
			width:     80,
			wantLines: []Line{{Text: "01File", Links: []LinkSpan{{Start: 0, End: 6, Index: 1, Label: 2}}}},
			wantLinks: []Link{{Index: 1, URL: "https://example.com/My%20File", Text: "File"}},
		},
		{
			name:  "相対リンクの解決と番号",
			src:   `<p>Go <a href="/a">Alpha</a> and <a href="b.html"> Beta</a>.</p>`,
			width: 80,
			wantLines: []Line{
				{Text: "Go 01Alpha and 02Beta.", Links: []LinkSpan{{Start: 3, End: 10, Index: 1, Label: 2}, {Start: 15, End: 21, Index: 2, Label: 2}}},
			},
			wantLinks: []Link{
				{Index: 1, URL: "https://example.com/a", Text: "Alpha"},
				{Index: 2, URL: "https://example.com/dir/b.html", Text: "Beta"},
			},
		},
		{
			name:  "辿れないスキームは通常テキスト",
			src:   `<p><a href="mailto:a@b.c">Mail</a> <a href="javascript:void(0)">JS</a> <a href="tel:123">Tel</a> <a href="data:text/plain,x">Data</a> <a>NoHref</a> <a href="https://x.org/">X</a></p>`,
			width: 80,
			wantLines: []Line{
				{Text: "Mail JS Tel Data NoHref 01X", Links: []LinkSpan{{Start: 24, End: 27, Index: 1, Label: 2}}},
			},
			wantLinks: []Link{{Index: 1, URL: "https://x.org/", Text: "X"}},
		},
		{
			name:  "全角を含むリンク範囲",
			src:   `<p>日本<a href="https://e.x/">リンク</a></p>`,
			width: 80,
			wantLines: []Line{
				{Text: "日本01リンク", Links: []LinkSpan{{Start: 4, End: 12, Index: 1, Label: 2}}},
			},
			wantLinks: []Link{{Index: 1, URL: "https://e.x/", Text: "リンク"}},
		},
		{
			name:  "絵文字の直後のリンク範囲は表示幅から始まる",
			src:   `<p>🚀<a href="https://e.x/">Go</a></p>`,
			width: 80,
			wantLines: []Line{
				{Text: "🚀01Go", Links: []LinkSpan{{Start: 2, End: 6, Index: 1, Label: 2}}},
			},
			wantLinks: []Link{{Index: 1, URL: "https://e.x/", Text: "Go"}},
		},
		{
			name:  "折り返したリンクは各行に範囲",
			src:   `<p>xx <a href="https://e.x/">hello world</a></p>`,
			width: 9,
			wantLines: []Line{
				{Text: "xx"},
				{Text: "01hello", Links: []LinkSpan{{Start: 0, End: 7, Index: 1, Label: 2}}, Wrapped: true, WrapSpace: true},
				{Text: "world", Links: []LinkSpan{{Start: 0, End: 5, Index: 1}}, Wrapped: true, WrapSpace: true},
			},
			wantLinks: []Link{{Index: 1, URL: "https://e.x/", Text: "hello world"}},
		},
		{
			name:  "表の中のリンク",
			src:   `<table><tr><td><a href="https://a.example/">A</a></td><td>B</td></tr></table>`,
			width: 80,
			wantLines: []Line{
				{Text: "01A │ B", Links: []LinkSpan{{Start: 0, End: 3, Index: 1, Label: 2}}},
			},
			wantLinks: []Link{{Index: 1, URL: "https://a.example/", Text: "A"}},
		},
		{
			name:  "pre の中のリンク",
			src:   `<pre>see <a href="https://e.x/">here</a></pre>`,
			width: 80,
			wantLines: []Line{
				{Text: "see 01here", Links: []LinkSpan{{Start: 4, End: 10, Index: 1, Label: 2}}},
			},
			wantLinks: []Link{{Index: 1, URL: "https://e.x/", Text: "here"}},
		},
		{
			name:  "画像リンクは alt を使う",
			src:   `<a href="https://e.x/"><img src="logo.png" alt="Logo"></a>`,
			width: 80,
			wantLines: []Line{
				{Text: "01Logo", Links: []LinkSpan{{Start: 0, End: 6, Index: 1, Label: 2}}},
			},
			wantLinks: []Link{{Index: 1, URL: "https://e.x/", Text: "Logo"}},
		},
		{
			name:  "リンク内のブロック要素で番号と本文が分かれない",
			src:   `<a href="https://e.x/"><div>Card</div></a>`,
			width: 80,
			wantLines: []Line{
				{Text: "01Card", Links: []LinkSpan{{Start: 0, End: 6, Index: 1, Label: 2}}},
			},
			wantLinks: []Link{{Index: 1, URL: "https://e.x/", Text: "Card"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page := renderString(t, tt.src, base, false, tt.width)
			if !reflect.DeepEqual(page.Lines, tt.wantLines) {
				t.Errorf("Lines = %#v, want %#v", page.Lines, tt.wantLines)
			}
			if !reflect.DeepEqual(page.Links, tt.wantLinks) {
				t.Errorf("Links = %#v, want %#v", page.Links, tt.wantLinks)
			}
		})
	}
}

func TestRenderLinkNumberDigits(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 100; i++ {
		fmt.Fprintf(&b, `<a href="/p%d">L%d</a> `, i, i)
	}
	page := renderString(t, b.String(), mustParseURL(t, "https://e.x/"), false, 0)
	if len(page.Links) != 100 {
		t.Fatalf("len(Links) = %d, want 100", len(page.Links))
	}
	last := page.Links[99]
	if last.Index != 100 || last.URL != "https://e.x/p100" || last.Text != "L100" {
		t.Errorf("Links[99] = %#v", last)
	}
	if len(page.Lines) != 1 {
		t.Fatalf("len(Lines) = %d, want 1", len(page.Lines))
	}
	text := page.Lines[0].Text
	tests := []struct {
		sub  string
		want bool
	}{
		{"001L1 ", true},
		{"009L9 ", true},
		{"010L10 ", true},
		{"099L99 ", true},
		{"100L100", true},
		{"[", false},
	}
	for _, tt := range tests {
		if got := strings.Contains(text, tt.sub); got != tt.want {
			t.Errorf("Contains(%q) = %v, want %v", tt.sub, got, tt.want)
		}
	}
	if n := len(page.Lines[0].Links); n != 100 {
		t.Errorf("len(spans) = %d, want 100", n)
	}
}

func TestRenderBaseHref(t *testing.T) {
	doc := mustParseURL(t, "https://example.com/dir/page.html")
	tests := []struct {
		name string
		src  string
		base *url.URL
		want []string
	}{
		{
			name: "絶対URLの base",
			src:  `<head><base href="https://cdn.example.org/root/"></head><a href="x.html">X</a><a href="/abs">A</a><a href="https://other.example/">O</a>`,
			base: doc,
			want: []string{"https://cdn.example.org/root/x.html", "https://cdn.example.org/abs", "https://other.example/"},
		},
		{
			name: "相対URLの base は文書URLで解決",
			src:  `<head><base href="/other/"></head><a href="x.html">X</a>`,
			base: doc,
			want: []string{"https://example.com/other/x.html"},
		},
		{
			name: "最初の base href を使う",
			src:  `<head><base target="_blank"><base href="/first/"><base href="/second/"></head><a href="x.html">X</a>`,
			base: doc,
			want: []string{"https://example.com/first/x.html"},
		},
		{
			name: "文書URLなしでも絶対URLの base は使う",
			src:  `<base href="https://cdn.example.org/root/"><a href="x.html">X</a>`,
			want: []string{"https://cdn.example.org/root/x.html"},
		},
		{
			name: "辿れないスキームの base は無視",
			src:  `<base href="javascript:void(0)/"><a href="x.html">X</a>`,
			base: doc,
			want: []string{"https://example.com/dir/x.html"},
		},
		{
			name: "template 内の base は使わない",
			src:  `<head><template><base href="https://evil.example/"></template></head><a href="x.html">X</a>`,
			base: doc,
			want: []string{"https://example.com/dir/x.html"},
		},
		{
			name: "body の template 内の base も使わず、後の base を使う",
			src:  `<body><template><base href="https://evil.example/"></template><base href="/ok/"><a href="x.html">X</a></body>`,
			base: doc,
			want: []string{"https://example.com/ok/x.html"},
		},
		{
			name: "header 内の最初の base を使う",
			src:  `<header><base href="/assets/"></header><base href="/later/"><a href="x.html">X</a>`,
			base: doc,
			want: []string{"https://example.com/assets/x.html"},
		},
		{
			name: "base がなければ文書URL",
			src:  `<a href="x.html">X</a>`,
			base: doc,
			want: []string{"https://example.com/dir/x.html"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page := renderString(t, tt.src, tt.base, false, 80)
			var got []string
			for _, l := range page.Links {
				got = append(got, l.URL)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("link URLs = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRenderDeepNesting(t *testing.T) {
	tests := []struct {
		name string
		tag  string
		n    int
	}{
		{"div", "div", 5000},
		{"span", "span", 50000},
		{"ul", "ul", 3000},
		{"blockquote", "blockquote", 3000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := "<p>top</p>" + strings.Repeat("<"+tt.tag+">", tt.n) + "deep" + strings.Repeat("</"+tt.tag+">", tt.n)
			for _, contentOnly := range []bool{false, true} {
				page, err := Render(strings.NewReader(src), nil, contentOnly, 80)
				if err != nil {
					t.Fatalf("contentOnly=%v: Render: %v", contentOnly, err)
				}
				text := strings.Join(lineTexts(page), "\n")
				if !strings.Contains(text, "top") {
					t.Errorf("contentOnly=%v: 浅い部分が表示されない: %q", contentOnly, text)
				}
				// 深さ上限を超えた部分は辿らない
				if strings.Contains(text, "deep") {
					t.Errorf("contentOnly=%v: 深さ上限を超えた部分が表示された", contentOnly)
				}
			}
		})
	}
}

func TestRenderLineLimit(t *testing.T) {
	src := strings.Repeat("x<br>", MaxLines+10)
	page := renderString(t, src, nil, false, 80)
	if len(page.Lines) != MaxLines {
		t.Errorf("len(Lines) = %d, want %d", len(page.Lines), MaxLines)
	}

	// 1段落が上限を超える行に折り返される場合も打ち切る
	src = "<p>" + strings.Repeat("a ", MaxLines+10) + "</p>"
	page = renderString(t, src, nil, false, 1)
	if len(page.Lines) != MaxLines {
		t.Errorf("折り返し: len(Lines) = %d, want %d", len(page.Lines), MaxLines)
	}
}

func TestWrapCellsLimit(t *testing.T) {
	cells := make([]cell, 1000)
	for i := range cells {
		cells[i] = cell{r: 'a'}
	}
	for _, limit := range []int{0, 1, 10} {
		if lines, _, _ := wrapCells(cells, 1, "", "", limit, MaxCells); len(lines) != limit {
			t.Errorf("limit %d: len = %d, want %d", limit, len(lines), limit)
		}
	}
	// 2行目以降の字下げで1文字に2行確定する場合も limit を超えない
	var two []cell
	for _, r := range "a bcde" {
		two = append(two, cell{r: r})
	}
	if lines, _, _ := wrapCells(two, 5, "", "    ", 1, MaxCells); len(lines) != 1 {
		t.Errorf("2行確定: len = %d, want 1", len(lines))
	}
}

func TestWrapCellsCellLimit(t *testing.T) {
	var cells []cell
	for _, r := range "aaa bbb ccc" {
		cells = append(cells, cell{r: r})
	}
	// 字下げ込みで "aaa"(3) + "  bbb"(5) = 8 まで収まり、"  ccc" は収まる分だけ残す
	lines, used, ok := wrapCells(cells, 5, "", "  ", MaxLines, 11)
	want := []string{"aaa", "  bbb", "  c"}
	if got := lineTexts(&Page{Lines: lines}); !reflect.DeepEqual(got, want) || used != 11 || ok {
		t.Errorf("got %q, used %d, ok %v; want %q, 11, false", got, used, ok, want)
	}

	// 収まれば打ち切らない
	if lines, used, ok := wrapCells(cells, 0, "", "", MaxLines, 11); len(lines) != 1 || used != 11 || !ok {
		t.Errorf("収まる: len %d, used %d, ok %v", len(lines), used, ok)
	}
	// 折り返さない場合も長すぎる行は予算までで切り詰める
	if lines, used, ok := wrapCells(cells, 0, "", "", MaxLines, 5); len(lines) != 1 || lines[0].Text != "aaa b" || used != 5 || ok {
		t.Errorf("折り返しなし: %q, used %d, ok %v", lineTexts(&Page{Lines: lines}), used, ok)
	}
}

func TestRenderWrapStopsAtBudget(t *testing.T) {
	// 既に確定した行の分だけ、長い段落の折り返し行数が減る
	src := strings.Repeat("x<br>", MaxLines-5) + "<p>" + strings.Repeat("a", 3*MaxLines) + "</p>"
	page := renderString(t, src, nil, false, 1)
	if n := len(page.Lines); n != MaxLines {
		t.Fatalf("len(Lines) = %d, want %d", n, MaxLines)
	}
	if got := page.Lines[MaxLines-1].Text; got != "a" {
		t.Errorf("last line = %q, want %q", got, "a")
	}

	// 幅1・空白なしの長い段落も MaxLines で打ち切る
	page = renderString(t, "<p>"+strings.Repeat("a", 3*MaxLines)+"</p>", nil, false, 1)
	if n := len(page.Lines); n != MaxLines {
		t.Errorf("幅1: len(Lines) = %d, want %d", n, MaxLines)
	}
}

func TestRenderPreLimits(t *testing.T) {
	// タブを大量に含む1行は maxPreCells 桁で切り捨てる
	page := renderString(t, "<pre>a"+strings.Repeat("\t", 10000)+"z</pre>", nil, false, 80)
	if len(page.Lines) != 1 {
		t.Fatalf("len(Lines) = %d, want 1", len(page.Lines))
	}
	if w := DisplayWidth(page.Lines[0].Text); w > maxPreCells {
		t.Errorf("width = %d, want <= %d", w, maxPreCells)
	}
	if strings.Contains(page.Lines[0].Text, "z") {
		t.Errorf("上限を超えた文字が残っている")
	}

	// 全角文字でも表示幅で上限を守る
	page = renderString(t, "<pre>"+strings.Repeat("あ", maxPreCells)+"</pre>", nil, false, 80)
	if w := DisplayWidth(page.Lines[0].Text); w != maxPreCells {
		t.Errorf("全角: width = %d, want %d", w, maxPreCells)
	}

	// 行数も残りの予算で打ち切る
	src := strings.Repeat("x<br>", MaxLines-5) + "<pre>" + strings.Repeat("p\n", 100) + "</pre>"
	page = renderString(t, src, nil, false, 80)
	if n := len(page.Lines); n > MaxLines {
		t.Errorf("len(Lines) = %d, want <= %d", n, MaxLines)
	}
	if got := page.Lines[len(page.Lines)-1].Text; got != "p" {
		t.Errorf("last line = %q, want %q", got, "p")
	}
}

func totalWidth(page *Page) int {
	total := 0
	for _, l := range page.Lines {
		total += DisplayWidth(l.Text)
	}
	return total
}

func TestRenderCellLimit(t *testing.T) {
	// タブを大量に含む複数行の pre は、行ごとの上限内でも合計が MaxCells で打ち切られる
	const rows = 1000 // 1行 maxPreCells 桁なので合計は MaxCells を超える
	src := "<pre>" + strings.Repeat(strings.Repeat("\t", 600)+"x\n", rows) + "</pre><p>after</p>"
	page := renderString(t, src, nil, false, 80)
	if total := totalWidth(page); total > MaxCells {
		t.Errorf("total width = %d, want <= %d", total, MaxCells)
	}
	if len(page.Lines) == 0 || len(page.Lines) >= rows {
		t.Errorf("len(Lines) = %d, want 1..%d", len(page.Lines), rows-1)
	}
	if strings.Contains(strings.Join(lineTexts(page), "\n"), "after") {
		t.Errorf("予算に達した後も出力が続いた")
	}

	// 深い字下げで折り返す段落も、字下げを含めた合計が MaxCells で打ち切られる
	const levels = 200 // 字下げ 400 桁
	src = strings.Repeat("<ul><li>", levels) + strings.Repeat("a ", 30000) + strings.Repeat("</li></ul>", levels) + "<p>after</p>"
	page = renderString(t, src, nil, false, 80)
	if total := totalWidth(page); total > MaxCells {
		t.Errorf("字下げ: total width = %d, want <= %d", total, MaxCells)
	}
	if len(page.Lines) == 0 || len(page.Lines) >= 30000 {
		t.Errorf("字下げ: len(Lines) = %d, want 1..29999", len(page.Lines))
	}
	if strings.Contains(strings.Join(lineTexts(page), "\n"), "after") {
		t.Errorf("字下げ: 予算に達した後も出力が続いた")
	}
}

func TestRenderResolveLimits(t *testing.T) {
	// base の URL が maxResolveBaseBytes を超えると、相対リンクの解決を一切試みない（絶対URLは辿れる）
	hugeBase := "https://e.x/" + strings.Repeat("a", 100000) + "/"
	var b strings.Builder
	b.WriteString(`<base href="` + hugeBase + `">`)
	const n = 100
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, `<a href="p%d">L%d</a> `, i, i)
	}
	b.WriteString(`<a href="https://ok.example/">OK</a>`)
	page := renderString(t, b.String(), nil, false, 0)
	want := []Link{{Index: 1, URL: "https://ok.example/", Text: "OK"}}
	if !reflect.DeepEqual(page.Links, want) {
		t.Errorf("Links = %d 件, want %#v", len(page.Links), want)
	}
	if text := strings.Join(lineTexts(page), "\n"); !strings.Contains(text, fmt.Sprintf(" L%d ", n-1)) {
		t.Errorf("相対リンクの文字列が通常テキストとして残っていない")
	}
	rd := &renderer{base: mustParseURL(t, hugeBase), baseLen: len(hugeBase)}
	for i := 0; i < n; i++ {
		if _, ok := rd.resolve(fmt.Sprintf("p%d", i)); ok {
			t.Fatalf("巨大な base で相対リンク p%d を解決した", i)
		}
	}
	if rd.resolveBytes != 0 {
		t.Errorf("resolveBytes = %d, want 0", rd.resolveBytes)
	}

	// 解決後のURLが短くても、解決に使った base と href のバイト数の累計は maxResolveBytes まで
	const base = "https://e.x/dir/"
	// "./" は解決すると消える。1件約20KBなので累計は上限を超える
	dots := "/" + strings.Repeat("./", 10000)
	const m = 300
	b.Reset()
	for i := 0; i < m; i++ {
		fmt.Fprintf(&b, `<a href="%sp%d">L%d</a> `, dots, i, i)
	}
	page = renderString(t, b.String(), mustParseURL(t, base), false, 0)
	if len(page.Links) == 0 || len(page.Links) >= m {
		t.Fatalf("len(Links) = %d, want 1..%d", len(page.Links), m-1)
	}
	cost := func(i int) int { return len(base) + len(fmt.Sprintf("%sp%d", dots, i)) }
	total := 0
	for i := range page.Links {
		if want := fmt.Sprintf("https://e.x/p%d", i); page.Links[i].URL != want {
			t.Fatalf("Links[%d].URL = %q, want %q", i, page.Links[i].URL, want)
		}
		total += cost(i)
	}
	if total > maxResolveBytes || total+cost(len(page.Links)) <= maxResolveBytes {
		t.Errorf("解決したリンク %d 件の累計 %d バイトが上限 %d で打ち切られていない", len(page.Links), total, maxResolveBytes)
	}
	if text := strings.Join(lineTexts(page), "\n"); !strings.Contains(text, fmt.Sprintf(" L%d ", m-2)) {
		t.Errorf("上限を超えたリンクの文字列が通常テキストとして残っていない")
	}
}

func TestRenderURLLimits(t *testing.T) {
	// 解決後に maxURLBytes を超えるリンクは番号を付けずに通常テキストにする
	// （base 自体は maxResolveBaseBytes 以内なので解決は試みる）
	long := "https://e.x/" + strings.Repeat("a", maxResolveBaseBytes-100) + "/"
	src := `<base href="` + long + `"><p><a href="` + strings.Repeat("x", 200) + `">Long</a> <a href="https://short.example/">S</a></p>`
	page := renderString(t, src, nil, false, 0)
	want := []Link{{Index: 1, URL: "https://short.example/", Text: "S"}}
	if !reflect.DeepEqual(page.Links, want) {
		t.Errorf("Links = %#v, want %#v", page.Links, want)
	}
	if got := lineTexts(page); !reflect.DeepEqual(got, []string{"Long 01S"}) {
		t.Errorf("lines = %q", got)
	}

	// 保持する URL の総バイト数は maxTotalURLBytes まで
	base := "https://e.x/" + strings.Repeat("b", 1000) + "/"
	var b strings.Builder
	b.WriteString(`<base href="` + base + `">`)
	const n = 6000 // 1件約1KBなので総量は上限を超える
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, `<a href="p%d">L%d</a> `, i, i)
	}
	page = renderString(t, b.String(), nil, false, 0)
	total := 0
	for _, l := range page.Links {
		total += len(l.URL)
	}
	if total > maxTotalURLBytes {
		t.Errorf("total URL bytes = %d, want <= %d", total, maxTotalURLBytes)
	}
	if len(page.Links) == 0 || len(page.Links) >= n {
		t.Fatalf("len(Links) = %d, want 1..%d", len(page.Links), n-1)
	}
	text := strings.Join(lineTexts(page), "\n")
	last := fmt.Sprintf(" L%d ", n-2)
	if !strings.Contains(text, last) {
		t.Errorf("上限を超えたリンクの文字列 %q が通常テキストとして残っていない", last)
	}
}

func TestRenderTotalURLBytesAbsolute(t *testing.T) {
	// 絶対URLは解決予算を使わないので、長い絶対URLのリンクが多数あれば保持量（総バイト数）の上限で打ち切られる
	long := strings.Repeat("c", 4000)
	target := func(i int) string { return fmt.Sprintf("https://e.x/%s/p%d", long, i) }
	const n = 2000 // 1件約4KBなので総量は上限を超える
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, `<a href="%s">L%d</a> `, target(i), i)
	}
	base := mustParseURL(t, "https://e.x/")
	page := renderString(t, b.String(), base, false, 0)
	if len(page.Links) == 0 || len(page.Links) >= n {
		t.Fatalf("len(Links) = %d, want 1..%d", len(page.Links), n-1)
	}
	total := 0
	for i, l := range page.Links {
		if l.URL != target(i) {
			t.Fatalf("Links[%d].URL = %q", i, l.URL)
		}
		total += len(l.URL)
	}
	k := len(page.Links)
	if total > maxTotalURLBytes || total+len(target(k)) <= maxTotalURLBytes {
		t.Errorf("保持したリンク %d 件の総量 %d バイトが上限 %d で打ち切られていない", k, total, maxTotalURLBytes)
	}
	if text := strings.Join(lineTexts(page), "\n"); !strings.Contains(text, fmt.Sprintf(" L%d ", k)) {
		t.Errorf("上限を超えたリンクの文字列が通常テキストとして残っていない")
	}

	// 同じリンクをすべて解決しても解決予算は使わない
	rd := &renderer{base: base, baseLen: len(base.String())}
	for i := 0; i < n; i++ {
		if _, ok := rd.resolve(target(i)); !ok {
			t.Fatalf("絶対URL %d を解決できない", i)
		}
	}
	if rd.resolveBytes != 0 {
		t.Errorf("resolveBytes = %d, want 0", rd.resolveBytes)
	}
}

func TestRenderCombiningLimit(t *testing.T) {
	// 1つの基底文字に続く結合文字は MaxCombining 個までにして、残りは捨てる
	comb := strings.Repeat("́", 1000)
	kept := strings.Repeat("́", MaxCombining)
	tests := []struct {
		name     string
		src      string
		want     string
		wantLink string
	}{
		{"段落", "<p>a" + comb + "b" + comb + "</p>", "a" + kept + "b" + kept, ""},
		{"pre", "<pre>a" + comb + "\nb" + comb + "</pre>", "a" + kept + "\nb" + kept, ""},
		{"リンク", `<p><a href="https://e.x/">x` + comb + `</a></p>`, "01x" + kept, "x" + kept},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page := renderString(t, tt.src, nil, false, 80)
			if got := strings.Join(lineTexts(page), "\n"); got != tt.want {
				t.Errorf("結合文字 %d 個が残った, want 基底文字あたり %d 個", strings.Count(got, "́"), MaxCombining)
			}
			if tt.wantLink != "" && (len(page.Links) != 1 || page.Links[0].Text != tt.wantLink) {
				t.Errorf("リンク文字列の結合文字が制限されていない")
			}
		})
	}
}

func TestRenderParagraphLimit(t *testing.T) {
	// 1段落が maxParagraphCells セルを超えたら先頭から切り詰めて折り返し、後続の要素の処理も続ける
	const n = 1100000
	const width = 80
	page := renderString(t, "<p>"+strings.Repeat("a", n)+"</p><p>after</p>", nil, false, width)
	lines := lineTexts(page)
	if want := maxParagraphCells/width + 2; len(lines) != want { // 空行と "after" の分
		t.Fatalf("len(Lines) = %d, want %d", len(lines), want)
	}
	if lines[0] != strings.Repeat("a", width) {
		t.Errorf("Lines[0] = %q", lines[0])
	}
	if got := lines[len(lines)-1]; got != "after" {
		t.Errorf("last line = %q, want %q", got, "after")
	}
	if total := totalWidth(page) - len("after"); total != maxParagraphCells {
		t.Errorf("段落の表示幅 = %d, want %d", total, maxParagraphCells)
	}
}

func TestPushParagraphLimit(t *testing.T) {
	// 組み立て中の段落は追加の時点で maxParagraphCells セルまでに抑え、入力サイズまで膨らませない
	for _, pre := range []int{0, 1} {
		rd := &renderer{pre: pre}
		rd.addText(strings.Repeat("a", maxParagraphCells+100000))
		if len(rd.runs) != maxParagraphCells {
			t.Errorf("pre=%d: len(runs) = %d, want %d", pre, len(rd.runs), maxParagraphCells)
		}
		if rd.push(cell{r: 'b'}) {
			t.Errorf("pre=%d: 上限到達後の push が true を返した", pre)
		}
		if len(rd.runs) != maxParagraphCells {
			t.Errorf("pre=%d: 上限到達後に len(runs) = %d", pre, len(rd.runs))
		}
	}
}

func TestRenderPreParagraphLimit(t *testing.T) {
	// <pre> も同じ上限で切り詰める（各行は maxPreCells 桁まで）
	row := strings.Repeat("a", 999) + "\n" // 改行を含めて 1000 セル
	n := maxParagraphCells/len(row) + 100
	page := renderString(t, "<pre>"+strings.Repeat(row, n)+"</pre><p>after</p>", nil, false, 0)
	lines := lineTexts(page)
	if want := maxParagraphCells/len(row) + 2; len(lines) != want { // 空行と "after" の分
		t.Fatalf("len(Lines) = %d, want %d", len(lines), want)
	}
	if got := lines[len(lines)-1]; got != "after" {
		t.Errorf("last line = %q, want %q", got, "after")
	}
}

func TestRenderLinkAfterParagraphLimit(t *testing.T) {
	// 段落が上限に達した後のリンクは登録せず、表示される番号と Page.Links を一致させる
	base := mustParseURL(t, "https://e.x/")
	src := "<p>" + strings.Repeat("a", maxParagraphCells-20) +
		`<a href="/before">B</a>` + strings.Repeat("c", 100) +
		`<a href="/after">A</a></p><p><a href="/next">N</a></p>`
	page := renderString(t, src, base, false, 0)
	wantURLs := []string{"https://e.x/before", "https://e.x/next"}
	var urls []string
	for i, l := range page.Links {
		if l.Index != i+1 {
			t.Errorf("Links[%d].Index = %d", i, l.Index)
		}
		urls = append(urls, l.URL)
	}
	if !reflect.DeepEqual(urls, wantURLs) {
		t.Fatalf("Links = %v, want %v", urls, wantURLs)
	}
	text := strings.Join(lineTexts(page), "\n")
	for _, label := range []string{"01B", "02N"} {
		if !strings.Contains(text, label) {
			t.Errorf("%q が表示されていない", label)
		}
	}
	if strings.Contains(text, "03") {
		t.Errorf("登録されていない番号が表示された")
	}
	// 行内のリンク範囲もすべて Page.Links のリンクを指す
	for _, l := range page.Lines {
		for _, s := range l.Links {
			if s.Index < 1 || s.Index > len(page.Links) {
				t.Errorf("LinkSpan.Index = %d が Page.Links にない", s.Index)
			}
		}
	}
}

func TestRenderLinkLabelAtParagraphLimit(t *testing.T) {
	// 番号ラベルが途中で切れる位置のリンクも登録しない
	src := "<p>" + strings.Repeat("a", maxParagraphCells-1) + `<a href="https://e.x/">x</a></p>`
	page := renderString(t, src, nil, false, 0)
	if len(page.Links) != 0 {
		t.Errorf("len(Links) = %d, want 0", len(page.Links))
	}
	if text := strings.Join(lineTexts(page), "\n"); strings.Contains(text, "0") {
		t.Errorf("切れた番号ラベルが表示された")
	}
}

// checkShownLinks は Page.Links の各リンクの番号が1から順に振られ、その番号ラベルがリンク範囲内に
// 完全な形で表示されていることと、行内のリンク範囲がすべて Page.Links のリンクを指すことを確かめる。
func checkShownLinks(t *testing.T, page *Page) {
	t.Helper()
	shown := make([]bool, len(page.Links))
	for _, l := range page.Lines {
		for _, s := range l.Links {
			if s.Index < 1 || s.Index > len(page.Links) {
				t.Errorf("LinkSpan.Index = %d が Page.Links にない", s.Index)
				continue
			}
			if strings.Contains(spanText(l.Text, s.Start, s.End), fmt.Sprintf("%0*d", page.LinkDigits, s.Index)) {
				shown[s.Index-1] = true
			}
		}
	}
	for i, l := range page.Links {
		if l.Index != i+1 {
			t.Errorf("Links[%d].Index = %d, want %d", i, l.Index, i+1)
		}
		if !shown[i] {
			t.Errorf("Links[%d]（%s）の番号ラベルが表示されていない", i, l.URL)
		}
	}
}

func linkURLs(page *Page) []string {
	var urls []string
	for _, l := range page.Links {
		urls = append(urls, l.URL)
	}
	return urls
}

func TestSpanText(t *testing.T) {
	tests := []struct {
		text       string
		start, end int
		want       string
	}{
		{"ab01cd", 2, 6, "01cd"},
		{"日本01x", 4, 7, "01x"},
		{"🚀01Go", 2, 6, "01Go"},
		{"が01x", 2, 5, "01x"},
		{"abc", 1, 2, "b"},
		{"abc", 3, 5, ""},
		{"abc", 2, 2, ""},
	}
	for _, tt := range tests {
		if got := spanText(tt.text, tt.start, tt.end); got != tt.want {
			t.Errorf("spanText(%q, %d, %d) = %q, want %q", tt.text, tt.start, tt.end, got, tt.want)
		}
	}
}

func TestRenderLinkHiddenInPre(t *testing.T) {
	// pre の1行が maxPreCells 桁に達した後のリンクは番号ラベルが表示されないので登録せず、
	// 後続のリンクの番号を詰めて振り直す
	for _, n := range []int{maxPreCells + 10, maxPreCells - 1} { // ラベル全体が切れる場合と途中で切れる場合
		src := "<pre>" + strings.Repeat("a", n) + `<a href="https://e.x/hidden">H</a>` + "\n" +
			`<a href="https://e.x/shown">S</a></pre>`
		page := renderString(t, src, nil, false, 80)
		checkShownLinks(t, page)
		want := []Link{{Index: 1, URL: "https://e.x/shown", Text: "S"}}
		if !reflect.DeepEqual(page.Links, want) {
			t.Errorf("n=%d: Links = %#v, want %#v", n, page.Links, want)
		}
		lines := lineTexts(page)
		if len(lines) != 2 || lines[1] != "01S" {
			t.Errorf("n=%d: 2行目 = %q, want %q", n, lines[1:], "01S")
		}
		if strings.Contains(lines[0], "0") {
			t.Errorf("n=%d: 切れた番号ラベルが残った", n)
		}
	}
}

func TestRenderLinkBeyondLineLimit(t *testing.T) {
	// MaxLines を超える位置のリンクは登録しない
	src := `<p><a href="https://e.x/first">F</a> ` + strings.Repeat("aaaaaaaa ", MaxLines+10) +
		`<a href="https://e.x/last">L</a></p>`
	page := renderString(t, src, nil, false, 10)
	if n := len(page.Lines); n != MaxLines {
		t.Fatalf("len(Lines) = %d, want %d", n, MaxLines)
	}
	checkShownLinks(t, page)
	if got, want := linkURLs(page), []string{"https://e.x/first"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Links = %v, want %v", got, want)
	}
}

func TestRenderLinkAtCellLimit(t *testing.T) {
	// MaxCells の境界で番号ラベルが切れるリンクは登録せず、残ったリンクの表示番号と Page.Links の順序を一致させる。
	// 1行目は maxPreCells 桁で切れるリンク、2行目は表示されるリンク、続いて maxPreCells 桁の行で
	// 予算を使い、最後の行のリンクの番号ラベルが途中で切れるようにする
	rest := MaxCells - maxPreCells - len("02F")
	rows := rest / maxPreCells
	rest -= rows * maxPreCells
	if rest < 3 {
		t.Fatalf("残りの予算 %d ではラベルの途中で切れない", rest)
	}
	src := "<pre>" + strings.Repeat("x", maxPreCells) + `<a href="https://e.x/hidden">H</a>` + "\n" +
		`<a href="https://e.x/first">F</a>` + "\n" +
		strings.Repeat(strings.Repeat("\t", maxPreCells/8)+"\n", rows) +
		strings.Repeat("b", rest-2) + `<a href="https://e.x/cut">C</a></pre>`
	page := renderString(t, src, nil, false, 80)
	if total := totalWidth(page); total > MaxCells {
		t.Errorf("total width = %d, want <= %d", total, MaxCells)
	}
	checkShownLinks(t, page)
	if got, want := linkURLs(page), []string{"https://e.x/first"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Links = %v, want %v", got, want)
	}
	lines := lineTexts(page)
	if lines[1] != "01F" {
		t.Errorf("Lines[1] = %q, want %q", lines[1], "01F")
	}
	if last := lines[len(lines)-1]; last != strings.Repeat("b", rest-2)+"C" {
		t.Errorf("最後の行の末尾 = %q", last[max(len(last)-10, 0):])
	}
}

func TestRenderLinkLimit(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= maxLinks+5; i++ {
		fmt.Fprintf(&b, `<a href="/p%d">L%d</a> `, i, i)
	}
	page := renderString(t, b.String(), mustParseURL(t, "https://e.x/"), false, 0)
	if len(page.Links) != maxLinks {
		t.Fatalf("len(Links) = %d, want %d", len(page.Links), maxLinks)
	}
	text := strings.Join(lineTexts(page), "\n")
	last := fmt.Sprintf("L%d", maxLinks+1)
	if !strings.Contains(text, " "+last+" ") {
		t.Errorf("上限を超えたリンクの文字列 %q が通常テキストとして残っていない", last)
	}
	if strings.Contains(text, fmt.Sprintf("[%d]", maxLinks+1)) {
		t.Errorf("上限を超えたリンクに番号が振られた")
	}
}

func TestRenderLineWidth(t *testing.T) {
	src := "<p>これは日本語と English が混在した、少し長めの段落です。折り返し幅を超えないことを確認します。</p>"
	for _, width := range []int{5, 10, 17, 30} {
		page := renderString(t, src, nil, false, width)
		for _, l := range page.Lines {
			if w := DisplayWidth(l.Text); w > width {
				t.Errorf("width %d: line %q has width %d", width, l.Text, w)
			}
		}
	}
}

func TestDisplayWidth(t *testing.T) {
	tests := []struct {
		s    string
		want int
	}{
		{"", 0},
		{"abc", 3},
		{"日本", 4},
		{"かな カナ", 9},
		{"Ａ", 2},
		{"ｱ", 1},
		{"é", 1},
		{"a​b", 2},
		{"😀", 2},
		{"🚀", 2},
		{"é", 1},
		{"が", 2},
	}
	for _, tt := range tests {
		if got := DisplayWidth(tt.s); got != tt.want {
			t.Errorf("DisplayWidth(%q) = %d, want %d", tt.s, got, tt.want)
		}
	}
}

func TestRuneWidthMatchesRunewidth(t *testing.T) {
	// tcell と同じく go-runewidth の既定の条件で判定する。East Asian Ambiguous の文字
	// （…、α、○、→ など）の幅は環境設定で変わるので、固定値ではなく runewidth.RuneWidth と比べる
	for _, r := range "a日ｱ😀́​…α○→é§" {
		if got, want := RuneWidth(r), runewidth.RuneWidth(r); got != want {
			t.Errorf("RuneWidth(%U) = %d, want %d", r, got, want)
		}
	}
}

func spanText(text string, start, end int) string {
	col, from, to := 0, -1, len(text)
	for i, r := range text {
		if col >= end {
			to = i
			break
		}
		if from < 0 && col >= start {
			from = i
		}
		col += RuneWidth(r)
	}
	if from < 0 {
		return ""
	}
	return text[from:to]
}

func TestLabelVisibilityRegressions(t *testing.T) {
	base := mustParseURL(t, "https://example.com/")
	for _, src := range []string{
		"<pre>" + strings.Repeat("x", 80) + `<a href="/a">x</a></pre>`,
	} {
		page := renderString(t, src, base, false, 80)
		if len(page.Links) != 0 {
			t.Errorf("hidden link retained: %v", page.Links)
		}
	}
}

func TestRenderSplitLabels(t *testing.T) {
	base := mustParseURL(t, "https://example.com/")
	for _, tt := range []struct {
		name, src string
		width     int
	}{
		{"wrap after prefix", `xx<a href="/a">x</a>`, 3},
		{"width narrower than label", `<a href="/a">x</a>`, 1},
		{"body resembles label", `xxxxx<a href="/a">01</a>`, 6},
	} {
		t.Run(tt.name, func(t *testing.T) {
			page := renderString(t, tt.src, base, false, tt.width)
			wantLinks := 0
			if tt.name == "wrap after prefix" || tt.name == "body resembles label" {
				wantLinks = 1
			}
			if len(page.Links) != wantLinks {
				t.Errorf("Links = %v, want %d links", page.Links, wantLinks)
			}
		})
	}
}

func TestRenderCellBudgetFallback(t *testing.T) {
	base := mustParseURL(t, "https://example.com/")
	page, err := renderWithCellBudget(strings.NewReader(`<a href="/a">hello</a>`), base, false, 80, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Links) != 0 || !reflect.DeepEqual(lineTexts(page), []string{"hello"}) {
		t.Errorf("fallback = %#v", page)
	}
}

func TestRenderManyHiddenLinks(t *testing.T) {
	base := mustParseURL(t, "https://example.com/")
	src := `<p><a href="/before">before</a></p><pre>` + strings.Repeat("x", maxPreCells) + strings.Repeat(`<a href="/a">x</a>`, maxLinks*10) + `</pre><p><a href="/after">after</a></p>`
	page := renderString(t, src, base, false, 80)
	checkShownLinks(t, page)
	want := []Link{{Index: 1, URL: "https://example.com/before", Text: "before"}, {Index: 2, URL: "https://example.com/after", Text: "after"}}
	if !reflect.DeepEqual(page.Links, want) {
		t.Errorf("Links = %v, want %v", page.Links, want)
	}
}

func TestRenderWorkBudgetAcrossPasses(t *testing.T) {
	base := mustParseURL(t, "https://example.com/")
	src := `<pre>xxxxx<a href="/a"><img alt="Logo"></a></pre><a href="/b">next</a>`
	// 整形済みテキストの右端で最初の番号が切れ、無効化後にもう一度描画する。
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	remaining := 1000
	first := &renderer{base: base, baseLen: len(base.String()), width: 5, disabled: map[int]bool{}, work: &remaining}
	first.walkChildren(doc)
	first.flush()
	missing := first.hiddenLinks(trimLines(first.lines))
	if len(missing) == 0 {
		t.Fatal("expected a split label")
	}
	firstCost := 1000 - remaining
	disabled := map[int]bool{}
	for _, seq := range missing {
		disabled[seq] = true
	}
	before := remaining
	second := &renderer{base: base, baseLen: len(base.String()), width: 5, disabled: disabled, work: &remaining}
	second.walkChildren(doc)
	second.flush()
	secondCost := before - remaining
	if len(second.links) != 1 || second.links[0].URL != "https://example.com/b" || len(second.hiddenLinks(trimLines(second.lines))) != 0 {
		t.Fatalf("second pass = %#v", second.links)
	}
	full, err := renderWithBudgets(strings.NewReader(src), base, false, 5, maxRenderCells, 1000)
	if err != nil || len(full.Links) != 1 || full.Links[0].URL != "https://example.com/b" {
		t.Fatalf("full budget: page=%#v err=%v", full, err)
	}
	budget := max(firstCost, secondCost)
	if budget >= firstCost+secondCost {
		t.Fatal("invalid test budget")
	}
	page, err := renderWithBudgets(strings.NewReader(src), base, false, 5, maxRenderCells, budget)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Links) != 0 || !strings.Contains(strings.ReplaceAll(strings.Join(lineTexts(page), ""), " ", ""), "Logo") {
		t.Fatalf("fallback = %#v", page)
	}
}

func TestRenderWorkBudgetStopsScanning(t *testing.T) {
	for _, src := range []string{"<p>" + strings.Repeat(" ", 1000) + "</p>", "<div>" + strings.Repeat("<script></script>", 1000) + "</div>"} {
		doc, err := html.Parse(strings.NewReader(src))
		if err != nil {
			t.Fatal(err)
		}
		remaining := 20
		rd := &renderer{work: &remaining}
		rd.walkChildren(doc)
		if !rd.stopped || remaining != 0 || rd.pushed > 1 {
			t.Fatalf("scan did not stop: stopped=%v remaining=%d cells=%d", rd.stopped, remaining, rd.pushed)
		}
		page, err := renderWithBudgets(strings.NewReader(`<a href="https://example.com/">link</a>`+src), nil, false, 80, maxRenderCells, 30)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Links) != 0 {
			t.Fatalf("expected fallback: %#v", page.Links)
		}
	}
}

func TestRenderSplitImageLinkKeepsAlt(t *testing.T) {
	page := renderString(t, `<a href="https://example.com/"><img alt="Logo"></a>`, nil, false, 1)
	if len(page.Links) != 0 || strings.Join(lineTexts(page), "") != "Logo" {
		t.Fatalf("page = %#v", page)
	}
	page, err := renderWithBudgets(strings.NewReader(`<a href="https://example.com/"><img alt="Logo"></a>`), nil, false, 80, maxRenderCells, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Links) != 0 || strings.Join(lineTexts(page), "") != "Logo" {
		t.Fatalf("fallback = %#v", page)
	}
}

func TestResolveChargesInputBytesBeforeParsing(t *testing.T) {
	base := mustParseURL(t, "https://example.com/")
	for _, href := range []string{
		"  https://example.com/" + strings.Repeat("x", 10000) + "  ",
		"https://example.com/" + strings.Repeat("x", 10000) + "%zz",
	} {
		t.Run(href[:8], func(t *testing.T) {
			cost := 1 + len(href)
			remaining := cost + 10
			rd := &renderer{base: base, baseLen: len(base.String()), work: &remaining}
			rd.resolve(href)
			if remaining != 10 || rd.stopped {
				t.Fatalf("remaining=%d stopped=%v", remaining, rd.stopped)
			}
			remaining = cost - 1
			rd = &renderer{base: base, baseLen: len(base.String()), work: &remaining}
			if _, ok := rd.resolve(href); ok || !rd.stopped || remaining != 0 {
				t.Fatalf("ok=%v stopped=%v remaining=%d", ok, rd.stopped, remaining)
			}
		})
	}
}

func TestRenderAbsoluteLinksWithHugeBase(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<base href="https://example.com/` + strings.Repeat("a", 1<<20) + `/">`)
	for i := 0; i < 50; i++ {
		fmt.Fprintf(&b, `<a href="https://other.example/a/../p%d">link</a> `, i)
	}
	page := renderString(t, b.String(), nil, false, 0)
	if len(page.Links) != 50 {
		t.Fatalf("links = %d, want 50", len(page.Links))
	}
	for i, link := range page.Links {
		if want := fmt.Sprintf("https://other.example/p%d", i); link.URL != want {
			t.Errorf("link %d = %q, want %q", i, link.URL, want)
		}
	}
}

func TestRenderNestedTableDepthLimit(t *testing.T) {
	root := &html.Node{Type: html.DocumentNode}
	parent := root
	for i := 0; i < maxDepth/3+1; i++ {
		for _, tag := range []atom.Atom{atom.Table, atom.Tr, atom.Td} {
			n := &html.Node{Type: html.ElementNode, DataAtom: tag, Data: tag.String()}
			parent.AppendChild(n)
			parent = n
		}
	}
	parent.AppendChild(&html.Node{Type: html.TextNode, Data: "TOO_DEEP"})
	rd := &renderer{}
	rd.walkChildren(root)
	rd.flush()
	for _, line := range rd.lines {
		if strings.Contains(line.Text, "TOO_DEEP") {
			t.Fatal("rendered text beyond the depth limit")
		}
	}
}

func TestRenderAttributeWorkBudgetDisabledAnchor(t *testing.T) {
	doc, err := html.Parse(strings.NewReader(`<a data-long="1234567890" href="https://example.com/">text</a>`))
	if err != nil {
		t.Fatal(err)
	}
	anchor := findElement(doc, atom.A)
	for _, disabled := range []bool{false, true} {
		remaining := 1 + len("data-long") + len("1234567890") - 1
		rd := &renderer{work: &remaining, disabled: map[int]bool{0: disabled}}
		rd.walk(anchor)
		if !rd.stopped || remaining != 0 {
			t.Errorf("disabled=%v: stopped=%v remaining=%d", disabled, rd.stopped, remaining)
		}
	}
}

func TestInvalidNavigationURL(t *testing.T) {
	page := renderString(t, `<a href="https://:443/">invalid</a>`, mustParseURL(t, "https://example.com/"), false, 80)
	if len(page.Links) != 0 {
		t.Fatalf("invalid link was numbered: %+v", page.Links)
	}
	got, ok := DocumentBase([]byte(`<base href="https://example.com:/">`), "https://example.com/start")
	if !ok || got != "https://example.com/start" {
		t.Fatalf("DocumentBase = %q, %v", got, ok)
	}
}

func TestRenderDeepBaseBeforeShallowBase(t *testing.T) {
	src := strings.Repeat("<div>", maxDepth-3) + `<base href="/first/">` + strings.Repeat("</div>", maxDepth-3) + `<base href="/later/"><a href="next">Next</a>`
	page := renderString(t, src, mustParseURL(t, "https://example.com/page"), false, 80)
	if len(page.Links) != 1 || page.Links[0].URL != "https://example.com/first/next" {
		t.Fatalf("links = %+v", page.Links)
	}
}

func TestRenderNarrowPrefixes(t *testing.T) {
	for _, src := range []string{`<h6>Title</h6>`, strings.Repeat("<ul><li>", 8) + "Title" + strings.Repeat("</li></ul>", 8)} {
		page := renderString(t, src, nil, false, 6)
		var text strings.Builder
		for _, line := range page.Lines {
			if DisplayWidth(line.Text) > 6 {
				t.Errorf("line too wide: %q", line.Text)
			}
			text.WriteString(strings.TrimSpace(line.Text))
		}
		if !strings.Contains(text.String(), "Title") {
			t.Errorf("body missing from %q", lineTexts(page))
		}
	}
}

func TestDocumentBaseBeyondDepthLimit(t *testing.T) {
	doc := &html.Node{Type: html.DocumentNode}
	parent := doc
	for i := 0; i <= maxDepth; i++ {
		child := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
		parent.AppendChild(child)
		parent = child
	}
	parent.AppendChild(&html.Node{Type: html.ElementNode, Data: "base", DataAtom: atom.Base, Attr: []html.Attribute{{Key: "href", Val: "/first/"}}})
	doc.AppendChild(&html.Node{Type: html.ElementNode, Data: "base", DataAtom: atom.Base, Attr: []html.Attribute{{Key: "href", Val: "/later/"}}})
	if got := documentBase(doc, mustParseURL(t, "https://example.com/page")).String(); got != "https://example.com/first/" {
		t.Fatalf("base = %q", got)
	}
}

func TestRenderLabelWrapAfterLongWord(t *testing.T) {
	base := mustParseURL(t, "https://example.com/")
	page := renderString(t, strings.Repeat("x", 79)+`<a href="/a">link</a>`, base, false, 80)
	lines := lineTexts(page)
	if len(lines) < 2 || !strings.HasPrefix(lines[1], "01") {
		t.Fatalf("lines = %q", lines)
	}
	if len(page.Links) != 1 || page.Links[0].URL != "https://example.com/a" {
		t.Fatalf("Links = %v", page.Links)
	}
}

func TestRenderDeepNestingFallback(t *testing.T) {
	cases := []struct {
		name  string
		open  string
		close string
		count int
	}{
		{"div", "<div>", "</div>", 600},
		{"table", "<table><tr><td>", "</td></tr></table>", 200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := `<!doctype html><html><head><title>深い  ページ</title><style>.a{color:red}</style><script>var secret=1;</script></head>` +
				`<body><template><title>無視タイトル</title>テンプレート内</template>` +
				`<nav>ナビゲーション</nav>` +
				`<p>先頭テキスト</p>` +
				strings.Repeat(tc.open, tc.count) + `TOO_DEEP` + strings.Repeat(tc.close, tc.count) +
				`<p>末尾テキスト <a href="https://example.com/next">リンク文言</a></p>` +
				`<p>制御` + "\x1b[31m" + `除去</p>` +
				`</body></html>`

			for _, contentOnly := range []bool{false, true} {
				page, err := Render(strings.NewReader(src), mustParseURL(t, "https://example.com/"), contentOnly, 80)
				if err != nil {
					t.Fatalf("contentOnly=%v: Render: %v", contentOnly, err)
				}
				if page.Title != "深い ページ" {
					t.Errorf("contentOnly=%v: Title = %q, want %q", contentOnly, page.Title, "深い ページ")
				}
				if len(page.Links) != 0 {
					t.Errorf("contentOnly=%v: フォールバック描画ではリンクを付けない想定: %+v", contentOnly, page.Links)
				}
				text := strings.Join(lineTexts(page), "\n")
				for _, want := range []string{"先頭テキスト", "末尾テキスト", "リンク文言", "制御[31m除去"} {
					if !strings.Contains(text, want) {
						t.Errorf("contentOnly=%v: %q が表示されない: %q", contentOnly, want, text)
					}
				}
				for _, unwanted := range []string{"TOO_DEEP", "color:red", "secret", "テンプレート内", "\x1b"} {
					if strings.Contains(text, unwanted) {
						t.Errorf("contentOnly=%v: %q が表示された: %q", contentOnly, unwanted, text)
					}
				}
				hasNav := strings.Contains(text, "ナビゲーション")
				if contentOnly && hasNav {
					t.Errorf("contentOnly=true で nav が表示された: %q", text)
				}
				if !contentOnly && !hasNav {
					t.Errorf("contentOnly=false で nav が表示されない: %q", text)
				}
			}
		})
	}
}

func TestRenderDeepNestingFallbackNonSeekableAndUnclosedHead(t *testing.T) {
	// </head> 省略かつ io.ReadSeeker でない入力でもフォールバック描画できること
	src := `<head><title>省略ヘッド</title><p>本文前</p>` +
		strings.Repeat("<div>", 600) + `TOO_DEEP` + strings.Repeat("</div>", 600) +
		`<p>本文後</p>`
	r := struct{ io.Reader }{strings.NewReader(src)}
	page, err := Render(r, nil, false, 80)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if page.Title != "省略ヘッド" {
		t.Errorf("Title = %q, want %q", page.Title, "省略ヘッド")
	}
	text := strings.Join(lineTexts(page), "\n")
	if !strings.Contains(text, "本文前") || !strings.Contains(text, "本文後") {
		t.Errorf("本文が欠落: %q", text)
	}
	if strings.Contains(text, "TOO_DEEP") {
		t.Errorf("深さ上限を超えた部分が表示された: %q", text)
	}
}

func TestRenderReadErrorNotMaskedByFallback(t *testing.T) {
	wantErr := errors.New("boom")
	_, err := Render(iotest.ErrReader(wantErr), nil, false, 80)
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}
}

func TestRenderDeepNestingFallbackWorkBudget(t *testing.T) {
	src := `<p>先頭</p>` + strings.Repeat("<div>", 600) + `TOO_DEEP` + strings.Repeat("</div>", 600) + `<p>末尾</p>`
	page, err := renderWithBudgets(strings.NewReader(src), nil, false, 80, maxRenderCells, 500)
	if err != nil {
		t.Fatalf("renderWithBudgets: %v", err)
	}
	text := strings.Join(lineTexts(page), "\n")
	if !strings.Contains(text, "先頭") {
		t.Errorf("先頭が表示されない: %q", text)
	}
	if strings.Contains(text, "末尾") {
		t.Errorf("処理量上限を超えて末尾まで処理された: %q", text)
	}
}

func TestRenderLinkDigits(t *testing.T) {
	base := mustParseURL(t, "https://e.x/")
	links := func(n int) string { return strings.Repeat(`<p><a href="/a">x</a></p>`, n) }
	hidden := `<pre>` + strings.Repeat("x", 80) + strings.Repeat(`<a href="/a">x</a>`, 50) + `</pre>`
	for _, tt := range []struct {
		name, src   string
		links       int
		digits      int
		first, last string
	}{
		{"99個までは2桁", links(99), 99, 2, "01x", "99x"},
		{"100個から3桁", links(100), 100, 3, "001x", "100x"},
		{"1000以降は4桁に伸びる", links(1000), 1000, 3, "001x", "1000x"},
		{"番号が画面に出ないリンクは数えない", links(99) + hidden + "<p>end</p>", 99, 2, "01x", "end"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			page := renderString(t, tt.src, base, false, 80)
			checkShownLinks(t, page)
			lines := lineTexts(page)
			if len(page.Links) != tt.links || page.LinkDigits != tt.digits || lines[0] != tt.first || lines[len(lines)-1] != tt.last {
				t.Errorf("links = %d, digits = %d, first = %q, last = %q", len(page.Links), page.LinkDigits, lines[0], lines[len(lines)-1])
			}
		})
	}
}

// 3桁で描き直しても、1回分の処理量で足りるページのリンクは無効にならない。
func TestRenderLinkDigitsKeepsBudget(t *testing.T) {
	links := func(n, budget int) int {
		src := strings.Repeat(`<p><a href="https://e.x/a">x</a></p>`, n)
		page, err := renderWithBudgets(strings.NewReader(src), nil, false, 80, maxRenderCells, budget)
		if err != nil {
			t.Fatal(err)
		}
		return len(page.Links)
	}
	budget := 100 // 2桁のまま1回で描ける処理量
	for links(99, budget) == 0 {
		budget += 100
	}
	if got := links(100, budget+100); got != 100 { // 増えたリンク1個分だけ足す
		t.Errorf("budget = %d: links = %d, want 100", budget+100, got)
	}
}
