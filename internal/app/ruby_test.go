package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestShowRuby(t *testing.T) {
	a, _ := newTestApp(t, 40, 12)
	a.bookmarks.path = filepath.Join(t.TempDir(), "config.toml")
	a.res = htmlResult("https://h.test/", "<ruby>漢字<rt>かんじ</rt></ruby>")
	for _, c := range []struct{ value, want string }{{"true", "漢字(かんじ)"}, {"false", "漢字"}, {"bad", "漢字"}, {"true", "漢字(かんじ)"}} { // 誤りなら変えない
		writeFile(t, a.bookmarks.path, "[ui]\nshow_ruby = "+c.value+"\n")
		a.loadShowRuby()
		page, err := a.render(a.res, 40, nil)
		if err != nil || page.Lines[0].Text != c.want {
			t.Errorf("%s: 画面 = %v, %v", c.value, page.Lines, err)
		}
		if text, err := a.pageText(); err != nil || strings.TrimSpace(text) != c.want {
			t.Errorf("%s: テキスト = %q, %v", c.value, text, err)
		}
		if text, err := a.pageMarkdown(); err != nil || strings.TrimSpace(text) != c.want {
			t.Errorf("%s: Markdown = %q, %v", c.value, text, err)
		}
	}
}

// ルビの表示を変えて開き直しても、読んでいた段落から始まる。
func TestShowRubyKeepsPosition(t *testing.T) {
	var b strings.Builder
	for i := range 60 {
		fmt.Fprintf(&b, "<p>段落%d <ruby>漢字<rt>%s</rt></ruby>", i, strings.Repeat("かんじ", 20))
	}
	a, _ := newTestApp(t, 40, 12)
	a.res = htmlResult("https://h.test/", b.String())
	a.contentOnly = true
	a.rerender()
	scrollToText(t, a, "段落30 ")
	for _, hide := range []bool{true, false} {
		pos := a.position()
		a.hideRuby = hide
		a.rerender()
		a.scrollTo(pos)
		if got := topText(a); !strings.HasPrefix(got, "段落30 ") {
			t.Errorf("省く = %v: 先頭 = %q", hide, got)
		}
	}
}
