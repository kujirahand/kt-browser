package app

import (
	"context"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// watchState は表示中のページの自動更新（:watch）。
type watchState struct {
	url      string // 対象のページ。フラグメントなし
	interval time.Duration
	next     time.Time
	timer    *time.Timer
}

// watchCommand は ":watch 30"・":watch off"・":watch" を実行する。
func (a *App) watchCommand(cmd core.Command) {
	switch {
	case cmd.Value == "off" && a.watch == nil:
		a.setStatus(i18n.T("自動更新はしていません"))
		return
	case cmd.Value == "off":
		a.cancelWatch()
		return
	case cmd.Seconds == 0 && a.watch == nil:
		a.setStatus(i18n.T("自動更新はしていません。:watch 30 のように間隔を秒数で指定してください"))
		return
	case cmd.Seconds == 0:
		a.setStatus(i18n.T("%d 秒ごとに自動更新しています（Esc か :watch off で停止）", int(a.watch.interval/time.Second)))
		return
	case a.res == nil:
		a.setError(i18n.T("ページがありません"))
		return
	}
	page := withoutFragment(a.res.FinalURL)
	if _, builtin := builtinName(page); builtin {
		a.setError(i18n.T("KTB に組み込まれたページは自動更新できません"))
		return
	}
	if a.isApproved(a.res.FinalURL) {
		// 送信の承認は、利用者の操作による要求だけに効く。自動で何度も送ることまでは承認されていない
		a.setError(i18n.T("送信を確認した URL は自動更新できません"))
		return
	}
	a.stopWatch()
	a.watch = &watchState{url: page, interval: time.Duration(cmd.Seconds) * time.Second}
	a.scheduleWatch()
	a.setStatus(i18n.T("%d 秒ごとに自動更新します（Esc か :watch off で停止）", cmd.Seconds))
}

func (a *App) cancelWatch() {
	a.stopWatch()
	a.setStatus(i18n.T("自動更新をやめました"))
}

func (a *App) stopWatch() {
	if a.watch != nil {
		a.watch.timer.Stop()
		a.watch = nil
	}
}

// scheduleWatch は次の更新の時刻を決め、その時刻に UI のイベントループを起こす。更新そのものは checkWatch が行う。
func (a *App) scheduleWatch() {
	w, s := a.watch, a.screen
	w.next = time.Now().Add(w.interval)
	w.timer = time.AfterFunc(w.interval, func() {
		_ = s.PostEvent(tcell.NewEventInterrupt(nil)) // あふれて失われても、次のイベントの後に checkWatch が気付く
	})
}

// checkWatch は、更新の時刻が来ていればページを読み直す。どのイベントの後でも呼ぶ。
func (a *App) checkWatch() {
	if a.watch == nil || a.quit {
		return
	}
	if a.res == nil || withoutFragment(a.res.FinalURL) != a.watch.url {
		a.stopWatch() // 別のページに移った
		return
	}
	if a.watchDue() && !a.watchBusy() {
		a.autoReload()
	}
}

func (a *App) watchDue() bool { return !time.Now().Before(a.watch.next) }

// watchBusy は、読み直すと利用者の操作の途中の状態が失われるなら true を返す。終わるまで更新を待つ。
func (a *App) watchBusy() bool {
	s := a.selecting()
	return a.mode != modeView || a.digits != "" || a.paste.active || a.drag.down || len(a.queued) > 0 ||
		s != nil && s.active || a.find.query != "" || a.imageShow || len(a.formValues) > 0
}

// autoReload は読んでいる位置を保ってページを読み直す。利用者の操作ではないので、送信の承認は使わない。
func (a *App) autoReload() {
	u, ok := a.history.Current()
	if !ok || withoutFragment(u) != a.watch.url {
		a.stopWatch()
		return
	}
	pos, cursor := a.position(), a.selecting()
	f := a.fetcher
	ok = a.reloadPage(u, func(ctx context.Context) (*Result, error) { return f.fetch(ctx, u, "", nil, true) },
		loadOptions{reloadImages: true, auto: true})
	switch {
	case a.quit:
		return
	case !ok && !a.statusErr: // 読み込みを Esc で中止した
		a.cancelWatch()
		return
	case !ok: // 一時的な障害かもしれないので、次の時刻にもう一度試す
		a.scheduleWatch()
		return
	case withoutFragment(a.res.FinalURL) != a.watch.url: // ログイン画面に移されたなど
		a.stopWatch()
		a.setError(i18n.T("別のページに移されたため、自動更新をやめました"))
		return
	}
	a.scrollTo(pos)
	if last := len(a.page.Lines) - 1; cursor != nil && last >= 0 { // カーソルモードのカーソルも、元の位置に残す
		s := *cursor
		s.page = a.page
		s.cursor.Line = min(s.cursor.Line, last)
		s.anchor = s.cursor
		a.sel = &s
	}
	if a.status == "" || !a.statusErr {
		a.setStatus(i18n.T("自動更新しました（%s）", time.Now().Format("15:04:05")))
	}
	a.scheduleWatch()
}

// watchLabel は下部バーに出す、自動更新の状態。
func (a *App) watchLabel() string {
	if a.watchDue() && a.watchBusy() {
		return i18n.T("[自動更新 待機中]")
	}
	return i18n.T("[自動更新 %d秒]", int(a.watch.interval/time.Second))
}
