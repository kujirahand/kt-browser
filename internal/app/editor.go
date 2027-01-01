package app

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

const (
	editorTab     = 4    // Tab を表示する幅
	maxEditorUndo = 1000 // 元に戻せる操作の数

	minEditorWidth = 16 // 確定のキーの案内が収まる幅
)

// editorAsk は、書きかけの文章をどうするかの確認の状態。
type editorAsk int

const (
	askNone  editorAsk = iota
	askLeave           // 捨てて、ページの表示に戻る
	askQuit            // 捨てて、KTB を終了する
	askSave            // 確定するか捨てるかを選ぶ（nano と同じ Ctrl+X）
)

// editor は textarea の編集画面（modeEditor）の状態。文章とカーソルは、ほかの入力欄と同じ App.input と App.cursor に置く。
type editor struct {
	number   int    // 欄の番号
	orig     []rune // 編集を始めたときの文章
	top      int    // 画面の先頭に出す行（折り返した後の行で数える）
	goal     int    // ↑ ↓ で短い行を通っても元の桁に戻れるよう、覚えておく桁。-1 なら今のカーソルの桁
	undo     []editorEdit
	redo     []editorEdit
	group    int    // 今の操作の番号。同じ番号の変更は、まとめて元に戻す
	typing   bool   // 直前の操作が文字の入力か。続けて入力した文字は、まとめて元に戻す
	cut      []rune // 切り取ったか、コピーした文字
	cutLines bool   // cut が行単位か。Vim 風の p で、入れる場所が変わる
	cutting  bool   // 直前の操作が Ctrl+K か。続けて切り取った行は、まとめて貼り付ける
	ask      editorAsk
	vim      vimState
	search   []rune // Vim 風の操作で、最後に探した語句

	// HTML ソースの表示（:source）。文章は変わらず、最大で DefaultMaxBodySize と長いので、求めた結果を使い回す
	readOnly  bool
	matches   []int // search が始まる位置
	rows      []editorRow
	rowsWidth int // rows を折り返した幅
}

// editorEdit は元に戻すための記録。長い文章を操作のたびに写さないよう、変わった部分だけを持つ。
type editorEdit struct {
	pos, inserted int // pos に inserted 文字を入れた
	removed       []rune
	cursor        int // 操作の前のカーソル
	group         int
}

// editorRow は折り返した後の1行で、文章の [start, end) を表す。改行は含まない。
type editorRow struct {
	start, end int
	wrapped    bool // 次の行に続く
	line       int  // 折り返しを数えない、本来の行番号（1始まり）
}

// openEditor は textarea の編集画面を開く。
func (a *App) openEditor(number int, ref core.FieldRef, label, value string) {
	a.enterInput(modeEditor)
	if a.mode != modeEditor {
		return
	}
	a.editing, a.editLabel = ref, label
	a.input = []rune(normalizeNewlines(value))
	a.cursor = len(a.input)
	a.editor = editor{number: number, orig: slices.Clone(a.input), goal: -1}
	if a.vimEditor { // Vim と同じく、ノーマルモードで先頭から始める
		a.editor.vim.on = true
		a.cursor = 0
	}
	a.setStatus("")
	a.revealCursor()
}

func normalizeNewlines(s string) string {
	return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s)
}

func (a *App) commitEditor() {
	number, changed := a.editor.number, a.editorChanged()
	if !changed {
		a.leaveInput()
		a.setStatus("")
		return
	}
	a.commitField(string(a.input))
	a.setStatus(i18n.T("F%d を変更しました", number))
}

// saveEditor は、編集を続けたまま、今の文章を欄に入れる。
func (a *App) saveEditor() {
	if a.formValues == nil {
		a.formValues = core.FormValues{}
	}
	a.formValues.Set(a.page.Forms, a.editing, core.FieldValue{Text: string(a.input)})
	a.editor.orig = slices.Clone(a.input)
	a.setStatus(i18n.T("F%d を変更しました", a.editor.number))
	a.rerender()
}

func (a *App) editorChanged() bool { return !slices.Equal(a.input, a.editor.orig) }

// closeEditor は変更を反映せずに編集をやめる。書いた文章を失わないよう、変更があれば先に確認する。
func (a *App) closeEditor(ask editorAsk) {
	if a.editor.ask == askNone && a.editorChanged() {
		a.editor.ask = ask
		return
	}
	a.discardEditor()
	if ask == askQuit {
		a.requestQuit()
	}
}

func (a *App) discardEditor() {
	a.leaveInput()
	a.setStatus(i18n.T("欄の編集を取り消しました"))
}

// ---- 操作 ----

