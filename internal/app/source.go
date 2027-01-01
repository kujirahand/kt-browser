package app

import (
	"sort"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/i18n"
)

// openSource は表示中のページの HTML か、整形する前の JSON・XML を、編集画面を使って読み取り専用で開く。取得済みの内容を出すので、通信はしない。
func (a *App) openSource() {
	if a.res == nil || !a.res.IsHTML() && !isJSONType(a.res.ContentType) && !isXMLType(a.res.ContentType) {
		a.setError(i18n.T("HTML・JSON・XML のページではないため、ソースを表示できません"))
		return
	}
	a.enterInput(modeEditor)
	if a.mode != modeEditor {
		return // 画面が小さすぎる
	}
	a.editLabel = i18n.T("ソース: %s", displayURL(a.res.FinalURL))
	a.input, a.cursor = []rune(normalizeNewlines(string(a.res.Body))), 0
	a.editor = editor{readOnly: true, goal: -1}
	a.setStatus("")
}

func (a *App) closeSource() {
	a.leaveInput() // 本文の表示位置（scroll）は変えていないので、元の場所に戻る
	a.setStatus("")
}

// handleSourceKey はソースの表示中のキーを処理する。書き換える操作が紛れ込まないよう、編集用の処理には渡さず、
// 使えるキーだけをここに並べる。
func (a *App) handleSourceKey(ev *tcell.EventKey) {
	e := &a.editor
	if ev.Key() == tcell.KeyCtrlQ {
		a.requestQuit()
		return
	}
	if e.vim.mode == vimCommand {
		a.sourcePromptKey(ev)
		return
	}
	goal := e.goal
	e.goal = -1
	switch ev.Key() {
	case tcell.KeyEscape:
		a.closeSource()
		return
	case tcell.KeyUp:
		a.moveRows(-1, goal)
	case tcell.KeyDown, tcell.KeyEnter:
		a.moveRows(1, goal)
	case tcell.KeyPgUp:
		a.scrollSource(-a.editorHeight(), goal)
	case tcell.KeyPgDn:
		a.scrollSource(a.editorHeight(), goal)
	case tcell.KeyLeft:
		a.cursor = prevChar(a.input, a.cursor)
	case tcell.KeyRight:
		a.cursor = nextChar(a.input, a.cursor)
	case tcell.KeyHome:
		a.cursor = lineStart(a.input, a.cursor)
	case tcell.KeyEnd:
		a.cursor = lineEnd(a.input, a.cursor)
	case tcell.KeyRune:
		switch ev.Rune() {
		case 'q':
			a.closeSource()
			return
		case 'k':
			a.moveRows(-1, goal)
		case 'j':
			a.moveRows(1, goal)
		case 'h':
			a.cursor = prevChar(a.input, a.cursor)
		case 'l':
			a.cursor = nextChar(a.input, a.cursor)
		case ' ':
			a.scrollSource(a.editorHeight(), goal)
		case '0':
			a.cursor = lineStart(a.input, a.cursor)
		case '^':
			a.cursor = firstNonBlank(a.input, a.cursor)
		case '$':
			a.cursor = lineEnd(a.input, a.cursor)
		case 'g':
			a.cursor = 0
		case 'G':
			a.cursor = len(a.input)
		case 'n':
			a.searchSource(1)
		case 'N':
			a.searchSource(-1)
		case '/', '／':
			a.startSourcePrompt('/')
		case ':', '：':
			a.startSourcePrompt(':')
		}
	}
	a.revealCursor()
}

// scrollSource は画面ごと n 行動かす。カーソルだけを動かすと、画面の端に着くまで続きが見えない。
func (a *App) scrollSource(n, goal int) {
	a.editor.top += n // はみ出した分は、moveRows の後の revealCursor が直す
	a.moveRows(n, goal)
}

func (a *App) startSourcePrompt(prompt rune) {
	a.editor.vim = vimState{mode: vimCommand, prompt: prompt}
}

// sourcePromptKey は "/"（検索）か ":"（行番号など）の後の入力を処理する。
func (a *App) sourcePromptKey(ev *tcell.EventKey) {
	v := &a.editor.vim
	switch ev.Key() {
	case tcell.KeyEscape:
		a.editor.vim = vimState{}
	case tcell.KeyEnter:
		prompt, text := v.prompt, string(v.command)
		a.editor.vim = vimState{}
		if prompt == ':' {
			a.runSourceCommand(strings.TrimSpace(text))
		} else {
			if text != "" { // 何も入力しなければ、前の語句で探す
				a.editor.search = []rune(text)
				a.editor.matches = findRunes(a.input, a.editor.search)
			}
			a.searchSource(1)
		}
		if a.mode == modeEditor {
			a.revealCursor()
		}
	default:
		a.vimCommandKey(ev)
	}
}

func (a *App) runSourceCommand(text string) {
	switch {
	case text == "q" || text == "q!":
		a.closeSource()
	case strings.Trim(text, "0123456789") == "" || text == "$":
		a.runVimCommand(text) // 行番号への移動
	default:
		a.setError(i18n.T("%s には対応していません", ":"+text))
	}
}

// searchSource は次（step が負なら前）の候補へ移動し、件数を表示する。
func (a *App) searchSource(step int) {
	matches := a.editor.matches
	if len(matches) == 0 {
		a.setError(i18n.T("見つかりません"))
		return
	}
	i := nextMatch(matches, a.cursor, step)
	a.cursor = matches[i]
	a.setStatus(i18n.T("検索 %d/%d（n 次 / N 前）", i+1, len(matches)))
}

// wheelSource はホイールで n 行動かす。続けてキーを押したときに元の場所へ戻らないよう、カーソルを見える範囲に入れる。
func (a *App) wheelSource(n int) {
	rows, row, col := a.editorLayout()
	h := a.editorHeight()
	top := max(min(a.editor.top+n, len(rows)-h), 0)
	a.editor.top, a.editor.goal = top, -1
	if to := max(min(row, top+h-1), top); to != row {
		a.cursor = a.editorPos(rows[to], col)
	}
}

// matchStyle は、文章の i 文字目が検索で見つかった語句の中なら、強調するスタイルを返す。
func (a *App) matchStyle(i int) (tcell.Style, bool) {
	e := &a.editor
	k := sort.SearchInts(e.matches, i+1) - 1 // i 以前に始まる最後の候補
	if k < 0 || i >= e.matches[k]+len(e.search) {
		return tcell.Style{}, false
	}
	if c := a.cursor; i >= c && i < c+len(e.search) { // カーソルのある候補
		if at := sort.SearchInts(e.matches, c); at < len(e.matches) && e.matches[at] == c {
			return a.theme.currentMatch, true
		}
	}
	return a.theme.match, true
}
