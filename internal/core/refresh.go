package core

import (
	"strconv"
	"strings"
)

// ParseMetaRefresh は <meta http-equiv="refresh" content="..."> の content を解析する。
// "5; url=https://..." や "0;URL='...'" のような形式に対応し、URL がなければ target は空。
// 先頭に秒数がない、または秒数の直後に区切りがない場合は ok が false。
func ParseMetaRefresh(content string) (delaySec float64, target string, ok bool) {
	s := strings.TrimSpace(content)
	end := 0
	for end < len(s) && (s[end] == '.' || (s[end] >= '0' && s[end] <= '9')) {
		end++
	}
	if end == 0 {
		return 0, "", false
	}
	delay, err := strconv.ParseFloat(s[:end], 64)
	if err != nil {
		return 0, "", false
	}
	rest := s[end:]
	if rest != "" && rest[0] != ';' && rest[0] != ',' && !isASCIISpace(rest[0]) {
		return 0, "", false
	}
	rest = strings.TrimLeft(rest, " \t\n\r\f")
	if rest != "" && (rest[0] == ';' || rest[0] == ',') {
		rest = rest[1:]
	}
	rest = strings.TrimSpace(rest)

	if len(rest) >= 3 && strings.EqualFold(rest[:3], "url") {
		after := strings.TrimLeft(rest[3:], " \t\n\r\f")
		if strings.HasPrefix(after, "=") {
			rest = strings.TrimSpace(after[1:])
		}
	}
	if rest != "" && (rest[0] == '\'' || rest[0] == '"') {
		q := rest[0]
		rest = rest[1:]
		if i := strings.IndexByte(rest, q); i >= 0 {
			rest = rest[:i]
		}
		rest = strings.TrimSpace(rest)
	}
	return delay, rest, true
}

func isASCIISpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}
