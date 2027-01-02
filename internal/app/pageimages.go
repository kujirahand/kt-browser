package app

import (
	"bytes"
	"fmt"
	"slices"
	"sort"
	"unicode"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// pageImages は表示中のページの画像の状態。
//
// 画面の行は、本文の行（page.Lines）の間に画像の行を挟んだもので、App.scroll は画面の行で数える。
// 本文の行と画面の行は rowAt と rowOfLine で変換する。
type pageImages struct {
	gfx *graphics // nil なら端末が画像に対応していない

	loader    *imageLoader
	requested map[string]int          // 取得を始めた画像の URL と画像番号
	images    map[string]*loadedImage // 届いた画像
	failed    map[string]bool         // 取得か復号に失敗した画像
	places    []imagePlace            // 表示する画像。line の昇順

	regions []imageRegion // 今回の描画で画面に入る画像

	kittySent map[int][2]int // 端末に送った画像番号と、そのときの桁数・行数

	sixels     map[string]*sixelImage
	sixelDrawn []imageRegion // 画面に出ている Sixel。この範囲は tcell が描かないよう固定してある
	sixelStale bool          // 画面が消えたので、同じ位置でも描き直す
}

// imagePlace は画像を表示する場所。本文の line 行目の下に cols 桁 × rows 行を使う。
type imagePlace struct {
	url        string
	line       int
	cols, rows int
	end        int // この画像の最後の行の次の、画面の行
}

// imageRegion は画面に見えている画像の範囲。画像の first 行目から rows 行が、画面の y 行目からに入る。
type imageRegion struct {
	url         string
	x, y, first int
	rows        int
	cols, total int  // 画像全体の桁数と行数
	zoom        bool // 拡大表示。元の大きさより大きくもする
}

func (a *App) imagesEnabled() bool {
	return a.gfx != nil && !a.noImages
}

func (a *App) toggleImages() {
	a.setImages(a.noImages)
}

func (a *App) setImages(on bool) {
	a.digits = ""
	if a.gfx == nil {
		a.setError(i18n.T("この端末は画像の表示に対応していません"))
		return
	}
	if on != a.noImages { // すでにその状態
		a.setImagesStatus()
		return
	}
	if on {
		if a.loadStyles(a.res, false); a.quit {
			return
		}
	}
	keep := a.keepPosition() // 画像の配置を捨てる前に、読んでいる位置を覚える
	a.noImages = !on
	if a.noImages {
		a.resetImages()
	}
	a.setImagesStatus()
	a.rerender()
	keep()
}

func (a *App) setImagesStatus() {
	if a.noImages {
		a.setStatus(i18n.T("画像をOFFにしました"))
	} else {
		a.setStatus(i18n.T("画像をONにしました"))
	}
}

// keepPosition は画面の先頭にある本文の位置を覚え、描き直した後にそこへ戻す関数を返す。
// 画像の ON/OFF では画像の行だけでなく説明の行も増減し、本文の行番号がずれるので、文字数で数える。
func (a *App) keepPosition() func() {
	// ページの先頭では、先頭にある画像の説明が隠れないよう、先頭のままにする。
	// プレーンテキストと簡易表示は画像を含まず、描き直しても変わらない
	if a.scroll == 0 || a.page == nil || a.page.Chars == nil {
		return func() {}
	}
	pos := a.position()
	return func() { a.scrollTo(pos) }
}

// position は画面の先頭にある本文の位置を返す。
func (a *App) position() core.Position {
	if a.page == nil {
		return core.Position{}
	}
	top, _, _ := a.rowAt(a.scroll)
	lines := a.page.Lines
	top = min(top, len(lines))
	pos := core.Position{Line: top, Blank: top < len(lines) && lines[top].Text == "",
		Width: a.renderWidth, Images: a.imagesEnabled() || a.imageShow, WrapPre: a.wrapPre, HideRuby: a.hideRuby, ContentOnly: a.contentOnly}
	if row, ok := a.anchorRow(); ok && row == a.scroll {
		pos.AtAnchor = true
	}
	chars := pageChars(a.page)
	for _, n := range chars[:min(top, len(chars))] {
		pos.Chars += n
	}
	return pos
}

// pageChars は行ごとの本文の文字数を返す。プレーンテキストと簡易表示には Page.Chars がないので、空白以外の文字を数える。
func pageChars(page *core.Page) []int {
	if page.Chars != nil {
		return page.Chars
	}
	chars := make([]int, len(page.Lines))
	for i, line := range page.Lines {
		for _, r := range line.Text {
			if !unicode.IsSpace(r) {
				chars[i]++
			}
		}
	}
	return chars
}

// scrollTo は pos を画面の先頭にする。
func (a *App) scrollTo(pos core.Position) {
	same := pos.Width == a.renderWidth && pos.Images == (a.imagesEnabled() || a.imageShow) && pos.WrapPre == a.wrapPre && pos.HideRuby == a.hideRuby && pos.ContentOnly == a.contentOnly
	if row, ok := a.anchorRow(); ok && pos.AtAnchor && !same {
		a.scroll = row
		return
	}
	line := pos.Line
	if !same && a.page != nil && line > 0 {
		chars, n := pageChars(a.page), 0
		line = 0
		for line < len(chars) && n+chars[line] <= pos.Chars {
			n += chars[line]
			line++
		}
		if pos.Blank && line > 0 && a.page.Lines[line-1].Text == "" {
			line--
		}
	}
	a.scroll = a.rowOfLine(line)
	a.clampScroll()
}

func (a *App) render(res *Result, width int, values core.FormValues) (*core.Page, error) {
	return renderResult(res, a.renderOptions(a.contentOnly, width, values))
}

// renderOptions は今の設定での描画の条件を返す。
func (a *App) renderOptions(contentOnly bool, width int, values core.FormValues) core.RenderOptions {
	return core.RenderOptions{ContentOnly: contentOnly, Images: a.imagesEnabled() || a.imageShow, ImageNumbers: a.imageShow, WrapPre: a.wrapPre, HideRuby: a.hideRuby, Width: width, Values: values}
}

// resetImages は画像の取得をやめ、届いた画像を端末に送ったものも含めて捨てる。
func (a *App) resetImages() {
	if a.loader != nil {
		a.loader.cancel()
		a.loader = nil
	}
	if a.gfx != nil {
		var b bytes.Buffer
		for id := range a.kittySent {
			b.WriteString(kittyDelete(id))
		}
		a.gfx.write(b.Bytes())
	}
	// Sixel の表示は、次の描画で範囲の固定を解いて消す
	a.requested, a.images, a.failed, a.places, a.kittySent, a.sixels = nil, nil, nil, nil, nil, nil
}

// requestImages は表示中のページの、まだ取得していない画像を取得し始める。
// 表示モードを切り替えると画像が増えることがあるが、1ページでの取得数は core.MaxPageImages までとする。
func (a *App) requestImages() {
	a.requestImagesWith(false)
}

func (a *App) requestImagesWith(reload bool) {
	if !a.imagesEnabled() || a.page == nil {
		return
	}
	usePNG := a.gfx.protocol == protocolKitty
	var urls []string
	cachedHit := false
	for _, img := range a.page.Images {
		if _, ok := a.requested[img.URL]; ok || len(a.requested) >= core.MaxPageImages {
			continue
		}
		if a.requested == nil {
			a.requested = make(map[string]int)
		}
		id := firstImageID + len(a.requested)
		a.requested[img.URL] = id
		if !reload {
			// 開くたびに変わる画像（人間か確認する画面など）を使い回さないよう、期限を確かめる
			key := a.fetcher.imageCacheKey(img.URL, a.currentURL())
			var cached *loadedImage
			if a.fetcher.cache.isFresh(true, key) {
				cached = a.imageCache.get(key, usePNG)
			}
			if cached != nil {
				if a.images == nil {
					a.images = make(map[string]*loadedImage)
				}
				cached.id = id
				a.images[img.URL] = cached
				cachedHit = true
				continue
			}
		}
		urls = append(urls, img.URL)
	}
	if cachedHit {
		a.layoutImages()
	}
	if len(urls) == 0 {
		return
	}
	a.loadImages(urls, reload)
}

func (a *App) loadImages(urls []string, reload bool) {
	if a.loader == nil {
		s := a.screen
		a.loader = newImageLoader(a.fetcher, a.imageCache, a.currentURL(), a.gfx.protocol == protocolKitty, reload, func() {
			_ = s.PostEvent(tcell.NewEventInterrupt(nil))
		})
	}
	a.loader.load(urls)
}

// collectImages は届いた画像をページに加える。上に画像が増えても、読んでいる位置を保つ。
func (a *App) collectImages() {
	if a.loader == nil {
		return
	}
	results := a.loader.take()
	if len(results) == 0 {
		return
	}
	if a.images == nil {
		a.images = make(map[string]*loadedImage)
	}
	for _, r := range results {
		if r.img == nil {
			if a.failed == nil {
				a.failed = make(map[string]bool)
			}
			a.failed[r.url] = true
			continue
		}
		r.img.id = a.requested[r.url]
		a.images[r.url] = r.img
	}
	line, place, row := a.rowAt(a.scroll)
	below := 0 // 先頭に見えている画像と同じ行に付いた画像のうち、何番目か
	var url string
	if place >= 0 {
		url = a.places[place].url
		for i := place - 1; i >= 0 && a.places[i].line == line; i-- {
			if a.places[i].url == url {
				below++
			}
		}
	}
	a.layoutImages()
	a.scroll = a.rowOfLine(line)
	if place >= 0 {
		for _, p := range a.places {
			if p.line != line || p.url != url {
				continue
			}
			if below == 0 {
				a.scroll = p.end - p.rows + min(row, p.rows-1)
				break
			}
			below--
		}
	}
	a.clampScroll()
}

// layoutImages は届いた画像の場所を決め直す。
func (a *App) layoutImages() {
	a.places = nil
	if a.page == nil || !a.imagesEnabled() { // 画像が OFF のときは、拡大するために取得したものも本文には出さない
		return
	}
	w, _ := a.screen.Size()
	total := 0 // ここまでの画像の行数
	for _, img := range a.page.Images {
		loaded := a.images[img.URL]
		if loaded == nil {
			continue
		}
		cols, rows := a.gfx.fit(loaded.width, loaded.height, w)
		if len(a.page.Lines)+total+rows > core.MaxLines {
			break
		}
		total += rows
		a.places = append(a.places, imagePlace{url: img.URL, line: img.Line, cols: cols, rows: rows, end: img.Line + 1 + total})
	}
}

// rowCount は画面の行の総数を返す。
func (a *App) rowCount() int {
	if a.page == nil {
		return 0
	}
	n := len(a.page.Lines)
	for _, p := range a.places {
		n += p.rows
	}
	return n
}

// rowAt は画面の row 行目にあるものを返す。本文なら place は -1、画像なら place は places の添字、
// sub は画像の中の行。line は本文の行（画像なら、その上にある行）。
func (a *App) rowAt(row int) (line, place, sub int) {
	i := sort.Search(len(a.places), func(i int) bool { return a.places[i].end > row })
	if i < len(a.places) {
		if p := a.places[i]; row >= p.end-p.rows {
			return p.line, i, row - (p.end - p.rows)
		}
	}
	if i > 0 {
		p := a.places[i-1]
		return p.line + 1 + row - p.end, -1, 0
	}
	return row, -1, 0
}

// rowOfLine は本文の line 行目の、画面の行を返す。
func (a *App) rowOfLine(line int) int {
	i := sort.Search(len(a.places), func(i int) bool { return a.places[i].line >= line })
	if i == 0 {
		return line
	}
	p := a.places[i-1]
	return p.end + line - p.line - 1
}

// drawImageRow は画像 place の row 行目を画面の y 行目に描く。
// Sixel は文字の後にまとめて描くので、ここでは範囲だけを記録する。
func (a *App) drawImageRow(y, place, row int) {
	p := a.places[place]
	if n := len(a.regions); n > 0 && row > 0 {
		a.regions[n-1].rows++
	} else {
		a.regions = append(a.regions, imageRegion{url: p.url, y: y, first: row, rows: 1, cols: p.cols, total: p.rows})
	}
	a.drawPlaceholders(0, y, p.url, p.cols, row)
}

// drawPlaceholders は kitty 方式の端末で、画像 url の row 行目が出る cols 桁の場所を作る。
func (a *App) drawPlaceholders(x0, y int, url string, cols, row int) {
	if a.gfx.protocol != protocolKitty {
		return
	}
	style := a.theme.text.Foreground(tcell.PaletteColor(a.images[url].id))
	for x := range cols {
		comb := []rune{rowDiacritics[row]}
		if x == 0 {
			comb = append(comb, rowDiacritics[0]) // 0桁目。以降の桁は、端末が左隣の続きとみなす
		}
		a.screen.SetContent(x0+x, y, placeholder, comb, style)
	}
}

// invalidateImages は、画面が消えた後や文字の大きさが変わった後に、画像を送り直させる。
func (a *App) invalidateImages() {
	if a.gfx == nil {
		return
	}
	a.gfx.updateCellSize(a.screen)
	for id := range a.kittySent {
		a.kittySent[id] = [2]int{} // 終了時に消せるよう、番号は残す
	}
	a.sixelStale = true
}

// show は描いた文字と画像を端末に出す。
func (a *App) show() {
	switch {
	case a.gfx == nil:
		a.screen.Show()
	case a.gfx.protocol == protocolKitty:
		a.sendKitty()
		a.screen.Show()
	default:
		a.showSixel()
	}
}

// sendKitty は画面に入った画像のうち、まだ送っていないものを送る。
func (a *App) sendKitty() {
	for _, r := range a.regions {
		img := a.images[r.url]
		size := [2]int{r.cols, r.total}
		if a.kittySent[img.id] == size {
			continue
		}
		if a.kittySent == nil {
			a.kittySent = make(map[int][2]int)
		}
		a.kittySent[img.id] = size
		a.gfx.write(kittyTransmit(img.id, r.cols, r.total, img.png))
	}
}

// showSixel は文字を出した後に、見えている画像の行だけを Sixel で描く。
func (a *App) showSixel() {
	if !a.sixelStale && slices.Equal(a.regions, a.sixelDrawn) {
		a.screen.Show()
		return
	}
	// 固定を解くと、その範囲は次の Show で空白に描き直され、前の画像が消える
	for _, r := range a.sixelDrawn {
		a.screen.LockRegion(r.x, r.y, r.cols, r.rows, false)
	}
	a.screen.Show()
	var b bytes.Buffer
	for _, r := range a.regions {
		a.screen.LockRegion(r.x, r.y, r.cols, r.rows, true)
		// tcell が覚えているカーソル位置とずれないよう、保存して戻す
		fmt.Fprintf(&b, "\x1b7\x1b[%d;%dH", r.y+1, r.x+1)
		a.sixel(r).encode(&b, r.first*a.gfx.cellH, (r.first+r.rows)*a.gfx.cellH)
		b.WriteString("\x1b8")
	}
	a.gfx.write(b.Bytes())
	a.sixelDrawn, a.sixelStale = a.regions, false
}

func (a *App) sixel(r imageRegion) *sixelImage {
	img := a.images[r.url]
	scale := a.gfx.scale(img.width, img.height, r.cols)
	if r.zoom {
		scale = a.gfx.zoomScale(img.width, img.height, r.cols, r.total)
	}
	w, h := scaled(img.width, scale), scaled(img.height, scale)
	// 丸めで1文字分はみ出すと、下や右の文字に重なる
	w, h = min(w, r.cols*a.gfx.cellW), min(h, r.total*a.gfx.cellH)
	if s := a.sixels[r.url]; s != nil && s.w == w && s.h == h {
		return s
	}
	if a.sixels == nil {
		a.sixels = make(map[string]*sixelImage)
	}
	s := newSixelImage(img.pixels, w, h)
	a.sixels[r.url] = s
	return s
}
