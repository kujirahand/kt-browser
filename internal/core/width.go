package core

import "github.com/mattn/go-runewidth"

// RuneWidth は r の端末上の表示幅（0, 1, 2）を返す。制御文字・結合文字・ゼロ幅文字は 0。
// 描画位置を端末側と一致させるため、判定は go-runewidth の既定の条件（DefaultCondition）に委ねる。
// tcell v2.8.1 も同じ runewidth.RuneWidth でセル幅を決めるので、East Asian Ambiguous の文字の幅を
// 環境変数 RUNEWIDTH_EASTASIAN などで切り替えた場合も含めて、tcell の表示と一致する。
func RuneWidth(r rune) int {
	return runewidth.RuneWidth(r)
}

// DisplayWidth は文字列 s の表示幅を返す。
func DisplayWidth(s string) int {
	w := 0
	for _, r := range s {
		w += RuneWidth(r)
	}
	return w
}
