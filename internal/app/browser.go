package app

import (
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/kujirahand/kt-browser/internal/i18n"
)

// browserStartWait は、ブラウザを起動するコマンドの失敗を待つ時間。xdg-open は、ブラウザを閉じるまで
// 終わらないことがあるので、これを過ぎたら起動できたとみなす。
const browserStartWait = time.Second

var errNoBrowser = i18n.Error("この環境では、ほかのブラウザを起動できません")

// systemBrowser は OS の既定のブラウザで target を開く。
func systemBrowser(target string) error {
	args := browserCommand(runtime.GOOS, os.Getenv)
	if args == nil {
		return errNoBrowser
	}
	return startDetached(append(args, target), browserStartWait)
}

// browserCommand は、最後に URL を加えると既定のブラウザで開くコマンドを返す。使えなければ nil。
// "cmd /c start" は、URL の中の "&" などを命令として解釈するので使わない。
func browserCommand(goos string, getenv func(string) string) []string {
	if getenv("SSH_CONNECTION") != "" || getenv("SSH_TTY") != "" {
		return nil // 接続先の画面で開いても、手元では見えない
	}
	switch {
	case goos == "darwin":
		return []string{"open"}
	case goos == "windows":
		return []string{"rundll32.exe", "url.dll,FileProtocolHandler"}
	case getenv("DISPLAY") != "" || getenv("WAYLAND_DISPLAY") != "":
		return []string{"xdg-open"} // 画面がないと、KTB と同じ端末で w3m などを起動して表示が崩れる
	}
	return nil
}

// startDetached は args を、KTB や端末を閉じても終わらないように起動する。wait の間に失敗したら、エラーを返す。
func startDetached(args []string, wait time.Duration) error {
	cmd := exec.Command(args[0], args[1:]...) // 出力先を決めなければ捨てられ、KTB の画面を崩さない
	cmd.SysProcAttr = detachedAttr()
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(wait):
		return nil
	}
}

// openExternal は表示中のページか、link が1以上ならその番号のリンクを、OS の既定のブラウザで開く。
func (a *App) openExternal(link int) {
	target, ok := a.outsideURL(link, i18n.T("KTB に組み込まれたページは、ほかのブラウザで開けません"),
		i18n.T("認証情報を含む可能性がある URL は、ほかのブラウザで開けません")) // コマンドの引数は、ほかのプロセスから見えることがある
	if !ok {
		return
	}
	if err := a.browser(target); err != nil {
		a.setError(i18n.T("ブラウザで開けません: %v", err))
		return
	}
	a.setStatus(i18n.T("ブラウザで開きました: %s", displayURL(target)))
}
