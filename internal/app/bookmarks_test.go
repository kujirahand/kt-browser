package app

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/kujirahand/kt-browser/internal/core"
)

func newBookmarkApp(t *testing.T) (*App, *[]*http.Request, string) {
	t.Helper()
	a, _, sent := newConfirmApp(t, 80, 24, func(r *http.Request) *http.Response {
		body := "<title>題名 " + r.URL.Path + "\n&lt;b&gt;\x1b</title><p>本文"
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html; charset=utf-8"}}, Body: io.NopCloser(strings.NewReader(body))}
	})
	path := filepath.Join(t.TempDir(), "conf", "config.toml")
	a.bookmarks.path = path
	return a, sent, path
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestBookmarkCommands(t *testing.T) {
	a, sent, path := newBookmarkApp(t)
	a.open("https://h.test/a?x=1#y")
	command(a, "bookmark")
	if a.statusErr || a.status != "ブックマークに追加しました" {
		t.Fatalf("status = %q", a.status)
	}
	if got := readFile(t, path); got != "[bookmark]\n0 = {\"title\" = \"題名 /a <b>\", \"url\" = \"https://h.test/a?x=1#y\", \"memo\" = \"\"}\n" {
		t.Errorf("ファイル = %q", got)
	}
	if info, _ := os.Stat(path); runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("権限 = %v", info.Mode())
	}
	command(a, "bookmark")
	if a.status != "すでにブックマークにあります" {
		t.Errorf("status = %q", a.status)
	}
	a.open("https://h.test/b")
	command(a, "bookmark あとで <読む>")

	// 新しい順に並び、通信せずに表示し、番号で開ける
	n := len(*sent)
	command(a, "bookmarks")
	text := bodyText(a)
	if i, j := strings.Index(text, "01題名 /b <b> (h.test) あとで <読む>"), strings.Index(text, "02題名 /a <b> (h.test)"); i < 0 || j < i || len(*sent) != n {
		t.Fatalf("一覧 = %q", text)
	}
	command(a, "unbookmark 1")
	if text := bodyText(a); a.statusErr || strings.Contains(text, "/b") || !strings.Contains(text, "01題名 /a") || a.status != "ブックマークから削除しました" {
		t.Errorf("削除後 = %q, status = %q", text, a.status)
	}
	command(a, "unbookmark 9")
	if !a.statusErr {
		t.Errorf("status = %q", a.status)
	}
	a.follow(1)
	if a.res.FinalURL != "https://h.test/a?x=1#y" {
		t.Errorf("url = %q", a.res.FinalURL)
	}
	command(a, "unbookmark")
	if a.statusErr || strings.Contains(readFile(t, path), "h.test") {
		t.Errorf("status = %q", a.status)
	}
	command(a, "unbookmark")
	if a.status != "ブックマークにありません" {
		t.Errorf("status = %q", a.status)
	}
	a.back() // 残してあった画面ではなく、今の一覧を出す
	if text := bodyText(a); !strings.Contains(text, "ブックマークはありません") {
		t.Errorf("戻った一覧 = %q", text)
	}
}

func TestBookmarkOnStartPage(t *testing.T) {
	a, _, _ := newBookmarkApp(t)
	a.openApproved(startURL)
	if !strings.Contains(bodyText(a), "ブックマークはありません") {
		t.Error("ブックマークがないことを示していない")
	}
	for i := range startPageBookmarks + 1 {
		if err := a.bookmarks.add(core.Bookmark{URL: fmt.Sprintf("https://h.test/%d", i), Title: fmt.Sprintf("T%d.", i)}); err != nil {
			t.Fatal(err)
		}
	}
	a.reload()
	if text := bodyText(a); !strings.Contains(text, "01T10.") || !strings.Contains(text, "10T1.") || strings.Contains(text, "T0.") || !strings.Contains(text, "すべてのブックマーク") {
		t.Errorf("起動画面 = %q", text)
	}
	a.follow(startPageBookmarks + 1)
	if a.res.FinalURL != bookmarksURL || !strings.Contains(bodyText(a), "T0.") || !strings.Contains(a.topBarText(), "ブックマーク") {
		t.Errorf("url = %q", a.res.FinalURL)
	}
	command(a, "bookmark")
	if !a.statusErr {
		t.Error("組み込みのページを追加した")
	}
}

