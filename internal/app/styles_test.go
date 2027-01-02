package app

import (
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

const stylePage = `<title>T</title><link rel=stylesheet href=/slow.css>
<p class=a style="background:url(/1.png)">one<p class=b style="background:url(/2.png)">two`

// newStyleApp は、/slow.css が release を閉じるまで応答しないサイトにつながるアプリを作る。
func newStyleApp(t *testing.T, page, cssType string) (a *App, s tcell.SimulationScreen, started chan *http.Request, release chan struct{}, hits func(string) int) {
	t.Helper()
	a, s, _ = newImageApp(t, protocolKitty, 80, 30)
	started, release = make(chan *http.Request, 10), make(chan struct{})
	var mu sync.Mutex
	count := map[string]int{}
	a.fetcher.Client.Transport = roundTripFunc51(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		count[r.URL.Path]++
		mu.Unlock()
		res := func(status int, kind, body string) (*http.Response, error) {
			return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {kind}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
		}
		switch r.URL.Path {
		case "/slow.css":
			started <- r
			select {
			case <-release:
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
			return res(200, cssType, "@media (min-width:900px){.a{display:none}}")
		case "/":
			return res(200, "text/html", page)
		}
		return res(404, "text/plain", "")
	})
	return a, s, started, release, func(path string) int {
		mu.Lock()
		defer mu.Unlock()
		return count[path]
	}
}

func imagePaths(a *App) string {
	var urls []string
	for _, img := range a.page.Images {
		urls = append(urls, strings.TrimPrefix(img.URL, "https://h.test"))
	}
	return strings.Join(urls, " ")
}

func TestPageStylesheet(t *testing.T) {
	a, _, _, release, hits := newStyleApp(t, stylePage, "text/css")
	close(release)
	a.open("https://h.test/")
	if got := imagePaths(a); got != "/2.png" || a.status != "" {
		t.Errorf("images = %q, status = %q", got, a.status)
	}
	if hits("/1.png") != 0 {
		t.Error("隠れた画像を取得した")
	}
	a.resize()
	a.rerender()
	if got := imagePaths(a); got != "/2.png" || hits("/slow.css") != 1 {
		t.Errorf("描き直し: images = %q, CSS = %d 回", got, hits("/slow.css"))
	}
	if md, err := a.pageMarkdown(); err != nil || strings.Contains(md, "1.png") || !strings.Contains(md, "2.png") {
		t.Errorf("Markdown = %q, %v", md, err)
	}
	a.reload()
	if hits("/slow.css") != 2 {
		t.Errorf("再読込で CSS を取得し直していない: %d 回", hits("/slow.css"))
	}
}

// 画像が OFF のときは、CSS のあるサイトにも接続しない。ON にしたときに取得する。
func TestStylesheetImagesOff(t *testing.T) {
	a, _, _, release, hits := newStyleApp(t, stylePage, "text/css")
	close(release)
	a.noImages = true
	a.open("https://h.test/")
	if hits("/slow.css") != 0 {
		t.Error("画像が OFF なのに取得した")
	}
	a.setImages(true)
	if got := imagePaths(a); got != "/2.png" || a.status != "画像をONにしました" {
		t.Errorf("images = %q, status = %q", got, a.status)
	}
}

func TestStylesheetType(t *testing.T) {
	a, _, _, release, _ := newStyleApp(t, stylePage, "text/html")
	close(release)
	a.open("https://h.test/")
	if got := imagePaths(a); got != "/1.png /2.png" {
		t.Errorf("images = %q", got)
	}
}

// CSS を待つのをやめても、ページは表示する。
func TestCancelStylesheet(t *testing.T) {
	a, s, started, _, _ := newStyleApp(t, stylePage, "text/css")
	r := during(t, started, func() { a.open("https://h.test/") }, func() { s.InjectKey(tcell.KeyEscape, 0, tcell.ModNone) })
	waitCanceled(t, r)
	if got := imagePaths(a); got != "/1.png /2.png" || a.history.Len() != 1 || a.status != "" {
		t.Errorf("images = %q, 履歴 = %d, status = %q", got, a.history.Len(), a.status)
	}
}

// CSS を待つ間に終了したら、描き直しも画像の取得もしない。
func TestQuitStylesheet(t *testing.T) {
	quit := func(s tcell.SimulationScreen) func() {
		return func() { s.InjectKey(tcell.KeyCtrlQ, 0, tcell.ModCtrl) }
	}
	check := func(name string, a *App, hits func(string) int) {
		t.Helper()
		if !a.quit || a.loader != nil || hits("/1.png")+hits("/2.png") != 0 {
			t.Errorf("%s: quit = %v, 画像 = %d 回", name, a.quit, hits("/1.png")+hits("/2.png"))
		}
	}

	a, s, started, _, hits := newStyleApp(t, stylePage, "text/css")
	during(t, started, func() { a.open("https://h.test/") }, quit(s))
	check("開く", a, hits)
	if a.history.Len() != 0 {
		t.Errorf("履歴 = %d 件", a.history.Len())
	}

	a, s, started, _, hits = newStyleApp(t, stylePage, "text/css")
	a.noImages = true
	a.open("https://h.test/")
	during(t, started, func() { a.setImages(true) }, quit(s))
	check("画像を ON", a, hits)

	a, s, started, _, hits = newStyleApp(t, stylePage, "text/css")
	a.noImages = true
	a.open("https://h.test/")
	during(t, started, func() { a.setImageNumbers(true) }, quit(s))
	check("番号", a, hits)
	if a.imageShow {
		t.Error("番号を付けた")
	}

	// 画像が OFF の間に開いたページへ戻る途中。履歴の位置は、表示中のページのまま
	a, s, started, _, hits = newStyleApp(t, stylePage, "text/css")
	a.noImages = true
	a.open("https://h.test/")
	a.open("https://h.test/other")
	a.noImages = false
	during(t, started, a.back, quit(s))
	check("戻る", a, hits)
	if cur, _ := a.history.Current(); cur != "https://h.test/other" || a.res.FinalURL != cur {
		t.Errorf("履歴 = %q, 表示 = %q", cur, a.res.FinalURL)
	}
}

// 書き方が違っても、同じ URL の CSS は1回だけ取得する。
func TestStylesheetOnce(t *testing.T) {
	a, _, _, release, hits := newStyleApp(t, "<link rel=stylesheet href=./slow.css>"+stylePage, "text/css")
	close(release)
	a.open("https://h.test/")
	if got := imagePaths(a); got != "/2.png" || hits("/slow.css") != 1 {
		t.Errorf("images = %q, CSS = %d 回", got, hits("/slow.css"))
	}
}

// 画像と CSS で索引を共有していても、違う種類の応答は使わない。期限切れの再検証にも使わない。
func TestPartCacheType(t *testing.T) {
	f := NewFetcher()
	f.cache = newHTTPCache("")
	now := time.Now()
	f.cache.now = func() time.Time { return now }
	f.Client.Transport = roundTripFunc51(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("If-None-Match") != "" {
			return &http.Response{StatusCode: 304, Header: http.Header{}, Body: http.NoBody, Request: r}, nil
		}
		kind := "image/png"
		if strings.Contains(r.Header.Get("Accept"), "text/css") {
			kind = "text/css"
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {kind}, "Etag": {`"1"`}}, Body: io.NopCloser(strings.NewReader(kind)), Request: r}, nil
	})
	page := parseURLOr("https://h.test/", nil)
	for range 2 {
		for range 2 {
			img, err := f.FetchImage(t.Context(), "https://h.test/x", page)
			css, err2 := f.fetchPart(t.Context(), "https://h.test/x", page, styleAccept, isStyleType, false)
			if string(img) != "image/png" || string(css) != "text/css" || err != nil || err2 != nil {
				t.Errorf("画像 = %q, %v; CSS = %q, %v", img, err, css, err2)
			}
		}
		now = now.Add(48 * time.Hour)
	}
}

