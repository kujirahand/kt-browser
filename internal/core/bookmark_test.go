package core

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestAddBookmark(t *testing.T) {
	b := Bookmark{Title: `"引用" \ 題名`, URL: "https://b.test/?q=1#x", Memo: "メモ"}
	const body = ` = {"title" = "\"引用\" \\ 題名", "url" = "https://b.test/?q=1#x", "memo" = "メモ"}` + "\n"
	const entry = "0" + body
	for _, c := range []struct{ name, src, want string }{
		{"空", "", "[bookmark]\n" + entry},
		{"ほかの設定だけ", "# c\n[ui]\nlanguage = \"ja\"", "# c\n[ui]\nlanguage = \"ja\"\n\n[bookmark]\n" + entry},
		{"見出しだけ", "[bookmark]", "[bookmark]\n" + entry},
		{"後ろに別の見出し", "[bookmark] # x\n7 = {'title': 'A', url: 'https://a.test/'} # y\n\n# 表示\n[ui]\nlanguage = \"ja\"\n",
			"[bookmark] # x\n7 = {'title': 'A', url: 'https://a.test/'} # y\n8" + body + "\n# 表示\n[ui]\nlanguage = \"ja\"\n"},
		{"値の中の見出しに似た行", "[x]\na = \"\"\"\n[bookmark]\n\"\"\"\nb = [\n[1],\n]\n",
			"[x]\na = \"\"\"\n[bookmark]\n\"\"\"\nb = [\n[1],\n]\n\n[bookmark]\n" + entry},
		{"複数行の値の後", "[bookmark]\nmemo = '''\n[ui]\n'''\n[ui]\n", "[bookmark]\nmemo = '''\n[ui]\n'''\n" + entry + "[ui]\n"},
		{"CRLF", "[ui]\r\nlanguage = \"ja\"\r\n", "[ui]\r\nlanguage = \"ja\"\r\n\r\n[bookmark]\r\n" + strings.TrimSpace(entry) + "\r\n"},
		{"BOM と引用符付きの見出し", "\ufeff[ \"bookmark\" ]\n", "\ufeff[ \"bookmark\" ]\n" + entry},
	} {
		got, err := AddBookmark(c.src, b)
		if err != nil || got != c.want {
			t.Errorf("%s: %q (%v)\nwant %q", c.name, got, err, c.want)
			continue
		}
		list, err := ParseBookmarks(got)
		if err != nil || len(list) == 0 || list[len(list)-1] != b {
			t.Errorf("%s: 読み直すと %v (%v)", c.name, list, err)
		}
		if _, err := AddBookmark(got, b); !errors.Is(err, ErrBookmarkExists) {
			t.Errorf("%s: 重複を追加した: %v", c.name, err)
		}
		back, err := RemoveBookmark(got, b.URL)
		if err != nil || strings.Contains(back, "b.test") || strings.Contains(c.src, "a.test") != strings.Contains(back, "a.test") {
			t.Errorf("%s: 削除後 = %q (%v)", c.name, back, err)
		}
	}
}

// 書き換えると壊すおそれのあるファイルは、変更しない
func TestBookmarkRefusesConfig(t *testing.T) {
	for src, want := range map[string]error{
		"bookmark = {}\n":              ErrBookmarkTable,
		"bookmark.a = \"b\"\n":         ErrBookmarkTable,
		"[[bookmark]]\n":               ErrBookmarkTable,
		"[bookmark.x]\n":               ErrBookmarkTable,
		"[bookmark]\n[ui]\n[bookmark]": ErrBookmarkTable,
		"ただの文章\n":                      ErrConfigSyntax,
		"[ui\n":                        ErrConfigSyntax,
		"[ui]\na = \"x\n":              ErrConfigSyntax,
		"[ui]\na =\n":                  ErrConfigSyntax,
		"[ui]\na = \"\"\"\nx\n":        ErrConfigSyntax,
		"[ui]\na = [1,\n":              ErrConfigSyntax,
		"[ui]\na = 1]\n":               ErrConfigSyntax,
		"[ui] x\n":                     ErrConfigSyntax,
	} {
		if _, err := AddBookmark(src, Bookmark{URL: "https://a.test/"}); !errors.Is(err, want) {
			t.Errorf("%q: %v, want %v", src, err, want)
		}
	}
}

