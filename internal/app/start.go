package app

import (
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"slices"
	"strings"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// 起動画面・ヘルプ・README は KTB に埋め込んであり、通信せずに表示する。普通のページと同じように、履歴・ページ内リンク・
// 相対リンクを扱えるよう URL を付ける。".invalid" は実在しないと決められているので、本物のサイトと重ならない。
// ページからここへリンクされても、決まった内容を表示するだけなので害はない。
const (
	startURL      = "https://ktb.invalid/"
	helpName      = "help"
	helpURL       = startURL + helpName
	bookmarksName = "bookmarks"
	bookmarksURL  = startURL + bookmarksName
	githubURL     = "https://github.com/kujirahand/kt-browser/blob/main/"
)

var readmes = []string{"README.md", "README-ja.md"}

// builtinPage は、target が KTB に埋め込んだページなら、その内容を返す。
func (a *App) builtinPage(target string) (*Result, bool) {
	name, ok := builtinName(target)
	if !ok {
		return nil, false
	}
	if name == "" {
		return a.startPage(), true
	}
	if name == helpName {
		return helpPage(), true
	}
	if name == bookmarksName {
		return a.bookmarksPage(), true
	}
	if a.docs == nil || !slices.Contains(readmes, name) {
		return nil, false
	}
	src, err := fs.ReadFile(a.docs, name)
	if err != nil {
		return nil, false
	}
	body := "<main>" + core.MarkdownToHTML(string(src), func(link string) string {
		if strings.HasPrefix(link, "#") || strings.Contains(link, "://") || slices.Contains(readmes, link) {
			return link
		}
		return githubURL + link // 埋め込んでいない docs/release.md など
	}) + "</main>"
	return htmlResult(startURL+name, body), true
}

// builtinName は、埋め込んだページの URL から "README.md" のような名前を返す。起動画面は空文字。
func builtinName(target string) (string, bool) {
	return strings.CutPrefix(withoutFragment(target), startURL)
}

func htmlResult(u, body string) *Result {
	return &Result{FinalURL: u, ContentType: "text/html", StatusCode: http.StatusOK, Body: []byte(body)}
}

// onStartPage は起動画面を表示しているなら true を返す。
func (a *App) onStartPage() bool {
	return a.res != nil && withoutFragment(a.res.FinalURL) == startURL
}

// startPage は起動画面を HTML で作る。検索ボックスや折り返しなどを、普通のページと同じ処理で扱うため。
func (a *App) startPage() *Result {
	var b strings.Builder
	text := func(s string) string { return html.EscapeString(s) }
	fmt.Fprintf(&b, "<main><h1>KTB (kt-browser)</h1>")
	fmt.Fprintf(&b, `<form action="%s"><p>%s <input name="q"> <button>%s</button></p></form>`,
		text(strings.TrimSuffix(core.SearchURLPrefix, "?q=")), text(i18n.T("DuckDuckGo で検索")), text(i18n.T("検索")))
	// 読めないときの理由は一覧のページで示し、起動の妨げにしない
	if list, err := a.bookmarks.list(); err != nil || len(list) > 0 {
		fmt.Fprintf(&b, "<h2>%s</h2>", text(i18n.T("ブックマーク")))
		writeBookmarks(&b, list[:min(len(list), startPageBookmarks)])
		if err != nil || len(list) > startPageBookmarks {
			fmt.Fprintf(&b, `<p><a href="%s">%s</a></p>`, bookmarksURL, text(i18n.T("すべてのブックマーク")))
		}
	}
	fmt.Fprintf(&b, "<h2>%s</h2><ul>", text(i18n.T("使い方")))
	for _, s := range []string{
		i18n.T("検索ボックスは、クリックするか f 1 の順にキーを押すと使えます。Enter で検索します。"),
		i18n.T("i を押すと、URL か検索語句を入力してページを開けます。Esc で取り消します。"),
		i18n.T("リンクは、クリックするか番号（例: 01）を入力すると開きます。"),
	} {
		fmt.Fprintf(&b, "<li>%s</li>", text(s))
	}
	b.WriteString("</ul>")
	writeHelpTable(&b, i18n.T("キー"), [][2]string{
		{"i, Ctrl+L", i18n.T("URL・検索語句の入力")},
		{"f 1", i18n.T("フォームの欄 F1 の操作")},
		{"b / n, ← / →", i18n.T("戻る / 進む")},
		{"j / k, ↓ / ↑", i18n.T("1行スクロール")},
		{"l / h, PageDown / PageUp", i18n.T("1画面スクロール")},
		{"Ctrl+R", i18n.T("再読込")},
		{"Ctrl+T", i18n.T("本文のみ / ページ全体の切り替え")},
		{"Ctrl+G", i18n.T("画像の ON / OFF の切り替え")},
		{":", i18n.T("コマンドの入力")},
		{":help", i18n.T("キーとコマンドの一覧")},
		{"q, Ctrl+Q", i18n.T("終了")},
	})
	fmt.Fprintf(&b, "<h2>%s</h2><ul>", text(i18n.T("詳しい説明")))
	names := map[string]string{"README.md": "English", "README-ja.md": "日本語"}
	order := slices.Clone(readmes)
	if i18n.Language() == "ja" {
		slices.Reverse(order)
	}
	for _, name := range order {
		fmt.Fprintf(&b, `<li><a href="%s">README (%s)</a></li>`, name, names[name])
	}
	b.WriteString("</ul></main>")
	return htmlResult(startURL, b.String())
}

// writeHelpTable は、キーやコマンドと動作の表を書く。head は1列目の列名。
func writeHelpTable(b *strings.Builder, head string, rows [][2]string) {
	fmt.Fprintf(b, "<table><tr><th>%s</th><th>%s</th></tr>", html.EscapeString(head), html.EscapeString(i18n.T("動作")))
	for _, row := range rows {
		fmt.Fprintf(b, "<tr><td>%s</td><td>%s</td></tr>", html.EscapeString(row[0]), html.EscapeString(row[1]))
	}
	b.WriteString("</table>")
}

// helpPage は、キーとコマンドの一覧を HTML で作る。キーやコマンドを変えたら、README の表と一緒に直す。
func helpPage() *Result {
	var b strings.Builder
	heading := func(s string) { fmt.Fprintf(&b, "<h2>%s</h2>", html.EscapeString(s)) }
	fmt.Fprintf(&b, "<main><h1>%s</h1><p>%s</p>", html.EscapeString(i18n.T("ヘルプ")),
		html.EscapeString(i18n.T("← か Ctrl+P を押すと、元のページに戻ります。")))
	heading(i18n.T("ショートカットキー"))
	writeHelpTable(&b, i18n.T("キー"), [][2]string{
		{"i, Ctrl+L", i18n.T("URL・検索語句の入力")},
		{"u", i18n.T("表示中の URL の編集")},
		{"0 1", i18n.T("リンク 01 を開く（番号が3桁なら 0 0 1）")},
		{"f 1", i18n.T("フォームの欄 F1 の操作")},
		{"b, ←, Ctrl+P", i18n.T("戻る")},
		{"n, →, Ctrl+N", i18n.T("進む")},
		{"j / k, ↓ / ↑", i18n.T("1行スクロール")},
		{"l / h, PageDown / PageUp", i18n.T("1画面スクロール")},
		{"Space", i18n.T("1画面下へスクロール")},
		{"g / G, Home / End", i18n.T("ページの先頭 / 末尾")},
		{"/", i18n.T("ページ内検索")},
		{"n / N", i18n.T("検索中は、次 / 前の候補へ移動")},
		{"v / V", i18n.T("文字 / 行の選択を始める（y でコピー）")},
		{"Ctrl+R", i18n.T("再読込")},
		{"Ctrl+T", i18n.T("本文のみ / ページ全体の切り替え")},
		{"Ctrl+G, Ctrl+I", i18n.T("画像の ON / OFF の切り替え")},
		{":", i18n.T("コマンドの入力")},
		{"Esc", i18n.T("入力の取り消し・検索の終了")},
		{"q, Ctrl+Q", i18n.T("終了")},
	})
	heading(i18n.T("コマンド"))
	writeHelpTable(&b, i18n.T("コマンド"), [][2]string{
		{":help", i18n.T("キーとコマンドの一覧")},
		{":back", i18n.T("戻る")},
		{":forward", i18n.T("進む")},
		{":reload", i18n.T("再読込")},
		{":toggle", i18n.T("本文のみ / ページ全体の切り替え")},
		{":open URL, :o URL", i18n.T("URL を開く（または検索する）")},
		{":find python", i18n.T("ページ内検索")},
		{":12", i18n.T("リンク 12 を開く")},
		{":F1", i18n.T("フォームの欄 F1 の操作")},
		{":fill F1 python", i18n.T("フォームの欄 F1 に値を入れる")},
		{":submit, :submit 2", i18n.T("最初の（2番目の）フォームを送信")},
		{":bookmark", i18n.T("表示中のページをブックマークに追加")},
		{":bookmark memo", i18n.T("メモを付けてブックマークに追加")},
		{":bookmarks", i18n.T("ブックマークの一覧")},
		{":unbookmark, :unbookmark 1", i18n.T("表示中のページ（リンク 01）のブックマークを削除")},
		{":clear-cache", i18n.T("保存したキャッシュをすべて消去")},
		{":q, :quit", i18n.T("終了")},
	})
	heading(i18n.T("入力中のキー"))
	writeHelpTable(&b, i18n.T("キー"), [][2]string{
		{"Enter / Esc", i18n.T("確定 / 取り消し")},
		{"← / →", i18n.T("カーソルの移動")},
		{"Home / End, Ctrl+A / Ctrl+E", i18n.T("行の先頭 / 末尾")},
		{"Backspace / Delete", i18n.T("1文字削除")},
		{"Ctrl+U", i18n.T("行を消去")},
	})
	b.WriteString("</main>")
	return htmlResult(helpURL, b.String())
}
