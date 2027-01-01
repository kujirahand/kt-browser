package core

import (
	"errors"
	"testing"
)

func TestParseSearch(t *testing.T) {
	c, err := ParseSearch("search.g = 'https://g.test/?q=%s'\n[ui]\nw = 'x'\n[search] # 検索\ndefault = \"https://d.test/s?q=%s&l=ja\"\n\"辞書\" = \"http://j.test/%s/\"\n")
	if err != nil || c.Default != "https://d.test/s?q=%s&l=ja" || len(c.Prefixes) != 2 || c.Prefixes["g"] != "https://g.test/?q=%s" || c.Prefixes["辞書"] != "http://j.test/%s/" {
		t.Errorf("%+v, %v", c, err)
	}
	for _, src := range []string{"", "[ui]\n", "壊れた [ファイル", "[bookmark]\n0 = {\"url\" = \"https://search.test/\"}\nx"} {
		if c, err := ParseSearch(src); err != nil || c.Default != "" || c.Prefixes != nil {
			t.Errorf("%q: %+v, %v", src, c, err)
		}
	}
	for _, src := range []string{
		"[search]\ndefault = \"https://d.test/\"\n",           // %s がない
		"[search]\ndefault = \"ftp://d.test/%s\"\n",           // スキーム
		"[search]\ndefault = \"d.test/?q=%s\"\n",              // スキームなし
		"[search]\ndefault = \"https://%s.test/\"\n",          // ホストに語句
		"[search]\ndefault = \"https://d.test/#%s\"\n",        // 送信されない
		"[search]\ndefault = \"https://u:p@d.test/?q=%s\"\n",  // 認証情報
		"[search]\ndefault = \"https://d.test/u:p@h?q=%s\"\n", // 同上
		"[search]\nw = 1\n", "[search]\n\"a b\" = \"https://d.test/?q=%s\"\n", "[search.x]\n", "[[search]]\n",
		"search = {w = \"https://d.test/?q=%s\"}\n", "[search]\ndefault = \"https://d.test/?q=%s\"\n[broken\n",
	} {
		if _, err := ParseSearch(src); !errors.Is(err, ErrSearch) {
			t.Errorf("%q: %v", src, err)
		}
	}
}

func TestSearchConfigResolveInput(t *testing.T) {
	c := SearchConfig{Default: "https://d.test/?q=%s&x=%E6%97%A5", Prefixes: map[string]string{
		"w": "https://w.test/wiki/%s?go=1", "c": "https://c.test/?q=site:e.test+%s", "https://x.test/": "https://bad.test/?q=%s"}}
	base := mustURL(t, "https://site.test/dir/")
	for input, want := range map[string]Target{
		"go 言語 & C++":              {URL: "https://d.test/?q=go+%E8%A8%80%E8%AA%9E+%26+C%2B%2B&x=%E6%97%A5", Search: true},
		"w":                        {URL: "https://d.test/?q=w&x=%E6%97%A5", Search: true},
		" w　日本 a/b? ":              {URL: "https://w.test/wiki/%E6%97%A5%E6%9C%AC%20a%2Fb%3F?go=1", Search: true},
		"w example.com":            {URL: "https://w.test/wiki/example.com?go=1", Search: true},
		"W 日本":                     {URL: "https://d.test/?q=W+%E6%97%A5%E6%9C%AC&x=%E6%97%A5", Search: true},
		"std::vector @ cpp":        {URL: "https://d.test/?q=std%3A%3Avector+%40+cpp&x=%E6%97%A5", Search: true, Confirm: true},
		"w std::vector @ cpp":      {URL: "https://w.test/wiki/std::vector%20@%20cpp?go=1", Search: true, Confirm: true},
		"bob: my secret @e.test":   {URL: "https://d.test/?q=bob%3A+my+secret+%40e.test&x=%E6%97%A5", Search: true, Confirm: true},
		"w bob: my secret @e.test": {URL: "https://w.test/wiki/bob:%20my%20secret%20@e.test?go=1", Search: true, Confirm: true},
		"example.com":              {URL: "https://example.com"},
		"/w x":                     {URL: "https://site.test/w%20x"},
		"https://e.test/?q=w":      {URL: "https://e.test/?q=w"},
		"":                         {},
	} {
		got, err := c.ResolveInput(input, base)
		if plain, plainErr := ResolveInput(input, base); !want.Search && (got != plain || (err == nil) != (plainErr == nil)) {
			t.Errorf("%q: URL の扱いが変わった: %+v, %+v", input, got, plain)
		}
		if err != nil || got != want {
			t.Errorf("%q:\n got %+v, %v\nwant %+v", input, got, err, want)
		}
	}
	for _, input := range []string{"w bob:secret@e.test", "foo bob:secret@e.test"} {
		if got, err := c.ResolveInput(input, base); err == nil {
			t.Errorf("%q = %+v", input, got)
		}
	}
	// 検索先とつなげて初めて認証情報の形になるものも、送信関門で止まる前に確認する
	if got, err := c.ResolveInput("c foo @e.test", base); err != nil || got.Confirm != (CheckURLCredentials(mustURL(t, got.URL), false) != nil) {
		t.Errorf("%+v, %v", got, err)
	}
	if got, err := (SearchConfig{}).ResolveInput("w 日本", nil); err != nil || got.URL != SearchURL("w 日本") {
		t.Errorf("設定なし: %+v, %v", got, err)
	}
}