// handleEditorKey は編集画面のキーを処理する。Ctrl+L や Ctrl+R などの共通のキーは、別のページに移って
// 書きかけの文章を失うので、ここでは働かせない。Ctrl+P と Ctrl+N は、nano と同じくカーソルを動かす。
func (a *App) handleEditorKey(ev *tcell.EventKey) {
	e := &a.editor
	a.setStatus("")
	if e.readOnly {
		a.handleSourceKey(ev)
		return
	}
	if ev.Key() == tcell.KeyCtrlQ {
		if e.ask == askSave {
			e.ask = askNone // 捨ててよいかは、まだ聞いていない
		}
		a.closeEditor(askQuit) // 確認中にもう一度押したときは、そのまま終了する
		return
	}
	visible := a.inputFits(modeEditor)
	if e.ask != askNone {
		switch {
		case !visible:
		case e.ask == askSave && isYes(ev):
			a.commitEditor()
			return
		case e.ask == askSave && isAnswer(ev, "nNｎＮ"), e.ask != askSave && isYes(ev):
			a.closeEditor(e.ask)
			return
		}
		e.ask = askNone
		return
	}
	if !visible {
		return // 画面が縮んで見えない文章を、見えないまま変えさせない
	}

	if ev.Key() == tcell.KeyCtrlT { // Ctrl+M は、端末では Enter と区別できないので使えない
		a.toggleVim()
		return
	}
	if e.vim.on {
		if a.handleVimKey(ev) {
			return
		}
	} else {
		e.group++
	}

	typing, cutting, goal := e.typing, e.cutting, e.goal
	e.typing, e.cutting, e.goal = false, false, -1
	switch ev.Key() {
	case tcell.KeyCtrlS:
		a.commitEditor()
		return
	case tcell.KeyEscape:
		a.closeEditor(askLeave)
		return
	case tcell.KeyCtrlX:
		a.closeEditor(askSave)
		return
	case tcell.KeyEnter, tcell.KeyCtrlJ:
		a.insertEditor([]rune{'\n'})
	case tcell.KeyTab:
		a.insertEditor([]rune{'\t'})
	case tcell.KeyRune:
		if ev.Modifiers()&^tcell.ModShift == tcell.ModAlt && strings.ContainsRune("uU", ev.Rune()) {
			a.undoEditor()
			break
		}
		if a.insertEditor([]rune{ev.Rune()}) {
			if n := len(e.undo); typing && n > 1 {
				e.undo = e.undo[:n-1]
				e.undo[n-2].inserted++
			}
			e.typing = true
		}
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if a.cursor > 0 {
			a.replaceEditor(a.cursor-1, a.cursor, nil)
		}
	case tcell.KeyDelete:
		a.replaceEditor(a.cursor, nextChar(a.input, a.cursor), nil)
	case tcell.KeyCtrlK:
		a.cutLine(cutting)
	case tcell.KeyCtrlU:
		a.insertEditor(e.cut)
	case tcell.KeyCtrlZ:
		a.undoEditor()
	case tcell.KeyLeft, tcell.KeyCtrlB:
		a.cursor = prevChar(a.input, a.cursor)
	case tcell.KeyRight, tcell.KeyCtrlF:
		a.cursor = nextChar(a.input, a.cursor)
	case tcell.KeyHome, tcell.KeyCtrlA:
		a.cursor = lineStart(a.input, a.cursor)
	case tcell.KeyEnd, tcell.KeyCtrlE:
		a.cursor = lineEnd(a.input, a.cursor)
	case tcell.KeyUp, tcell.KeyCtrlP:
		a.moveRows(-1, goal)
	case tcell.KeyDown, tcell.KeyCtrlN:
		a.moveRows(1, goal)
	case tcell.KeyPgUp, tcell.KeyCtrlY:
		a.moveRows(-a.editorHeight(), goal)
	case tcell.KeyPgDn, tcell.KeyCtrlV:
		a.moveRows(a.editorHeight(), goal)
	}
	a.revealCursor()
}

// pasteEditor は貼り付けた文字を、改行を保って入れる。
func (a *App) pasteEditor(text []rune) {
	if a.editor.ask != askNone {
		a.editor.ask = askNone // 貼り付けた文字は、先頭が y でも承認とみなさない
		return
	}
	if !a.inputFits(modeEditor) {
		return
	}
	a.editor.typing, a.editor.cutting, a.editor.goal = false, false, -1
	if len(text) > maxFieldRunes { // 受け取る途中で切れている
		a.setError(i18n.T("入力は %d 文字までです", maxFieldRunes))
		return
	}
	if a.editor.vim.mode == vimCommand {
		a.addVimCommand([]rune(strings.ReplaceAll(strings.Trim(normalizeNewlines(string(text)), "\n"), "\n", " ")))
		return
	}
	if a.editor.readOnly {
		return
	}
	a.editor.vim.resetKeys()
	a.editor.group++
	a.insertEditor([]rune(normalizeNewlines(string(text))))
	a.clampVimCursor()
	a.revealCursor()
}