// 認証情報を含むかもしれない URL は、ファイルに残さない
func TestBookmarkRefusesCredentials(t *testing.T) {
	a, _, path := newBookmarkApp(t)
	submitURL(a, "bob: my secret @example.com")
	pressRune(a, 'y')
	if a.res == nil {
		t.Fatal("開けていない")
	}
	command(a, "bookmark")
	if !a.statusErr || strings.Contains(a.status, "secret") {
		t.Errorf("status = %q", a.status)
	}
	for _, u := range []string{"https://bob:secret@h.test/", "https://bob@h.test/", "https://h.test/?u=https://bob:secret@b.test/",
		"https://h.test/" + strings.Repeat("a", maxBookmarkURLBytes)} {
		a.res.FinalURL = u
		command(a, "bookmark")
		if !a.statusErr {
			t.Errorf("%.60q を追加した", u)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("ファイルを作った: %v", err)
	}

	// 利用者がファイルに書いたものも、一覧に出さない
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	src := "[bookmark]\n0 = {url = \"https://bob:secret@h.test/\"}\n1 = {url = \"javascript:alert(1)\"}\n2 = {url = \"https://h.test/ok\", title = \"see https://x:hidden@h.test/ \", memo = \"https://x:hidden@h.test/ \"}\n"
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	command(a, "bookmarks")
	if text := bodyText(a); strings.Contains(text, "secret") || strings.Contains(text, "hidden") || len(a.page.Links) != 1 {
		t.Errorf("一覧 = %q", text)
	}
}

func TestBookmarkKeepsConfig(t *testing.T) {
	a, _, path := newBookmarkApp(t)
	a.open("https://h.test/a")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	const config = "# 自分の設定\n[ui]\nlanguage = \"ja\" # 日本語\n"
	if err := os.WriteFile(path, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(filepath.Dir(path), "link.toml")
	if err := os.Symlink("config.toml", link); err == nil { // dotfiles をリンクで管理していても、リンクを壊さない
		a.bookmarks.path = link
	}
	command(a, "bookmark")
	if got := readFile(t, path); !strings.HasPrefix(got, config) || !strings.Contains(got, "https://h.test/a") {
		t.Errorf("ファイル = %q", got)
	}
	if info, _ := os.Stat(path); runtime.GOOS != "windows" && info.Mode().Perm() != 0o644 {
		t.Errorf("権限を変えた: %v", info.Mode())
	}

	// 読み取れないファイルは変更しない
	const broken = "これは設定ではない\n"
	if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	command(a, "bookmark")
	if got := readFile(t, path); got != broken || !a.statusErr {
		t.Errorf("ファイル = %q, status = %q", got, a.status)
	}
	command(a, "bookmarks")
	if !strings.Contains(bodyText(a), "読み込めません") {
		t.Errorf("一覧 = %q", bodyText(a))
	}
	a.openApproved(startURL) // 起動画面は出る
	if !strings.Contains(bodyText(a), "[検索]") {
		t.Error("起動画面を出せない")
	}
}

// 複数の KTB が同時に追加しても、どれも失われない
func TestBookmarkConcurrentAdd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			s := bookmarkStore{path: path}
			if err := s.add(core.Bookmark{URL: fmt.Sprintf("https://h.test/%d", i)}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	list, err := (&bookmarkStore{path: path}).list()
	if err != nil || len(list) != 8 {
		t.Errorf("%d 件 (%v)", len(list), err)
	}
}
