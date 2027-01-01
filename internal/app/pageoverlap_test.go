package app

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestPageOverlap(t *testing.T) {
	down := map[string]func(*App){
		"Space": func(a *App) { pressRune(a, ' ') }, "l": func(a *App) { pressRune(a, 'l') }, "PageDown": func(a *App) { pressKey(a, tcell.KeyPgDn) }}
	up := map[string]func(*App){
		"h": func(a *App) { pressRune(a, 'h') }, "PageUp": func(a *App) { pressKey(a, tcell.KeyPgUp) }}
	for _, c := range []struct{ height, overlap, step int }{
		{12, 1, 9}, {12, 0, 10}, {12, 3, 7},
		{12, 9, 1}, {12, 10, 1}, {12, 100, 1}, // 残す行が画面の高さ以上でも、1行は進む
		{4, 1, 1}, {3, 1, 1}, {4, 3, 1}, // 低い画面
	} {
		a, _ := newFindApp(t, 40, c.height, numbered(100, 2))
		a.pageOverlap = c.overlap
		for name, press := range down {
			a.scroll = 50
			if press(a); a.scroll != 50+c.step {
				t.Errorf("%+v %s: %d 行動いた（本文 %d 行）", c, name, a.scroll-50, a.bodyHeight())
			}
		}
		for name, press := range up {
			a.scroll = 50
			if press(a); a.scroll != 50-c.step {
				t.Errorf("%+v %s: %d 行動いた（本文 %d 行）", c, name, 50-a.scroll, a.bodyHeight())
			}
		}
	}
}

// カーソルモードでも、画面の端から送ると前の画面の行が残る。
func TestPageOverlapInCursorMode(t *testing.T) {
	a, _ := newFindApp(t, 40, 12, numbered(100, 2))
	a.pageOverlap = 2
	a.scroll = 20
	pressRune(a, 'v')
	pressRune(a, 'v')
	a.sel.cursor.Line = 20 + a.bodyHeight() - 1
	if pressRune(a, ' '); a.scroll != 20+a.bodyHeight()-2 {
		t.Errorf("scroll = %d", a.scroll)
	}
}

func TestLoadPageOverlap(t *testing.T) {
	a, _ := newTestApp(t, 40, 12)
	if a.pageOverlap != 1 {
		t.Errorf("既定 = %d", a.pageOverlap)
	}
	a.bookmarks.path = filepath.Join(t.TempDir(), "config.toml")
	for _, c := range []struct{ value, want string }{{"3", "3"}, {"bad", "3"}, {"0", "0"}} { // 誤りなら変えない
		writeFile(t, a.bookmarks.path, "[ui]\npage_overlap = "+c.value+"\n")
		if a.loadPageOverlap(); fmt.Sprint(a.pageOverlap) != c.want {
			t.Errorf("%s: %d", c.value, a.pageOverlap)
		}
	}
}
