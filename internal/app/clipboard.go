package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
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
