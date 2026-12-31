package app

import (
	"slices"

	"github.com/kujirahand/kt-browser/internal/core"
)

// maxInputHistory は、入力欄の種類ごとに覚える件数。
const maxInputHistory = 100

// inputHistory は、入力欄の ↑ ↓ で呼び出す以前の入力。何を検索したかなどを残さないよう、ファイルには保存しない。
type inputHistory struct {
	items map[mode][]string // URL の入力、コマンド、ページ内検索で分ける。古い順

	// 呼び出しの途中の状態。秘密を書きかけていることもあるので、入力を終えたら捨てる
	back      int // 新しいほうから何件目を出しているか。0 なら、呼び出す前の書きかけ
	draft     []rune
	truncated bool // 書きかけが、入力の上限を超えていたか
}

func (h *inputHistory) reset() {
	h.back, h.draft, h.truncated = 0, nil, false
}

// remember は確定した入力 text を覚える。
func (a *App) remember(m mode, text string) {
	if !a.memorable(m, text) {
		return
	}
	if a.inputs.items == nil {
		a.inputs.items = make(map[mode][]string)
	}
	list := slices.DeleteFunc(a.inputs.items[m], func(s string) bool { return s == text })
	list = append(list, text)
	a.inputs.items[m] = list[max(len(list)-maxInputHistory, 0):]
}

// memorable は、text を後で画面に出してよいかどうかを返す。パスワードを含みうる入力は、送信を承認したものや、
// エラーになったもの（コマンドの書き誤りを含む）も覚えない。
func (a *App) memorable(m mode, text string) bool {
	if text == "" || core.SuspiciousText(text) {
		return false
	}
	switch m {
	case modeFind:
		return true
	case modeURL:
		return a.plainTarget(text)
	case modeCommand:
		cmd, err := core.ParseCommand(text)
		if err != nil || cmd.Kind == core.CmdFill {
			return false
		}
		return cmd.Kind != core.CmdOpen || a.plainTarget(cmd.URL)
	}
	return false // フォームの欄
}

// plainTarget は、text が確認なしで開ける入力かどうかを返す。
func (a *App) plainTarget(text string) bool {
	target, err := core.ResolveInput(text, a.inputBase())
	return err == nil && target.URL != "" && !target.Confirm && shareableURL(target.URL)
}

// recall は入力欄の内容を、n が正なら古いほうへ、負なら新しいほうへ n 件動かして置き換える。
func (a *App) recall(n int) {
	h := &a.inputs
	list := h.items[a.mode]
	back := max(min(h.back+n, len(list)), 0)
	if back == h.back {
		return
	}
	if h.back == 0 {
		h.draft, h.truncated = a.input, a.inputTruncated
	}
	h.back = back
	if back == 0 {
		a.input, a.inputTruncated = h.draft, h.truncated
	} else {
		a.input, a.inputTruncated = []rune(list[len(list)-back]), false
	}
	a.cursor = len(a.input)
}
