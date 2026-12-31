package app

import (
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// lockFile は他の ktb と保存が重ならないよう path をロックし、解放する関数を返す。
// 画面が止まり続けないよう、1秒待っても取れなければあきらめる。
func lockFile(path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	const flags = windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY
	for range 50 {
		if err = windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, new(windows.Overlapped)); err == nil {
			return func() { _ = f.Close() }, nil // 閉じるとロックも解放される
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = f.Close()
	return nil, err
}
