package app

import (
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// savePage は content の返す内容をファイルに保存する（:save-md と :save-text）。通信はせず、表示中の内容を使う。
func (a *App) savePage(dst, ext string, content func() (string, error)) {
	if a.res == nil || a.page == nil {
		a.setError(i18n.T("ページがありません"))
		return
	}
	text, err := content()
	if err == nil {
		dst, err = writeNewFile(dst, a.downloadDir, a.pageFilename(ext), text)
	}
	if err != nil {
		a.setError(i18n.T("保存できません: %s", printable(err.Error())))
		return
	}
	a.setStatus(i18n.T("保存しました: %s（%s）", printable(shortenHome(dst)), formatBytes(int64(len(text)))))
}

// shortenHome は、画面に収まりやすいよう、ホームフォルダーを "~" と書いた場所を返す。
func shortenHome(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if rest, ok := strings.CutPrefix(p, filepath.Clean(home)+string(filepath.Separator)); ok {
		return "~" + string(filepath.Separator) + rest
	}
	return p
}

// writeNewFile は text を新しいファイルに書き、その場所を返す。dst が空なら dir に、フォルダーならその中に、name で作る。
// 相対パスは、シェルと同じく今のフォルダーから数える。ダウンロードと同じく、既存のファイルは上書きせず連番を付ける。
func writeNewFile(dst, dir, name, text string) (string, error) {
	if dst == "" {
		if dir == "" {
			return "", i18n.Error("保存先フォルダーが決まりません")
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
	} else {
		expanded, ok := expandHomeDir(dst)
		if !ok {
			return "", i18n.Error("保存先フォルダーが決まりません")
		}
		info, err := os.Stat(expanded)
		switch {
		case err == nil && info.IsDir(), os.IsPathSeparator(expanded[len(expanded)-1]):
			dir = expanded
		default:
			dir, name = filepath.Split(expanded)
		}
		if dir, err = filepath.Abs(dir); err != nil { // 保存した場所が分かるよう、絶対パスで知らせる
			return "", err
		}
	}
	file, full, err := createUniqueFile(dir, name)
	if err != nil {
		return "", err
	}
	_, err = file.WriteString(text)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(full) // 途中までの内容を残さない
		return "", err
	}
	return full, nil
}

// pageFilename は、ページの題名か URL から決めたファイル名を返す。
func (a *App) pageFilename(ext string) string {
	name := sanitizeFilename(strings.NewReplacer("/", "_", `\`, "_").Replace(a.page.Title))
	if u, err := url.Parse(a.res.FinalURL); name == "" && err == nil {
		base := path.Base(u.Path)
		if name = sanitizeFilename(strings.TrimSuffix(base, path.Ext(base))); name == "" {
			name = sanitizeFilename(u.Hostname())
		}
	}
	if name == "" {
		name = "page"
	}
	return name + ext
}

// pageMarkdown は、今の表示範囲（本文のみ・ページ全体）を Markdown にする。
func (a *App) pageMarkdown() (string, error) {
	res := a.res
	body := strings.TrimPrefix(string(res.Body), "\ufeff")
	switch ext := strings.ToLower(path.Ext(pathOf(res.FinalURL))); {
	case res.IsHTML():
	case isJSONType(res.ContentType):
		if formatted, ok := core.FormatJSON(res.Body); ok {
			body = string(formatted)
		}
		return core.CodeBlock(body, "json"), nil
	case isXMLType(res.ContentType):
		feed, ok := core.ParseFeed(res.Body)
		if !ok {
			return core.CodeBlock(body, "xml"), nil
		}
		body = feedHTML(feed)
	case mediaType(res.ContentType) == "text/markdown", ext == ".md", ext == ".markdown":
		return body, nil
	default:
		return core.CodeBlock(body, ""), nil
	}
	return core.HTMLToMarkdown([]byte(body), parseURLOr(withoutFragment(res.FinalURL), nil),
		core.RenderOptions{ContentOnly: a.contentOnly, Images: a.imagesEnabled(), HideRuby: a.hideRuby, Stylesheets: res.styles}, displayURL)
}

func pathOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Path
}

// pageText は、今の表示範囲を --dump と同じ形のテキストにする。画面の幅では折り返さず、欄に入れた値は含めない。
func (a *App) pageText() (string, error) {
	page, err := renderResult(a.res, a.renderOptions(a.contentOnly, 0, nil))
	if err != nil {
		return "", err
	}
	var b strings.Builder
	err = writePage(&b, page)
	return b.String(), err
}
