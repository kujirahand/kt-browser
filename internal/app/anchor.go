package app

import (
	"net/url"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// jump は表示中のページの中で target（"#" より後ろがエスケープ形の frag）へ移動する。通信はしない。
func (a *App) jump(target, frag string) {
	from := a.position()
	found, switched := a.scrollToAnchor(frag)
	if !found {
		a.setError(i18n.T("リンク先（#%s）がこのページに見つかりません", redactURLPasswords(frag)))
		return
	}
	a.history.SetPosition(from)
	a.res.FinalURL = target
	a.history.VisitAnchor(target)
	a.showJumpStatus(switched)
}

func (a *App) showJumpStatus(switched bool) {
	a.setStatus("")
	if switched {
		a.setStatus(i18n.T("ページ全体の表示に切り替えました"))
	}
}

// scrollToAnchor は frag の位置を画面の先頭にする。「本文のみ」の範囲になければ、ページ全体の表示に切り替えて探す。
func (a *App) scrollToAnchor(frag string) (found, switched bool) {
	if a.page == nil {
		return false, false
	}
	line, ok := a.page.Anchor(frag)
	if !ok && a.contentOnly {
		w, _ := a.screen.Size()
		full, err := renderResult(a.res, core.RenderOptions{Images: a.imagesEnabled(), Width: w, Values: a.formValues})
		if err != nil {
			return false, false
		}
		if _, ok = full.Anchor(frag); ok {
			a.contentOnly = false
			a.rerender()
			line, ok = a.page.Anchor(frag)
			switched = true
		}
	}
	if ok {
		a.scroll = a.rowOfLine(line)
		a.clampScroll()
	}
	return ok, switched
}

// anchorRow は表示中の URL の "#..." が指す画面の行を返す。
func (a *App) anchorRow() (int, bool) {
	frag := ""
	if a.page != nil && a.res != nil {
		frag = fragmentOf(a.res.FinalURL)
	}
	if frag == "" {
		return 0, false
	}
	line, ok := a.page.Anchor(frag)
	return max(min(a.rowOfLine(line), a.rowCount()-a.bodyHeight()), 0), ok
}

// inheritFragment は、リダイレクトされたときに、元の URL の "#..." を引き継いだ URL を返す。
// 再読込や戻る操作でも同じ位置を表示するため。
func inheritFragment(final, target string) string {
	f, err := url.Parse(final)
	t, err2 := url.Parse(target)
	if err != nil || err2 != nil || f.Fragment != "" || t.Fragment == "" {
		return final
	}
	f.Fragment, f.RawFragment = t.Fragment, t.RawFragment
	if core.CheckURLCredentials(f, true) != nil {
		return final
	}
	return f.String()
}

// moveInPage は、履歴を戻る・進む前のページの番号 doc と移動先が同じページなら、読み直さずに元の位置を表示する。
func (a *App) moveInPage(doc int, target string) bool {
	if a.res == nil || a.history.Doc() != doc || withoutFragment(target) != withoutFragment(a.res.FinalURL) {
		return false
	}
	a.res.FinalURL = target
	a.setStatus("")
	pos := a.history.Position()
	if pos.ContentOnly != a.contentOnly { // 読んでいたときの表示に戻さないと、位置がずれる
		a.contentOnly = pos.ContentOnly
		a.rerender()
		if a.contentOnly {
			a.setStatus(i18n.T("本文のみ表示に切り替えました"))
		} else {
			a.setStatus(i18n.T("ページ全体の表示に切り替えました"))
		}
	}
	a.scrollTo(pos)
	return true
}

// withoutFragment は URL の "#" 以降を除く。
func withoutFragment(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.Fragment, u.RawFragment = "", ""
	return u.String()
}

func fragmentOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.EscapedFragment()
}
