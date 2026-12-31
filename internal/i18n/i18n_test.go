package i18n

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func setLanguage(t *testing.T, lang string) {
	t.Helper()
	old := current.Load()
	t.Cleanup(func() { current.Store(old) })
	Set(lang)
}

// sourceMessages は、ソースコードの i18n.T・Errorf・Error に渡している原文を集める。
func sourceMessages(t *testing.T) map[string]string {
	t.Helper()
	files := []string{"../../main.go"}
	for _, dir := range []string{"../app", "../core"} {
		found, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, found...)
	}
	used := map[string]string{}
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok || pkg.Name != "i18n" || !slices.Contains([]string{"T", "Errorf", "Error"}, sel.Sel.Name) {
				return true
			}
			pos := fset.Position(call.Pos()).String()
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok {
				t.Errorf("%s: 原文は文字列リテラルで書く", pos)
				return true
			}
			text, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Fatal(err)
			}
			used[text] = pos
			return true
		})
	}
	return used
}

func TestMessagesMatchSource(t *testing.T) {
	used := sourceMessages(t)
	if len(used) < 100 {
		t.Fatalf("原文が %d 件しか見つからない", len(used))
	}
	for text, pos := range used {
		if _, ok := messages[text]; !ok {
			t.Errorf("%s: 訳がない: %q", pos, text)
		}
	}
	for text := range messages {
		if _, ok := used[text]; !ok {
			t.Errorf("使われていない訳: %q", text)
		}
	}
}

// 埋め込む値の種類と順番が原文と違うと、"%!d(string=…)" のような表示になる。
func TestMessagesVerbs(t *testing.T) {
	verbs := regexp.MustCompile(`%[^a-zA-Z%]*[a-zA-Z%]`)
	kana := regexp.MustCompile(`[ぁ-んァ-ヶ]`)
	for text, trs := range messages {
		for i, tr := range trs {
			lang := languages[i+1]
			if strings.TrimSpace(tr) == "" || kana.MatchString(tr) {
				t.Errorf("%s: %q の訳が %q", lang, text, tr)
			}
			if want, got := verbs.FindAllString(text, -1), verbs.FindAllString(tr, -1); !slices.Equal(want, got) {
				t.Errorf("%s: %q の埋め込みが %v でなく %v", lang, text, want, got)
			}
		}
	}
}

func TestT(t *testing.T) {
	base := Error("ページが大きすぎます")
	for lang, want := range map[string]string{
		"ja":         "ページが大きすぎます（上限 5 バイト）",
		"en_US":      "The page is too large (limit 5 bytes)",
		"zh-Hans-CN": "页面太大（上限 5 字节）",
		"fr":         "The page is too large (limit 5 bytes)",
	} {
		setLanguage(t, lang)
		err := Errorf("%w（上限 %d バイト）", base, 5)
		if err.Error() != want || !errors.Is(err, base) {
			t.Errorf("%s: got %q, want %q", lang, err, want)
		}
	}
	if got := T("訳のない文言 %d", 3); got != "訳のない文言 3" {
		t.Errorf("got %q", got)
	}
}

