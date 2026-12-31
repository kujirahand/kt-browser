package app

import (
	"fmt"
	"sort"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// 見出しの帯やリンクの上でも見分けられるよう、文字の色も一緒に変える。
var (
	styleMatch        = tcell.StyleDefault.Background(tcell.PaletteColor(222)).Foreground(tcell.PaletteColor(16))
	styleCurrentMatch = tcell.StyleDefault.Background(tcell.PaletteColor(208)).Foreground(tcell.PaletteColor(16)).Bold(true)
	styleSelection    = tcell.StyleDefault.Background(tcell.PaletteColor(153)).Foreground(tcell.PaletteColor(16))
)

// findState はページ内検索の状態。query が空なら検索していない。
type findState struct {
	query   string
	page    *core.Page // matches を求めたページ。描き直すと行が変わるので、違うページなら求め直す
	matches []core.Match
	more    bool // 件数の上限を超えた
	current int
}

// findMark は1行の中の、強調する桁の範囲 [start, end)。
type findMark struct {
	start, end int
	current    bool // 検索の今の候補
	selected   bool // 検索ではなく、選択範囲
}

// findText は query を探し、画面の先頭より後の最初の候補へ移動する。
func (a *App) findText(query string) {
	a.endFind()
	if a.page == nil || query == "" {
		return
	}
	a.find.query = query
	a.updateFind()
	if len(a.find.matches) == 0 {
		a.endFind()
		if a.contentOnly && a.res != nil && a.res.IsHTML() {
			a.setError(i18n.T("見つかりません（本文のみを検索。Ctrl+T でページ全体）"))
		} else {
			a.setError(i18n.T("見つかりません"))
		}
		return
	}
	a.showMatch()
}

// updateFind は、表示中のページが変わっていれば候補を求め直す。
func (a *App) updateFind() {
	f := &a.find
	if f.query == "" || f.page == a.page {
		return
	}
	old := len(f.matches)
	f.matches, f.more = core.Find(a.page.Lines, f.query)
	first := f.page == nil
	f.page = a.page
	if first || len(f.matches) != old { // 画面の幅だけが変わったのなら件数は同じなので、今の候補を保つ
		f.current = sort.Search(len(f.matches), func(i int) bool { return a.rowOfLine(f.matches[i].Line) >= a.scroll })
		if f.current == len(f.matches) {
			f.current = 0
		}
	}
}

// moveMatch は n 個先の候補へ移動する。末尾の次は先頭に戻る。
func (a *App) moveMatch(n int) {
	a.updateFind()
	count := len(a.find.matches)
	if count == 0 { // 表示モードを切り替えて、候補がなくなった
		a.setError(i18n.T("見つかりません"))
		return
	}
	a.find.current = (a.find.current + n + count) % count
	a.showMatch()
}

// showMatch は今の候補が見える位置へスクロールし、件数を表示する。
func (a *App) showMatch() {
	f := &a.find
	m, height := f.matches[f.current], a.bodyHeight()
	if row := a.rowOfLine(m.Line); row < a.scroll || a.rowOfLine(m.EndLine) >= a.scroll+height {
		a.scroll = row - height/3 // 前後の文も読めるよう、上端には寄せない
		a.clampScroll()
	}
	count := fmt.Sprint(len(f.matches))
	if f.more {
		count += "+"
	}
	a.setStatus(i18n.T("検索 %d/%s（n 次 / N 前 / Esc 終了）", f.current+1, count))
}

// endFind は検索を終え、強調を消す。
func (a *App) endFind() {
	a.find = findState{}
}

// findMarks は本文の i 行目で強調する範囲を返す。
func (a *App) findMarks(i int) []findMark {
	f := &a.find
	var marks []findMark
	for n := sort.Search(len(f.matches), func(n int) bool { return f.matches[n].EndLine >= i }); n < len(f.matches); n++ {
		m := f.matches[n]
		if m.Line > i {
			break
		}
		mark := findMark{start: a.page.Lines[i].Indent, end: 1 << 30, current: n == f.current}
		if m.Line == i {
			mark.start = m.Col
		}
		if m.EndLine == i {
			mark.end = m.EndCol
		}
		marks = append(marks, mark)
	}
	return marks
}
