package app

import (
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
