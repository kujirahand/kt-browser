package core

import (
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"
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
			want: []string{"Name | Age", "Alice | 30"},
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
			want:        []string{"## Main", "", "Text"},
		},
		{
			name:        "contentOnly で main がなければ article",
			src:         "<div>Outside</div><article><p>In</p></article>",
			contentOnly: true,
			want:        []string{"In"},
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
			name:  "相対リンクの解決と番号",
			src:   `<p>Go <a href="/a">Alpha</a> and <a href="b.html"> Beta</a>.</p>`,
			width: 80,
			wantLines: []Line{
				{Text: "Go [01]Alpha and [02]Beta.", Links: []LinkSpan{{Start: 3, End: 12, Index: 1}, {Start: 17, End: 25, Index: 2}}},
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
				{Text: "Mail JS Tel Data NoHref [01]X", Links: []LinkSpan{{Start: 24, End: 29, Index: 1}}},
			},
			wantLinks: []Link{{Index: 1, URL: "https://x.org/", Text: "X"}},
		},
		{
			name:  "全角を含むリンク範囲",
			src:   `<p>日本<a href="https://e.x/">リンク</a></p>`,
			width: 80,
			wantLines: []Line{
				{Text: "日本[01]リンク", Links: []LinkSpan{{Start: 4, End: 14, Index: 1}}},
			},
			wantLinks: []Link{{Index: 1, URL: "https://e.x/", Text: "リンク"}},
		},
		{
			name:  "折り返したリンクは各行に範囲",
			src:   `<p>xx <a href="https://e.x/">hello world</a></p>`,
			width: 10,
			wantLines: []Line{
				{Text: "xx"},
				{Text: "[01]hello", Links: []LinkSpan{{Start: 0, End: 9, Index: 1}}},
				{Text: "world", Links: []LinkSpan{{Start: 0, End: 5, Index: 1}}},
			},
			wantLinks: []Link{{Index: 1, URL: "https://e.x/", Text: "hello world"}},
		},
		{
			name:  "表の中のリンク",
			src:   `<table><tr><td><a href="https://a.example/">A</a></td><td>B</td></tr></table>`,
			width: 80,
			wantLines: []Line{
				{Text: "[01]A | B", Links: []LinkSpan{{Start: 0, End: 5, Index: 1}}},
			},
			wantLinks: []Link{{Index: 1, URL: "https://a.example/", Text: "A"}},
		},
		{
			name:  "pre の中のリンク",
			src:   `<pre>see <a href="https://e.x/">here</a></pre>`,
			width: 80,
			wantLines: []Line{
				{Text: "see [01]here", Links: []LinkSpan{{Start: 4, End: 12, Index: 1}}},
			},
			wantLinks: []Link{{Index: 1, URL: "https://e.x/", Text: "here"}},
		},
		{
			name:  "画像リンクは alt を使う",
			src:   `<a href="https://e.x/"><img src="logo.png" alt="Logo"></a>`,
			width: 80,
			wantLines: []Line{
				{Text: "[01]Logo", Links: []LinkSpan{{Start: 0, End: 8, Index: 1}}},
			},
			wantLinks: []Link{{Index: 1, URL: "https://e.x/", Text: "Logo"}},
		},
		{
			name:  "リンク内のブロック要素で番号と本文が分かれない",
			src:   `<a href="https://e.x/"><div>Card</div></a>`,
			width: 80,
			wantLines: []Line{
				{Text: "[01]Card", Links: []LinkSpan{{Start: 0, End: 8, Index: 1}}},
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
		{"[01]L1 ", true},
		{"[09]L9 ", true},
		{"[10]L10 ", true},
		{"[99]L99 ", true},
		{"[100]L100", true},
		{"[001]", false},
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
	}
	for _, tt := range tests {
		if got := DisplayWidth(tt.s); got != tt.want {
			t.Errorf("DisplayWidth(%q) = %d, want %d", tt.s, got, tt.want)
		}
	}
}
