package app

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func anchorPage() string {
	var b strings.Builder
	b.WriteString(`<nav id="menu">MENU</nav><main><p><a href="#sec">go</a> <a href="#menu">menu</a> <a href="#none">none</a></p>`)
	for i := range 100 {
		fmt.Fprintf(&b, "<p>line%d</p>", i)
	}
	b.WriteString(`<h2 id="sec">SECTION</h2>`)
	for i := range 100 {
		fmt.Fprintf(&b, "<p>after%d</p>", i)
	}
	return b.String() + "</main>"
}

func topLine(a *App) string {
	line, _, _ := a.rowAt(a.scroll)
	return a.page.Lines[line].Text
}

func TestAnchorJumpAndHistory(t *testing.T) {
	a, _, sent := newConfirmApp(t, 80, 24, func(r *http.Request) *http.Response {
		return response54(200, "text/html; charset=utf-8", anchorPage(), "")
	})
	a.contentOnly = true
	submitURL(a, "https://h.test/")
	a.scroll = 4
	from := topLine(a)
	a.follow(1)
	if !strings.Contains(topLine(a), "SECTION") || a.res.FinalURL != "https://h.test/#sec" || a.history.Len() != 2 {
		t.Fatalf("移動していない: %q %s（%s）", topLine(a), a.res.FinalURL, a.status)
	}
	a.back()
	if topLine(a) != from || a.res.FinalURL != "https://h.test/" {
		t.Errorf("戻る: %q, want %q（%s）", topLine(a), from, a.res.FinalURL)
	}
	a.forward()
	if !strings.Contains(topLine(a), "SECTION") {
		t.Errorf("進む: %q", topLine(a))
	}
	a.follow(3)
	if !a.statusErr || a.history.Len() != 2 || !strings.Contains(topLine(a), "SECTION") {
		t.Errorf("ない移動先: %q, Len = %d", a.status, a.history.Len())
	}
	if len(*sent) != 1 {
		t.Errorf("ページ内の移動で %d 回通信した", len(*sent)-1)
	}
	a.follow(2)
	if a.contentOnly || !strings.Contains(topLine(a), "MENU") || a.status == "" {
		t.Errorf("本文の外: contentOnly = %v, %q, status = %q", a.contentOnly, topLine(a), a.status)
	}
	if len(*sent) != 1 {
		t.Errorf("ページ全体への切り替えで通信した")
	}
	a.back()
	if !a.contentOnly || !strings.Contains(topLine(a), "SECTION") {
		t.Errorf("切り替える前へ戻る: contentOnly = %v, %q", a.contentOnly, topLine(a))
	}
	a.forward()
	if a.contentOnly || !strings.Contains(topLine(a), "MENU") {
		t.Errorf("切り替えた後へ進む: contentOnly = %v, %q", a.contentOnly, topLine(a))
	}
}

func TestAnchorOnLoadAndReload(t *testing.T) {
	a, _, sent := newConfirmApp(t, 80, 24, func(r *http.Request) *http.Response {
		if r.URL.Path == "/old" {
			return response54(302, "text/html", "", "/new")
		}
		return response54(200, "text/html; charset=utf-8", anchorPage(), "")
	})
	for _, u := range []string{"https://h.test/#sec", "https://h.test/old#sec"} {
		submitURL(a, u)
		if !strings.Contains(topLine(a), "SECTION") {
			t.Errorf("%s: %q（%s）", u, topLine(a), a.status)
		}
	}
	submitURL(a, "https://h.test/#sec")
	a.scroll = 0
	n := len(*sent)
	a.reload()
	if len(*sent) != n+1 || !strings.Contains(topLine(a), "SECTION") {
		t.Errorf("再読込: %d 回, %q", len(*sent)-n, topLine(a))
	}
	// 別のページから戻ったときは、スナップショットから通信せずに復元でき、--no-cache なら読み直す
	submitURL(a, "https://other.test/")
	n = len(*sent)
	a.back()
	if len(*sent) != n || a.res.FinalURL != "https://h.test/#sec" {
		t.Errorf("戻る（キャッシュあり）: %d 回, %s", len(*sent)-n, a.res.FinalURL)
	}
	a.forward()
	a.noCache = true
	a.fetcher.cache = nil
	n = len(*sent)
	a.back()
	if len(*sent) != n+1 || a.res.FinalURL != "https://h.test/#sec" {
		t.Errorf("戻る（キャッシュなし）: %d 回, %s", len(*sent)-n, a.res.FinalURL)
	}
}

