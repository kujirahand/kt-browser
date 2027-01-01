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
	"unicode"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

const (
	maxConfigBytes      = 1 << 20 // 表示言語を決めるときに読む大きさ（i18n）と同じ
	maxBookmarkURLBytes = 8192    // これより長い URL は、一覧のリンクとして開けない（core の maxURLBytes）
	maxBookmarkText     = 200     // 題名とメモの文字数
	startPageBookmarks  = 10      // 起動画面に出す件数
)

// bookmarkStore はブックマークの保存先。設定ファイルの [bookmark] を使う。
// 複数の KTB で同時に使え、利用者が編集した内容も反映されるよう、毎回ファイルを読む。
type bookmarkStore struct {
	path   string // 空なら、起動中だけ覚える
	memory string // path が空のときの内容
}

func (s *bookmarkStore) read(path string) (string, error) {
	if path == "" {
		return s.memory, nil
	}
	body, err := readRegularFile(path, maxConfigBytes, core.ErrConfigSyntax)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return string(body), err
}

// savableURL は、ファイルに保存して一覧に出してよい URL かどうかを返す。認証情報を含むものは保存しない。
func savableURL(raw string) bool {
	return len(raw) <= maxBookmarkURLBytes && shareableURL(raw)
}

// shareableURL は、KTB の外に渡してよい URL かどうかを返す。
func shareableURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && core.IsNavigableScheme(u.Scheme) && core.ValidateURL(u) == nil &&
		u.User == nil && displayURL(raw) == raw && core.CheckURLCredentials(u, true) == nil
}

// cleanText は題名やメモを1行に収める。題名はページが決めるので、端末の制御文字や長すぎる題名を
// 保存しないようにする。
func cleanText(text string) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
	runes := []rune(strings.Join(strings.Fields(text), " "))
	return redactAuthorities(string(runes[:min(len(runes), maxBookmarkText)]))
}

// list は新しい順に返す。
func (s *bookmarkStore) list() ([]core.Bookmark, error) {
	src, err := s.read(s.path)
	if err != nil {
		return nil, err
	}
	all, err := core.ParseBookmarks(src)
	if err != nil {
		return nil, err
	}
	var list []core.Bookmark
	for _, b := range slices.Backward(all) {
		if savableURL(b.URL) { // 利用者がファイルに書いた、認証情報を含む URL などは出さない
			list = append(list, core.Bookmark{Title: cleanText(b.Title), URL: b.URL, Memo: cleanText(b.Memo)})
		}
	}
	return list, nil
}

// update は設定ファイルの内容を edit で書き換えて保存する。edit がエラーを返したら保存しない。
func (s *bookmarkStore) update(edit func(string) (string, error), tooLarge error) error {
	if s.path == "" {
		src, err := edit(s.memory)
		if err == nil {
			s.memory = src
		}
		return err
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
	src, err := s.read(path)
	if err != nil {
		return err
	}
	if src, err = edit(src); err != nil {
		return err
	}
	mode := os.FileMode(0o600)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm() // 利用者のファイルなので、権限を変えない
	}
	return replaceFile(path, mode, maxConfigBytes, tooLarge, func(w io.Writer) error {
		_, err := io.WriteString(w, src)
		return err
	})
}

func (s *bookmarkStore) add(b core.Bookmark) error {
	return s.update(func(src string) (string, error) { return core.AddBookmark(src, b) }, core.ErrTooManyBookmarks)
}

func (s *bookmarkStore) remove(target string) error {
	return s.update(func(src string) (string, error) { return core.RemoveBookmark(src, target) }, core.ErrConfigSyntax)
}

// ---- 操作 ----

