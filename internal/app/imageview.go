package app

import (
	"fmt"
	"strconv"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// setImageNumbers は画像の番号を付けたり消したりする。画像に対応しない端末や画像が OFF のときも、保存する画像を
// 選べるよう、説明と番号だけを出す。
func (a *App) setImageNumbers(on bool) {
	if a.res == nil || on == a.imageShow {
		return
	}
	if on {
		if a.loadStyles(a.res, false); a.quit {
			return
		}
	}
	page, scroll, pos := a.page, a.scroll, a.position()
	a.imageShow = on
	a.rerender()
	if on && !a.page.HasNumberedImage() {
		a.imageShow = false
		a.rerender()
		a.scroll = scroll
		a.setError(i18n.T("このページに番号を付けられる画像はありません"))
		return
	}
	if scroll == 0 || len(page.Lines) == len(a.page.Lines) { // 折り返しが変わらなければ、画像の途中でも位置を保つ
		a.scroll = scroll
		a.clampScroll()
	} else {
		pos.Width = -1 // 番号で行がずれたので、行番号ではなく文字数で戻る
		a.scrollTo(pos)
	}
	if on {
		a.showImageNumberHelp()
	} else {
		a.setStatus(i18n.T("画像の番号を消しました"))
	}
}

func (a *App) showImageNumberHelp() {
	label := "m1"
	if a.page != nil && a.page.ImageDigits > 1 {
		label = "m01"
	}
	a.setStatus(i18n.T("画像の番号を入力（%s などで拡大、Esc 終了）", label))
}

func (a *App) startImageNumber() {
	a.digits = "m"
	a.setStatus(i18n.T("画像の番号: %s_", a.digits))
}

// handleImageNumberKey は m に続くキーを処理する。リンク番号と同じく、画面の番号と同じ桁数がそろったら開く。
func (a *App) handleImageNumberKey(ev *tcell.EventKey) {
	d, ok := digitOf(ev)
	if !ok {
		a.cancelDigits()
		return
	}
	a.digits += string(d)
	if len(a.digits)-1 < a.page.ImageDigits {
		a.setStatus(i18n.T("画像の番号: %s_", a.digits))
		return
	}
	n, _ := strconv.Atoi(a.digits[1:]) // digitOf が返すのは '0'〜'9' だけなので失敗しない
	a.openImage(n)
}

// imageAt は画面の (x, y) に出ている画像の番号を返す。なければ 0。
func (a *App) imageAt(x, y int) int {
	i, ok := a.lineAt(y)
	if !ok {
		return 0
	}
	for _, sp := range a.page.Lines[i].Images {
		if x >= sp.Start && x < sp.End {
			return sp.Index
		}
	}
	return 0
}

// openImage は番号 n の画像を、画面いっぱいに表示する。
func (a *App) openImage(n int) {
	a.digits = ""
	img, ok := a.page.NumberedImage(n)
	if !ok {
		a.setError(i18n.T("画像 m%d はありません", n))
		return
	}
	a.enterInput(modeImage)
	if a.mode != modeImage {
		return // 画面が小さすぎる
	}
	a.viewing = img
	a.requestViewing()
	a.setStatus("")
}

// requestViewing は拡大する画像がまだなければ取得する。画像が OFF でも、利用者が選んだ1枚だけは取得する。
// 前に失敗していれば、もう一度試す。
func (a *App) requestViewing() {
	u := a.viewing.URL
	_, requested := a.requested[u]
	if a.gfx == nil || a.images[u] != nil || requested && !a.failed[u] {
		return
	}
	if !requested {
		id := firstImageID + len(a.requested)
		if id > 255 { // 番号は256色のパレットで伝える
			a.failed = map[string]bool{u: true}
			return
		}
		if a.requested == nil {
			a.requested = make(map[string]int)
		}
		a.requested[u] = id
	}
	delete(a.failed, u)
	a.loadImages([]string{u}, false)
}

// closeImage は拡大表示を閉じる。続けて別の画像を選べるよう、番号は付けたままにする。
func (a *App) closeImage() {
	a.leaveInput() // 本文の表示位置（scroll）は変えていないので、元の場所に戻る
	if a.imageShow {
		a.showImageNumberHelp()
	}
}

func (a *App) handleImageKey(ev *tcell.EventKey) {
	switch ev.Key() {
	case tcell.KeyCtrlQ:
		a.requestQuit()
	case tcell.KeyEscape:
		a.closeImage()
	case tcell.KeyRune:
		switch ev.Rune() {
		case 'q':
			a.closeImage()
		case 'd', 'ｄ':
			a.downloadURL(a.viewing.URL)
		}
	}
}

// drawImageView は選んだ画像を、上下のバーと説明の行を除いた場所いっぱいに描く。大きさは描くたびに画面から決めるので、
// 端末の大きさが変わっても合う。
func (a *App) drawImageView(w, h int) {
	a.fillRow(0, w, a.theme.topBar)
	img := a.images[a.viewing.URL]
	title := i18n.T("画像 m%d", a.viewing.Number)
	if img != nil {
		title += fmt.Sprintf("  %d×%d", img.width, img.height)
	}
	style := a.theme.topBar
	if a.status != "" {
		title = a.status
		if a.statusErr {
			style = a.theme.topBar.Bold(true)
		}
	}
	a.drawText(0, 0, w, title, style)
	if h > 1 {
		a.drawImageBar(h-1, w)
	}

	bottom := h - 1
	if a.viewing.Alt != "" {
		alt := textPage([]byte(a.viewing.Alt), w).Lines
		n := min(len(alt), 3, max((h-2)/3, 1)) // 長い説明で、画像の場所をなくさない
		if h-2 <= n {
			n = 0
		}
		bottom -= n
		for i, line := range alt[:n] {
			x := a.drawText(0, bottom+i, w, line.Text, a.theme.text)
			if i == n-1 && len(alt) > n {
				a.drawText(min(x, w-1), bottom+i, w, "…", a.theme.text)
			}
		}
	}
	height := bottom - 1
	if height <= 0 {
		return
	}
	if img == nil {
		msg := i18n.T("画像を読み込み中")
		switch {
		case a.gfx == nil:
			msg = i18n.T("この端末は画像の表示に対応していません")
		case a.failed[a.viewing.URL]:
			msg = i18n.T("この画像は表示できません")
		}
		a.drawText(max((w-core.DisplayWidth(msg))/2, 0), 1+(height-1)/2, w, msg, a.theme.text)
		return
	}
	cols, rows := a.gfx.zoom(img.width, img.height, w, height)
	r := imageRegion{url: a.viewing.URL, x: (w - cols) / 2, y: 1 + (height-rows)/2, rows: rows, cols: cols, total: rows, zoom: true}
	a.regions = append(a.regions, r)
	for row := range rows {
		a.drawPlaceholders(r.x, r.y+row, r.url, cols, row)
	}
}

func (a *App) drawImageBar(y, w int) {
	a.fillRow(y, w, a.theme.bar)
	x := a.drawText(0, y, w, i18n.T("[d]ダウンロード"), a.theme.bar)
	a.addHit(y, 0, x, func() { a.downloadURL(a.viewing.URL) })
	x0 := x + 1
	x = a.drawText(x0, y, w, i18n.T("[Esc]閉じる"), a.theme.bar)
	a.addHit(y, x0, x, a.closeImage)
}
