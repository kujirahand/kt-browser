package core

import "unicode"

// MaxMatches は検索で見つける件数の上限。"a" のような語句で、件数がページの文字数に近づくのを防ぐ。
const MaxMatches = 10000

// Match は検索で見つかった範囲。桁は表示桁で、EndCol は含まない。折り返しをまたぐと EndLine は Line より後になる。
type Match struct {
	Line, Col       int
	EndLine, EndCol int
}

// findPos は検索する文字列の1文字が、画面のどこにあるかを表す。
type findPos struct {
	line, start, end int
}

// Find は lines から query を探し、重ならない範囲を先頭から順に返す。大文字と小文字は区別しない。
// MaxMatches を超える分は返さず、more を true にする。
//
// 日本語は語の途中でも折り返すので、折り返した行はつなげて探す。リンクや欄の番号は、"read the 01docs" を
// "the docs" で見つけられるよう飛ばす。
func Find(lines []Line, query string) (matches []Match, more bool) {
	q := []rune(query)
	for i, r := range q {
		q[i] = unicode.ToLower(r)
	}
	if len(q) == 0 {
		return nil, false
	}
	// KMP 法。"aaaa…" のような本文と語句でも、本文の長さに比例する時間で終わる
	fail := make([]int, len(q))
	for i, k := 1, 0; i < len(q); i++ {
		for k > 0 && q[i] != q[k] {
			k = fail[k-1]
		}
		if q[i] == q[k] {
			k++
		}
		fail[i] = k
	}

	recent := make([]findPos, len(q)) // 直近の len(q) 文字の位置
	n, k := 0, 0
	// feed は1文字を調べる。件数の上限を超えたら false を返す。
	feed := func(r rune, p findPos) bool {
		recent[n%len(q)] = p
		n++
		r = unicode.ToLower(r)
		for k > 0 && r != q[k] {
			k = fail[k-1]
		}
		if r == q[k] {
			k++
		}
		if k < len(q) {
			return true
		}
		k = 0
		if len(matches) == MaxMatches {
			more = true
			return false
		}
		first := recent[n%len(q)]
		matches = append(matches, Match{Line: first.line, Col: first.start, EndLine: p.line, EndCol: p.end})
		return true
	}

	end := 0 // 前の行の末尾の桁
	for i, line := range lines {
		if !line.Wrapped {
			k = 0
		} else if line.WrapSpace && !feed(' ', findPos{i - 1, end, end}) {
			return matches, more
		}
		col, link, field, image := 0, 0, 0, 0
		for _, r := range line.Text {
			w := RuneWidth(r)
			start := col
			col += w
			// 番号の直前の文字に付いた結合文字は、幅がないので番号と同じ桁になる。番号とみなして飛ばさない
			label := w > 0 && (inLabel(line.Links, &link, start) || inLabel(line.Fields, &field, start) || inLabel(line.Images, &image, start))
			if label || line.Wrapped && start < line.Indent {
				continue
			}
			if !feed(r, findPos{i, start, col}) {
				return matches, more
			}
		}
		end = col
	}
	return matches, more
}

// inLabel は、桁 col がリンクや欄の番号の部分かどうかを返す。i は次に調べる範囲で、col を増やしながら呼ぶ。
func inLabel(spans []LinkSpan, i *int, col int) bool {
	for *i < len(spans) && col >= spans[*i].End {
		*i++
	}
	return *i < len(spans) && col >= spans[*i].Start && col < spans[*i].Start+spans[*i].Label
}