// ブックマークとして読めない行の番号とも重ならず、削除しても残りの番号は変わらない
func TestBookmarkNumbers(t *testing.T) {
	src := "[bookmark]\n0 = {\"url\" = \"https://a.test/\"}\n3 = \"x\"\n1 = {\"url\" = \"https://b.test/\"}\n"
	src, err := AddBookmark(src, Bookmark{URL: "https://c.test/"})
	if err != nil || !strings.HasSuffix(src, "\n4 = {\"title\" = \"\", \"url\" = \"https://c.test/\", \"memo\" = \"\"}\n") {
		t.Fatalf("%q (%v)", src, err)
	}
	src, err = RemoveBookmark(src, "https://a.test/")
	if err != nil || !strings.HasPrefix(src, "[bookmark]\n3 = \"x\"\n1 = {") || !strings.Contains(src, "\n4 = {") {
		t.Errorf("%q (%v)", src, err)
	}
}

func TestParseBookmarks(t *testing.T) {
	src := "[bookmark]\n" + `
2 = { "title" = "\u3042\U0001F600\t", "url" = "https://a.test/", "memo" = "m", } # comment
0 = {"title": "example", "url": "https://example.com", "memo": "hoge"}
1 = {url = 'C:\x', extra = "x"}
3 = {"title" = "url がない"}
4 = {"url" = 1}
5 = {"url" = "\q"}
6 = {"url" = "https://b.test/" "title" = "x"}
7 = "https://c.test/"
x = {"url" = "https://d.test/"}
8.a = {"url" = "https://e.test/"}
[ui]
9 = {"url" = "https://f.test/"}
`
	want := []Bookmark{{"example", "https://example.com", "hoge"}, {"", `C:\x`, ""}, {"あ😀\t", "https://a.test/", "m"}}
	if got, err := ParseBookmarks(src); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %q (%v), want %q", got, err, want)
	}
}

