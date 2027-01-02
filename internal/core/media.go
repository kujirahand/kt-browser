package core

import (
	"strconv"
	"strings"
)

// CSS の "@media" を調べるときの画面の大きさ。端末の幅に合わせると、広げただけで画像が入れ替わり、取得し直すことに
// なるので、PC のブラウザーでよくある大きさに決めておく。
const (
	viewportWidth  = 1280
	viewportHeight = 800
)

// mediaResult は条件を調べた結果。分からない条件は、"not" で裏返しても成り立ったことにしない。
type mediaResult int

const (
	mediaNo mediaResult = iota
	mediaUnknown
	mediaYes
)

func mediaBool(ok bool) mediaResult {
	if ok {
		return mediaYes
	}
	return mediaNo
}

// matchMedia は、"screen and (min-width: 600px), print" のような条件が、PC の画面で成り立つなら true を返す。
func matchMedia(query string) bool {
	if strings.TrimSpace(query) == "" {
		return true
	}
	query = strings.ToLower(query)
	for i := 0; i < len(query); i++ {
		start := i
		i = cssEnd(query, i, ",")
		if evalMedia(query[start:i], 0) == mediaYes {
			return true
		}
	}
	return false
}

// evalMedia は、"," を含まない1つの条件を調べる。
func evalMedia(s string, depth int) mediaResult {
	if depth > maxCSSNest {
		return mediaUnknown
	}
	result, negate, or, terms, joined := mediaYes, false, false, 0, true
	for s = strings.TrimSpace(s); s != ""; s = strings.TrimSpace(s) {
		var term mediaResult
		if s[0] == '(' {
			end := cssEnd(s[1:], 0, ")") + 1
			term = evalFeature(strings.TrimSpace(s[1:end]), depth)
			s = s[min(end+1, len(s)):]
		} else {
			n := 0
			for n < len(s) && isCSSNameByte(s[n]) {
				n++
			}
			if n == 0 {
				return mediaUnknown
			}
			word := s[:n]
			s = s[n:]
			switch word {
			case "not", "only":
				if terms > 0 || negate {
					return mediaUnknown
				}
				negate = word == "not"
				continue
			case "and", "or":
				if joined || terms > 1 && or != (word == "or") { // 混ぜて書くことはできない
					return mediaUnknown
				}
				or, joined = word == "or", true
				continue
			case "all", "screen":
				term = mediaYes
			default: // print など
				term = mediaNo
			}
		}
		if !joined {
			return mediaUnknown
		}
		joined = false
		if terms++; or {
			result = max(result, term)
		} else {
			result = min(result, term)
		}
	}
	if terms == 0 || joined {
		return mediaUnknown
	}
	if negate {
		return mediaYes - result
	}
	return result
}

// evalFeature は括弧の中を調べる。"min-width: 600px"・"400px <= width < 900px" と、入れ子の条件に対応する。
func evalFeature(s string, depth int) mediaResult {
	if rest, not := strings.CutPrefix(s, "not"); strings.HasPrefix(s, "(") || not && rest != "" && !isCSSNameByte(rest[0]) {
		return evalMedia(s, depth+1)
	}
	if name, value, ok := strings.Cut(s, ":"); ok {
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if bound, ok := strings.CutPrefix(name, "min-"); ok {
			return compareMedia(bound, ">=", value)
		}
		if bound, ok := strings.CutPrefix(name, "max-"); ok {
			return compareMedia(bound, "<=", value)
		}
		switch name {
		case "orientation":
			return mediaBool(value == "landscape")
		case "prefers-color-scheme":
			return mediaBool(value == "light")
		case "prefers-reduced-motion":
			return mediaBool(value == "no-preference")
		case "hover", "any-hover":
			return mediaBool(value == "hover")
		case "pointer", "any-pointer":
			return mediaBool(value == "fine")
		}
		return compareMedia(name, "=", value)
	}
	left, op, rest := cutCompare(s)
	if op == "" {
		return mediaUnknown
	}
	middle, op2, right := cutCompare(rest)
	if op2 != "" {
		return min(compareMedia(left, op, middle), compareMedia(middle, op2, right))
	}
	return compareMedia(left, op, middle)
}

// cutCompare は s を最初の比較の記号で分ける。記号がなければ op は空。
func cutCompare(s string) (left, op, right string) {
	i := strings.IndexAny(s, "<>=")
	if i < 0 {
		return strings.TrimSpace(s), "", ""
	}
	n := 1
	if s[i] != '=' && i+1 < len(s) && s[i+1] == '=' {
		n = 2
	}
	return strings.TrimSpace(s[:i]), s[i : i+n], strings.TrimSpace(s[i+n:])
}

func compareMedia(left, op, right string) mediaResult {
	a, ok := mediaLength(left)
	b, ok2 := mediaLength(right)
	if !ok || !ok2 {
		return mediaUnknown
	}
	switch op {
	case "<":
		return mediaBool(a < b)
	case "<=":
		return mediaBool(a <= b)
	case ">":
		return mediaBool(a > b)
	case ">=":
		return mediaBool(a >= b)
	}
	return mediaBool(a == b)
}

// mediaLength は "width" や "48em" をピクセル数にする。
func mediaLength(s string) (float64, bool) {
	switch s {
	case "width", "device-width":
		return viewportWidth, true
	case "height", "device-height":
		return viewportHeight, true
	}
	scale := 1.0
	if n, ok := strings.CutSuffix(s, "px"); ok {
		s = n
	} else if n, ok := strings.CutSuffix(s, "em"); ok {
		s, scale = strings.TrimSuffix(n, "r"), 16
	} else if s != "0" {
		return 0, false
	}
	// ParseFloat は "nan" や "inf" も読むが、CSS の数ではない
	if strings.Trim(s, "0123456789.+-e") != "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	return v * scale, err == nil
}
