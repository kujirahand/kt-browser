package app

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// maxFrontPageBytes は、起動時に表示する Markdown ファイルの大きさの上限。
const maxFrontPageBytes = 256 << 10

var (
	errFrontPageValue = i18n.Error("http:// か https:// で始まる URL か、.md ファイルを指定してください")
	errFrontPageFile  = i18n.Error("Markdown ファイルとして読めません（256KB まで）")
)

// defaultFrontPage は、埋め込んだ docs/FrontPage.md がないか、空のときに使う。
const defaultFrontPage = "# KTB (kt-browser)\n{{$searchbox}}\n{{$bookmarks}}\n{{$keys}}\n{{$readme}}\n"

// frontPageSetting は設定ファイルの FrontPage を読む。URL なら target、Markdown ファイルなら file を返す。
// 設定がなければ、どちらも空。利用者が編集した内容をすぐ反映できるよう、毎回読む。
func (a *App) frontPageSetting() (target core.Target, file string, err error) {
	src, err := a.bookmarks.read(a.bookmarks.path)
	if err != nil {
		return target, "", err
	}
	value, err := core.ParseFrontPage(src)
	if err != nil || value == "" {
		return target, "", err
	}
	lower := strings.ToLower(value)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		target, err = core.ResolveInput(value, nil)
		if err == nil && target.Search {
			err = errFrontPageValue
		}
		return target, "", err
	}
	// アドレス欄と違い、ほかの文字列を検索語句とみなさない。ファイル名の書き誤りを、起動のたびに検索サービスへ送ってしまう
	if ext := path.Ext(lower); strings.Contains(value, "://") || ext != ".md" && ext != ".markdown" {
		return target, "", errFrontPageValue
	}
	if rest, ok := strings.CutPrefix(value, "~"); ok && rest != "" && os.IsPathSeparator(rest[0]) {
		home, err := os.UserHomeDir()
		if err != nil {
			return target, "", err
		}
		return target, filepath.Join(home, rest), nil
	}
	if !filepath.IsAbs(value) {
		value = filepath.Join(filepath.Dir(a.bookmarks.path), value)
	}
	return target, value, nil
}

// openFrontPage は起動直後のページを開く。URL の指定があっても先に起動画面を出すので、読み込みに失敗したり
// 中止したりしても使い始められ、「戻る」で起動画面に戻れる。
func (a *App) openFrontPage() {
	a.openApproved(startURL)
	if target, _, err := a.frontPageSetting(); err == nil && target.URL != "" { // 設定の誤りは、起動画面の中で知らせる
		a.visit(target)
	}
}

// frontPageSource は起動画面の Markdown と、その中のリンクの書き換え方を返す。設定の誤りがあれば、標準の内容と err を返す。
func (a *App) frontPageSource() (src string, link func(string) string, err error) {
	_, file, err := a.frontPageSetting()
	if err == nil && file != "" {
		var body []byte
		if body, err = readRegularFile(file, maxFrontPageBytes, errFrontPageFile); err == nil {
			return strings.TrimPrefix(strings.ToValidUTF8(string(body), "\uFFFD"), "\ufeff"), nil, nil
		}
	}
	name := "docs/FrontPage.md"
	if i18n.Language() == "ja" {
		name = "docs/FrontPage-ja.md"
	}
	if a.docs != nil {
		if body, readErr := fs.ReadFile(a.docs, name); readErr == nil && len(strings.TrimSpace(string(body))) > 0 {
			return string(body), docLink(path.Dir(name)), err
		}
	}
	return defaultFrontPage, nil, err
}

// docLink は、dir にある埋め込んだ文書の中の相対リンクを、README なら埋め込んだもの、ほかは GitHub へ向ける。
func docLink(dir string) func(string) string {
	return func(link string) string {
		if strings.HasPrefix(link, "#") || strings.Contains(link, "://") {
			return link
		}
		link = path.Join(dir, link)
		if name, _, _ := strings.Cut(link, "#"); slices.Contains(readmes, name) {
			return link
		}
		return githubURL + link // 埋め込んでいない docs/release.md など
	}
}
