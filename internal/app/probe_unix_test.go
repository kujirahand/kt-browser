//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris || zos

package app

import (
	"io"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

// fakeTty は決まった応答を小分けに返し、その後は Drain されるまで Read が止まる端末。
type fakeTty struct {
	replies chan string
	drained chan struct{}
	stopped bool
	wrote   string
}

func (f *fakeTty) Start() error                          { return nil }
func (f *fakeTty) Stop() error                           { f.stopped = true; return nil }
func (f *fakeTty) Drain() error                          { close(f.drained); return nil }
func (f *fakeTty) NotifyResize(func())                   {}
func (f *fakeTty) WindowSize() (tcell.WindowSize, error) { return tcell.WindowSize{}, nil }
func (f *fakeTty) Close() error                          { return nil }
func (f *fakeTty) Write(b []byte) (int, error)           { f.wrote += string(b); return len(b), nil }
func (f *fakeTty) Read(b []byte) (int, error) {
	select {
	case s := <-f.replies:
		return copy(b, s), nil
	case <-f.drained:
		return 0, io.EOF
	}
}

func TestProbeTty(t *testing.T) {
	f := &fakeTty{replies: make(chan string, 3), drained: make(chan struct{})}
	f.replies <- "\x1b[6;18;"
	f.replies <- "9t\x1b[?62;4"
	f.replies <- ";22c"
	if g := probeTty(f, 10*time.Second); g != (graphics{protocol: protocolSixel, cellW: 9, cellH: 18}) {
		t.Errorf("%+v", g)
	}
	if !f.stopped || f.wrote != probeQuery {
		t.Errorf("stopped = %v, wrote = %q", f.stopped, f.wrote)
	}
}

func TestProbeTtyTimeout(t *testing.T) {
	f := &fakeTty{replies: make(chan string), drained: make(chan struct{})}
	if g := probeTty(f, 10*time.Millisecond); g != (graphics{}) || !f.stopped {
		t.Errorf("%+v, stopped = %v", g, f.stopped)
	}
}
