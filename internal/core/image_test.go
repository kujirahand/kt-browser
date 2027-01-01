package core

import (
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func renderImages(t *testing.T, src string, width int) *Page {
	t.Helper()
	page, err := RenderWithImages(strings.NewReader(src), mustParseURL(t, "https://e.x/dir/"), false, width)
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func TestRenderWithImages(t *testing.T) {
	tests := []struct {
		name, src string
		lines     []string
		images    []Image
	}{
		{"段落の下に置く", `<p>a <img src="i.png" alt=" x  y "> b</p><p>c</p>`,
			[]string{"a [画像: x y] b", "", "c"}, []Image{{URL: "https://e.x/dir/i.png", Line: 0, Alt: "x y"}}},
		{"altなし", `<p><img src="/i.png"></p>`, []string{"[画像]"}, []Image{{URL: "https://e.x/i.png", Line: 0}}},
		{"飾りの画像は出さない", `<p>a<img src="/i.png" alt=""></p>`, []string{"a"}, nil},
		{"空白だけの alt は飾りではない", `<form><label><input type="checkbox" name="n"><img src="/i.png" alt=" "></label></form>`, []string{"F1[ ] n [画像]"}, []Image{{URL: "https://e.x/i.png", Line: 0}}},
		{"リンク内は飾りでも出す", `<a href="/"><img src="/i.png" alt=""></a>`, []string{"01[画像]"}, []Image{{URL: "https://e.x/i.png", Line: 0}}},
		{"遅延読み込み", `<img src="data:image/gif;base64,AAAA" data-src="/real.jpg" alt="r">`, []string{"[画像: r]"}, []Image{{URL: "https://e.x/real.jpg", Line: 0, Alt: "r"}}},
		{"取得できないURLは文字だけ", `<img src="file:///etc/passwd" alt="f">`, []string{"[画像: f]"}, nil},
		{"認証情報はURLから除く", `<img src="https://u:p@e.y/i.png" alt="f">`, []string{"[画像: f]"}, []Image{{URL: "https://e.y/i.png", Line: 0, Alt: "f"}}},
		{"認証情報らしい相対URLは記録しない", `<img src="/user:secret@host/i.png" alt="f">`, []string{"[画像: f]"}, nil},
		{"表の画像は表の下", `<table><tr><td><img src="/1.png" alt="1"><td>x<tr><td>y</table><p>z</p>`,
			[]string{"[画像: 1] │ x", "y", "", "z"}, []Image{{URL: "https://e.x/1.png", Line: 1, Alt: "1"}}},
		{"pre", "<pre>a\n<img src=/1.png alt=1>\nb</pre>", []string{"a", "[画像: 1]", "b"}, []Image{{URL: "https://e.x/1.png", Line: 2, Alt: "1"}}},
		{"先頭の空行を除いた位置", `<br><br><p><img src="/1.png" alt="1"></p>`, []string{"[画像: 1]"}, []Image{{URL: "https://e.x/1.png", Line: 0, Alt: "1"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page := renderImages(t, tt.src, 80)
			if got := lineTexts(page); !reflect.DeepEqual(got, tt.lines) {
				t.Errorf("lines = %q, want %q", got, tt.lines)
			}
			if !reflect.DeepEqual(page.Images, tt.images) {
				t.Errorf("images = %+v, want %+v", page.Images, tt.images)
			}
		})
	}
}

// 折り返した段落では、段落の途中ではなく最後の行の下に置く。
func TestRenderImageBelowWrappedParagraph(t *testing.T) {
	page := renderImages(t, `<p><img src="/i.png" alt="x"> aaaa bbbb cccc dddd</p>`, 10)
	if len(page.Images) != 1 || page.Images[0].Line != len(page.Lines)-1 || len(page.Lines) < 2 {
		t.Fatalf("images = %+v, lines = %q", page.Images, lineTexts(page))
	}
}

func TestRenderImageLimits(t *testing.T) {
	var b strings.Builder
	for i := range MaxImages + 10 {
		fmt.Fprintf(&b, `<p><img src="/%d.png" alt="n%d"></p>`, i, i)
	}
	page := renderImages(t, b.String(), 80)
	if len(page.Images) != MaxImages {
		t.Errorf("len(Images) = %d, want %d", len(page.Images), MaxImages)
	}
	if text := strings.Join(lineTexts(page), "\n"); !strings.Contains(text, fmt.Sprintf("n%d]", MaxImages+9)) {
		t.Error("上限を超えた画像の説明が表示されていない")
	}
	page = renderImages(t, strings.Repeat(`<p><img src="/i.png"></p>`, maxImageTags+10), 80)
	if len(page.Images) != maxImageTags {
		t.Errorf("同じ画像: len(Images) = %d, want %d", len(page.Images), maxImageTags)
	}
}

// 大きな data: URL を埋め込んだページでも、処理量の上限に達してリンクが無効にならない。
func TestRenderLargeDataURLKeepsLinks(t *testing.T) {
	src := strings.Repeat(`<img alt="d" src="data:image/png;base64,`+strings.Repeat("A", 4<<20)+`">`, 15) + `<a href="/a">a</a>`
	if page := renderImages(t, src, 80); len(page.Links) != 1 || len(page.Images) != 0 {
		t.Errorf("links = %d, images = %d", len(page.Links), len(page.Images))
	}
}

// 画像を使わない描画は、これまでの表示を変えない。
func TestRenderWithoutImagesIsUnchanged(t *testing.T) {
	page := renderString(t, `<p>a<img src="/i.png" alt="x">b <a href="/l"><img src="/i.png" alt="L"></a></p>`, mustParseURL(t, "https://e.x/"), false, 80)
	if got := lineTexts(page); !reflect.DeepEqual(got, []string{"ab 01L"}) || page.Images != nil {
		t.Errorf("lines = %q, images = %v", got, page.Images)
	}
}

// 画像の有無で行が増減しても、本文の文字数は行ごとに対応する。
func TestLineCharsIgnoreImages(t *testing.T) {
	src := `<br><p><img src="/1.png" alt="xyz"></p><h2>He ad</h2><ul><li><img src="/2.png"></li><li>it</li></ul><a href="/l"><img src="/3.png" alt="alt"></a><pre>a	b</pre>`
	nonzero := func(chars []int) (out []int) {
		for _, n := range chars {
			if n > 0 {
				out = append(out, n)
			}
		}
		return out
	}
	on := renderImages(t, src, 80)
	off := renderString(t, src, mustParseURL(t, "https://e.x/dir/"), false, 80)
	want := []int{4, 2, 2} // "Head"、"it"、"ab"
	for name, page := range map[string]*Page{"ON": on, "OFF": off} {
		if len(page.Chars) != len(page.Lines) || !reflect.DeepEqual(nonzero(page.Chars), want) {
			t.Errorf("%s: Chars = %v, want 0 以外が %v（lines = %q）", name, page.Chars, want, lineTexts(page))
		}
	}
}

func numberedImages(t *testing.T, src string, width int) *Page {
	t.Helper()
	base, _ := url.Parse("https://e.x/dir/")
	page, err := RenderPage(strings.NewReader(src), base, RenderOptions{ContentOnly: true, Images: true, ImageNumbers: true, Width: width, WrapPre: true})
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func TestImageNumbers(t *testing.T) {
	for _, tt := range []struct {
		name, src string
		width     int
		lines     []string
		numbers   []int
	}{
		{"順に付ける", `<p>a <img src=1.png alt=one> b <img src=2.png alt=two>`, 80, []string{"a m1[画像: one] b m2[画像: two]"}, []int{1, 2}},
		{"同じ画像は同じ番号", `<img src=1.png><img src=2.png alt=two><img src=1.png alt=one>`, 80, []string{"m1[画像]m2[画像: two]m1[画像: one]"}, []int{1, 2, 1}},
		{"取得できない画像には付けない", `<img src="data:image/gif;base64,AA" alt=d><img src=1.png alt=one>`, 80, []string{"[画像: d]m1[画像: one]"}, []int{1}},
		{"リンクの中", `<a href=/x><img src=1.png alt=one></a>`, 80, []string{"01m1[画像: one]"}, []int{1}},
		{"番号の途中で折り返さない", `<p>aaaaaaa<img src=1.png alt=one>`, 8, []string{"aaaaaaa", "m1[画像:", "one]"}, []int{1}},
		{"表の列名にある画像の番号を2か所に出さない", `<table><tr><th>a<img src=1.png alt=x><th>b<tr><td>cccccc<td>dddddd<tr><td>ee<td>ff</table>`, 12, nil, []int{1}},
		{"狭すぎて見えない番号", `<pre><img src=1.png alt=one></pre>`, 1, nil, []int{0}},
	} {
		page := numberedImages(t, tt.src, tt.width)
		if got := lineTexts(page); tt.lines != nil && !reflect.DeepEqual(got, tt.lines) {
			t.Errorf("%s: lines = %q", tt.name, got)
		}
		var numbers []int
		for _, img := range page.Images {
			numbers = append(numbers, img.Number)
		}
		if !reflect.DeepEqual(numbers, tt.numbers) {
			t.Errorf("%s: 番号 = %v, lines = %q", tt.name, numbers, lineTexts(page))
		}
		if n := strings.Count(strings.Join(lineTexts(page), "\n"), "m1"); tt.name[:6] == "表の" && n != 1 {
			t.Errorf("%s: %q", tt.name, lineTexts(page))
		}
	}
	page := numberedImages(t, `<h1>a<img src=1.png></h1><p>b<img src=1.png alt=one>c`, 80)
	if img, ok := page.NumberedImage(1); !ok || img.Alt != "one" || img.URL != "https://e.x/dir/1.png" || !page.HasNumberedImage() {
		t.Errorf("img = %+v", img)
	}
	if _, ok := page.NumberedImage(0); ok {
		t.Error("番号 0 の画像がある")
	}
	// 番号は本文ではないので、コピー・検索・見出しに含めない
	if got := SelectedText(page.Lines, TextPos{}, TextPos{Line: len(page.Lines), Col: LineEnd}); strings.Contains(got, "m1") {
		t.Errorf("コピー = %q", got)
	}
	if found, _ := Find(page.Lines, "b[画像: one]c"); len(found) != 1 {
		t.Errorf("検索 = %v", found)
	}
	if h := page.Headings(); len(h) != 1 || h[0].Text != "a[画像]" {
		t.Errorf("見出し = %+v", h)
	}
}

// 桁数は全体の枚数で決まるので、多いときは描き直す。リンクが100個以上ある場合や、リンクを無効にした場合でもそろえる。
func TestImageNumberDigits(t *testing.T) {
	var images strings.Builder
	for i := range 12 {
		fmt.Fprintf(&images, "<p><img src=%d.png alt=x>", i)
	}
	base := mustParseURL(t, "https://e.x/")
	opts := RenderOptions{Images: true, ImageNumbers: true, Width: 80}
	for name, src := range map[string]string{"画像だけ": images.String(), "リンクも多い": images.String() + strings.Repeat("<a href=/x>a</a> ", 120)} {
		page := numberedImages(t, src, 80)
		if page.ImageDigits != 2 || page.Lines[0].Text != "m01[画像: x]" || page.Images[11].Number != 12 {
			t.Errorf("%s: 桁数 = %d, %q", name, page.ImageDigits, page.Lines[0].Text)
		}
	}
	// セル数の上限に達すると、リンクを無効にして描き直す
	page, err := renderPage(strings.NewReader(images.String()+"<a href=/x>a</a>"), base, opts, 10, maxRenderWork)
	if err != nil || page.ImageDigits != 2 || len(page.Links) != 0 || page.Lines[0].Text != "m01[画像: x]" {
		t.Errorf("%v, %+v", err, page)
	}
	opts.ImageNumbers = false
	if page, err = RenderPage(strings.NewReader(images.String()), base, opts); err != nil || page.Lines[0].Text != "[画像: x]" {
		t.Errorf("番号なし: %v", err)
	}
}
