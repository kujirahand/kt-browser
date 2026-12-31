package app

import (
	"net/url"
	"strings"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// linkInfo は、開く前に URL を見せるリンク。状態メッセージに重ねて表示し、終わったら元のメッセージに戻す。
type linkInfo struct {
	page   *core.Page // 違うページになったら表示しない
	link   int        // リンク番号。0 なら、なし
	pinned bool       // :url で表示した。ポインターが少し動いただけでは消さない
	quiet  bool       // クリックしたばかりのリンク。開けなかった理由を隠さないよう、ポインターが離れるまで表示しない
}

// shownLink は、URL を表示するリンクの番号を返す。なければ 0。
func (a *App) shownLink() int {
	if i := a.link; !i.quiet && i.page != nil && i.page == a.page && a.mode == modeView {
		return i.link
	}
	return 0
}

// hover は、ボタンを押さずにポインターを (x, y) へ動かしたときの処理をする。
func (a *App) hover(x, y int) {
	if a.mode != modeView || a.selecting() != nil {
		return
	}
	n := a.linkAt(x, y)
	if n == 0 && a.link.pinned || a.link.page == a.page && a.link.link == n {
		return
	}
	a.link = linkInfo{page: a.page, link: n}
}

// showLinkURL は n 番のリンクの URL を、開かずに表示する。
func (a *App) showLinkURL(n int) {
	if a.page == nil || n < 1 || n > len(a.page.Links) {
		a.setError(i18n.T("リンク番号 %02d はありません", n))
		return
	}
	a.setStatus("")
	a.link = linkInfo{page: a.page, link: n, pinned: true}
}

// linkText は n 番のリンクの URL を、room 桁の場所に出す文字列にして返す。長くて省くときも、どのサイトへ移動するかを
// 見誤らないようにする。"https://example.com.….evil.test/" は、先頭だけを見せると example.com に見える。
func (a *App) linkText(n, room int) string {
	raw := a.page.Links[n-1].URL
	if name, ok := builtinName(raw); ok {
		return "kt-browser: " + name
	}
	text := escapeInvisible(displayURL(raw))
	u, err := url.Parse(raw)
	if err != nil {
		return text
	}
	host := escapeInvisible(u.Host)
	end := strings.Index(text, host) + len(host)
	if core.DisplayWidth(text) <= room || core.DisplayWidth(text[:end]) < room { // 省略の印の1桁を残す
		return text
	}
	tail := []rune(host)
	for len(tail) > 0 && core.DisplayWidth(string(tail)) > room-2 { // 前後の省略の印
		tail = tail[1:]
	}
	return "…" + string(tail) + "…"
}
