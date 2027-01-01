package app

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// tocState は目次（:toc）の状態。本文の場所に重ねて出すだけで、ページは離れない。
type tocState struct {
	page       *core.Page // 描き直すと行が変わるので、違うページになったら作り直す
	items      []core.Heading
	index, top int // 選んでいる項目と、画面の先頭の項目
}

// headingMark は、最後に移動した見出し。ページの末尾近くの見出しは画面の先頭まで上げられず、
// スクロールの位置だけでは、どの見出しまで進んだか分からないため。
type headingMark struct {
	page         *core.Page
	scroll, line int
}

// headingRow は、前後の見出しを探す基準になる画面の行を返す。
func (a *App) headingRow() int {
	if s := a.selecting(); s != nil {
		return a.rowOfLine(s.cursor.Line)
	}
	if m := a.heading; m.page != nil && m.page == a.page && m.scroll == a.scroll {
		return a.rowOfLine(m.line)
	}
	return a.scroll
}

// moveHeading は、step が正なら次の見出しへ、負なら前の見出しへ移動する。節の途中なら、前の見出しはその節の見出しになる。
func (a *App) moveHeading(step int) {
	var items []core.Heading
	if a.page != nil {
		items = a.page.Headings()
	}
	if len(items) == 0 {
		a.setStatus(i18n.T("見出しがありません"))
		return
	}
	row, found := a.headingRow(), -1
	for i, h := range items {
		r := a.rowOfLine(h.Line)
		if step < 0 && r < row {
			found = i
		}
		if step > 0 && r > row {
			found = i
			break
		}
	}
	switch {
	case found >= 0:
		a.gotoHeading(items, found)
	case step > 0:
		a.setStatus(i18n.T("次の見出しはありません"))
	default:
		a.setStatus(i18n.T("前の見出しはありません"))
	}
}

// gotoHeading は items[i] を画面の先頭にする。
func (a *App) gotoHeading(items []core.Heading, i int) {
	h := items[i]
	a.scroll = a.rowOfLine(h.Line)
	a.clampScroll()
	if a.selecting() != nil {
		a.moveCursorTo(core.TextPos{Line: h.Line})
	}
	a.heading = headingMark{page: a.page, scroll: a.scroll, line: h.Line}
	a.setStatus(i18n.T("見出し %d/%d: %s", i+1, len(items), redactAuthorities(h.Text)))
}

// ---- 目次 ----

func (a *App) openTOC() {
	if a.page == nil || len(a.page.Headings()) == 0 {
		a.setStatus(i18n.T("見出しがありません"))
		return
	}
	a.enterInput(modeTOC)
	if a.mode != modeTOC {
		return // 画面が小さすぎる
	}
	a.toc = tocState{}
	a.updateTOC()
	a.setStatus(i18n.T("目次（j / k 選択、Enter 移動、Esc 閉じる）"))
}

// updateTOC は、画面の幅や表示の範囲が変わっていれば、今のページの見出しで目次を作り直す。
func (a *App) updateTOC() {
	t := &a.toc
	if t.page == a.page {
		return
	}
	items := a.page.Headings()
	if t.page == nil || len(items) != len(t.items) { // 同じ数なら、幅が変わっただけなので選んだ項目を保つ
		t.index = 0
		row := a.headingRow()
		for i, h := range items {
			if a.rowOfLine(h.Line) <= row {
				t.index = i // 今読んでいる節
			}
		}
	}
	t.page, t.items = a.page, items
}

func (a *App) moveTOC(n int) {
	a.updateTOC()
	a.toc.index = max(min(a.toc.index+n, len(a.toc.items)-1), 0)
}

func (a *App) chooseTOC(i int) {
	a.updateTOC()
	items := a.toc.items
	a.leaveInput()
	if i >= 0 && i < len(items) {
		a.gotoHeading(items, i)
	}
}

func (a *App) handleTOCKey(ev *tcell.EventKey) {
	page := max(a.bodyHeight(), 1)
	switch ev.Key() {
	case tcell.KeyUp:
		a.moveTOC(-1)
	case tcell.KeyDown:
		a.moveTOC(1)
	case tcell.KeyPgUp:
		a.moveTOC(-page)
	case tcell.KeyPgDn:
		a.moveTOC(page)
	case tcell.KeyHome:
		a.moveTOC(-len(a.toc.items))
	case tcell.KeyEnd:
		a.moveTOC(len(a.toc.items))
	case tcell.KeyEnter:
		a.chooseTOC(a.toc.index)
	case tcell.KeyRune:
		switch ev.Rune() {
		case 'k', '[':
			a.moveTOC(-1)
		case 'j', ']':
			a.moveTOC(1)
		case 'h':
			a.moveTOC(-page)
		case 'l', ' ':
			a.moveTOC(page)
		case 'g':
			a.moveTOC(-len(a.toc.items))
		case 'G':
			a.moveTOC(len(a.toc.items))
		case ':', '：':
			a.enterCommandMode()
		case 'q':
			a.closeTOC()
		}
	}
}

func (a *App) closeTOC() {
	a.leaveInput()
	a.setStatus(i18n.T("目次を閉じました"))
}

func (a *App) handleTOCMouse(ev *tcell.EventMouse, pressed bool) {
	switch btn := ev.Buttons(); {
	case btn&tcell.WheelUp != 0:
		a.moveTOC(-3)
	case btn&tcell.WheelDown != 0:
		a.moveTOC(3)
	case pressed:
		a.click(ev.Position())
	}
}

// tocPrefix は、幅 w の目次でレベルを表す行頭の文字を返す。題名が隠れないよう、幅の半分までに収める。
func tocPrefix(level, w int) string {
	mark := strings.Repeat("#", level) + " "
	if w < 2*len("###### ") { // どのレベルも同じ書き方にそろえる
		mark = fmt.Sprintf("h%d ", level)
	}
	return strings.Repeat(" ", max(min(2*(level-1), w/2-len(mark)), 0)) + mark
}

// drawTOC は目次を、本文の場所に描く。レベルは、本文の見出しと同じ "#" の数と字下げで表す。
func (a *App) drawTOC(top, bottom, w int) {
	a.updateTOC()
	t := &a.toc
	height := bottom - top
	if height <= 0 {
		return
	}
	if len(t.items) == 0 { // 表示の範囲を切り替えた
		a.drawText(0, top, w, i18n.T("見出しがありません"), a.theme.text)
		return
	}
	t.top = max(min(t.top, t.index, len(t.items)-height), t.index-height+1, 0)
	for i := t.top; i < len(t.items) && i < t.top+height; i++ {
		y, h, style := top+i-t.top, t.items[i], a.theme.text
		if i == t.index {
			style = a.theme.selection
			a.fillRow(y, w, style)
		}
		a.drawText(0, y, w, tocPrefix(h.Level, w)+h.Text, style)
		a.addHit(y, 0, w, func() { a.chooseTOC(i) })
	}
}
