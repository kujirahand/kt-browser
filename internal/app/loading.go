package app

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/i18n"
)

// maxQueuedEvents は、読み込み中の操作をためておく数の上限。長い貼り付けが途中で切れたまま入力されないよう、
// 入力欄の上限を超えたと分かる数まで受け取る。
const maxQueuedEvents = maxFieldRunes + 1000

// fetchFunc はページを取得する。UI とは別の goroutine で動き、中止した後もしばらく動き続けることがあるので、
// App の状態を読み書きしてはならない。
type fetchFunc func(ctx context.Context) (*Result, error)

// spinInterval は、読み込み中のアニメーションを進める間隔。最初の1コマもこの時間だけ待つので、すぐに開けるページでは
// 何も出ず、画面がちらつかない。
const spinInterval = 120 * time.Millisecond

var spinFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// loadingMark は、読み込み中にタイトルバーの先頭に出す文字を返す。
func (a *App) loadingMark() string {
	if a.spin == 0 {
		return ""
	}
	return spinFrames[(a.spin-1)%len(spinFrames)] + " " + i18n.T("読み込み中") + " | "
}

type fetchResult struct {
	res *Result
	err error
}

// await は fetch が終わるまで待つ。待つ間も画面の大きさの変更に応じ、Esc で中止、Ctrl+Q で終了できる。
// 中止したら ok は false。その後で届いた結果は、どこにも反映しない。
//
// ほかの操作はためておき、読み込みが終わってから実行する。待つ間に別のページを開いたり送信したりすると、
// 履歴の移動やフォームの送信の途中に割り込むことになるため。
func (a *App) await(fetch fetchFunc) (res *Result, err error, ok bool) {
	return awaitTask(a, fetch)
}

type taskResult[T any] struct {
	val T
	err error
}

// awaitTask は別 goroutine で fn を実行し、終わるまで UI イベントを処理しながら待つ。
func awaitTask[T any](a *App, fn func(context.Context) (T, error)) (val T, err error, ok bool) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := new(taskResult[T]) // 終わったことを知らせるイベントの目印も兼ねる
	go func() {
		done.val, done.err = fn(ctx)
		// イベントの待ち行列があふれていたら、空くまで待つ。中止されたら、もう知らせる相手がいない
		for ctx.Err() == nil && a.screen.PostEvent(tcell.NewEventInterrupt(done)) != nil {
			time.Sleep(5 * time.Millisecond)
		}
	}()

	// アニメーションのコマを進める。描画が追い付かないときは、知らせを待ち行列にためない
	tick := new(atomic.Bool) // 知らせを送って、まだ描いていないなら true
	go func() {
		ticker := time.NewTicker(spinInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if !tick.Swap(true) && a.screen.PostEvent(tcell.NewEventInterrupt(tick)) != nil {
					tick.Store(false)
				}
			}
		}
	}()
	defer func() { a.spin = 0 }()

	pasting, last := a.paste.active, time.Time{}
	for {
		switch ev := a.screen.PollEvent().(type) {
		case nil:
			a.quit = true
			return val, nil, false
		case *tcell.EventInterrupt:
			if ev.Data() == any(done) {
				return done.val, done.err, true
			}
			if ev.Data() == any(tick) {
				tick.Store(false)
				a.spin++
			}
			a.collectImages()
			a.draw()
		case *tcell.EventResize:
			status, isErr := a.status, a.statusErr
			a.screen.Sync()
			a.resize()
			a.status, a.statusErr = status, isErr // 「読み込み中」などを残す
			a.draw()
		case *tcell.EventKey:
			// 貼り付けた文字の中の Esc では中止しない。ただし、途切れた後のものは利用者の操作とみなす（pasteKey と同じ）
			inPaste := pasting && ev.When().Sub(last) <= pasteStall
			last = ev.When()
			if !inPaste && (ev.Key() == tcell.KeyEscape || ev.Key() == tcell.KeyCtrlQ) {
				a.dropQueued() // 開くはずだったページへの操作なので、元のページでは実行しない
				a.quit = a.quit || ev.Key() == tcell.KeyCtrlQ
				return val, nil, false
			}
			a.queue(ev)
		case *tcell.EventPaste:
			pasting, last = ev.Start(), ev.When()
			a.queue(ev)
		case *tcell.EventMouse:
			a.queue(ev)
		}
	}
}

// queue は ev を、読み込みが終わった後に実行する操作としてためる。
func (a *App) queue(ev tcell.Event) {
	if _, paste := ev.(*tcell.EventPaste); !paste && len(a.queued) >= maxQueuedEvents {
		if m, ok := ev.(*tcell.EventMouse); ok {
			a.prevButtons = m.Buttons()
		}
		return
	}
	a.queued = append(a.queued, ev)
}

// nextEvent は次の操作を返す。読み込み中にためたものがあれば、先に返す。
func (a *App) nextEvent() tcell.Event {
	if len(a.queued) == 0 {
		return a.screen.PollEvent()
	}
	ev := a.queued[0]
	a.queued = a.queued[1:]
	return ev
}

// dropQueued はためた操作を捨てる。
func (a *App) dropQueued() {
	for _, ev := range a.queued {
		a.dropEvent(ev)
	}
	a.queued = nil
}

// dropEvent は ev を実行せずに捨てる。後の操作の解釈に必要な状態だけを更新する。
func (a *App) dropEvent(ev tcell.Event) {
	switch ev := ev.(type) {
	case *tcell.EventMouse:
		a.prevButtons = ev.Buttons() // ボタンを離したことを見落とすと、次のクリックに反応しない
	case *tcell.EventPaste:
		// 貼り付けの途中までしか届いていないこともある。開始だけを捨てると、残りがキー操作として働く。
		a.paste = pasteState{active: ev.Start(), drop: true, last: ev.When()}
	}
}

// cancelMessage は中止したときの文言を返す。
func cancelMessage(post bool) string {
	if post { // 中止しても、送信の取り消しにはならない
		return i18n.T("待つのを中止しました（送信はサーバーに届いている場合があります）")
	}
	return i18n.T("読み込みを中止しました")
}
