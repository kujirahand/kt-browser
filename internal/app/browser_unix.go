//go:build !windows

package app

import "syscall"

// detachedAttr は、端末を閉じたときの SIGHUP が届かないよう、別のセッションで起動する設定を返す。
func detachedAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }
