package app

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

// newSlowApp は、パスに "slow" を含む要求にだけ、release を閉じるまで応答しないアプリを作る。
// started には、そのような要求が届くたびに要求が入る。
func newSlowApp(t *testing.T) (a *App, s tcell.SimulationScreen, started chan *http.Request, release chan struct{}) {
	t.Helper()
	a, s = newTestApp(t, 80, 24)
	started, release = make(chan *http.Request, 10), make(chan struct{})
	a.fetcher.Client.Transport = roundTripFunc51(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Path, "slow") {
			started <- r
			select {
			case <-release:
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
		}
		body := "<title>" + r.URL.Path + "</title><form method=post action=/slow><input name=q><button>Go</button></form>" + strings.Repeat("<p>行", 100)
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html; charset=utf-8"}, "Cache-Control": {"no-store"}},
			Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
	return a, s, started, release
}

// during は load を実行し、通信が始まったら別の goroutine で act を呼ぶ。止まったままなら失敗させる。
func during(t *testing.T, started chan *http.Request, load func(), act func()) *http.Request {
	t.Helper()
	got := make(chan *http.Request, 1)
	go func() {
		r := <-started
		act()
		got <- r
	}()
	timer := time.AfterFunc(20*time.Second, func() { panic("読み込みから戻らない") })
	defer timer.Stop()
	load()
	return <-got
}

func waitCanceled(t *testing.T, r *http.Request) {
	t.Helper()
	select {
	case <-r.Context().Done():
	case <-time.After(5 * time.Second):
		t.Error("通信が中止されていない")
	}
}

func TestCancelLoading(t *testing.T) {
	a, s, started, _ := newSlowApp(t)
	esc := func() { s.InjectKey(tcell.KeyEscape, 0, tcell.ModNone) }
	check := func(step, wantURL string) {
		t.Helper()
		cur, _ := a.history.Current()
		if a.res.FinalURL != wantURL || cur != wantURL || a.page.Title != strings.TrimPrefix(wantURL, "https://h.test") ||
			a.status != "読み込みを中止しました" || a.statusErr || a.quit || a.mode != modeView {
			t.Errorf("%s: url = %q, 履歴 = %q, status = %q", step, a.res.FinalURL, cur, a.status)
		}
	}
	a.noCache = true // 「戻る」「進む」でも通信させる
	a.open("https://h.test/a")
	a.scroll = 5

	waitCanceled(t, during(t, started, func() { a.open("https://h.test/slow") }, esc))
	check("リンク", "https://h.test/a")
	if a.history.Len() != 1 || a.scroll != 5 {
		t.Errorf("履歴 = %d 件, scroll = %d", a.history.Len(), a.scroll)
	}

	// 履歴を /slow1 → /b → /slow2 とし、/b から戻る・進む・再読込を中止する
	for _, u := range []string{"https://h.test/slow1", "https://h.test/b", "https://h.test/slow2"} {
		a.history.Visit(u)
	}
	a.history.Back()
	if !a.load("https://h.test/b") {
		t.Fatal(a.status)
	}
	during(t, started, a.back, esc)
	check("戻る", "https://h.test/b")
	during(t, started, a.forward, esc)
	check("進む", "https://h.test/b")
	if !a.history.CanBack() || !a.history.CanForward() {
		t.Error("履歴が失われた")
	}
	a.history.ReplaceCurrent("https://h.test/slow")
	during(t, started, a.reload, esc)
	if a.res.FinalURL != "https://h.test/b" || a.status != "読み込みを中止しました" {
		t.Errorf("再読込: url = %q, status = %q", a.res.FinalURL, a.status)
	}
}

func TestQuitWhileLoading(t *testing.T) {
	a, s, started, _ := newSlowApp(t)
	waitCanceled(t, during(t, started, func() { a.open("https://h.test/slow") }, func() { s.InjectKey(tcell.KeyCtrlQ, 0, tcell.ModCtrl) }))
	if !a.quit || a.res != nil {
		t.Errorf("quit = %v", a.quit)
	}
}

// 送信中の中止は、届いている場合があることを知らせる。その間の操作は捨て、二重に送信しない
func TestCancelPost(t *testing.T) {
	a, s, started, _ := newSlowApp(t)
	a.open("https://h.test/a")
	r := during(t, started, func() { command(a, "submit") }, func() {
		s.InjectKey(tcell.KeyRune, ':', tcell.ModNone)
		s.InjectKey(tcell.KeyRune, 'q', tcell.ModNone)
		s.InjectKey(tcell.KeyEscape, 0, tcell.ModNone)
	})
	if r.Method != http.MethodPost || !strings.Contains(a.status, "届いている場合があります") || a.res.FinalURL != "https://h.test/a" ||
		len(a.queued) != 0 || len(started) != 0 || a.history.Len() != 1 {
		t.Errorf("%s: status = %q, queued = %d, 追加の送信 = %d", r.Method, a.status, len(a.queued), len(started))
	}
}

// 読み込み中の操作は、終わってから順に実行する。中止したときは捨てる
func TestInputWhileLoading(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		a, s, started, release := newSlowApp(t)
		a.open("https://h.test/a")
		during(t, started, func() { a.open("https://h.test/slow") }, func() {
			s.InjectKey(tcell.KeyRune, 'j', tcell.ModNone)
			s.InjectKey(tcell.KeyRune, 'j', tcell.ModNone)
			s.InjectMouse(1, 1, tcell.Button1, tcell.ModNone)
			s.InjectMouse(1, 1, tcell.ButtonNone, tcell.ModNone)
			if cancel {
				s.InjectKey(tcell.KeyEscape, 0, tcell.ModNone)
				return
			}
			for s.HasPendingEvent() {
				time.Sleep(time.Millisecond)
			}
			close(release)
		})
		if cancel {
			if len(a.queued) != 0 || a.scroll != 0 || a.prevButtons != 0 {
				t.Errorf("中止: queued = %d, scroll = %d", len(a.queued), a.scroll)
			}
			continue
		}
		if a.page.Title != "/slow" || a.scroll != 0 || len(a.queued) != 4 {
			t.Fatalf("title = %q, scroll = %d, queued = %d", a.page.Title, a.scroll, len(a.queued))
		}
		for range 2 {
			a.handleKey(a.nextEvent().(*tcell.EventKey))
		}
		if a.scroll != 2 {
			t.Errorf("scroll = %d", a.scroll)
		}
	}
}

