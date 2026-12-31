package app

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// newFrontApp は、設定ファイルの内容を config にしたアプリを作る。dir は設定ファイルのあるフォルダー。
func newFrontApp(t *testing.T, config string) (a *App, tr *startTransport, dir string) {
	t.Helper()
	a, _ = newTestApp(t, 80, 24)
	tr = &startTransport{}
	a.fetcher.Client.Transport = tr
	a.docs = testDocs(t)
	dir = t.TempDir()
	a.bookmarks.path = filepath.Join(dir, "config.toml")
	writeFile(t, a.bookmarks.path, config)
	return a, tr, dir
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFrontPageURL(t *testing.T) {
	a, tr, _ := newFrontApp(t, "[ui]\nFrontPage = \"https://h.test/home\"\n")
	a.openFrontPage()
	if a.res.FinalURL != "https://h.test/home" || len(tr.sent) != 1 || a.statusErr {
		t.Fatalf("url = %q, sent = %v, status = %q", a.res.FinalURL, tr.sent, a.status)
	}
	a.back()
	if !a.onStartPage() || !strings.Contains(bodyText(a), "[検索]") {
		t.Errorf("戻った先 = %q", a.res.FinalURL)
	}
}

// 読み込めなくても、起動画面から使い始められる
func TestFrontPageURLFails(t *testing.T) {
	a, _, _ := newFrontApp(t, "[ui]\nFrontPage = \"https://h.test/\"\n")
	a.fetcher.Client.Transport = roundTripFunc51(func(*http.Request) (*http.Response, error) { return nil, errors.New("offline") })
	a.openFrontPage()
	if !a.onStartPage() || !a.statusErr || !strings.Contains(bodyText(a), "[検索]") {
		t.Errorf("url = %q, status = %q", a.res.FinalURL, a.status)
	}
}

// 認証情報を含むかもしれない URL は、設定に書いてあっても確認する
func TestFrontPageURLConfirm(t *testing.T) {
	a, tr, _ := newFrontApp(t, "[ui]\nFrontPage = \"https://h.test/bob:sec?r=et@example.com\"\n")
	a.openFrontPage()
	if a.mode != modeConfirm || len(tr.sent) != 0 {
		t.Errorf("mode = %v, sent = %v", a.mode, tr.sent)
	}
}

func TestFrontPageFile(t *testing.T) {
	a, tr, dir := newFrontApp(t, "[ui]\nFrontPage = 'home.md'\n")
	file := filepath.Join(dir, "home.md")
	writeFile(t, file, "\ufeff# My page\r\n{{ $searchbox }}\r\n- [A](https://h.test/a)\r\n- [説明](README-ja.md)\r\n\r\n{{$bookmarks}}\r\n\r\n{{$typo}} \x1b[31m\xff <b>\r\n")
	a.openFrontPage()
	text := bodyText(a)
	if !a.onStartPage() || len(tr.sent) != 0 || a.statusErr {
		t.Fatalf("url = %q, sent = %v, status = %q", a.res.FinalURL, tr.sent, a.status)
	}
	for _, want := range []string{"# My page", "F1q: ____ F2[検索]", "- 01A", "- 02説明", "{{$typo}}", "<b>", "ブックマークはありません"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q がない:\n%s", want, text)
		}
	}
	if strings.Contains(text, "使い方") || strings.Contains(text, "\x1b") {
		t.Errorf("text = %q", text)
	}
	a.follow(2)
	if a.res.FinalURL != startURL+"README-ja.md" || a.statusErr {
		t.Errorf("url = %q, status = %q", a.res.FinalURL, a.status)
	}
	a.back()
	writeFile(t, file, "編集後") // 再読込で反映する
	a.reload()
	if got := bodyText(a); !strings.Contains(got, "編集後") {
		t.Errorf("再読込 = %q", got)
	}

	// 絶対パスと、ホームフォルダーからのパス
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	for _, value := range []string{file, "~/home.md"} {
		writeFile(t, a.bookmarks.path, "[ui]\nFrontPage = '"+value+"'\n")
		a.openFrontPage()
		if got := bodyText(a); !strings.Contains(got, "編集後") {
			t.Errorf("%s: %q", value, got)
		}
	}
}

