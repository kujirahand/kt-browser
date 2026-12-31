package core

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestAddBookmark(t *testing.T) {
	b := Bookmark{URL: "https://b.test/?q=1#x", Title: `"引用" \ 題名`}
	entry := `"https://b.test/?q=1#x" = "\"引用\" \\ 題名"` + "\n"
	for _, c := range []struct{ name, src, want string }{
		{"空", "", "[bookmark]\n" + entry},
		{"ほかの設定だけ", "# c\n[ui]\nlanguage = \"ja\"", "# c\n[ui]\nlanguage = \"ja\"\n\n[bookmark]\n" + entry},
		{"見出しだけ", "[bookmark]", "[bookmark]\n" + entry},
		{"後ろに別の見出し", "[bookmark] # x\n\"https://a.test/\" = 'A'\n\n# 表示\n[ui]\nlanguage = \"ja\"\n",
			"[bookmark] # x\n\"https://a.test/\" = 'A'\n" + entry + "\n# 表示\n[ui]\nlanguage = \"ja\"\n"},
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

func TestParseBookmarks(t *testing.T) {
	src := "[bookmark]\n" + `
"https://a.test/" = "\u3042\U0001F600\t" # comment
'https://b.test/' = 'C:\x'
https = 1
"https://c.test/" = "\q"
"https://d.test/" = { title = "x" }
a."b" = "c"
[ui]
"https://e.test/" = "E"
`
	want := []Bookmark{{"https://a.test/", "あ😀\t"}, {"https://b.test/", `C:\x`}}
	if got, err := ParseBookmarks(src); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %q (%v), want %q", got, err, want)
	}
}

// 題名の文字によって、別の行や設定を紛れ込ませられないこと
func TestBookmarkTitleQuoting(t *testing.T) {
	for _, title := range []string{"a\"\n[ui]\nlanguage = \"zh", "\x00\x1b[31m\x7f\r", `\`, `"""`, "\u2028"} {
		src, err := AddBookmark("[ui]\n", Bookmark{URL: "https://a.test/", Title: title})
		if err != nil || strings.Count(src, "\n") != 4 {
			t.Errorf("%q: %q (%v)", title, src, err)
		}
		if got, err := ParseBookmarks(src); err != nil || len(got) != 1 || got[0].Title != title {
			t.Errorf("%q: %q (%v)", title, got, err)
		}
	}
}

func TestBookmarkLimit(t *testing.T) {
	var b strings.Builder
	b.WriteString("[bookmark]\n")
	for i := range MaxBookmarks {
		b.WriteString("\"https://a.test/" + strings.Repeat("x", i%7) + strings.Repeat("y", i/7) + "\" = \"\"\n")
	}
	if _, err := AddBookmark(b.String(), Bookmark{URL: "https://b.test/"}); !errors.Is(err, ErrTooManyBookmarks) {
		t.Errorf("err = %v", err)
	}
}