// 題名の文字によって、別の行や設定を紛れ込ませられないこと
func TestBookmarkTitleQuoting(t *testing.T) {
	for _, title := range []string{"a\"\n[ui]\nlanguage = \"zh", "\x00\x1b[31m\x7f\r", `\`, `"""`, "\u2028"} {
		src, err := AddBookmark("[ui]\n", Bookmark{URL: "https://a.test/", Title: title, Memo: title})
		if err != nil || strings.Count(src, "\n") != 4 {
			t.Errorf("%q: %q (%v)", title, src, err)
		}
		if got, err := ParseBookmarks(src); err != nil || len(got) != 1 || got[0].Title != title || got[0].Memo != title {
			t.Errorf("%q: %q (%v)", title, got, err)
		}
	}
}

func TestBookmarkLimit(t *testing.T) {
	var b strings.Builder
	b.WriteString("[bookmark]\n")
	for i := range MaxBookmarks {
		fmt.Fprintf(&b, "%d = {\"url\" = \"https://a.test/%d\"}\n", i, i)
	}
	if _, err := AddBookmark(b.String(), Bookmark{URL: "https://b.test/"}); !errors.Is(err, ErrTooManyBookmarks) {
		t.Errorf("err = %v", err)
	}
}

func TestParseFrontPage(t *testing.T) {
	for _, c := range []struct {
		src, want string
		bad       bool
	}{
		{"", "", false},
		{"[ui]\nFrontPage = \"https://h.test/#a\" # c\n", "https://h.test/#a", false},
		{"[ui]\nfrontpage = 'C:\\a.md'\n", `C:\a.md`, false},
		{"ui.FrontPage = \"C:\\\\a.md\"\n", `C:\a.md`, false},
		{"FrontPage = \"a.md\"\n[x]\nFrontPage = \"b.md\"\n[[ui]]\nFrontPage = \"c.md\"\n", "", false},
		{"[x]\na = \"\"\"\n[ui]\nFrontPage = \"b.md\"\n\"\"\"\n", "", false},
		{"[bookmark]\n0 = {\"url\" = \"https://b.test/\"}\n[ui]\nFrontPage = \"a.md\"\n", "a.md", false},
		{"[ui]\nFrontPage = 1\n", "", true},
		{"[ui]\nFrontPage = \"\"\"a.md\"\"\"\n", "", true},
		{"[ui\n", "", true},
	} {
		if got, err := ParseFrontPage(c.src); got != c.want || (err != nil) != c.bad {
			t.Errorf("%q: %q, %v", c.src, got, err)
		}
	}
	// FrontPage の誤りで、ブックマークまで使えなくしない
	if list, err := ParseBookmarks("[ui]\nFrontPage = 1\n[bookmark]\n0 = {\"url\" = \"https://b.test/\"}\n"); err != nil || len(list) != 1 {
		t.Errorf("list = %v, %v", list, err)
	}
}

func TestParseCursorMode(t *testing.T) {
	for _, c := range []struct {
		src  string
		want bool
		bad  bool
	}{
		{"", false, false},
		{"[ui]\nlanguage = \"ja\"\n", false, false},
		{"[ui]\ncursor_mode = true\n", true, false},
		{"[ui]\ncursor_mode = false\n", false, false},
		{"[ui]\ncursor_mode = true # comment\n", true, false},
		{"[ui]\nCursor_Mode = true\n", true, false},
		{"ui.cursor_mode = true\n", true, false},
		{"[other]\ncursor_mode = true\n", false, false},
		{"[ui]\ncursor_mode = \"true\"\n", false, true},
		{"[ui]\ncursor_mode = true extra\n", false, true},
		{"[ui]\ncursor_mode = 1\n", false, true},
		{"[ui\n", false, true},
	} {
		if got, err := ParseCursorMode(c.src); got != c.want || (err != nil) != c.bad {
			t.Errorf("%q: %v, %v", c.src, got, err)
		}
	}
	// cursor_mode の誤りで、ブックマークまで使えなくしない
	if list, err := ParseBookmarks("[ui]\ncursor_mode = 1\n[bookmark]\n0 = {\"url\" = \"https://b.test/\"}\n"); err != nil || len(list) != 1 {
		t.Errorf("list = %v, %v", list, err)
	}
}

func TestParseColors(t *testing.T) {
	for _, c := range []struct {
		src  string
		want ColorConfig
		bad  bool
	}{
		{"", ColorConfig{}, false},
		{"[ui]\nlanguage = \"ja\"\n", ColorConfig{}, false},
		{
			"[color]\nlink = \"cyan\" # comment\nlink_label_fg = 'black'\nlink_label_bg = \"#005f87\"\n",
			ColorConfig{Link: "cyan", LinkLabelFG: "black", LinkLabelBG: "#005f87"},
			false,
		},
		{
			"[color]\nLink_Label_BG = \" 30 \"\n",
			ColorConfig{LinkLabelBG: "30"},
			false,
		},
		{
			"color.link = \"aqua\"\ncolor.link_label_fg = \"white\"\ncolor.link_label_bg = \"navy\"\n",
			ColorConfig{Link: "aqua", LinkLabelFG: "white", LinkLabelBG: "navy"},
			false,
		},
		{
			"[other]\nlink_label_bg = \"red\"\n[[color]]\nlink_label_bg = \"green\"\n",
			ColorConfig{},
			false,
		},
		{
			"[x]\na = \"\"\"\n[color]\nlink_label_bg = \"red\"\n\"\"\"\n",
			ColorConfig{},
			false,
		},
		{
			"[color]\nlink_label_fg = \"black\"\nlink_label_bg = 231\n",
			ColorConfig{LinkLabelFG: "black"},
			true,
		},
		{
			"[color]\nlink_label_bg = \"\"\"blue\"\"\"\n",
			ColorConfig{},
			true,
		},
		{
			"[color\n",
			ColorConfig{},
			true,
		},
	} {
		got, err := ParseColors(c.src)
		if got != c.want || (err != nil) != c.bad {
			t.Errorf("%q: got %+v, err %v; want %+v, bad=%v", c.src, got, err, c.want, c.bad)
		}
	}
	// [color] の誤りで、ブックマークまで使えなくしない
	if list, err := ParseBookmarks("[color]\nlink_label_bg = 1\n[bookmark]\n0 = {\"url\" = \"https://b.test/\"}\n"); err != nil || len(list) != 1 {
		t.Errorf("list = %v, %v", list, err)
	}
}

func TestParseDownloadDir(t *testing.T) {
	for _, c := range []struct {
		src  string
		want string
		bad  bool
	}{
		{"", "", false},
		{"[ui]\nlanguage = \"ja\"\n", "", false},
		{"[ui]\ndownload_dir = \"~/Downloads\" # comment\n", "~/Downloads", false},
		{"[ui]\nDownload_Dir = '/tmp/dl'\n", "/tmp/dl", false},
		{"ui.download_dir = \"./dl\"\n", "./dl", false},
		{"[other]\ndownload_dir = \"/tmp\"\n", "", false},
		{"[ui]\ndownload_dir = 1\n", "", true},
		{"[ui]\ndownload_dir = \"\"\"/tmp\"\"\"\n", "", true},
		{"[ui\n", "", true},
	} {
		if got, err := ParseDownloadDir(c.src); got != c.want || (err != nil) != c.bad {
			t.Errorf("%q: %q, %v", c.src, got, err)
		}
	}
	// download_dir の誤りで、ブックマークまで使えなくしない
	if list, err := ParseBookmarks("[ui]\ndownload_dir = 1\n[bookmark]\n0 = {\"url\" = \"https://b.test/\"}\n"); err != nil || len(list) != 1 {
		t.Errorf("list = %v, %v", list, err)
	}
}

func TestParseUserAgent(t *testing.T) {
	for _, c := range []struct {
		src  string
		want string
		bad  bool
	}{
		{"", "", false},
		{"[ui]\nlanguage = \"ja\"\n", "", false},
		{"[http]\nuser_agent = \"MyBrowser/1.0\" # comment\n", "MyBrowser/1.0", false},
		{"[http]\nUser_Agent = 'Custom/2.0'\n", "Custom/2.0", false},
		{"http.user_agent = \"Dot/1.0\"\n", "Dot/1.0", false},
		{"[other]\nuser_agent = \"Other/1.0\"\n", "", false},
		{"[http]\nuser_agent = \"bad\\r\\nInjected: 1\"\n", "", true},
		{"[http]\nuser_agent = 1\n", "", true},
		{"[http]\nuser_agent = \"\"\"Multi\"\"\"\n", "", true},
		{"[http\n", "", true},
	} {
		if got, err := ParseUserAgent(c.src); got != c.want || (err != nil) != c.bad {
			t.Errorf("%q: %q, %v", c.src, got, err)
		}
	}
	// user_agent の誤りで、ブックマークまで使えなくしない
	if list, err := ParseBookmarks("[http]\nuser_agent = 1\n[bookmark]\n0 = {\"url\" = \"https://b.test/\"}\n"); err != nil || len(list) != 1 {
		t.Errorf("list = %v, %v", list, err)
	}
}

func TestParseCookieFile(t *testing.T) {
	for _, c := range []struct {
		src  string
		want string
		bad  bool
	}{
		{"", "", false},
		{"[http]\ncookie_file = \"~/c.txt\" # comment\n", "~/c.txt", false},
		{"[http]\nCookie_File = 'C:\\c.txt'\n", `C:\c.txt`, false},
		{"http.cookie_file = \"c.txt\"\n", "c.txt", false},
		{"[ui]\ncookie_file = \"c.txt\"\n", "", false},
		{"[http]\ncookie_file = 1\n", "", true},
		{"[http]\ncookie_file = \"\"\"c.txt\"\"\"\n", "", true},
		{"[http\ncookie_file = \"c.txt\"\n", "", true}, // 指定を読み取れない
		{"[http\n", "", false},                         // 保存先と関係のない誤りでは、既定の場所を使う
	} {
		if got, err := ParseCookieFile(c.src); got != c.want || (err != nil) != c.bad {
			t.Errorf("%q: %q, %v", c.src, got, err)
		}
	}
	// cookie_file の誤りで、ブックマークまで使えなくしない
	if list, err := ParseBookmarks("[http]\ncookie_file = 1\n[bookmark]\n0 = {\"url\" = \"https://b.test/\"}\n"); err != nil || len(list) != 1 {
		t.Errorf("list = %v, %v", list, err)
	}
}

func TestParseEditor(t *testing.T) {
	for _, c := range []struct {
		src, want string
		bad       bool
	}{
		{"", "nano", false},
		{"[ui]\neditor = \"vim\" # comment\n", "vim", false},
		{"[ui]\neditor = 'Nano'\n", "nano", false},
		{"ui.editor = \"vim\"\n", "vim", false},
		{"[other]\neditor = \"vim\"\n", "nano", false},
		{"[ui]\neditor = vim\n", "", true},
		{"[ui]\neditor = \"emacs\"\n", "", true},
		{"[ui]\neditor = \"\"\n", "", true},
	} {
		if got, err := ParseEditor(c.src); got != c.want || (err != nil) != c.bad {
			t.Errorf("%q: %q, %v", c.src, got, err)
		}
	}
}
