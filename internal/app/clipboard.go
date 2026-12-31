package app

import (
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
	"unicode"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/i18n"
)

const (
	clipboardTimeout = 3 * time.Second
	// maxTerminalClipboard は、端末のコピー機能（OSC 52）に渡す最大のバイト数。これより長いと、無視する端末が多い。
	maxTerminalClipboard = 74 << 10
)

var errClipboardTooLong = errors.New("too long for the terminal clipboard")

// copyFunc は text をクリップボードに入れる。端末に頼んだだけで、できたかどうか分からないときは sure が false になる。
type copyFunc func(text string) (sure bool, err error)

// terminalClipboard は端末のコピー機能（OSC 52）を使う。
func terminalClipboard(s tcell.Screen) copyFunc {
	return func(text string) (bool, error) {
		if len(text) > maxTerminalClipboard {
			return false, errClipboardTooLong
		}
		s.SetClipboard([]byte(text))
		return false, nil
	}
}

// systemClipboard は OS のコマンドを使い、なければ端末のコピー機能を使う。
func systemClipboard(s tcell.Screen) copyFunc {
	return func(text string) (bool, error) {
		args := clipboardCommand(runtime.GOOS, os.Getenv, func(name string) bool {
			_, err := exec.LookPath(name)
			return err == nil
		})
		if args != nil {
			err := runClipboardCommand(args, text)
			if err == nil || runtime.GOOS == "windows" { // tcell は Windows で OSC 52 に対応していない
				return err == nil, err
			}
		}
		return terminalClipboard(s)(text)
	}
}

// clipboardCommand は、標準入力の UTF-8 の文字列をクリップボードに入れるコマンドを返す。使えるものがなければ nil。
func clipboardCommand(goos string, getenv func(string) string, exists func(string) bool) []string {
	if goos == "windows" {
		// clip.exe は文字コードの判定を誤ることがあるので、UTF-8 と決めて読ませる
		return []string{"powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
			"$r = New-Object IO.StreamReader([Console]::OpenStandardInput(), [Text.Encoding]::UTF8); Set-Clipboard -Value $r.ReadToEnd()"}
	}
	if getenv("SSH_CONNECTION") != "" || getenv("SSH_TTY") != "" {
		return nil // 接続先のクリップボードに入れても、手元では使えない
	}
	var candidates [][]string
	if goos == "darwin" {
		candidates = append(candidates, []string{"pbcopy"})
	}
	if getenv("WAYLAND_DISPLAY") != "" {
		candidates = append(candidates, []string{"wl-copy"})
	}
	if getenv("DISPLAY") != "" {
		candidates = append(candidates, []string{"xclip", "-selection", "clipboard"}, []string{"xsel", "--clipboard", "--input"})
	}
	for _, args := range candidates {
		if exists(args[0]) {
			return args
		}
	}
	return nil
}

func runClipboardCommand(args []string, text string) error {
	if runtime.GOOS == "windows" {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	ctx, cancel := context.WithTimeout(context.Background(), clipboardTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Stdin = strings.NewReader(text)
	if runtime.GOOS == "darwin" {
		// pbcopy は、環境変数の文字コードが UTF-8 でないと日本語を壊す
		cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8")
	}
	return cmd.Run()
}

// copyURL は表示中のページか、link が1以上ならその番号のリンクの URL をコピーする。
func (a *App) copyURL(link int) {
	target, ok := a.outsideURL(link, i18n.T("KTB に組み込まれたページの URL はコピーできません"),
		i18n.T("認証情報を含む可能性がある URL はコピーできません"))
	if !ok {
		return
	}
	shown := displayURL(target)
	a.copyText(target, i18n.T("URL をコピーしました: %s", shown), i18n.T("URL のコピーを端末に頼みました: %s", shown))
}

// outsideURL は、表示中のページか、link が1以上ならその番号のリンクの URL を、KTB の外に渡せる形で返す。
// 渡せなければエラーを表示して false を返す。builtin と credentials は、組み込みのページと、認証情報を含みうる URL のときの文言。
func (a *App) outsideURL(link int, builtin, credentials string) (target string, ok bool) {
	switch {
	case link > 0 && (a.page == nil || link > len(a.page.Links)):
		a.setError(i18n.T("リンク番号 %02d はありません", link))
		return "", false
	case link > 0:
		target = a.page.Links[link-1].URL
	case a.res != nil:
		target = a.res.FinalURL
	default:
		a.setError(i18n.T("ページがありません"))
		return "", false
	}
	if _, ok := builtinName(target); ok {
		a.setError(builtin)
		return "", false
	}
	if !shareableURL(target) {
		a.setError(credentials)
		return "", false
	}
	return escapeInvisible(target), true
}

// escapeInvisible は、文字の並びを入れ替えて見せる U+202E などの見えない文字を、同じ URL を表す %XX の形にする。
// 貼り付けた先で、別の URL に見えないようにするため。制御文字を含む URL は shareableURL が拒否する。
func escapeInvisible(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if unicode.Is(unicode.Cf, r) {
			b.WriteString(url.QueryEscape(string(r)))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
