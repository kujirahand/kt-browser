//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris || zos

package app

import (
	"os"
	"time"

	"github.com/gdamore/tcell/v2"
)

// probeTimeout は端末の応答を待つ時間。対応している端末はすぐに答えるが、SSH 越しでは往復に時間がかかる。
// 遅れて届いた応答は tcell がキー入力と解釈してしまうので、短くしすぎない。
const probeTimeout = time.Second

// probeGraphics は、画像を表示できるかを端末に問い合わせる。tcell が入力を読み始める前に呼ぶ。
func probeGraphics() graphics {
	// macOS のターミナルはどちらの方式にも対応せず、問い合わせの一部を文字として表示する
	if os.Getenv("TERM_PROGRAM") == "Apple_Terminal" || os.Getenv("TERM") == "dumb" {
		return graphics{}
	}
	tty, err := tcell.NewDevTty()
	if err != nil {
		return graphics{}
	}
	return probeTty(tty, probeTimeout)
}

func probeTty(tty tcell.Tty, timeout time.Duration) graphics {
	if err := tty.Start(); err != nil {
		return graphics{}
	}
	defer func() { _ = tty.Stop() }()
	if _, err := tty.Write([]byte(probeQuery)); err != nil {
		return graphics{}
	}
	done := make(chan []byte, 1)
	stop := make(chan struct{})
	go func() {
		var reply []byte
		buf := make([]byte, 256)
		for {
			n, err := tty.Read(buf)
			reply = append(reply, buf[:n]...)
			// 応答を装った大量の出力を読み続けないよう、長さにも上限を設ける
			if reDA1.Match(reply) || err != nil || len(reply) > 4096 {
				done <- reply
				return
			}
			select {
			case <-stop:
				done <- reply
				return
			default:
			}
		}
	}()
	select {
	case reply := <-done:
		return parseProbe(reply)
	case <-time.After(timeout):
		close(stop)
		_ = tty.Drain() // 待っている Read を起こす。終わるまで待たないと、tcell への入力を横取りする
		<-done
		return graphics{}
	}
}
