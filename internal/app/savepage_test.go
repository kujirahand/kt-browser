package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newSaveApp(t *testing.T, contentType, body string) *App {
	t.Helper()
	a, _ := newTestApp(t, 100, 20)
	a.downloadDir = filepath.Join(t.TempDir(), "dl")
	a.res = &Result{FinalURL: "https://h.test/dir/page.html", StatusCode: 200, ContentType: contentType, Body: []byte(body)}
	a.rerender()
	return a
}

func savedFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSavePage(t *testing.T) {
	a := newSaveApp(t, "text/html", "<title>A/B: 題</title><nav>案内</nav><main><h1>見出し</h1><p><a href=/x>先</a></p><form><input name=q></form></main>")
	command(a, "fill F1 秘密")
	command(a, "save-md")
	dst := filepath.Join(a.downloadDir, "A_B_ 題.md")
	if got := savedFile(t, dst); got != "# 見出し\n\n[先](https://h.test/x)\n" || a.statusErr || !strings.Contains(a.status, shortenHome(dst)) {
		t.Errorf("%q, status = %q", got, a.status)
	}
	// 上書きせず、表示範囲に従う
	a.contentOnly = false
	a.rerender()
	command(a, "save-md")
	if got := savedFile(t, filepath.Join(a.downloadDir, "A_B_ 題 (1).md")); !strings.HasPrefix(got, "案内\n\n# 見出し") {
		t.Errorf("ページ全体 = %q", got)
	}
	command(a, "save-text")
	if got := savedFile(t, filepath.Join(a.downloadDir, "A_B_ 題.txt")); !strings.Contains(got, "# 見出し") || !strings.Contains(got, "01 https://h.test/x") || strings.Contains(got, "秘密") {
		t.Errorf("テキスト = %q", got)
	}
}

func TestShortenHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	sep := string(filepath.Separator)
	for in, want := range map[string]string{home + sep + "a.md": "~" + sep + "a.md", home + "2" + sep + "a.md": home + "2" + sep + "a.md"} {
		if got := shortenHome(in); got != want {
			t.Errorf("%q = %q", in, got)
		}
	}
}

func TestSavePageDestination(t *testing.T) {
	a := newSaveApp(t, "text/html", "<p>x")
	dir := t.TempDir()
	t.Chdir(dir)
	command(a, "save-md my memo.md")
	command(a, "save-md .")
	command(a, "save-text "+dir)
	for _, name := range []string{"my memo.md", "page.md", "page.txt"} {
		if got := savedFile(t, filepath.Join(dir, name)); got != "x\n" {
			t.Errorf("%s = %q", name, got)
		}
	}
	command(a, "save-md none/x.md")
	if !a.statusErr {
		t.Errorf("ないフォルダー: %q", a.status)
	}
	if _, err := os.Stat(a.downloadDir); err == nil {
		t.Error("保存先を指定したのに、既定のフォルダーを作った")
	}
	a, _ = newTestApp(t, 100, 20)
	command(a, "save-md")
	if !a.statusErr {
		t.Errorf("ページなし: %q", a.status)
	}
}

func TestSaveMarkdownOtherTypes(t *testing.T) {
	for _, c := range []struct{ kind, body, want string }{
		{"application/json", `{"a":1}`, "```json\n{\n  \"a\": 1\n}\n```\n"},
		{"text/plain", "# a\n*b*", "```\n# a\n*b*\n```\n"},
		{"text/markdown", "# a\n*b*", "# a\n*b*"},
		{"application/xml", "<a>b</a>", "```xml\n<a>b</a>\n```\n"},
	} {
		a := newSaveApp(t, c.kind, c.body)
		if got, err := a.pageMarkdown(); err != nil || got != c.want {
			t.Errorf("%s = %q, %v", c.kind, got, err)
		}
	}
	a := newSaveApp(t, "application/rss+xml", "<rss><channel><title>記事</title><item><title>一</title><link>https://h.test/1</link></item></channel></rss>")
	if got, err := a.pageMarkdown(); err != nil || !strings.Contains(got, "[一](https://h.test/1)") {
		t.Errorf("フィード = %q, %v", got, err)
	}
}
