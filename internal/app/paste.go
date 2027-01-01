package app

import (
	"slices"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/i18n"
)

// pasteStall は、貼り付けが途切れたとみなすまでの時間。
const pasteStall = time.Second

// pasteState は受け取っている途中の貼り付け。端末は貼り付けた文字を、開始と終了の知らせで挟んだキー入力として送る。
// そのままキー操作として扱うと、"example.com/q" を貼っただけで q が働いて終了してしまう。
type pasteState struct {
	active bool
	drop   bool // 受け取り終えたら、入力欄に入れずに捨てる
	text   []rune
	last   time.Time // 最後に文字が届いた時刻
}

func (a *App) handlePaste(ev *tcell.EventPaste) {
	switch {
	case ev.End():
		a.endPaste()
	case !a.paste.active:
		a.paste = pasteState{active: true, last: ev.When()}
	}
}

// pasteKey は貼り付けの中の1文字をためる。キー操作として続けて扱うべきなら false を返す。
func (a *App) pasteKey(ev *tcell.EventKey) bool {
	stalled := ev.When().Sub(a.paste.last) > pasteStall
	a.paste.last = ev.When()
	if stalled && (ev.Key() == tcell.KeyEscape || ev.Key() == tcell.KeyCtrlQ) {
		// 通信の遅れなどで終了の知らせが崩れると、終わりが分からず、終了もできなくなる。
		// 途切れた後のこの2つのキーは、貼り付けの中身ではなく利用者の操作とみなす。
		a.endPaste()
		return ev.Key() == tcell.KeyEscape
	}
	if len(a.paste.text) > maxFieldRunes {
		return true // どの入力欄の上限も超えているので、これ以上はためない
	}
	switch ev.Key() {
	case tcell.KeyRune:
		a.paste.text = append(a.paste.text, ev.Rune())
	case tcell.KeyEnter:
		a.paste.text = append(a.paste.text, '\r')
	case tcell.KeyCtrlJ:
		a.paste.text = append(a.paste.text, '\n')
	case tcell.KeyTab:
		r := ' '
		if a.mode == modeEditor {
			r = '\t' // 貼り付けた表やコードの字下げを保つ
		}
		a.paste.text = append(a.paste.text, r)
	}
	return true
}

// endPaste は貼り付けた文字を入力欄に入れる。本文の表示中なら URL の入力欄を開く。内容を確かめられるよう、送信はしない。
func (a *App) endPaste() {
	p := a.paste
	a.paste = pasteState{}
	if !p.active || p.drop {
		return
	}
	if a.mode == modeConfirm {
		// 確認の答えは y 以外すべて取り消し。貼り付けた文字は、先頭が y でも承認とみなさない。
		a.leaveInput()
		a.setStatus(i18n.T("送信を取り消しました"))
		return
	}
	if a.mode == modeEditor {
		a.pasteEditor(p.text)
		return
	}
	// 行ごとコピーすると末尾に改行が付く。途中の改行は、前後の語がつながらないよう空白にする。
	text := strings.Trim(string(p.text), "\r\n")
	text = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(text)
	if text == "" {
		return
	}
	if a.mode == modeView || a.mode == modeTOC || a.mode == modeImage {
		a.enterInput(modeURL)
		if a.mode != modeURL {
			return // 入力欄を表示できない画面
		}
	}
	a.insertInput([]rune(text))
}

// insertInput は入力欄のカーソルの位置に文字を入れる。上限を超えた分は入れず、途中で切れた内容を送信させない。
func (a *App) insertInput(text []rune) {
	limit := maxInputRunes
	if a.mode == modeField {
		limit = maxFieldRunes
	}
	room := max(limit-len(a.input), 0)
	over := len(text) > room
	text = text[:min(len(text), room)]
	a.input = slices.Insert(a.input, a.cursor, text...)
	a.cursor += len(text)
	if over {
		a.inputTruncated = true
		a.setError(i18n.T("入力は %d 文字までです", limit))
	}
}
