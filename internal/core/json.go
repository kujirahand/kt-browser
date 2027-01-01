package core

import (
	"bytes"
	"encoding/json"
	"strconv"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

const jsonIndent = "  "

// FormatJSON は JSON を字下げして読みやすくする。キーの順序、重複したキー、数値の書き方（1.0 や 1e400）は変えない。
// "\u65e5" のようなエスケープは、表示できる文字なら "日" に直す。JSON として正しくなければ false を返す。
//
// json.Indent を使わないのは、"[[[…" のように深い入れ子に要素が並ぶと、字下げの空白だけで入力の数千倍になるため。
// 字下げの空白が MaxCells を超えたところで打ち切る。画面に出す範囲もそこまでに終わる。
func FormatJSON(src []byte) ([]byte, bool) {
	src = bytes.TrimPrefix(src, []byte("\ufeff"))
	if !json.Valid(src) { // 入れ子が深すぎるもの（10,000段超）も false になる
		return nil, false
	}
	out := make([]byte, 0, len(src)+len(src)/2)
	depth, spaces := 0, 0
	newline := func() {
		out = append(out, '\n')
		for range depth {
			out = append(out, jsonIndent...)
		}
		spaces += depth * len(jsonIndent)
	}
	for i := 0; i < len(src) && spaces <= MaxCells; i++ {
		switch c := src[i]; c {
		case ' ', '\t', '\r', '\n':
		case '"':
			var end int
			out, end = appendJSONString(out, src, i)
			i = end - 1
		case '{', '[':
			out = append(out, c)
			next := i + 1
			for next < len(src) && bytes.IndexByte([]byte(" \t\r\n"), src[next]) >= 0 {
				next++
			}
			if src[next] == c+2 { // '{' と '}'、'[' と ']' は、どちらも文字コードが2つ違い。空なら1行で書く
				out = append(out, src[next])
				i = next
				continue
			}
			depth++
			newline()
		case '}', ']':
			depth--
			newline()
			out = append(out, c)
		case ',':
			out = append(out, c)
			newline()
		case ':':
			out = append(out, ':', ' ')
		default:
			out = append(out, c)
		}
	}
	return out, true
}

// appendJSONString は src[start] の '"' から始まる文字列を out に加え、文字列の次の位置とともに返す。
// 直すのは ASCII の外の表示できる文字だけなので、結果も同じ内容の正しい JSON になる。
func appendJSONString(out, src []byte, start int) ([]byte, int) {
	out = append(out, '"')
	for i := start + 1; i < len(src); {
		switch {
		case src[i] == '"':
			return append(out, '"'), i + 1
		case src[i] != '\\':
			out = append(out, src[i])
			i++
		case src[i+1] != 'u':
			out = append(out, src[i], src[i+1]) // "\\u65e5" の "\\" を読み飛ばし、続く u を誤って直さない
			i += 2
		default:
			size := 6
			r := jsonEscape(src[i:])
			if utf16.IsSurrogate(r) && bytes.HasPrefix(src[i+6:], []byte(`\u`)) {
				if pair := utf16.DecodeRune(r, jsonEscape(src[i+6:])); pair != utf8.RuneError {
					r, size = pair, 12
				}
			}
			if r >= utf8.RuneSelf && r != utf8.RuneError && unicode.IsPrint(r) {
				out = utf8.AppendRune(out, r)
			} else {
				out = append(out, src[i:i+size]...)
			}
			i += size
		}
	}
	return out, len(src)
}

// jsonEscape は s の先頭の "\uXXXX" の値を返す。
func jsonEscape(s []byte) rune {
	v, _ := strconv.ParseUint(string(s[2:6]), 16, 32)
	return rune(v)
}
