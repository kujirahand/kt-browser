//go:build darwin || linux

package app

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// 名前付きパイプを指定しても、書き手を待って止まらない。
func TestCookieFileFIFO(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fifo")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Skip(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		receive(t, newCookieJar(path), "https://a.test/", "a=1")
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("止まった")
	}
}