func TestDetect(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	const ja = "[ui]\nlanguage = \"ja\"\n"
	for _, tt := range []struct {
		name, config string
		env          map[string]string
		want         string
	}{
		{"設定ファイルが優先", ja, map[string]string{"LC_ALL": "ko_KR.UTF-8"}, "ja"},
		{"コメントと単一引用符", "# x\n[other]\nlanguage='en'\n[ ui ] # y\r\n  language = 'zh' # z\r\n", nil, "zh"},
		{"BOM", "\ufeff" + ja, map[string]string{"LANG": "ko"}, "ja"},
		{"表名を省いた書き方", "ui.language = \"ko\"", nil, "ko"},
		{"別の表は見ない", "[uix]\nlanguage = \"ja\"", map[string]string{"LANG": "ko_KR"}, "ko"},
		{"対応していない言語は無視", "[ui]\nlanguage = \"fr\"", map[string]string{"LANG": "zh_CN.UTF-8"}, "zh"},
		{"壊れた設定は無視", "[ui]\nlanguage = \"ja", map[string]string{"LANG": "ko"}, "ko"},
		{"複数行の文字列の中は見ない", "[other]\nnotes = '''\n[ui]\nlanguage = \"ko\"\n'''\n" + ja, nil, "ja"},
		{"配列の中の複数行文字列", "notes = [\"\"\"\n[ui]\nlanguage = \"ko\"\n\"\"\"]\n" + ja, nil, "ja"},
		{"1行の文字列の中の三重引用符", "a = '\"\"\"'\nb = \"\\\"'''\\\"\" # \"\"\"\n" + ja, nil, "ja"},
		{"閉じた行でまた開く", "a = ['''\nx''', \"\"\"\n[ui]\nlanguage = 'ko'\n\"\"\"]\n" + ja, nil, "ja"},
		{"引用符で終わる複数行文字列", "a = \"\"\"note\"\"\"\" # \" and \"\"\"\nb = '''x''''' # '''\n" + ja, nil, "ja"},
		{"1行で終わる三重引用符", "a = \"\"\"x\"\"\"\n" + ja, nil, "ja"},
		{"LC_ALLは一覧ではない", "", map[string]string{"LC_ALL": "ja_JP.UTF-8:ko_KR.UTF-8", "LANG": "ko_KR.UTF-8"}, "ko"},
		{"コメントの中の三重引用符", "[other]\n# notes = \"\"\"\n" + ja, nil, "ja"},
		{"LC_ALLがあればLC_CTYPEは見ない", "", map[string]string{"LC_ALL": "C", "LC_CTYPE": "ja_JP.UTF-8"}, "en"},
		{"LC_CTYPEだけ", "", map[string]string{"LC_CTYPE": "ja_JP.UTF-8"}, "ja"},
		{"LANGUAGEは一覧", "", map[string]string{"LANGUAGE": "fr:ja:en", "LC_ALL": "ko"}, "ja"},
		{"LC_ALLはLANGより優先", "", map[string]string{"LC_ALL": "zh_TW", "LANG": "ja_JP"}, "zh"},
		{"Cは飛ばす", "", map[string]string{"LC_ALL": "C.UTF-8", "LANG": "ja_JP@x"}, "ja"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.want == "en" && len(systemLanguages()) > 0 {
				t.Skip("Windows では、最後に OS の表示言語を使う")
			}
			if err := os.WriteFile(path, []byte(tt.config), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("KTB_CONFIG_FILE", path)
			for _, name := range []string{"LANGUAGE", "LC_ALL", "LC_MESSAGES", "LANG", "LC_CTYPE"} {
				t.Setenv(name, tt.env[name])
			}
			if got := Detect(); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
	t.Setenv("KTB_CONFIG_FILE", "")
	t.Setenv("XDG_CONFIG_HOME", "/x")
	if got, want := ConfigPath(), filepath.Join("/x", "kt-browser", "config.toml"); got != want {
		t.Errorf("ConfigPath = %q, want %q", got, want)
	}
	if got, want := sharedConfigPath(), filepath.Join("/x", "ktb", "config.toml"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// 言語は KTB の設定ファイルから先に読み、なければ Python 版と共用のものを読む
func TestDetectConfigOrder(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"KTB_CONFIG_FILE", "LANGUAGE", "LC_ALL", "LC_MESSAGES", "LANG", "LC_CTYPE"} {
		t.Setenv(name, "")
	}
	t.Setenv("XDG_CONFIG_HOME", dir)
	for _, c := range []struct{ folder, config, want string }{
		{"ktb", "[ui]\nlanguage = \"ko\"\n", "ko"},
		{"kt-browser", "[bookmark]\n\"https://h.test/#[ui]\" = \"language\"\n", "ko"},
		{"kt-browser", "[bookmark]\n\"https://h.test/\" = \"x\"\n[ui]\nlanguage = \"zh\"\n", "zh"},
	} {
		if err := os.MkdirAll(filepath.Join(dir, c.folder), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, c.folder, "config.toml"), []byte(c.config), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := Detect(); got != c.want {
			t.Errorf("%s に %q: got %q, want %q", c.folder, c.config, got, c.want)
		}
	}
}