func TestAnchorResizeKeepsURL(t *testing.T) {
	a, s, _ := newConfirmApp(t, 80, 24, func(r *http.Request) *http.Response {
		return response54(200, "text/html; charset=utf-8", `<p>x</p><p id="s"><a href="?q=1">q</a> <a href="">self</a></p>`, "")
	})
	submitURL(a, "https://h.test/#s")
	s.SetSize(40, 24)
	a.rerender()
	for _, l := range a.page.Links {
		if strings.Contains(l.URL, "#") {
			t.Errorf("リンク %q に今の位置が引き継がれた", l.URL)
		}
	}
}

func TestAnchorReloadedPageIsNewDocument(t *testing.T) {
	body := anchorPage()
	a, _, sent := newConfirmApp(t, 80, 24, func(r *http.Request) *http.Response {
		return response54(200, "text/html; charset=utf-8", body, "")
	})
	submitURL(a, "https://h.test/")
	a.follow(1)
	body = strings.Replace(body, "SECTION", "UPDATED", 1)
	a.reload()
	if !strings.Contains(topLine(a), "UPDATED") {
		t.Fatalf("reload 後 = %q", topLine(a))
	}
	n := len(*sent)
	a.back()
	// moveInPage で読み直した後のページ内の先頭へスクロールするだけにならず、履歴の前のページとして扱う
	if a.res.FinalURL != "https://h.test/" {
		t.Errorf("FinalURL = %s", a.res.FinalURL)
	}
	// キャッシュなしならサーバーへ再取得に行くことも確かめる
	a.forward()
	a.noCache = true
	a.fetcher.cache = nil
	n = len(*sent)
	a.back()
	if len(*sent) != n+1 {
		t.Error("読み直す前のページへ、読み直した後の内容のまま戻った")
	}
}

func TestAnchorTopLink(t *testing.T) {
	a, _, sent := newConfirmApp(t, 80, 24, func(r *http.Request) *http.Response {
		return response54(200, "text/html; charset=utf-8", `<a href="#">top</a>`+strings.Repeat("<p>x</p>", 100), "")
	})
	submitURL(a, "https://h.test/")
	a.scroll = 50
	a.follow(1)
	if len(*sent) != 1 || a.scroll != 0 || a.statusErr {
		t.Errorf("通信 %d 回, scroll = %d, %q", len(*sent), a.scroll, a.status)
	}
	a.back()
	if len(*sent) != 1 || a.scroll != 50 {
		t.Errorf("戻る: 通信 %d 回, scroll = %d", len(*sent), a.scroll)
	}
}

func TestAnchorKeptAfterRedirect(t *testing.T) {
	a, _, _ := newConfirmApp(t, 80, 24, func(r *http.Request) *http.Response {
		if r.URL.Path == "/old" {
			return response54(302, "text/html", "", "/new")
		}
		return response54(200, "text/html; charset=utf-8", anchorPage(), "")
	})
	submitURL(a, "https://h.test/old#sec")
	a.reload()
	if a.res.FinalURL != "https://h.test/new#sec" || !strings.Contains(topLine(a), "SECTION") {
		t.Errorf("%s: %q", a.res.FinalURL, topLine(a))
	}
}

func TestAnchorKeptAfterRerender(t *testing.T) {
	src := `<nav><p>a</p><p>b</p><p>c</p></nav><p>` + strings.Repeat("word ", 800) + `</p><h2 id="s">SECTION</h2>` + strings.Repeat("<p>x</p>", 100)
	a, s, _ := newConfirmApp(t, 80, 24, func(r *http.Request) *http.Response {
		return response54(200, "text/html; charset=utf-8", src, "")
	})
	submitURL(a, "https://h.test/#s")
	check := func(step string) {
		t.Helper()
		if !strings.Contains(topLine(a), "SECTION") {
			t.Errorf("%s: %q", step, topLine(a))
		}
	}
	check("開く")
	s.SetSize(20, 24)
	a.resize()
	check("幅を縮める")
	a.toggle()
	check("表示を切り替える")
	a.scroll = 30 // 見出しから離れた後は、読んでいた位置を保つ
	s.SetSize(80, 24)
	a.resize()
	if !strings.Contains(topLine(a), "word") {
		t.Errorf("離れた後: %q", topLine(a))
	}
}

func TestAnchorImageOnForward(t *testing.T) {
	site := newImageSite(t, `<p><a href="#photo">go</a></p>`+strings.Repeat("<p>x</p>", 50)+`<p><img id="photo" src="/1.png" alt="PHOTO"></p>`+strings.Repeat("<p>AFTER</p>", 50))
	close(site.release)
	a, _, _ := newImageApp(t, protocolKitty, 80, 24)
	a.open(site.URL + "/")
	waitImages(t, a, 1)
	a.follow(1)
	want := topLine(a)
	a.back()
	a.forward()
	if got := topLine(a); got != want || !strings.Contains(got, "PHOTO") {
		t.Errorf("進む: %q, want %q", got, want)
	}
}
