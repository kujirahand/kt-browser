package app

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/testenv"
)

func newVisitApp(t *testing.T) (*App, *[]*http.Request, string) {
	t.Helper()
	a, _, sent := newConfirmApp(t, 80, 24, func(r *http.Request) *http.Response {
		h := http.Header{"Content-Type": {"text/html; charset=utf-8"}}
		switch r.URL.Path {
		case "/missing":
			return &http.Response{StatusCode: 404, Header: h, Body: io.NopCloser(strings.NewReader("<p>x"))}
		case "/move":
			h.Set("Location", "/moved")
			return &http.Response{StatusCode: 302, Header: h, Body: http.NoBody}
		}
		body := "<title>題名 " + r.URL.Path + " &lt;b&gt;\x1b</title><p>本文<p id=y>y<form method=post action=/post><button>送る</button></form>"
		return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(body))}
	})
	a.visits.path = filepath.Join(t.TempDir(), "data", "history.jsonl")
	a.visits.now = func() time.Time { return time.Date(2027, 1, 1, 9, 5, 0, 0, time.Local) }
	return a, sent, a.visits.path
}

func visitURLs(t *testing.T, a *App) string {
	t.Helper()
	list, _, err := a.visits.search("", core.MaxVisits)
	if err != nil {
		t.Fatal(err)
	}
	var urls []string
	for _, v := range list {
		urls = append(urls, strings.TrimPrefix(v.URL, "https://h.test"))
	}
	return strings.Join(urls, " ")
}

func TestVisits(t *testing.T) {
	a, sent, path := newVisitApp(t)
	a.open("https://h.test/a")
	a.open("https://h.test/b?x=1&y=2#y")
	a.open("https://h.test/move")
	a.open("https://h.test/missing")
	a.back()
	a.open("https://h.test/a") // 2回目は、新しい位置へ移すだけ
	a.open("https://h.test/a#y")
	if got := visitURLs(t, a); got != "/a /moved /b?x=1&y=2" {
		t.Fatalf("履歴 = %q", got)
	}
	if info, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("権限 = %v, %v", info, err)
	}

	// 別の KTB（再起動した後）でも、通信せずに一覧を出し、番号で開ける
	b, sentB, _ := newVisitApp(t)
	b.visits.path = path
	command(b, "history")
	text := bodyText(b)
	i, j := strings.Index(text, "09:05 01題名 /a <b> (h.test)"), strings.Index(text, "03題名 /b <b> (h.test)")
	if i < 0 || j < i || !strings.Contains(text, "2027-01-01") || len(*sentB) != 0 || !strings.Contains(b.topBarText(), "閲覧履歴") {
		t.Fatalf("一覧 = %q, 上部 = %q", text, b.topBarText())
	}
	command(b, "history /B")
	if text := bodyText(b); len(b.page.Links) != 1 || !strings.Contains(text, "01題名 /b") {
		t.Fatalf("検索 = %q", text)
	}
	b.follow(1)
	if b.res.FinalURL != "https://h.test/b?x=1&y=2" || visitURLs(t, b) != "/b?x=1&y=2 /a /moved" {
		t.Errorf("url = %q, 履歴 = %q", b.res.FinalURL, visitURLs(t, b))
	}
	b.back()
	if len(b.page.Links) != 1 || len(*sentB) != 1 {
		t.Errorf("戻った一覧 = %q", bodyText(b))
	}

	// 一覧の検索欄。どの入力も送信しない
	n := len(*sent)
	for _, c := range []struct {
		query string
		links int
	}{{"moved", 1}, {"bob: my secret @example.com", 0}, {"", 3}} {
		command(b, "F1")
		pressKey(b, tcell.KeyCtrlU)
		typeText(b, c.query)
		pressKey(b, tcell.KeyEnter)
		if b.mode != modeView || len(b.page.Links) != c.links || len(*sentB) != 1 {
			t.Errorf("%q: mode = %v, 一覧 = %q", c.query, b.mode, bodyText(b))
		}
	}

	command(b, "clear-history")
	if b.statusErr || b.status != "閲覧履歴を消去しました" || !strings.Contains(bodyText(b), "閲覧履歴はありません") {
		t.Errorf("status = %q, 一覧 = %q", b.status, bodyText(b))
	}
	for b.history.CanBack() { // 消した履歴を、残してある画面で出さない
		b.back()
		if len(b.page.Links) != 0 {
			t.Errorf("戻った一覧 = %q", bodyText(b))
		}
	}
	command(a, "history")
	if got := visitURLs(t, a); got != "" || len(*sent) != n {
		t.Errorf("履歴 = %q", got)
	}
}

