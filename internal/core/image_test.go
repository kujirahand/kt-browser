package core

import (
	"fmt"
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
			[]string{"a [画像: x y] b", "", "c"}, []Image{{"https://e.x/dir/i.png", 0}}},
		{"altなし", `<p><img src="/i.png"></p>`, []string{"[画像]"}, []Image{{"https://e.x/i.png", 0}}},
		{"飾りの画像は出さない", `<p>a<img src="/i.png" alt=""></p>`, []string{"a"}, nil},
		{"空白だけの alt は飾りではない", `<form><label><input type="checkbox" name="n"><img src="/i.png" alt=" "></label></form>`, []string{"[F1][ ] n [画像]"}, []Image{{"https://e.x/i.png", 0}}},
		{"リンク内は飾りでも出す", `<a href="/"><img src="/i.png" alt=""></a>`, []string{"[01][画像]"}, []Image{{"https://e.x/i.png", 0}}},
		{"遅延読み込み", `<img src="data:image/gif;base64,AAAA" data-src="/real.jpg" alt="r">`, []string{"[画像: r]"}, []Image{{"https://e.x/real.jpg", 0}}},
		{"取得できないURLは文字だけ", `<img src="file:///etc/passwd" alt="f">`, []string{"[画像: f]"}, nil},
		{"認証情報はURLから除く", `<img src="https://u:p@e.y/i.png" alt="f">`, []string{"[画像: f]"}, []Image{{"https://e.y/i.png", 0}}},
		{"認証情報らしい相対URLは記録しない", `<img src="/user:secret@host/i.png" alt="f">`, []string{"[画像: f]"}, nil},
		{"表の画像は表の下", `<table><tr><td><img src="/1.png" alt="1"><td>x<tr><td>y</table><p>z</p>`,
			[]string{"[画像: 1] | x", "y", "", "z"}, []Image{{"https://e.x/1.png", 1}}},
		{"pre", "<pre>a\n<img src=/1.png alt=1>\nb</pre>", []string{"a", "[画像: 1]", "b"}, []Image{{"https://e.x/1.png", 2}}},
		{"先頭の空行を除いた位置", `<br><br><p><img src="/1.png" alt="1"></p>`, []string{"[画像: 1]"}, []Image{{"https://e.x/1.png", 0}}},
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
	if got := lineTexts(page); !reflect.DeepEqual(got, []string{"ab [01]L"}) || page.Images != nil {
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
