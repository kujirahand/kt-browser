package app

import "syscall"

// detachedAttr は、KTB の端末への Ctrl+C などが届かないようにする設定を返す。
func detachedAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}