// 認証情報を含むかもしれない URL は、ファイルに残さない
func TestVisitsExcludeCredentials(t *testing.T) {
	a, _, path := newVisitApp(t)
	submitURL(a, "bob: my secret @example.com") // 検索サービスへの送信を認める
	pressRune(a, 'y')
	submitURL(a, "https://bob:secret@h.test/")
	a.open("https://h.test/login?token=secret")
	a.open("https://h.test/cb#access_token=secret")
	a.open("https://h.test/" + strings.Repeat("a", maxVisitURLBytes))

	// 送信を認めた URL の転送先
	a.approved["https://h.test/move"] = true
	a.openApproved("https://h.test/move#x")
	if a.res.FinalURL != "https://h.test/moved#x" {
		t.Fatalf("url = %q", a.res.FinalURL)
	}
	command(a, "submit") // POST の結果
	if a.res.FinalURL != "https://h.test/post" {
		t.Fatalf("url = %q", a.res.FinalURL)
	}
	command(a, "help")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("ファイルを作った: %q", readFile(t, path))
	}

	// 書き換えられたファイルのものも、一覧に出さない
	a.open("https://h.test/ok")
	body := readFile(t, path)
	for _, u := range []string{"https://bob:secret@h.test/", "javascript:alert(1)", "https://h.test/?password=secret"} {
		body += fmt.Sprintf(`{"time":"2027-01-01T00:00:00Z","url":%q,"title":"https://x:hidden@h.test/ "}`+"\n", u)
	}
	body += `{"time":"2027-01-01T00:00:00Z","url":"https://h.test/t","title":"see https://x:hidden@h.test/ "}` + "\n"
	writeFile(t, path, body)
	command(a, "history")
	if text := bodyText(a); strings.Contains(text, "secret") || strings.Contains(text, "hidden") || len(a.page.Links) != 2 {
		t.Errorf("一覧 = %q", text)
	}
}

// 別のファイルを指定していたら上書きせず、ページは普通に表示する
func TestVisitsKeepOtherFile(t *testing.T) {
	a, _, _ := newVisitApp(t)
	a.visits.path = filepath.Join(t.TempDir(), "note.txt")
	writeFile(t, a.visits.path, "memo\n")
	a.open("https://h.test/a")
	if !a.statusErr || !strings.Contains(a.status, "閲覧履歴を保存できません") || a.res == nil {
		t.Errorf("status = %q", a.status)
	}
	a.open("https://h.test/b")
	if a.statusErr { // 同じ失敗は1回だけ知らせる
		t.Errorf("status = %q", a.status)
	}
	command(a, "history")
	if !strings.Contains(bodyText(a), "閲覧履歴を読み込めません") {
		t.Errorf("一覧 = %q", bodyText(a))
	}
	command(a, "clear-history")
	if !a.statusErr || readFile(t, a.visits.path) != "memo\n" {
		t.Errorf("status = %q", a.status)
	}
}

func TestLoadVisits(t *testing.T) {
	a, _, _ := newVisitApp(t)
	cfg, file := filepath.Join(t.TempDir(), "config.toml"), filepath.Join(t.TempDir(), "h.jsonl")
	a.bookmarks.path = cfg
	t.Setenv("KTB_HISTORY_FILE", file)
	a.loadVisits()
	if a.visits.path != file {
		t.Errorf("path = %q", a.visits.path)
	}
	writeFile(t, cfg, "[ui]\nsave_history = no\n")
	a.loadVisits()
	command(a, "history")
	if a.visits.path != "" || !strings.Contains(bodyText(a), "設定を読み込めないため") {
		t.Errorf("path = %q, 一覧 = %q", a.visits.path, bodyText(a))
	}
	writeFile(t, cfg, "[ui]\nsave_history = false\n")
	a.loadVisits()
	a.open("https://h.test/a")
	command(a, "history")
	if a.visits.path != "" || len(a.page.Links) != 1 || !strings.Contains(bodyText(a), "終了すると消えます") {
		t.Errorf("path = %q, 一覧 = %q", a.visits.path, bodyText(a))
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Error("ファイルに残した")
	}
}

// 上限まで保存していても、記録と一覧で画面を待たせない
func TestVisitsMany(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	a, _, path := newVisitApp(t)
	var list []core.Visit
	for i := range core.MaxVisits {
		u := fmt.Sprintf("https://h.test/%d?q=", i)
		list = append(list, core.Visit{Time: a.visits.now(), URL: u + strings.Repeat("a:", (maxVisitURLBytes-len(u))/2), Title: "T"})
	}
	body, err := core.FormatVisits(list)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, string(body))
	start := time.Now()
	a.open("https://h.test/a")
	command(a, "history")
	t.Logf("%v", time.Since(start))
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("%v かかった", d)
	}
	if !strings.Contains(bodyText(a), "新しい 200 件だけを表示しています（全 2000 件）") || len(a.page.Links) != maxShownVisits {
		t.Errorf("リンク = %d", len(a.page.Links))
	}
}
