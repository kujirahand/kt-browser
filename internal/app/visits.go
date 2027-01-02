package app

import (
	"errors"
	"fmt"
	"html"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

const (
	maxVisitFileBytes = 16 << 20
	maxVisitURLBytes  = 2048 // ページを開くたびにファイルを書き直すので、極端に長い URL は残さない
	maxShownVisits    = 200  // 一覧に出す件数。これより古いものは、語句で絞り込んで探す
)

// visitStore は閲覧履歴の保存先。戻る・進むの履歴（core.History）とは別に、終了しても残す。
// 複数の KTB が互いの記録を消さないよう、毎回ファイルを読む。
type visitStore struct {
	path   string // 空なら、起動中だけ覚える
	memory []core.Visit
	now    func() time.Time
	err    error // 設定を読めず、保存していない理由
	warned bool  // 保存の失敗を知らせたか
}

// loadVisits は保存先を決める。設定を読めなければ、残したくない履歴を残さないよう、ファイルに保存しない。
func (a *App) loadVisits() {
	src, err := a.bookmarks.read(a.bookmarks.path)
	save := false
	if err == nil {
		save, err = core.ParseSaveHistory(src)
	}
	a.visits.path, a.visits.err = "", err
	if err == nil && save {
		a.visits.path = visitPath()
	}
}

// visitPath は保存先を返す。決められなければ空文字を返す（起動中だけ覚える）。
func visitPath() string {
	if path := os.Getenv("KTB_HISTORY_FILE"); path != "" {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local", "share", "ktb", "history.jsonl")
}

func (s *visitStore) read(path string) ([]core.Visit, error) {
	body, err := readRegularFile(path, maxVisitFileBytes, core.ErrVisitFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return core.ParseVisits(body)
}

// all は保存した履歴を、古い順にすべて返す。
func (s *visitStore) all() ([]core.Visit, error) {
	if s.path == "" {
		return s.memory, nil
	}
	return s.read(s.path)
}

// last は、前回終了したときに開いていたページの URL を返す。それが分からなければ最も新しい履歴を、履歴がなければ空文字を返す。
func (s *visitStore) last() (string, error) {
	list, err := s.all()
	if err != nil {
		return "", err
	}
	newest := ""
	for _, v := range slices.Backward(list) {
		if !v.Last && newest != "" || !recordableURL(v.URL) { // ファイルが書き換えられていても、認証情報を含む URL などは開かない
			continue
		}
		if v.Last {
			return v.URL, nil
		}
		newest = v.URL
	}
	return newest, nil
}

// search は query に合う履歴を、新しい順に limit 件まで返す。total は合うものの全件数。
// URL の検査は1件ずつに時間がかかるので、一覧に出す分だけを調べる。そのため、limit 件を超えるときの total には、
// 出さない URL も含まれることがある。
func (s *visitStore) search(query string, limit int) (list []core.Visit, total int, err error) {
	all, err := s.all()
	if err != nil {
		return nil, 0, err
	}
	found := core.SearchVisits(all, query)
	for i, v := range found {
		if len(list) == limit {
			return list, limit + len(found) - i, nil
		}
		if recordableURL(v.URL) { // ファイルが書き換えられていても、認証情報を含む URL などは出さない
			v.Title = cleanText(v.Title)
			list = append(list, v)
		}
	}
	return list, len(list), nil
}

// update は履歴を edit で書き換えて保存する。edit が false を返したら、変更がないので保存しない。
func (s *visitStore) update(edit func([]core.Visit) ([]core.Visit, bool)) error {
	if s.path == "" {
		s.memory, _ = edit(s.memory)
		return nil
	}
	path, err := resolveLink(s.path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	unlock, err := lockFile(path + ".lock")
	if err != nil {
		return err
	}
	defer unlock()
	list, err := s.read(path)
	if err != nil {
		return err
	}
	list, changed := edit(list)
	if !changed {
		return nil
	}
	body, err := core.FormatVisits(list)
	if err != nil {
		return err
	}
	return replaceFile(path, 0o600, maxVisitFileBytes, core.ErrVisitFile, func(w io.Writer) error {
		_, err := w.Write(body)
		return err
	})
}

// recordableURL は、履歴に残して一覧に出してよい URL かどうかを返す。
func recordableURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && len(raw) <= maxVisitURLBytes && shareableURL(raw) && core.RecordableURL(u)
}

// isApproved は、利用者が送信を認めた URL かどうかを返す。"#" 以降だけが違うものも含む。
func (a *App) isApproved(target string) bool {
	return a.approved[canonicalURL(target)] || a.approved[canonicalURL(withoutFragment(target))]
}

// recordVisit は、target を開いて表示したページを閲覧履歴に残す。ブックマークと違って利用者が選んで残すものではないので、
// 認証情報を含むかもしれない URL は黙って除く。送信を認めた URL は、転送先にも同じ内容が入りうるので、転送先も残さない。
// 前に読んでいた位置を返す。なければゼロ値。
func (a *App) recordVisit(target string) (pos core.Position) {
	if _, builtin := builtinName(a.res.FinalURL); builtin || a.res.StatusCode >= 400 {
		return pos
	}
	// 確かめるのは "#" 以降も含めた URL。"#access_token=…" があれば、ほかの部分にも秘密がありうる
	if !recordableURL(a.res.FinalURL) || a.isApproved(target) || a.isApproved(a.res.FinalURL) {
		return pos
	}
	v := core.Visit{Time: a.visits.now(), URL: withoutFragment(a.res.FinalURL), Title: cleanText(a.page.Title)}
	err := a.visits.update(func(list []core.Visit) ([]core.Visit, bool) {
		list = core.AddVisit(list, v)
		pos = list[len(list)-1].Position
		return list, true
	})
	if err != nil && !a.visits.warned && !a.statusErr { // ページを開くたびに同じ失敗を知らせない
		a.visits.warned = true
		a.setError(i18n.T("閲覧履歴を保存できません: %v", err))
	}
	return pos
}

// leavePage は、別のページを開く前に、読んでいる位置を「戻る」と閲覧履歴のために記録する。
func (a *App) leavePage() {
	a.history.SetPosition(a.position())
	a.saveReading(false)
}

// saveReading は、表示中のページの読書位置を閲覧履歴に保存する。履歴にないページは、記録しないと決めたものか、利用者が
// 消したものなので加えない。失敗は recordVisit が知らせるので、ここでは知らせない。
// 終了するとき（quitting）は、次に --continue で開けるよう、そのページに印を付ける。
func (a *App) saveReading(quitting bool) {
	if a.res == nil || a.page == nil || a.res.posted || a.res.StatusCode >= 400 {
		return // エラーや送信の結果のページの位置で、同じ URL の本来のページの位置を上書きしない
	}
	if _, builtin := builtinName(a.res.FinalURL); builtin {
		return
	}
	target, pos := withoutFragment(a.res.FinalURL), a.position()
	pos.AtAnchor = false
	if a.scroll == 0 {
		pos = core.Position{}
	}
	_ = a.visits.update(func(list []core.Visit) ([]core.Visit, bool) {
		for i := range list {
			if list[i].URL != target {
				continue
			}
			changed := list[i].Position != pos
			list[i].Position = pos
			if quitting && !list[i].Last {
				for j := range list {
					list[j].Last = j == i
				}
				changed = true
			}
			return list, changed
		}
		return list, false
	})
}

// openLastPage は --continue で起動したときのページを開く。openFrontPage と同じく、先に起動画面を出す。
// 前回のページが分からなければ、理由を知らせて、いつもの起動直後のページを開く。
func (a *App) openLastPage() {
	target, err := a.visits.last()
	if err == nil && target != "" {
		a.openApproved(startURL)
		a.open(target)
		return
	}
	a.openFrontPage()
	switch {
	case a.statusErr: // ページのエラーを隠さない
	case err != nil:
		a.setError(i18n.T("閲覧履歴を読み込めません: %v", err))
	case a.visits.err != nil:
		a.setError(i18n.T("設定を読み込めないため、閲覧履歴をファイルに保存していません: %v", a.visits.err))
	default:
		a.setStatus(i18n.T("前回開いていたページの記録がありません"))
	}
}

// resumeReading は、target を開いて表示したページを、前に読んでいた位置 pos まで動かす。
func (a *App) resumeReading(target string, pos core.Position) {
	// "#..." で位置を指定して開いたら、見つからなくてもそちらを優先する。"#" だけなら先頭を指す
	if pos.Line <= 0 || pos.Chars < 0 || strings.Contains(target, "#") || fragmentOf(a.res.FinalURL) != "" {
		return
	}
	if pos.ContentOnly != a.contentOnly { // 読んでいたときの表示に戻さないと、位置がずれる
		a.contentOnly = pos.ContentOnly
		a.rerender()
	}
	pos.Line = min(pos.Line, len(a.page.Lines)) // ファイルが書き換えられているか、ページが短くなった
	a.scrollTo(pos)
	if a.scroll == 0 {
		return
	}
	notice := a.status == "" || a.sel != nil && !a.statusErr && !a.page.Simplified // カーソルモードの説明よりは優先する
	if a.sel != nil {                                                              // loadWith が先頭に置いたカーソルを、今の画面に置き直す
		a.sel = nil
		a.enterDefaultCursorMode()
	}
	if notice {
		a.setStatus(i18n.T("続きから表示（g で先頭へ）"))
	}
}

// openVisits は閲覧履歴の一覧を開く。query があれば、合うものだけを出す。
func (a *App) openVisits(query string) {
	target := historyURL
	if query = strings.TrimSpace(query); query != "" {
		target += "?" + url.Values{"q": {query}}.Encode()
	}
	a.openApproved(target)
}

// onVisits は閲覧履歴の一覧を表示しているなら true を返す。
func (a *App) onVisits() bool {
	if a.res == nil {
		return false
	}
	_, ok := visitsQuery(a.res.FinalURL)
	return ok
}

// visitsQuery は、target が閲覧履歴の一覧の URL なら、絞り込む語句を返す。
func visitsQuery(target string) (string, bool) {
	name, _ := builtinName(target)
	name, query, _ := strings.Cut(name, "?")
	if name != historyName {
		return "", false
	}
	values, _ := url.ParseQuery(query)
	return values.Get("q"), true
}

func (a *App) clearVisits() {
	if err := a.visits.update(func([]core.Visit) ([]core.Visit, bool) { return nil, true }); err != nil {
		a.setError(i18n.T("閲覧履歴を消去できません: %v", err))
		return
	}
	if a.onVisits() {
		a.reload()
	}
	a.dropBuiltinSnaps()
	a.setStatus(i18n.T("閲覧履歴を消去しました"))
}

func (a *App) visitsPage(target, query string) *Result {
	var b strings.Builder
	paragraph := func(s string) { fmt.Fprintf(&b, "<p>%s</p>", html.EscapeString(s)) }
	fmt.Fprintf(&b, `<main><h1>%s</h1><form action="%s"><p><input name="q" value="%s"> <button>%s</button></p></form>`,
		html.EscapeString(i18n.T("閲覧履歴")), historyURL, html.EscapeString(query), html.EscapeString(i18n.T("検索")))
	if a.visits.err != nil {
		paragraph(i18n.T("設定を読み込めないため、閲覧履歴をファイルに保存していません: %v", a.visits.err))
	} else if a.visits.path == "" {
		paragraph(i18n.T("この閲覧履歴は、終了すると消えます。"))
	}
	list, total, err := a.visits.search(query, maxShownVisits)
	switch {
	case err != nil:
		paragraph(i18n.T("閲覧履歴を読み込めません: %v", err))
	case len(list) == 0 && query != "":
		paragraph(i18n.T("一致する閲覧履歴はありません。"))
	case len(list) == 0:
		paragraph(i18n.T("閲覧履歴はありません。"))
	default:
		writeVisits(&b, list)
		if total > len(list) {
			paragraph(i18n.T("新しい %d 件だけを表示しています（全 %d 件）。:history 語句 で絞り込めます。", len(list), total))
		}
		paragraph(i18n.T(":clear-history と入力すると、閲覧履歴をすべて消去します。"))
	}
	b.WriteString("</main>")
	return htmlResult(target, b.String())
}

// writeVisits は一覧を、日付ごとに見出しを付けて HTML で書く。
func writeVisits(b *strings.Builder, list []core.Visit) {
	day := ""
	for _, v := range list {
		t := v.Time.Local()
		if d := t.Format("2006-01-02"); d != day {
			if day != "" {
				b.WriteString("</ul>")
			}
			fmt.Fprintf(b, "<h2>%s</h2><ul>", d)
			day = d
		}
		title, note := v.Title, ""
		if u, err := url.Parse(v.URL); err == nil {
			note = " (" + u.Host + ")"
		}
		if title == "" {
			title, note = v.URL, ""
		}
		fmt.Fprintf(b, `<li>%s <a href="%s">%s</a>%s</li>`, t.Format("15:04"), html.EscapeString(v.URL), html.EscapeString(title), html.EscapeString(note))
	}
	b.WriteString("</ul>")
}
