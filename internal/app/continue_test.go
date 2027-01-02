package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
)

// quitNow は、表示中のページを開いたまま終了する。
func quitNow(a *App) {
	a.screen.(tcell.SimulationScreen).InjectKey(tcell.KeyCtrlQ, 0, tcell.ModCtrl)
	a.run(core.Target{URL: a.res.FinalURL + "#none"}) // ページ内の移動なので、ページも位置も変わらない
}

// continued は、path の閲覧履歴を使って --continue で起動し、すぐに終了した画面を返す。
func continued(t *testing.T, path string) *App {
	t.Helper()
	a, _, _ := newVisitApp(t)
	a.visits.path = path
	a.openLastPage() // run に任せると、先に届いた Ctrl+Q が読み込みを中止することがある
	status, isErr := a.status, a.statusErr
	quitNow(a)
	a.status, a.statusErr = status, isErr
	return a
}

func TestContinue(t *testing.T) {
	a, _, path := newVisitApp(t)
	a.open("https://h.test/a")
	a.open("https://h.test/b")
	a.back() // 一覧では /b が最も新しいが、開いているのは /a
	quitNow(a)
	if got := visitURLs(t, a); got != "/b /a" {
		t.Errorf("履歴の順 = %q", got)
	}
	for range 2 { // 続けて使っても同じページを開く
		b := continued(t, path)
		if b.res.FinalURL != "https://h.test/a" || b.statusErr {
			t.Fatalf("開いたページ = %q, status = %q", b.res.FinalURL, b.status)
		}
		if b.back(); b.res.FinalURL != startURL {
			t.Errorf("戻った先 = %q", b.res.FinalURL)
		}
	}

	// 正常に終了しなかったら、最後に開いたページ
	c, _, _ := newVisitApp(t)
	c.visits.path = path
	c.open("https://h.test/c")
	if b := continued(t, path); b.res.FinalURL != "https://h.test/c" {
		t.Errorf("開いたページ = %q", b.res.FinalURL)
	}

	// 記録しないページで終了したら、記録した中で最も新しいページ
	d, _, _ := newVisitApp(t)
	d.visits.path = path
	d.open("https://h.test/d")
	d.open("https://h.test/x?access_token=abc")
	quitNow(d)
	if b := continued(t, path); b.res.FinalURL != "https://h.test/d" {
		t.Errorf("開いたページ = %q", b.res.FinalURL)
	}
}

func TestContinuePosition(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	a := newReadingApp(t, 80, path, "text/html")
	a.open("https://h.test/a")
	a.open("https://h.test/b")
	a.back()
	scrollToText(t, a, "段落30 ")
	quitNow(a)

	b := newReadingApp(t, 80, path, "text/html")
	b.openLastPage()
	if b.res.FinalURL != "https://h.test/a" || !strings.HasPrefix(topText(b), "段落30 ") {
		t.Errorf("開いたページ = %q, 先頭 = %q", b.res.FinalURL, topText(b))
	}
}

func TestContinueWithoutRecord(t *testing.T) {
	dir := t.TempDir()
	broken, edited := filepath.Join(dir, "broken"), filepath.Join(dir, "edited")
	writeFile(t, broken, "別のファイル\n")
	// 手で書き換えられていても、認証情報を含む URL や http 以外は開かない
	writeFile(t, edited, `{"time":"2027-01-01T00:00:00Z","url":"file:///etc/passwd","title":""}`+"\n"+
		`{"time":"2027-01-01T00:00:00Z","url":"https://u:secret@h.test/","title":"","last":true}`+"\n")
	for path, want := range map[string]string{
		"":                         "記録がありません",
		filepath.Join(dir, "none"): "記録がありません",
		edited:                     "記録がありません",
		broken:                     "閲覧履歴を読み込めません",
	} {
		a := continued(t, path)
		if a.res.FinalURL != startURL || !strings.Contains(a.status, want) || strings.Contains(a.status, "secret") {
			t.Errorf("%q: 開いたページ = %q, status = %q", path, a.res.FinalURL, a.status)
		}
	}
	if body, err := os.ReadFile(broken); err != nil || string(body) != "別のファイル\n" {
		t.Errorf("書き換えた: %q, %v", body, err)
	}
}
