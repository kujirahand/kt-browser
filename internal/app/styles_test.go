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

// 読み込みが長引いたら、タイトルバーの先頭でアニメーションを動かす（Issue #142）。
func TestLoadingAnimation(t *testing.T) {
	a, _, started, release := newSlowApp(t)
	a.open("https://h.test/a")
	frames := map[string]bool{}
	a.screen = &topBarWatcher{Screen: a.screen, seen: func(bar string) {
		if frame, title, ok := strings.Cut(bar, " 読み込み中 | "); ok && strings.HasPrefix(title, "/a") {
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
	if len(frames) < 3 {
		t.Errorf("コマ = %v", frames)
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
