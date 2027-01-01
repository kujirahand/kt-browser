package core

import (
	"errors"
	"testing"
)

func TestSetTheme(t *testing.T) {
	for _, tt := range []struct{ name, src, want string }{
		{"空", "", "[color]\ntheme = \"dark\"\n"},
		{"[color] なし", "# メモ\n[ui]\ncursor_mode = true", "# メモ\n[ui]\ncursor_mode = true\n\n[color]\ntheme = \"dark\"\n"},
		{"theme なし", "[color] # 色\nlink = \"blue\"\n\n[bookmark]\n", "[color] # 色\ntheme = \"dark\"\nlink = \"blue\"\n\n[bookmark]\n"},
		{"改行のない見出し", "[color]", "[color]\ntheme = \"dark\"\n"},
		{"値だけを変える", "[color]\r\n  Theme='a # b'  # 好み  \r\nlink = \"blue\"\r\n", "[color]\r\n  Theme=\"dark\"  # 好み  \r\nlink = \"blue\"\r\n"},
		{"CRLF", "[ui]\r\n", "[ui]\r\n\r\n[color]\r\ntheme = \"dark\"\r\n"},
		{"ドット付きのキー", "\ufeffcolor.theme = \"light\"\n", "\ufeffcolor.theme = \"dark\"\n"},
		{"ドット付きのキーに加える", "color.link = \"blue\"\n[ui]\n", "color.link = \"blue\"\ncolor.theme = \"dark\"\n[ui]\n"},
		{"ほかの表の theme", "[ui]\ntheme = \"x\"\n[color.sub]\ntheme = \"y\"\n", "[ui]\ntheme = \"x\"\n[color.sub]\ntheme = \"y\"\n\n[color]\ntheme = \"dark\"\n"},
		{"複数行の文字列の中", "memo = '''\n[color]\ntheme = \"x\"\n'''\n", "memo = '''\n[color]\ntheme = \"x\"\n'''\n\n[color]\ntheme = \"dark\"\n"},
	} {
		got, err := SetTheme(tt.src, "dark")
		if err != nil || got != tt.want {
			t.Errorf("%s: err=%v\n got %q\nwant %q", tt.name, err, got, tt.want)
			continue
		}
		if c, err := ParseColors(got); err != nil || c.Theme != "dark" {
			t.Errorf("%s: 読み直すと %q, %v", tt.name, c.Theme, err)
		}
	}
}

// 書き換えると壊すおそれのある形なら、書き換えない。
func TestSetThemeRefuses(t *testing.T) {
	for src, want := range map[string]error{
		"[color\n":                              ErrConfigSyntax,
		"[color]\ntheme = 1\n":                  ErrColor,
		"[color]\ntheme = \"\"\"\ndark\"\"\"\n": ErrColor,
		"color = {link = \"blue\"}\n":           ErrColorTable,
		"[[color]]\nlink = \"blue\"\n":          ErrColorTable,
		"color.x = [\n1]\n":                     ErrColorTable,
	} {
		if got, err := SetTheme(src, "dark"); got != "" || !errors.Is(err, want) {
			t.Errorf("SetTheme(%q) = %q, %v; want %v", src, got, err, want)
		}
	}
}
