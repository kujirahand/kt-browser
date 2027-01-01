package app

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
)

// newWatchApp は、要求のたびに内容が変わる40行のページを返すサーバーにつないだ App を作る。
func newWatchApp(t *testing.T) (a *App, sent *[]*http.Request) {
	t.Helper()
	n := 0
	a, _, sent = newConfirmApp(t, 100, 12, func(r *http.Request) *http.Response {
		n++
		body := fmt.Sprintf("<h1>版%d</h1><form method=post action=/post><input name=q></form>%s", n, strings.Repeat("<p>本文", 40))
		if r.URL.Path == "/moved" && n > 1 {
			return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"/login"}}, Body: http.NoBody}
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html"}, "Cache-Control": {"max-age=600"}},
			Body: io.NopCloser(strings.NewReader(body))}
	})
	t.Cleanup(func() { a.stopWatch() })
	return a, sent
}

// elapse は更新の時刻が来たことにして、イベントの後の確認を行う。
func elapse(a *App) {
	if a.watch != nil {
		a.watch.next = time.Now().Add(-time.Second)
	}
	a.checkWatch()
}

func TestWatchReloads(t *testing.T) {
	a, sent := newWatchApp(t)
	a.visit(core.Target{URL: "https://h.test/"})
	command(a, "watch 30")
	if a.watch == nil || a.watchLabel() != "[自動更新 30秒]" {
		t.Fatalf("status = %q", a.status)
	}
	a.checkWatch()
	if len(*sent) != 1 {
		t.Fatal("時刻の前に更新した")
	}
	a.scrollBy(10)
	before := a.scroll
	elapse(a)
	if len(*sent) != 2 || (*sent)[1].Method != "GET" || a.page.Lines[0].Text == "" || !strings.Contains(a.page.Lines[0].Text, "版2") {
		t.Fatalf("要求 %d 件, %q", len(*sent), a.page.Lines[0].Text)
	}
	if before == 0 || a.scroll != before || a.watch == nil || a.watchDue() {
		t.Errorf("scroll = %d（元は %d）, watch = %+v", a.scroll, before, a.watch)
	}
	// 失敗しても元のページを残して続ける
	a.fetcher.Client.Transport = failTransport{io.ErrUnexpectedEOF}
	elapse(a)
	if !a.statusErr || a.watch == nil || !strings.Contains(a.page.Lines[0].Text, "版2") {
		t.Errorf("status = %q, watch = %v", a.status, a.watch)
	}
}

func TestWatchStops(t *testing.T) {
	for name, stop := range map[string]func(*App){
		"off":  func(a *App) { command(a, "watch off") },
		"Esc":  func(a *App) { a.handleKey(tcell.NewEventKey(tcell.KeyEscape, 0, 0)) },
		"クリック": func(a *App) { a.cancelWatch() },
		"移動":   func(a *App) { a.visit(core.Target{URL: "https://h.test/other"}) },
		"戻る":   func(a *App) { a.back() },
	} {
		a, sent := newWatchApp(t)
		a.visit(core.Target{URL: "https://h.test/first"})
		a.visit(core.Target{URL: "https://h.test/"})
		command(a, "watch 30")
		stop(a)
		n := len(*sent)
		elapse(a)
		if a.watch != nil || len(*sent) != n {
			t.Errorf("%s: watch = %v, 要求 %d → %d", name, a.watch, n, len(*sent))
		}
	}
	a, sent := newWatchApp(t)
	a.visit(core.Target{URL: "https://h.test/moved"})
	command(a, "watch 30")
	elapse(a)
	if a.watch != nil || !a.statusErr {
		t.Errorf("転送先で止まらない: %q, %d 件", a.status, len(*sent))
	}
}

func TestWatchWaitsForUser(t *testing.T) {
	a, sent := newWatchApp(t)
	a.visit(core.Target{URL: "https://h.test/"})
	command(a, "watch 30")
	a.enterURLMode()
	elapse(a)
	if len(*sent) != 1 || a.mode != modeURL || a.watchLabel() != "[自動更新 待機中]" {
		t.Fatalf("入力中に更新した: %d 件, mode = %v", len(*sent), a.mode)
	}
	a.leaveInput()
	command(a, "fill F1 書きかけ")
	elapse(a)
	if len(*sent) != 1 || len(a.formValues) == 0 {
		t.Fatalf("欄の値があるのに更新した: %d 件", len(*sent))
	}
	a.formValues = nil
	elapse(a)
	if len(*sent) != 2 {
		t.Errorf("待った後に更新しない: %d 件", len(*sent))
	}
}

func TestWatchNeverPosts(t *testing.T) {
	a, sent := newWatchApp(t)
	a.visit(core.Target{URL: "https://h.test/"})
	command(a, "submit")
	command(a, "watch 30")
	elapse(a)
	if n := len(*sent); n != 3 || (*sent)[1].Method != "POST" || (*sent)[2].Method != "GET" {
		t.Errorf("要求 %d 件, 最後は %s", n, (*sent)[n-1].Method)
	}
}

func TestWatchRefused(t *testing.T) {
	a, sent := newWatchApp(t)
	command(a, "watch 30")
	if a.watch != nil || !a.statusErr {
		t.Errorf("ページなし: %q", a.status)
	}
	a.visit(core.Target{URL: "https://h.test/?q=bob:+sec+@host", Confirm: true})
	pressRune(a, 'y')
	command(a, "watch 30")
	if a.watch != nil || !a.statusErr || len(*sent) != 1 {
		t.Errorf("確認した URL: %q, %d 件", a.status, len(*sent))
	}
}

// タイマーがイベントループを起こし、更新した後に終了できることを確かめる。
func TestWatchTimer(t *testing.T) {
	a, sent := newWatchApp(t)
	a.visit(core.Target{URL: "https://h.test/"})
	a.watch = &watchState{url: "https://h.test/", interval: 20 * time.Millisecond}
	a.scheduleWatch()
	deadline := time.Now().Add(5 * time.Second)
	for len(*sent) < 3 && time.Now().Before(deadline) {
		a.nextEvent()
		a.checkWatch()
	}
	if len(*sent) < 3 {
		t.Errorf("要求 %d 件", len(*sent))
	}
}

// 画像の番号を付けている間は、番号が消えないよう更新を待つ。Esc は番号を先に消し、自動更新は続ける。
func TestWatchWaitsForImageNumbers(t *testing.T) {
	n := 0
	a, _, _ := newConfirmApp(t, 100, 12, func(*http.Request) *http.Response {
		n++
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html"}}, Body: io.NopCloser(strings.NewReader("<p><img src=/1.png alt=x>"))}
	})
	t.Cleanup(a.stopWatch)
	a.visit(core.Target{URL: "https://h.test/"})
	command(a, "watch 30")
	command(a, "image-show")
	elapse(a)
	typeImage(a, "1")
	elapse(a)
	if n != 1 || a.mode != modeImage || !a.imageShow {
		t.Errorf("取得 %d 回, mode = %v, 番号 = %v", n, a.mode, a.imageShow)
	}
	pressKey(a, tcell.KeyEscape)
	pressKey(a, tcell.KeyEscape)
	if a.imageShow || a.watch == nil {
		t.Fatalf("番号 = %v, 自動更新 = %v", a.imageShow, a.watch)
	}
	if elapse(a); n != 2 {
		t.Errorf("取得 %d 回", n)
	}
}
