package core

import "github.com/mattn/go-runewidth"

// widthCond は文字幅の判定条件。描画位置を端末側と一致させるため、tcell と同じ go-runewidth を使う。
// East Asian Ambiguous の文字は環境変数によらず幅1とする。
var widthCond = func() *runewidth.Condition {
	c := runewidth.NewCondition()
	c.EastAsianWidth = false
	return c
}()

// RuneWidth は r の端末上の表示幅（0, 1, 2）を返す。制御文字・結合文字・ゼロ幅文字は 0。
func RuneWidth(r rune) int {
	return widthCond.RuneWidth(r)
}

// DisplayWidth は文字列 s の表示幅を返す。
func DisplayWidth(s string) int {
	w := 0
	for _, r := range s {
		w += RuneWidth(r)
	}
	return w
}
