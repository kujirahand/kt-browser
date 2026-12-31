//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package app

import (
	"errors"
	"os"
	"syscall"
	"time"
)

// lockFile は他の ktb と保存が重ならないよう path をロックし、解放する関数を返す。
// 画面が止まり続けないよう、1秒待っても取れなければあきらめる。
func lockFile(path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for range 50 {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() { _ = f.Close() }, nil // 閉じるとロックも解放される
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = f.Close()
	return nil, err
}