// 貼り付けた文字の中の Esc では中止しない。貼り付けは、読み込みの後に入力欄へ入る
func TestPasteWhileLoading(t *testing.T) {
	a, s, started, release := newSlowApp(t)
	during(t, started, func() { a.open("https://h.test/slow") }, func() {
		_ = s.PostEvent(tcell.NewEventPaste(true))
		s.InjectKey(tcell.KeyRune, 'q', tcell.ModNone)
		s.InjectKey(tcell.KeyEscape, 0, tcell.ModNone)
		_ = s.PostEvent(tcell.NewEventPaste(false))
		for s.HasPendingEvent() {
			time.Sleep(time.Millisecond)
		}
		close(release)
	})
	if a.page == nil || a.page.Title != "/slow" {
		t.Fatalf("status = %q", a.status)
	}
	for len(a.queued) > 0 {
		switch ev := a.nextEvent().(type) {
		case *tcell.EventKey:
			a.handleKey(ev)
		case *tcell.EventPaste:
			a.handlePaste(ev)
		}
	}
	if a.quit || a.mode != modeURL || string(a.input) != "q" {
		t.Errorf("mode = %v, input = %q", a.mode, string(a.input))
	}
}

func TestResizeWhileLoading(t *testing.T) {
	a, s, started, release := newSlowApp(t)
	a.open("https://h.test/a")
	during(t, started, func() { a.open("https://h.test/slow") }, func() {
		s.SetSize(40, 10)
		_ = s.PostEvent(tcell.NewEventResize(40, 10))
		for s.HasPendingEvent() {
			time.Sleep(time.Millisecond)
		}
		close(release)
	})
	if a.page.Title != "/slow" || a.renderWidth != 40 || a.statusErr {
		t.Errorf("title = %q, 幅 = %d, status = %q", a.page.Title, a.renderWidth, a.status)
	}
}

// 中止した取得が残っている間に、次のページを開いても混ざらない
func TestLateResultIgnored(t *testing.T) {
	a, s := newTestApp(t, 80, 24)
	started, release, finished := make(chan struct{}, 1), make(chan struct{}), make(chan struct{})
	a.fetcher.Client.Transport = roundTripFunc51(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/slow" { // 中止に応じない通信
			started <- struct{}{}
			<-release
			defer close(finished)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html"}, "Cache-Control": {"max-age=60"}},
			Body: io.NopCloser(strings.NewReader("<title>" + r.URL.Path + "</title>")), Request: r}, nil
	})
	go func() {
		<-started
		s.InjectKey(tcell.KeyEscape, 0, tcell.ModNone)
	}()
	a.openApproved("https://h.test/slow")
	a.approved = map[string]bool{"https://h.test/b": true} // 残っている取得と競合しないこと（-race で確かめる）
	a.openApproved("https://h.test/b")
	close(release)
	<-finished
	a.open("https://h.test/c")
	if a.page.Title != "/c" || a.history.Len() != 2 || a.statusErr {
		t.Errorf("title = %q, 履歴 = %d 件, status = %q", a.page.Title, a.history.Len(), a.status)
	}
}
