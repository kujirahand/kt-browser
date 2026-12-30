package core

import "unicode"

// wideTable は端末上で幅2として表示する主な East Asian Wide / Fullwidth の範囲。
var wideTable = &unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0x1100, Hi: 0x115f, Stride: 1}, // ハングル字母
		{Lo: 0x2e80, Hi: 0x303e, Stride: 1}, // CJK部首・記号、全角空白
		{Lo: 0x3041, Hi: 0x33ff, Stride: 1}, // ひらがな・カタカナ・CJK互換
		{Lo: 0x3400, Hi: 0x4dbf, Stride: 1}, // CJK拡張A
		{Lo: 0x4e00, Hi: 0x9fff, Stride: 1}, // CJK統合漢字
		{Lo: 0xa000, Hi: 0xa4cf, Stride: 1}, // イ文字
		{Lo: 0xac00, Hi: 0xd7a3, Stride: 1}, // ハングル音節
		{Lo: 0xf900, Hi: 0xfaff, Stride: 1}, // CJK互換漢字
		{Lo: 0xfe30, Hi: 0xfe4f, Stride: 1}, // CJK互換形
		{Lo: 0xff00, Hi: 0xff60, Stride: 1}, // 全角英数・記号
		{Lo: 0xffe0, Hi: 0xffe6, Stride: 1}, // 全角記号
	},
	R32: []unicode.Range32{
		{Lo: 0x1f300, Hi: 0x1f64f, Stride: 1}, // 絵文字
		{Lo: 0x1f900, Hi: 0x1f9ff, Stride: 1}, // 補助絵文字
		{Lo: 0x20000, Hi: 0x2fffd, Stride: 1}, // CJK拡張B以降
		{Lo: 0x30000, Hi: 0x3fffd, Stride: 1},
	},
}

// RuneWidth は r の端末上の表示幅（0, 1, 2）を返す簡易実装。
func RuneWidth(r rune) int {
	switch {
	case r < 0x20 || (r >= 0x7f && r < 0xa0):
		return 0
	case unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf):
		return 0
	case unicode.Is(wideTable, r):
		return 2
	}
	return 1
}

// DisplayWidth は文字列 s の表示幅を返す。
func DisplayWidth(s string) int {
	w := 0
	for _, r := range s {
		w += RuneWidth(r)
	}
	return w
}