// 読み込みが長引いたら、タイトルバーの先頭でアニメーションを動かす（Issue #142）。
func TestLoadingAnimation(t *testing.T) {
	a, _, started, release := newSlowApp(t)
	a.open("https://h.test/a")
	frames, first := map[string]bool{}, ""
	a.screen = &topBarWatcher{Screen: a.screen, seen: func(bar string) {
		if frame, title, ok := strings.Cut(bar, " 読み込み中 | "); ok && strings.HasPrefix(title, "/a") {
			if first == "" {
				first = frame
			}
			frames[frame] = true
			if len(frames) == 3 {
				select {
				case <-release:
				default:
					close(release)
				}
			}
		}
	}}
	during(t, started, func() { a.open("https://h.test/slow") }, func() {})
	if len(frames) < 3 || first != spinFrames[0] {
		t.Errorf("コマ = %v, 最初 = %q", frames, first)
	}
	if a.draw(); a.loadingMark() != "" || a.page.Title != "/slow" {
		t.Errorf("終わった後: %q, %q", a.loadingMark(), a.page.Title)
	}
	// すぐに開けるページでは、ちらつかせない
	start := time.Now()
	a.screen.(*topBarWatcher).seen = func(bar string) {
		if strings.Contains(bar, "読み込み中") && time.Since(start) < spinInterval {
			t.Errorf("すぐに出た: %q", bar)
		}
	}

	a.open("https://h.test/b")
}

// topBarWatcher は、画面を出すたびにタイトルバーの文字を seen に渡す。
type topBarWatcher struct {
	tcell.Screen
	seen func(string)
}

func (w *topBarWatcher) Show() {
	w.Screen.Show()
	w.seen(rowText(w.Screen, 0, 80))
}