// insertEditor はカーソルの位置に text を入れる。上限を超えるときは、途中で切れた文章を送信させないよう、まったく入れない。
func (a *App) insertEditor(text []rune) bool {
	if len(text) == 0 {
		return false
	}
	if len(a.input)+len(text) > maxFieldRunes {
		a.setError(i18n.T("入力は %d 文字までです", maxFieldRunes))
		return false
	}
	a.replaceEditor(a.cursor, a.cursor, text)
	return true
}

// replaceEditor は [start, end) を text に置き換え、元に戻すための記録を残す。
func (a *App) replaceEditor(start, end int, text []rune) {
	if start == end && len(text) == 0 || a.editor.readOnly {
		return
	}
	e := &a.editor
	if len(e.undo) >= maxEditorUndo {
		e.undo = slices.Delete(e.undo, 0, 1)
	}
	e.redo = nil
	e.undo = append(e.undo, editorEdit{pos: start, inserted: len(text), removed: slices.Clone(a.input[start:end]), cursor: a.cursor, group: e.group})
	a.input = slices.Replace(a.input, start, end, text...)
	a.cursor = start + len(text)
}

func (a *App) undoEditor() {
	a.editor.group++ // 挿入モードの途中で元に戻した後の入力を、戻した操作とまとめない
	a.revertEdits(&a.editor.undo, &a.editor.redo)
}

func (a *App) redoEditor() { a.revertEdits(&a.editor.redo, &a.editor.undo) }

// revertEdits は from の最後のひとまとまりの変更を取り消し、その取り消しを取り消すための記録を to に加える。
func (a *App) revertEdits(from, to *[]editorEdit) {
	for n := len(*from); n > 0; n-- {
		last := (*from)[n-1]
		*from = (*from)[:n-1]
		end := last.pos + last.inserted
		*to = append(*to, editorEdit{
			pos: last.pos, inserted: len(last.removed), removed: slices.Clone(a.input[last.pos:end]),
			cursor: a.cursor, group: last.group,
		})
		a.input = slices.Replace(a.input, last.pos, end, last.removed...)
		a.cursor = last.cursor
		if n > 1 && (*from)[n-2].group != last.group {
			break
		}
	}
}

// cutLine はカーソルのある行を、改行も含めて切り取る。more なら、前に切り取った行の後ろに加える。
func (a *App) cutLine(more bool) {
	start, end := lineStart(a.input, a.cursor), lineEnd(a.input, a.cursor)
	if end < len(a.input) {
		end++
	}
	if start == end {
		return
	}
	e := &a.editor
	if !more {
		e.cut = nil
	}
	e.cut = append(e.cut, a.input[start:end]...)
	e.cutting, e.cutLines = true, true
	a.replaceEditor(start, end, nil)
}

// prevChar と nextChar は、結合文字の途中で止まらないように1文字動いた位置を返す。
func prevChar(text []rune, i int) int {
	for i > 0 {
		i--
		if !combines(text, i) {
			break
		}
	}
	return i
}

func nextChar(text []rune, i int) int {
	if i < len(text) {
		i++
	}
	for i < len(text) && combines(text, i) {
		i++
	}
	return i
}

// combines は、text[i] が前の文字と同じ場所に表示されるかどうかを返す。
func combines(text []rune, i int) bool {
	return i > 0 && text[i-1] != '\n' && text[i] != '\n' && text[i] != '\t' && core.RuneWidth(text[i]) == 0
}

func lineStart(text []rune, i int) int {
	for i > 0 && text[i-1] != '\n' {
		i--
	}
	return i
}

func lineEnd(text []rune, i int) int {
	for i < len(text) && text[i] != '\n' {
		i++
	}
	return i
}

// ---- 折り返しとカーソル ----

// editorRuneWidth は、行の x 桁目に置く r の幅を返す。
func editorRuneWidth(r rune, x int) int {
	if r == '\t' {
		return editorTab - x%editorTab
	}
	return core.RuneWidth(r)
}

