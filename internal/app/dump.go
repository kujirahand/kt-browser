package app

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// Dump は opts のページを、端末を開かずにテキストとして out へ書き出す（ktb --dump）。表示はできたが知らせておくべき
// ことは warn へ書く。エラーの文言は、そのまま画面に出せるよう伏字にしてある。
//
// 利用者がその場にいるとは限らないので、ログイン中の Cookie・キャッシュ・閲覧履歴のファイルは読み書きしない。
// 設定ファイルから使うのは、[http] の通信の設定だけ。
func Dump(out, warn io.Writer, opts Options) error {
	a := &App{fetcher: NewFetcher()}
	a.bookmarks.path = i18n.ConfigPath()
	a.loadHTTPConfig()
	return dump(out, warn, a.fetcher, opts)
}

func dump(out, warn io.Writer, f *Fetcher, opts Options) error {
	res := opts.Stdin
	if res == nil {
		if opts.Start.Confirm {
			// パイプの中では (y/N) を確認できないので、確認の既定と同じく送信しない
			return i18n.Error("認証情報を含む可能性があり、--dump では確認できないため送信しません")
		}
		var err error
		if res, err = f.Fetch(opts.Start.URL); err != nil {
			return i18n.Errorf("読み込み失敗: %s", printable(redactURLPasswords(err.Error())))
		}
		// エラーページの文章を、正しい内容としてパイプの先に渡さない
		if res.StatusCode >= 400 {
			return i18n.Errorf("読み込み失敗: %s", strings.TrimSpace(fmt.Sprintf("HTTP %d %s", res.StatusCode, http.StatusText(res.StatusCode))))
		}
	}
	// 幅 0 なら折り返さない。grep などで、行をまたいだ語句を見落とさないようにするため
	page, err := renderResult(res, core.RenderOptions{ContentOnly: true})
	if err != nil {
		return i18n.Errorf("表示に失敗しました: %v", err)
	}
	if page.Simplified {
		fmt.Fprintln(warn, "ktb:", i18n.T("入れ子が深いため簡易表示（リンク不可）"))
	}
	if err := writePage(out, page); err != nil {
		return i18n.Errorf("出力に失敗しました: %w", err)
	}
	return nil
}

// writePage は本文と、本文に出ているリンクの番号と URL の一覧を書き出す。
func writePage(out io.Writer, page *core.Page) error {
	w := bufio.NewWriter(out) // 書き込みの失敗は Flush がまとめて返す
	for _, line := range page.Lines {
		fmt.Fprintln(w, printable(line.Text))
	}
	if len(page.Links) > 0 {
		if len(page.Lines) > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprintln(w, i18n.T("リンク一覧:"))
		for _, link := range page.Links {
			fmt.Fprintf(w, "%0*d %s\n", page.LinkDigits, link.Index, printable(displayURL(link.URL)))
		}
	}
	return w.Flush()
}

// printable は、rowWriter と同じ文字を s から除く。出力先が端末のこともあるので、ページに仕込まれた命令を動かさない。
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r):
			return -1
		case r == placeholder:
			return unicode.ReplacementChar
		}
		return r
	}, s)
}