// 設定が誤っていたら、何も送信せずに、理由と標準の起動画面を出す
func TestFrontPageErrors(t *testing.T) {
	for name, config := range map[string]string{
		"ファイルがない":  "[ui]\nFrontPage = \"none.md\"",
		"フォルダー":    "[ui]\nFrontPage = \"dir.md\"",
		"大きすぎる":    "[ui]\nFrontPage = \"big.md\"",
		"検索語句になる":  "[ui]\nFrontPage = \"my home\"",
		"別の種類":     "[ui]\nFrontPage = \"~/secret.txt\"",
		"別のスキーム":   "[ui]\nFrontPage = \"file:///etc/a.md\"",
		"空白を含むURL": "[ui]\nFrontPage = \"https://h.test:x y\"",
		"文字列でない":   "[ui]\nFrontPage = 1",
		"壊れた設定":    "[ui",
	} {
		a, tr, dir := newFrontApp(t, config)
		if err := os.Mkdir(filepath.Join(dir, "dir.md"), 0o700); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, "big.md"), strings.Repeat("a", maxFrontPageBytes+1))
		a.openFrontPage()
		text := bodyText(a)
		if !a.onStartPage() || len(tr.sent) != 0 || !strings.Contains(text, "FrontPage を表示できません") || !strings.Contains(text, "[検索]") {
			t.Errorf("%s: url = %q, sent = %v\n%s", name, a.res.FinalURL, tr.sent, text)
		}
	}
}

// 検索ボックスには、アドレス欄と同じく URL も入力できる。F2 のボタンでも同じ
func TestSearchBoxAcceptsURL(t *testing.T) {
	a, _, tr := newStartApp(t, 80, 24)
	a.activateField(1)
	typeKeys(a, "h.test/a")
	if len(tr.sent) != 1 || tr.sent[0] != "https://h.test/a" {
		t.Errorf("sent = %v", tr.sent)
	}
	a, _, tr = newStartApp(t, 80, 24)
	command(a, "fill F1 https://h.test/b")
	a.activateField(2)
	if len(tr.sent) != 1 || tr.sent[0] != "https://h.test/b" {
		t.Errorf("sent = %v", tr.sent)
	}
	a, _, tr = newStartApp(t, 80, 24)
	a.activateField(2) // 空のまま
	if len(tr.sent) != 0 || a.mode != modeView {
		t.Errorf("sent = %v", tr.sent)
	}
	a.activateField(1)
	typeKeys(a, "lookup user:secret@example.com")
	if len(tr.sent) != 0 || !a.statusErr || strings.Contains(a.status, "secret") {
		t.Errorf("sent = %v, status = %q", tr.sent, a.status)
	}
}

// 埋め込む docs/FrontPage*.md が、変換し残しや、つながらないリンクなしに表示できること
func TestShippedFrontPages(t *testing.T) {
	t.Cleanup(func() { i18n.Set("ja") })
	for _, lang := range i18nLanguages {
		i18n.Set(lang)
		a, s := newTestApp(t, 80, 24)
		a.docs = os.DirFS("../..")
		a.fetcher.Client.Transport = roundTripFunc51(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html"}}, Request: r, Body: io.NopCloser(strings.NewReader("x"))}, nil
		})
		a.openFrontPage()
		a.draw()
		text := bodyText(a)
		if strings.Contains(text, "{{") || strings.Contains(text, "](") || len(a.page.ShownForms()) != 1 || rowText(s, 1, 80) == "" {
			t.Errorf("%s:\n%s", lang, text)
		}
		if hasKana := regexp.MustCompile(`[ぁ-ん]`).MatchString(text); hasKana != (lang == "ja") {
			t.Errorf("%s: 言語が違う:\n%s", lang, text)
		}
		for _, l := range a.page.Links {
			if name, ok := builtinName(l.URL); ok {
				if _, ok := a.builtinPage(l.URL); !ok {
					t.Errorf("%s: 開けないリンク %q", lang, name)
				}
			}
		}
	}
}

var i18nLanguages = []string{"en", "ja", "zh", "ko"}

// 文書がないか空でも、起動できる
func TestFrontPageFallback(t *testing.T) {
	a, _ := newTestApp(t, 80, 24)
	a.openFrontPage()
	if text := bodyText(a); !strings.Contains(text, "[検索]") || strings.Contains(text, "{{") || strings.Contains(text, core.ErrFrontPage.Error()) {
		t.Errorf("text = %q", text)
	}
	pressKey(a, tcell.KeyDown)
}