// addBookmark は表示中のページを、memo を付けて追加する。
func (a *App) addBookmark(memo string) {
	if a.res == nil {
		a.setError(i18n.T("ページを開いていません"))
		return
	}
	current := a.res.FinalURL
	if _, builtin := builtinName(current); builtin {
		a.setError(i18n.T("このページはブックマークに追加できません"))
		return
	}
	// 確認して開いた URL は、認証情報を含むかもしれない。送ることは認めていても、保存することは認めていない
	if !savableURL(current) || a.approved[canonicalURL(current)] {
		a.setError(i18n.T("認証情報を含む可能性がある URL や長すぎる URL は、ブックマークに追加できません"))
		return
	}
	b := core.Bookmark{URL: current, Memo: cleanText(memo)}
	if a.page != nil {
		b.Title = cleanText(a.page.Title)
	}
	a.bookmarksChanged(a.bookmarks.add(b), i18n.T("ブックマークに追加しました"))
}

// removeBookmark は、link 番のリンクのブックマークを消す。link が 0 なら表示中のページのものを消す。
func (a *App) removeBookmark(link int) {
	var target string
	switch {
	case link > 0 && (a.page == nil || link > len(a.page.Links)):
		a.setError(i18n.T("リンク番号 %02d はありません", link))
		return
	case link > 0:
		target = a.page.Links[link-1].URL
	case a.res != nil:
		target = a.res.FinalURL
	}
	err := a.bookmarks.remove(target)
	if err == nil && a.res != nil {
		if _, builtin := builtinName(a.res.FinalURL); builtin { // 一覧から消えたことが分かるよう、表示し直す
			scroll := a.scroll
			a.reload()
			a.scroll = scroll
			a.clampScroll()
		}
	}
	a.bookmarksChanged(err, i18n.T("ブックマークから削除しました"))
}

// bookmarksChanged は結果を表示する。
func (a *App) bookmarksChanged(err error, done string) {
	switch {
	case err == nil:
		a.dropBuiltinSnaps()
		a.setStatus(done)
	case errors.Is(err, core.ErrBookmarkExists):
		a.setStatus(err.Error())
	case errors.Is(err, core.ErrNoBookmark), errors.Is(err, core.ErrTooManyBookmarks):
		a.setError(err.Error())
	default:
		a.setError(i18n.T("ブックマークを保存できません: %v", err))
	}
}

// dropBuiltinSnaps は、変更前の一覧が「戻る」で出ないよう、残してある KTB のページの画面を消す。
func (a *App) dropBuiltinSnaps() {
	for doc, s := range a.snaps {
		if _, builtin := builtinName(s.res.FinalURL); builtin {
			a.deleteSnap(doc)
		}
	}
}

// ---- 一覧 ----

// writeBookmarks は一覧を HTML で書く。題名だけでは移動先が分からないので、ホスト名を添える。
func writeBookmarks(b *strings.Builder, list []core.Bookmark) {
	b.WriteString("<ul>")
	for _, m := range list {
		host := ""
		if u, err := url.Parse(m.URL); err == nil {
			host = u.Host
		}
		title, note := m.Title, " ("+host+")"
		if title == "" {
			title, note = m.URL, ""
		}
		if m.Memo != "" {
			note += " " + m.Memo
		}
		fmt.Fprintf(b, `<li><a href="%s">%s</a>%s</li>`, html.EscapeString(m.URL), html.EscapeString(title), html.EscapeString(note))
	}
	b.WriteString("</ul>")
}

func (a *App) bookmarksPage() *Result {
	var b strings.Builder
	paragraph := func(s string) { fmt.Fprintf(&b, "<p>%s</p>", html.EscapeString(s)) }
	fmt.Fprintf(&b, "<main><h1>%s</h1>", html.EscapeString(i18n.T("ブックマーク")))
	list, err := a.bookmarks.list()
	switch {
	case err != nil:
		paragraph(i18n.T("ブックマークを読み込めません: %v", err))
	case len(list) == 0:
		paragraph(i18n.T("ブックマークはありません。ページを開いて :bookmark と入力すると追加できます。"))
	default:
		writeBookmarks(&b, list)
		paragraph(i18n.T(":unbookmark 1 と入力すると、リンク 01 のブックマークを削除します。"))
	}
	b.WriteString("</main>")
	return htmlResult(bookmarksURL, b.String())
}
