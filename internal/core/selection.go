package core

import (
	"math"
	"strings"
	"unicode"
)

// LineEnd は、行の末尾までを選ぶときの TextPos.Col。
const LineEnd = math.MaxInt

// TextPos は本文の中の文字の位置。Col は文字の左端の表示桁。
type TextPos struct {
	Line, Col int
}

// Before は p が q より前にあるかどうかを返す。
func (p TextPos) Before(q TextPos) bool {
	return p.Line < q.Line || p.Line == q.Line && p.Col < q.Col
}

// CellAt は、行 text の桁 col にある文字の左端の桁と幅を返す。行の右端より後なら最後の文字、空行なら 0, 0 を返す。
func CellAt(text string, col int) (start, width int) {
	end := 0
	for _, r := range text {
		w := RuneWidth(r)
		if w == 0 {
			continue
		}
		if end > col {
			break
		}
		start, width = end, w
		end += w
	}
	return start, width
}

// SelectedText は from の文字から to の文字まで（to を含む）を、貼り付けて使いやすい文字列にして返す。
//
//   - 画面の幅で折り返しただけの行は、改行を入れずにつなげる
//   - リンク・欄・画像の番号は、KTB が付けたものなので除く
//   - 制御文字は除く。端末などに貼り付けたとき、ページに仕込まれた命令が動かないようにするため
func SelectedText(lines []Line, from, to TextPos) string {
	var b strings.Builder
	for i := max(from.Line, 0); i <= to.Line && i < len(lines); i++ {
		line := lines[i]
		if i > from.Line {
			switch {
			case !line.Wrapped:
				b.WriteByte('\n')
			case line.WrapSpace:
				b.WriteByte(' ')
			}
		}
		col, link, field, image := 0, 0, 0, 0
		inside := false // 直前の幅のある文字を選んでいるか。結合文字はそれに従う
		for _, r := range line.Text {
			w := RuneWidth(r)
			if w > 0 {
				start := col
				col += w
				inside = !(i == from.Line && start < from.Col || i == to.Line && start > to.Col || line.Wrapped && start < line.Indent)
				if inLabel(line.Links, &link, start) || inLabel(line.Fields, &field, start) || inLabel(line.Images, &image, start) {
					inside = false
				}
			}
			if inside && !unicode.IsControl(r) {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}
