package app

import (
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// selection は本文のカーソルと選択範囲。active なら、anchor から cursor まで（両端の文字を含む）を選んでいる。
type selection struct {
	page           *core.Page // 描き直すと行が変わるので、違うページになったら選択をやめる
	anchor, cursor core.TextPos
	active         bool // false なら、カーソルモードでカーソルだけを出している
	cursorMode     bool // a キーで始めた。選択をやめたら、カーソルモードに戻る
	wholeLines     bool
	want           int // 上下に動くときに保つ桁
}

// mouseDrag は、本文で押したままのマウスのボタンの状態。
type mouseDrag struct {
	down, moved bool
	x, y        int
	start       core.TextPos
}

// selecting は選択範囲かカーソルモードのカーソルを返す。どちらもなければ nil を返す。
func (a *App) selecting() *selection {
	if a.sel != nil && a.sel.page != a.page {
		a.sel = nil
	}
	return a.sel
}

// span は選択範囲を、前にあるほうから順に返す。
func (s *selection) span() (from, to core.TextPos) {
	from, to = s.anchor, s.cursor
	if to.Before(from) {
		from, to = to, from
	}
	if s.wholeLines {
		from.Col, to.Col = 0, core.LineEnd
	}
	return from, to
}

// loadCursorMode は設定ファイルの [ui] cursor_mode を読み込む。読めなければ既定の false のままにする。
func (a *App) loadCursorMode() {
	src, err := a.bookmarks.read(a.bookmarks.path)
	if err != nil {
		return
	}
	if enabled, err := core.ParseCursorMode(src); err == nil {
		a.defaultCursorMode = enabled
	}
}

// enterDefaultCursorMode は、設定でカーソルモードが既定のとき、ページを開いた直後にカーソルモードを始める。
// エラーや簡易表示の案内が出ているときは上書きしない。
func (a *App) enterDefaultCursorMode() {
	if !a.defaultCursorMode || a.page == nil || len(a.page.Lines) == 0 {
		return
	}
	savedStatus, savedErr := a.status, a.statusErr
	a.startCursor()
	if savedStatus != "" {
		a.status, a.statusErr = savedStatus, savedErr
	}
}

// toggleCursorMode はカーソルモードとページモードを切り替える。選択中は変更しない。
func (a *App) toggleCursorMode() {
	if a.mode != modeView {
		a.leaveInput()
	}
	if s := a.selecting(); s != nil {
		if !s.active {
			a.cancelSelection()
		}
		return
	}
	a.startCursor()
}

// startCursor はカーソルモードを始める。選択を始める位置まで、先にカーソルを動かせる。
func (a *App) startCursor() {
	a.startSelection(false)
	if a.sel != nil {
		a.sel.active, a.sel.cursorMode = false, true
		a.showSelectionHelp()
	}
}

// startSelection はキーでの選択を始める。検索中で候補が見えていればそこから、なければ画面の先頭の文字から始める。
func (a *App) startSelection(wholeLines bool) {
	if a.page == nil || len(a.page.Lines) == 0 {
		return
	}
	line, _, _ := a.rowAt(a.scroll)
	bottom := a.scroll + a.bodyHeight()
	pos := core.TextPos{Line: min(line, len(a.page.Lines)-1)}
	for l := pos.Line; l < len(a.page.Lines) && a.rowOfLine(l) < bottom; l++ {
		if a.page.Lines[l].Text != "" {
			pos.Line = l
			break
		}
	}
	if f := &a.find; f.page == a.page && f.current < len(f.matches) {
		m := f.matches[f.current]
		if row := a.rowOfLine(m.Line); row >= a.scroll && row < bottom {
			pos = core.TextPos{Line: m.Line, Col: m.Col}
		}
	}
	a.sel = &selection{page: a.page, anchor: pos, cursor: pos, want: pos.Col, active: true, wholeLines: wholeLines}
	a.showSelectionHelp()
}

func (a *App) showSelectionHelp() {
	if !a.sel.active {
		a.setStatus(i18n.T("カーソルモード（v 文字 / V 行 / Enter 開く / Esc 終了）"))
		return
	}
	a.setStatus(i18n.T("選択中（y コピー / v 文字 / V 行 / Esc 終了）"))
}

// handleSelectKey は選択中のキーを処理する。
func (a *App) handleSelectKey(ev *tcell.EventKey) {
	s := a.sel
	page := max(a.bodyHeight(), 1)
	switch ev.Key() {
	case tcell.KeyUp:
		a.moveCursorLines(-1)
	case tcell.KeyDown:
		a.moveCursorLines(1)
	case tcell.KeyPgUp:
		a.moveCursorLines(-page)
	case tcell.KeyPgDn:
		a.moveCursorLines(page)
	case tcell.KeyLeft:
		a.moveCursorChar(-1)
	case tcell.KeyRight:
		a.moveCursorChar(1)
	case tcell.KeyHome:
		a.moveCursorTo(core.TextPos{Line: s.cursor.Line})
	case tcell.KeyEnd:
		a.moveCursorTo(core.TextPos{Line: s.cursor.Line, Col: core.LineEnd})
	case tcell.KeyEnter:
		if !s.active {
			a.activateCursor()
			return
		}
		a.copySelection()
	case tcell.KeyRune:
		switch ev.Rune() {
		case 'k':
			a.moveCursorLines(-1)
		case 'j':
			a.moveCursorLines(1)
		case 'h':
			a.moveCursorChar(-1)
		case 'l':
			a.moveCursorChar(1)
		case ' ':
			a.moveCursorLines(page)
		case '0', '^':
			a.moveCursorTo(core.TextPos{Line: s.cursor.Line})
		case '$':
			a.moveCursorTo(core.TextPos{Line: s.cursor.Line, Col: core.LineEnd})
		case ']':
			a.moveHeading(1)
		case '[':
			a.moveHeading(-1)
		case 'g':
			a.moveCursorTo(core.TextPos{})
		case 'G':
			a.moveCursorTo(core.TextPos{Line: len(a.page.Lines) - 1, Col: core.LineEnd})
		case 'v', 'V':
			wholeLines := ev.Rune() == 'V'
			if !s.active || s.wholeLines == wholeLines { // 同じキーなら、ここから選び直す
				s.anchor = s.cursor
			}
			s.active, s.wholeLines = true, wholeLines
			a.showSelectionHelp()
		case 'o': // 反対の端を動かす
			if s.active {
				s.anchor, s.cursor = s.cursor, s.anchor
				a.moveCursorTo(s.cursor)
			}
		case 'y', 'Y', 'ｙ':
			a.copySelection()
		case 'a':
			if !s.active {
				a.cancelSelection()
			}
		case 'q':
			a.cancelSelection()
		}
	}
}

// moveCursorTo は選択の端を pos にある文字へ動かし、見える位置までスクロールする。
func (a *App) moveCursorTo(pos core.TextPos) {
	s := a.sel
	pos.Line = max(min(pos.Line, len(a.page.Lines)-1), 0)
	s.cursor.Line = pos.Line
	s.cursor.Col, _ = core.CellAt(a.page.Lines[pos.Line].Text, pos.Col)
	s.want = s.cursor.Col
	row, height := a.rowOfLine(pos.Line), a.bodyHeight()
	a.scroll = max(min(a.scroll, row), row-height+1)
	a.clampScroll()
}

func (a *App) moveCursorLines(n int) {
	want := a.sel.want // 短い行を通っても、元の桁に戻れるようにする
	a.moveCursorTo(core.TextPos{Line: a.sel.cursor.Line + n, Col: want})
	a.sel.want = want
}

// moveCursorChar は1文字ずつ動く。行の端では隣の行へ移る。
func (a *App) moveCursorChar(n int) {
	pos := a.sel.cursor
	start, width := core.CellAt(a.page.Lines[pos.Line].Text, pos.Col)
	switch {
	case n < 0 && start > 0:
		pos.Col = start - 1
	case n < 0 && pos.Line > 0:
		pos = core.TextPos{Line: pos.Line - 1, Col: core.LineEnd}
	case n > 0:
		pos.Col = start + width
		if next, _ := core.CellAt(a.page.Lines[pos.Line].Text, pos.Col); next == start {
			if pos.Line == len(a.page.Lines)-1 {
				return
			}
			pos = core.TextPos{Line: pos.Line + 1}
		}
	}
	a.moveCursorTo(pos)
}

// activateCursor はカーソル位置にあるリンクまたはフォームの欄を操作する。どちらもなければ案内を表示する。
func (a *App) activateCursor() {
	w, top, bottom := a.layout()
	x, y, ok := a.cursorPos(top, bottom, w)
	if !ok {
		a.showSelectionHelp()
		return
	}
	if n := a.linkAt(x, y); n > 0 {
		a.sel = nil
		a.follow(n)
		return
	}
	if n := a.fieldAt(x, y); n > 0 {
		pos, res := a.sel.cursor, a.res
		a.sel = nil
		a.activateField(n)
		// 編集行を開いたり送信したりせず同じページに留まったときは、続けて操作できるようカーソルモードを保つ
		if a.mode == modeView && a.page != nil && len(a.page.Lines) > 0 && a.res == res {
			a.sel = &selection{page: a.page, anchor: pos, cursor: pos, want: pos.Col, cursorMode: true}
			a.moveCursorTo(pos)
		}
		return
	}
	a.showSelectionHelp()
}

// cursorPos は画面に表示しているカーソルの位置を返す。画面外なら false を返す。
func (a *App) cursorPos(top, bottom, w int) (x, y int, ok bool) {
	s := a.selecting()
	if s == nil || a.mode != modeView || w <= 0 {
		return 0, 0, false
	}
	y = top + a.rowOfLine(s.cursor.Line) - a.scroll
	if y < top || y >= bottom {
		return 0, 0, false
	}
	return min(s.cursor.Col, w-1), y, true
}

// cancelSelection は選択をやめる。カーソルモードで始めた選択なら、カーソルモードに戻る。
func (a *App) cancelSelection() {
	switch {
	case !a.sel.active:
		a.sel = nil
		a.setStatus(i18n.T("カーソルモードを終了しました"))
	case a.sel.cursorMode:
		a.sel.active = false
		a.showSelectionHelp()
	default:
		a.sel = nil
		a.setStatus(i18n.T("選択をやめました"))
	}
}

func (a *App) copySelection() {
	if !a.sel.active {
		a.showSelectionHelp() // 何も選んでいない
		return
	}
	from, to := a.sel.span()
	text := core.SelectedText(a.page.Lines, from, to)
	if text == "" {
		a.setError(i18n.T("コピーする文字がありません"))
		return
	}
	n := utf8.RuneCountInString(text)
	if a.copyText(text, i18n.T("%d 文字をコピーしました", n),
		i18n.T("%d 文字のコピーを端末に頼みました（対応していない端末ではコピーされません）", n)) {
		a.sel = nil
	}
}

// copyText は text をクリップボードに入れ、結果を表示する。done はできたとき、asked は端末に頼んだだけで、
// できたかどうか分からないときの文言。
func (a *App) copyText(text, done, asked string) bool {
	sure, err := a.clipboard(text)
	switch {
	case err == errClipboardTooLong:
		a.setError(i18n.T("長すぎるためコピーできません"))
		return false
	case err != nil:
		a.setError(i18n.T("コピーできません: %v", err))
		return false
	case sure:
		a.setStatus(done)
	default:
		a.setStatus(asked)
	}
	return true
}

// selectionMark は本文の i 行目で選択している範囲を返す。
func (a *App) selectionMark(i int) (findMark, bool) {
	s := a.selecting()
	if s == nil || !s.active {
		return findMark{}, false
	}
	from, to := s.span()
	if i < from.Line || i > to.Line {
		return findMark{}, false
	}
	mark := findMark{start: 0, end: core.LineEnd, selected: true}
	if i == from.Line {
		mark.start = from.Col
	}
	if i == to.Line && to.Col != core.LineEnd {
		_, width := core.CellAt(a.page.Lines[i].Text, to.Col)
		mark.end = to.Col + width
	}
	return mark, true
}

// showSelectionCursor は、選択の動かしている端に端末のカーソルを出す。空行や番号の上でも位置が分かるようにするため。
func (a *App) showSelectionCursor(top, bottom, w int) {
	if x, y, ok := a.cursorPos(top, bottom, w); ok {
		a.screen.ShowCursor(x, y)
	}
}

// ---- マウス ----

// textPosAt は画面の (x, y) にある文字の位置を返す。画像の上なら、その上の行の末尾とする。
func (a *App) textPosAt(x, y int) core.TextPos {
	_, top, bottom := a.layout()
	line, place, _ := a.rowAt(a.scroll + max(min(y, bottom-1), top) - top)
	if place >= 0 || line >= len(a.page.Lines) {
		x = core.LineEnd
	}
	pos := core.TextPos{Line: min(line, len(a.page.Lines)-1)}
	pos.Col, _ = core.CellAt(a.page.Lines[pos.Line].Text, x)
	return pos
}

// pressBody は本文の上でボタンを押したときの処理をする。リンクの文字からも選択を始められるよう、
// リンクや欄を開くのは、動かさずに離したとき（releaseBody）にする。
func (a *App) pressBody(x, y int) {
	a.drag = mouseDrag{down: true, x: x, y: y, start: a.textPosAt(x, y)}
}

func (a *App) dragBody(x, y int) {
	d := &a.drag
	if !d.moved && x == d.x && y == d.y || a.mode != modeView || a.page == nil {
		return
	}
	if !d.moved {
		d.moved = true
		a.digits = ""
		cursorMode := a.selecting() != nil && a.sel.cursorMode
		a.sel = &selection{page: a.page, anchor: d.start, cursor: d.start, active: true, cursorMode: cursorMode}
		a.showSelectionHelp()
	}
	if a.selecting() == nil { // 途中でページが変わった
		return
	}
	_, top, bottom := a.layout()
	switch { // 端まで動かしたら、続きを選べるようにスクロールする
	case y < top:
		a.scrollBy(-1)
	case y >= bottom:
		a.scrollBy(1)
	}
	a.sel.cursor = a.textPosAt(x, y)
	a.sel.want = a.sel.cursor.Col
}

func (a *App) releaseBody() {
	d := a.drag
	a.drag = mouseDrag{}
	switch {
	case d.moved:
	case a.selecting() != nil && !a.sel.active:
		a.moveCursorTo(d.start)
	case a.selecting() != nil:
		a.cancelSelection()
	default:
		page, n := a.page, a.linkAt(d.x, d.y)
		a.click(d.x, d.y)
		if a.page == page {
			a.link = linkInfo{page: page, link: n, quiet: true}
		}
	}
}
