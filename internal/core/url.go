// Package core は KTB のUIに依存しない中核処理（URL正規化・HTML描画・履歴など）を提供する。
package core

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

// SearchURLPrefix は URL でない入力を検索するときの DuckDuckGo Lite の URL。
const SearchURLPrefix = "https://lite.duckduckgo.com/lite/?q="

// SearchURL はクエリを DuckDuckGo Lite の検索URLに変換する。
func SearchURL(query string) string {
	return SearchURLPrefix + url.QueryEscape(query)
}

// NormalizeInput はアドレス欄への入力を開くべきURLに変換する。
// URLらしい入力は正規化し（スキーム省略時は https:// を補完、相対URLは base で解決）、
// それ以外（空白を含む、ホストにドットがない等）は検索URLにする。空入力は空文字列を返す。
func NormalizeInput(input string, base *url.URL) (string, error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return "", nil
	}
	authority := s
	if i := strings.IndexAny(authority, "/?#"); i >= 0 {
		authority = authority[:i]
	}
	hasSchemeSeparator := strings.Contains(s, "://")
	if !hasSchemeSeparator && strings.ContainsFunc(s, unicode.IsSpace) {
		return SearchURL(s), nil
	}
	at := strings.LastIndexByte(authority, '@')
	hasPassword := at >= 0 && strings.Contains(authority[:at], ":")
	if !hasSchemeSeparator && !strings.HasPrefix(s, "//") && at >= 0 && !hasPassword {
		return SearchURL(s), nil
	}
	explicit := hasSchemeSeparator || strings.HasPrefix(s, "//") || hasPassword
	if explicit {
		raw := s
		if strings.HasPrefix(s, "//") {
			scheme := "https"
			if base != nil && base.Scheme != "" {
				scheme = base.Scheme
			}
			raw = scheme + ":" + s
		} else if !hasSchemeSeparator {
			raw = "https://" + s
		}
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || !validPort(u.Port()) || strings.ContainsFunc(s, unicode.IsSpace) {
			return "", errors.New("無効なURLです")
		}
		return normalizeURL(u), nil
	}
	if base != nil && isRelativeRef(s) {
		if ref, err := url.Parse(s); err == nil {
			return normalizeURL(base.ResolveReference(ref)), nil
		}
	}
	if looksLikeHost(hostPart(s)) {
		if u, err := url.Parse("https://" + s); err == nil && u.Host != "" {
			return normalizeURL(u), nil
		}
	}
	return SearchURL(s), nil
}

// IsNavigableScheme はブラウザで辿れるスキーム（http/https）なら true を返す。
func IsNavigableScheme(scheme string) bool {
	return strings.EqualFold(scheme, "http") || strings.EqualFold(scheme, "https")
}

func normalizeURL(u *url.URL) string {
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	return u.String()
}

func isRelativeRef(s string) bool {
	for _, p := range []string{"/", "./", "../", "?", "#"} {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// hostPart は "user@host:port/path?query" からホスト（ポート付き）部分を取り出す。
func hostPart(s string) string {
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if i := strings.LastIndex(s, "@"); i >= 0 {
		s = s[i+1:]
	}
	return s
}

func looksLikeHost(h string) bool {
	if h == "" {
		return false
	}
	if strings.HasPrefix(h, "[") {
		end := strings.Index(h, "]")
		if end < 0 {
			return false
		}
		rest := h[end+1:]
		return net.ParseIP(h[1:end]) != nil && (rest == "" || isPort(rest))
	}
	if i := strings.LastIndex(h, ":"); i >= 0 {
		if !isPort(h[i:]) {
			return false
		}
		h = h[:i]
	}
	if strings.EqualFold(h, "localhost") || net.ParseIP(h) != nil {
		return true
	}
	// 末尾ドット1つは完全修飾ドメイン名（example.com.）として許す
	labels := strings.Split(strings.TrimSuffix(h, "."), ".")
	if len(labels) < 2 {
		return false
	}
	for _, l := range labels {
		if l == "" {
			return false
		}
		for _, r := range l {
			if r != '-' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				return false
			}
		}
	}
	// "3.14" のような数値は検索語として扱う
	return strings.ContainsFunc(labels[len(labels)-1], unicode.IsLetter)
}

// isPort は ":8080" のような形式で、ポート番号が 1〜65535 なら true を返す。
func isPort(s string) bool {
	if len(s) < 2 || s[0] != ':' {
		return false
	}
	return validPort(s[1:])
}

// validPort はポート番号の文字列が空（省略）か 1〜65535 の数字なら true を返す。
func validPort(p string) bool {
	if p == "" {
		return true
	}
	for _, c := range p {
		if c < '0' || c > '9' {
			return false
		}
	}
	n, err := strconv.Atoi(p)
	return err == nil && n >= 1 && n <= 65535
}