// editorRows は text を width 桁で折り返す。空の文章や末尾の改行の後にも、カーソルを置く空の行を返す。
func editorRows(text []rune, width int) []editorRow {
	var rows []editorRow
	start, x, line := 0, 0, 1
	for i, r := range text {
		if r == '\n' {
			rows = append(rows, editorRow{start: start, end: i, line: line})
			start, x = i+1, 0
			line++
			continue
		}
		if cw := editorRuneWidth(r, x); x > 0 && x+cw > width {
			rows = append(rows, editorRow{start: start, end: i, wrapped: true, line: line})
			start, x = i, 0
		}
		x += editorRuneWidth(r, x)
	}
	return append(rows, editorRow{start: start, end: len(text), line: line})
}

// editorLayout は今の画面の幅で折り返した行と、カーソルの行・桁を返す。右端の1桁は、行末のカーソルのために空ける。
func (a *App) editorLayout() (rows []editorRow, row, col int) {
	w, _ := a.screen.Size()
	w = max(w-1, 1)
	if e := &a.editor; !e.readOnly {
		rows = editorRows(a.input, w)
	} else {
		if e.rowsWidth != w {
			e.rows, e.rowsWidth = editorRows(a.input, w), w
		}
		rows = e.rows
	}
	row = max(sort.Search(len(rows), func(i int) bool { return rows[i].start > a.cursor })-1, 0)
	for _, r := range a.input[rows[row].start:a.cursor] {
		col += editorRuneWidth(r, col)
	}
	return rows, row, col
}

// editorPos は行 row の x 桁目にある文字の位置を返す。行末より右なら行末を返す。
func (a *App) editorPos(row editorRow, x int) int {
	col := 0
	for i := row.start; i < row.end; i++ {
		col += editorRuneWidth(a.input[i], col)
		if col > x {
			return i
		}
	}
	if row.wrapped {
		return prevChar(a.input, row.end) // 折り返しの位置は、次の行の先頭として扱われる
	}
	return row.end
}

// moveRows はカーソルを、画面に見えている行で n 行動かす。goal は目指す桁（-1 なら今の桁）。
func (a *App) moveRows(n, goal int) {
	rows, row, col := a.editorLayout()
	if goal < 0 {
		goal = col
	}
	a.cursor = a.editorPos(rows[min(max(row+n, 0), len(rows)-1)], goal)
	a.editor.goal = goal
}

func (a *App) editorHeight() int {
	_, h := a.screen.Size()
	return max(h-2, 1)
}

// revealCursor はカーソルが見えるところまでスクロールする。
func (a *App) revealCursor() {
	rows, row, _ := a.editorLayout()
	h := a.editorHeight()
	top := min(max(a.editor.top, row-h+1), row)
	a.editor.top = max(min(top, len(rows)-h), 0)
}

func (a *App) handleEditorMouse(ev *tcell.EventMouse, pressed bool) {
	if a.editor.ask != askNone || !a.inputFits(modeEditor) {
		return
	}
	scroll := 0
	switch {
	case ev.Buttons()&tcell.WheelUp != 0:
		scroll = -3
	case ev.Buttons()&tcell.WheelDown != 0:
		scroll = 3
	case !pressed:
		return
	}
	rows, _, _ := a.editorLayout()
	h := a.editorHeight()
	if scroll != 0 && a.editor.readOnly {
		a.wheelSource(scroll)
		return
	}
	if scroll != 0 {
		a.editor.top = max(min(a.editor.top+scroll, len(rows)-h), 0)
		return
	}
	x, y := ev.Position()
	for _, hit := range a.hits {
		if y == hit.y && x >= hit.x0 && x < hit.x1 {
			hit.fn()
			return
		}
	}
	if i := a.editor.top + y - 1; y >= 1 && y <= h {
		a.editor.typing, a.editor.cutting, a.editor.goal = false, false, -1
		a.editor.vim.resetKeys()
		a.editor.group++
		a.cursor = a.editorPos(rows[min(i, len(rows)-1)], x)
		a.clampVimCursor()
		a.revealCursor()
	}
}

// ---- 描画 ----

func (a *App) drawEditor(w, h int) {
	if !a.inputFits(modeEditor) {
		a.fillRow(0, w, a.theme.bar)
		a.drawText(0, 0, w, i18n.T("画面を広げてください"), a.theme.barError)
		return
	}
	rows, row, col := a.editorLayout()
	a.fillRow(0, w, a.theme.topBar)
	position := fmt.Sprintf(" %d/%d", rows[row].line, rows[len(rows)-1].line)
	left := w - len(position)
	title := a.editLabel
	if a.status != "" {
		title = a.status
	}
	a.drawText(0, 0, left, title, a.theme.topBar)
	a.drawText(left, 0, w, position, a.theme.topBar)

	for y := 1; y < h-1; y++ {
		i := a.editor.top + y - 1
		if i >= len(rows) {
			break
		}
		a.drawEditorRow(y, w, rows[i])
	}
	if y := row - a.editor.top + 1; y >= 1 && y < h-1 {
		a.screen.ShowCursor(min(col, w-1), y)
	}
	a.drawEditorBar(h-1, w)
}

