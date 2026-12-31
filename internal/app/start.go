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

// 起動画面と README は KTB に埋め込んであり、通信せずに表示する。普通のページと同じように、履歴・ページ内リンク・
// 相対リンクを扱えるよう URL を付ける。".invalid" は実在しないと決められているので、本物のサイトと重ならない。
// ページからここへリンクされても、決まった内容を表示するだけなので害はない。
const (
	startURL  = "https://ktb.invalid/"
	githubURL = "https://github.com/kujirahand/kt-browser/blob/main/"
)

var readmes = []string{"README.md", "README-ja.md"}

// builtinPage は、target が KTB に埋め込んだページなら、その内容を返す。
func (a *App) builtinPage(target string) (*Result, bool) {
	name, ok := builtinName(target)
	if !ok {
		return nil, false
	}
	if name == "" {
		return startPage(), true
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

// showStartPage は起動画面を表示する。すぐに URL や検索語句を打てるよう、入力欄も開いておく。
func (a *App) showStartPage() {
	a.openApproved(startURL)
	a.enterURLMode()
}

// startPage は起動画面を HTML で作る。検索ボックスや折り返しなどを、普通のページと同じ処理で扱うため。
func startPage() *Result {
	var b strings.Builder
	text := func(s string) string { return html.EscapeString(s) }
	fmt.Fprintf(&b, "<main><h1>KTB (kt-browser)</h1>")
	fmt.Fprintf(&b, `<form action="%s"><p>%s <input name="q"> <button>%s</button></p></form>`,
		text(strings.TrimSuffix(core.SearchURLPrefix, "?q=")), text(i18n.T("DuckDuckGo で検索")), text(i18n.T("検索")))
	fmt.Fprintf(&b, "<h2>%s</h2><ul>", text(i18n.T("使い方")))
	for _, s := range []string{
		i18n.T("画面の上の欄に URL か検索語句を入力して Enter を押すと、ページを開きます。"),
		i18n.T("Esc を押すと欄を閉じ、下のキーを使えます。i を押すと、また入力できます。"),
		i18n.T("検索ボックスは、クリックするか :F1 と入力しても使えます。"),
		i18n.T("リンクは、クリックするか番号（例: 01）を入力すると開きます。"),
	} {
		fmt.Fprintf(&b, "<li>%s</li>", text(s))
	}
	fmt.Fprintf(&b, "</ul><table><tr><th>%s</th><th>%s</th></tr>", text(i18n.T("キー")), text(i18n.T("動作")))
	for _, row := range [][2]string{
		{"i, Ctrl+L", i18n.T("URL・検索語句の入力")},
		{"← / →", i18n.T("戻る / 進む")},
		{"j / k, ↓ / ↑", i18n.T("1行スクロール")},
		{"l / h, PageDown / PageUp", i18n.T("1画面スクロール")},
		{"Ctrl+R", i18n.T("再読込")},
		{"Ctrl+T", i18n.T("本文のみ / ページ全体の切り替え")},
		{"Ctrl+G", i18n.T("画像の ON / OFF の切り替え")},
		{":", i18n.T("コマンドの入力")},
		{"q, Ctrl+Q", i18n.T("終了")},
	} {
		fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td></tr>", text(row[0]), text(row[1]))
	}
	fmt.Fprintf(&b, "</table><h2>%s</h2><ul>", text(i18n.T("詳しい説明")))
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