func (a *App) drawEditorRow(y, w int, row editorRow) {
	rw := a.newRowWriter(0, y, w)
	col := 0
	for i := row.start; i < row.end; i++ {
		r, style := a.input[i], a.theme.text
		if len(a.editor.matches) > 0 {
			if s, ok := a.matchStyle(i); ok {
				style = s
			}
		}
		cw := editorRuneWidth(r, col)
		col += cw
		if r != '\t' {
			rw.put(r, style)
			continue
		}
		for range cw {
			rw.put(' ', style)
		}
	}
	rw.finish()
}

// tailFitting は、入力の続きを確かめられるよう、text の末尾から width 桁に収まる部分を返す。
func tailFitting(text []rune, width int) []rune {
	start, used := len(text), 0
	for start > 0 && used+core.RuneWidth(text[start-1]) <= width {
		start--
		used += core.RuneWidth(text[start])
	}
	for start > 0 && start < len(text) && core.RuneWidth(text[start]) == 0 {
		start++ // 付ける先の文字が隠れた結合文字を、案内の記号に付けない
	}
	return text[start:]
}

// drawEditorBar は下端に、使えるキーか、変更を捨てるかの確認を描く。キーの案内は途中で切らず、収まる分だけを出す。
// 確定のキーは必ず見えるよう、先頭に置く。
func (a *App) drawEditorBar(y, w int) {
	a.fillRow(y, w, a.theme.bar)
	if a.editor.ask != askNone {
		text, short := i18n.T("変更を破棄しますか？ (y/N)"), i18n.T("破棄？ (y/N)")
		if a.editor.ask == askSave {
			text, short = i18n.T("変更を確定しますか？ (y/n、Esc で編集に戻る)"), i18n.T("確定？ (y/n)")
		}
		if core.DisplayWidth(text) > w {
			text = short
		}
		a.drawText(0, y, w, text, a.theme.barError)
		return
	}
	type guide struct {
		label string
		fn    func()
	}
	leave := func() { a.closeEditor(askLeave) }
	guides := []guide{{i18n.T("[Ctrl+S]確定"), a.commitEditor}}
	if a.editor.readOnly {
		guides = []guide{{i18n.T("[Esc]閉じる"), a.closeSource}, {i18n.T("[/]検索"), func() { a.startSourcePrompt('/') }},
			{i18n.T("[g / G]先頭 / 末尾"), nil}, {i18n.T("[:番号]行へ移動"), func() { a.startSourcePrompt(':') }}}
	}
	switch v := &a.editor.vim; {
	case a.editor.readOnly && v.mode != vimCommand:
	case !v.on && !a.editor.readOnly:
		guides = append(guides, guide{i18n.T("[Esc]取り消し"), leave}, guide{i18n.T("[Ctrl+T]viモード"), a.toggleVim}, guide{i18n.T("[Ctrl+K]切り取り"), nil},
			guide{i18n.T("[Ctrl+U]貼り付け"), nil}, guide{i18n.T("[Ctrl+Z]元に戻す"), nil})
	case v.mode == vimCommand:
		x := a.drawText(0, y, w, string(v.prompt)+string(tailFitting(v.command, w-2)), a.theme.bar)
		a.screen.ShowCursor(x, y)
		return
	case v.mode == vimInsert:
		guides = append(guides, guide{i18n.T("-- 挿入 --"), nil}, guide{i18n.T("[Esc]ノーマルモード"), a.vimEscape},
			guide{i18n.T("[Ctrl+T]nanoモード"), a.toggleVim})
	default:
		guides = append(guides, guide{i18n.T("-- ノーマル --"), nil}, guide{i18n.T("[i]挿入"), func() { a.vimSimple('i', 1) }},
			guide{i18n.T("[Ctrl+T]nanoモード"), a.toggleVim}, guide{i18n.T("[u]元に戻す"), nil}, guide{i18n.T("[:q]取り消し"), leave})
	}
	x := 0
	for _, b := range guides {
		if x+core.DisplayWidth(b.label) > w {
			break
		}
		x0 := x
		x = a.drawText(x, y, w, b.label, a.theme.bar)
		if b.fn != nil {
			a.addHit(y, x0, x, b.fn)
		}
		x++
	}
}
