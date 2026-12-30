// Package core は KTB のUIに依存しない中核処理（URL正規化・HTML描画・履歴など）を提供する。
package core

import (
	"errors"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// SearchURLPrefix は URL でない入力を検索するときの DuckDuckGo Lite の URL。
const SearchURLPrefix = "https://lite.duckduckgo.com/lite/?q="

// SearchURL はクエリを DuckDuckGo Lite の検索URLに変換する。
func SearchURL(query string) string {
	return SearchURLPrefix + url.QueryEscape(query)
}

var explicitScheme = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*://`)
var schemePrefix = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*$`)

// NormalizeInput はアドレス欄への入力を開くべきURLに変換する。
// URLらしい入力は正規化し（スキーム省略時は https:// を補完、相対URLは base で解決）、
// それ以外（空白を含む、ホストにドットがない等）は検索URLにする。空入力は空文字列を返す。
func NormalizeInput(input string, base *url.URL) (string, error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return "", nil
	}
	invalid := func() (string, error) { return "", errors.New("無効なURLです") }
	search := func() (string, error) {
		if looksLikeCredentials(s) {
			return invalid()
		}
		return SearchURL(s), nil
	}
	parseURL := func(raw string) (string, error) {
		u, err := url.Parse(raw)
		if err != nil || ValidateURL(u) != nil || strings.ContainsFunc(s, unicode.IsSpace) {
			return invalid()
		}
		return normalizeURL(u), nil
	}
	if strings.HasPrefix(s, "//") {
		scheme := "https"
		if base != nil && base.Scheme != "" {
			scheme = base.Scheme
		}
		return parseURL(scheme + ":" + s)
	}
	if isRelativeRef(s) {
		if base != nil {
			if strings.ContainsFunc(s, unicode.IsSpace) && looksLikeCredentials(s) {
				return invalid()
			}
			if ref, err := url.Parse(s); err == nil {
				resolved := normalizeURL(base.ResolveReference(ref))
				u, err := url.Parse(resolved)
				if err != nil || ValidateURL(u) != nil {
					return invalid()
				}
				return resolved, nil
			}
		}
		return search()
	}
	if explicitScheme.MatchString(s) {
		i := strings.IndexByte(s, ':')
		if !IsNavigableScheme(s[:i]) {
			return "", errors.New("対応していないスキームです")
		}
		return parseURL(s)
	}
	if candidate, ok := userinfoHost(s); ok {
		u, err := url.Parse("https://" + s)
		if err != nil || ValidateURL(u) != nil || strings.ContainsFunc(s, unicode.IsSpace) || !equalRawHost(rawURLHost(u), candidate) {
			return invalid()
		}
		return normalizeURL(u), nil
	}
	i := strings.IndexByte(s, ':')
	unknownScheme := false
	if i >= 0 && !strings.Contains(s[:i], ".") && schemePrefix.MatchString(s[:i]) {
		scheme := strings.ToLower(s[:i])
		if knownUnsupportedScheme(scheme) {
			return "", errors.New("対応していないスキームです")
		}
		if IsNavigableScheme(scheme) {
			return invalid()
		}
		port := s[i+1:]
		if end := strings.IndexAny(port, "/?#"); end >= 0 {
			port = port[:end]
		}
		unknownScheme = port == "" || strings.Trim(port, "0123456789") != ""
	}
	if strings.ContainsFunc(s, unicode.IsSpace) {
		return search()
	}
	if unknownScheme {
		return "", errors.New("対応していないスキームです")
	}
	authority := hostAuthority(s)
	if strings.Contains(authority, "@") {
		return search()
	}
	host := authority
	port := ""
	hasPort := false
	if strings.HasPrefix(host, "[") {
		if end := strings.IndexByte(host, ']'); end >= 0 && len(host) > end+1 {
			hasPort = true
			port = strings.TrimPrefix(host[end+1:], ":")
			if host[end+1] != ':' {
				return invalid()
			}
			host = host[:end+1]
		}
	} else if pos := strings.LastIndexByte(host, ':'); pos >= 0 {
		hasPort = true
		port = host[pos+1:]
		host = host[:pos]
	}
	if hasPort && (port == "" || !validPort(port)) {
		return invalid()
	}
	if looksLikeHost(authority) || (hasPort && host != "") {
		return parseURL("https://" + s)
	}
	return search()
}

// IsNavigableScheme はブラウザで辿れるスキーム（http/https）なら true を返す。
func IsNavigableScheme(scheme string) bool {
	return strings.EqualFold(scheme, "http") || strings.EqualFold(scheme, "https")
}

func normalizeURL(u *url.URL) string {
	u.Scheme = strings.ToLower(u.Scheme)
	if i := strings.IndexByte(u.Host, '%'); i >= 0 {
		u.Host = strings.ToLower(u.Host[:i]) + u.Host[i:]
	} else {
		u.Host = strings.ToLower(u.Host)
	}
	var query strings.Builder
	for _, r := range u.RawQuery {
		if r == ' ' {
			query.WriteByte('+')
		} else if unicode.IsSpace(r) {
			query.WriteString(url.QueryEscape(string(r)))
		} else {
			query.WriteRune(r)
		}
	}
	u.RawQuery = query.String()
	return u.String()
}

// ValidateURL はページ遷移可能な URL かを検査する。
func ValidateURL(u *url.URL) error {
	if u == nil || !IsNavigableScheme(u.Scheme) || u.Hostname() == "" || strings.HasSuffix(u.Host, ":") || !validPort(u.Port()) || strings.ContainsFunc(u.String(), func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return errors.New("無効なURLです")
	}
	return nil
}

func rawURLHost(u *url.URL) string {
	s := u.String()
	s = strings.TrimPrefix(s, u.Scheme+"://")
	host := hostPart(s)
	if strings.HasPrefix(host, "[") {
		if end := strings.IndexByte(host, ']'); end >= 0 {
			return host[1:end]
		}
	}
	if i := strings.LastIndexByte(host, ':'); i >= 0 {
		host = host[:i]
	}
	return host
}

func equalRawHost(a, b string) bool {
	aAddr, aZone, aHas := strings.Cut(a, "%")
	bAddr, bZone, bHas := strings.Cut(b, "%")
	return aHas == bHas && strings.EqualFold(aAddr, bAddr) && aZone == bZone
}

// fullwidthCredentialMarks は判定時だけ全角の "：" "＠" を半角と同一視する。
var fullwidthCredentialMarks = strings.NewReplacer("：", ":", "＠", "@")

// timeToken は "10:30" "10:30:00" "10:30am" "14:00-15:00" のような時刻（範囲）のトークン。
var timeToken = regexp.MustCompile(`(?i)^(?:[01]?\d|2[0-4]):[0-5]\d(?::[0-5]\d)?(?:am|pm)?(?:[-~\x{301C}\x{FF5E}](?:[01]?\d|2[0-4]):[0-5]\d(?::[0-5]\d)?(?:am|pm)?)?$`)

// spaceAfterFullwidthLabels は "宛先：alice@example.com" のように既知のラベル語・日本語ラベルの
// 直後にある全角コロンを "宛先: " と同じに扱えるよう、半角コロンと空白に置き換える。
// "user：pass@example.com" のような認証情報らしい入力は変えない。
func spaceAfterFullwidthLabels(s string) string {
	if !strings.Contains(s, "：") {
		return s
	}
	var b strings.Builder
	tokenStart := 0
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case unicode.IsSpace(r):
			tokenStart = i + size
		case r == '：' && i > tokenStart && isPlainLabel(s[tokenStart:i]):
			b.WriteString(": ")
			i += size
			tokenStart = i
			continue
		}
		b.WriteString(s[i : i+size])
		i += size
	}
	return b.String()
}

func looksLikeCredentials(s string) bool {
	s = fullwidthCredentialMarks.Replace(spaceAfterFullwidthLabels(s))
	emailAt := make(map[int]bool)
	if strings.ContainsFunc(s, unicode.IsSpace) {
		start := 0
		previous := ""
		attachedColon := false
		colonBeforeEmail := false
		colonHasLabel := false
		for start < len(s) {
			end := start
			for end < len(s) {
				r, size := utf8.DecodeRuneInString(s[end:])
				if unicode.IsSpace(r) {
					break
				}
				end += size
			}
			token := s[start:end]
			// ラベルのコロンの後ろなら連絡語がなくてもメールアドレスとみなす。
			if at := strings.IndexByte(token, '@'); at > 0 && !strings.ContainsAny(token[:at], ":/") && strings.Contains(token[at+1:], ".") && !attachedColon && (colonBeforeEmail && colonHasLabel || !colonBeforeEmail && isContactWord(previous)) {
				emailAt[start+at] = true
			}
			// 時刻のコロンは認証情報の区切りとして扱わない。
			if !timeToken.MatchString(token) {
				// "/" の後や、メールアドレス・メンションの "@" の後のコロンは対象外。
				// それ以外の "@" の後（"alice@corp.com:pw" のユーザー名）は対象に含める。
				blocked, hasAt := false, false
				for i, r := range token {
					if r == '/' || (r == '@' && (i == 0 || emailAt[start+i])) {
						blocked = true
					} else if r == '@' {
						hasAt = true
					}
					if r != ':' {
						continue
					}
					if start+i+1 < len(s) {
						next, _ := utf8.DecodeRuneInString(s[start+i+1:])
						if !unicode.IsSpace(next) {
							attachedColon = true
						}
					}
					if !blocked {
						if !colonBeforeEmail {
							colonHasLabel = true
						}
						colonBeforeEmail = true
						colonHasLabel = colonHasLabel && !hasAt && i > 0 && isLabel(token[:i])
					}
				}
			}
			if token != "" {
				previous = token
			}
			if end == len(s) {
				break
			}
			_, size := utf8.DecodeRuneInString(s[end:])
			start = end + size
		}
	}
	colon := strings.IndexByte(s, ':')
	secondColon := -1
	if colon >= 0 {
		if offset := strings.IndexByte(s[colon+1:], ':'); offset >= 0 {
			secondColon = colon + 1 + offset
		}
	}
	prefixOK := false
	lastContent := -1
	for i, r := range s {
		if r != '/' && r != '?' && r != '#' && !unicode.IsSpace(r) {
			lastContent = i
		}
	}
	// Track the end and punctuation of each host candidate in one reverse pass.
	nextEnd, nextSpecial := len(s), len(s)
	hostMatch := make([]bool, len(s))
	nextAt := make([]int, len(s))
	lastHostAt := -1
	nearestAt := len(s)
	for i := len(s) - 1; i >= 0; i-- {
		nextAt[i] = nearestAt
		r, _ := utf8.DecodeRuneInString(s[i:])
		if s[i] == '/' || s[i] == '?' || s[i] == '#' || unicode.IsSpace(r) {
			nextEnd = i
			nextSpecial = len(s)
		}
		if s[i] == '.' || s[i] == ':' {
			nextSpecial = i
		}
		if s[i] == '@' && !emailAt[i] {
			nearestAt = i
			if i < lastContent && lastHostAt < 0 {
				lastHostAt = i
			}
			hostMatch[i] = nextSpecial < nextEnd || strings.EqualFold(s[i+1:nextEnd], "localhost")
		}
	}
	tokenStart := 0
	hasSlashAt, allDigits, hasDot, inTime := false, true, false, false
	slashAfterColon := false
	for i, r := range s {
		if i == tokenStart {
			end := strings.IndexFunc(s[i:], unicode.IsSpace)
			if end < 0 {
				end = len(s) - i
			}
			inTime = timeToken.MatchString(s[i : i+end])
		}
		candidate := r == ':' && !hasSlashAt && !inTime && !(i > tokenStart && allDigits && numericTokenEnd(s[i+1:nextAt[i]]))

		if i == colon {
			prefixOK = candidate && tokenStart == 0 && !startsWithTime(s[i+1:nextAt[i]])
		}
		if r == '@' && !emailAt[i] && prefixOK && i > colon {
			if i < lastContent && (secondColon < 0 || secondColon >= i) {
				return true
			}
			prev, _ := utf8.DecodeLastRuneInString(s[:i])
			next, _ := utf8.DecodeRuneInString(s[colon+1:])
			if hostMatch[i] || (i+1 < len(s) && !unicode.IsSpace(next)) || !unicode.IsSpace(prev) || slashAfterColon {
				return true
			}
		}
		if candidate && hasDot && i < lastHostAt {
			return true
		}
		if candidate && !strings.HasPrefix(s[i+1:], "//") && i < lastHostAt {
			if !startsWithTime(s[i+1 : nextAt[i]]) {
				return true
			}
		}
		if i > colon && r == '/' {
			slashAfterColon = true
		}
		if unicode.IsSpace(r) {
			tokenStart = i + utf8.RuneLen(r)
			hasSlashAt = false
			allDigits = true
			hasDot = false
		} else {
			if r == '.' {
				hasDot = true
			}
			if r == '/' || (r == '@' && (i == tokenStart || emailAt[i])) {
				hasSlashAt = true
			}
			if r < '0' || r > '9' {
				allDigits = false
			}
		}
	}
	return false
}

func isContactWord(token string) bool {
	token = strings.ToLower(strings.TrimFunc(token, func(r rune) bool {
		return unicode.IsPunct(r) || unicode.IsSymbol(r)
	}))
	switch token {
	case "contact", "email", "e-mail", "mail", "to", "cc", "bcc", "from", "send", "sent", "write", "wrote", "address", "宛先", "メール", "連絡先":
		return true
	}
	return false
}

// isLabel は "Note:" "宛先:" "from:" のようにコロンの直前がラベルらしい語なら true を返す。
// 大文字始まり、漢字・かな・カナを含む語、既知のラベル語（大文字小文字を問わない）を認める。
func isLabel(label string) bool {
	first, _ := utf8.DecodeRuneInString(label)
	if unicode.IsUpper(first) {
		return true
	}
	if strings.ContainsFunc(label, func(r rune) bool {
		return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana)
	}) {
		return true
	}
	return isKnownLabel(label)
}

// isKnownLabel は既知のラベル語（大文字小文字を問わない）なら true を返す。
func isKnownLabel(label string) bool {
	switch strings.ToLower(label) {
	case "from", "to", "cc", "bcc", "re", "fw", "fwd", "subject", "note", "notes", "memo", "error", "warning", "info", "tip", "todo", "contact", "email", "e-mail", "mail", "address", "件名", "宛先", "差出人", "メール", "連絡先", "備考":
		return true
	}
	return false
}

// isPlainLabel は既知のラベル語か、漢字・かな・カナ（長音符を含む）だけからなる日本語ラベルなら true を返す。
// isLabel と違い大文字始まりの語は認めない（"User：pass@..." を認証情報のまま扱うため）。
func isPlainLabel(label string) bool {
	if isKnownLabel(label) {
		return true
	}
	return label != "" && !strings.ContainsFunc(label, func(r rune) bool {
		return !unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) && r != 'ー'
	})
}

func numericTokenEnd(s string) bool {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return false
	}
	return strings.TrimFunc(s[i:], unicode.IsSpace) == ""
}

// startsWithTime reports a whitespace-prefixed time followed only by whitespace.
func startsWithTime(s string) bool {
	trimmed := strings.TrimLeftFunc(s, unicode.IsSpace)
	if len(trimmed) == len(s) {
		return false
	}
	if timeToken.MatchString(strings.TrimRightFunc(trimmed, unicode.IsSpace)) {
		return true
	}
	i := 0
	for i < len(trimmed) && trimmed[i] >= '0' && trimmed[i] <= '9' {
		i++
	}
	if i == 0 || i >= len(trimmed) || trimmed[i] != ':' {
		return false
	}
	i++
	start := i
	for i < len(trimmed) && trimmed[i] >= '0' && trimmed[i] <= '9' {
		i++
	}
	if i == start {
		return false
	}
	return strings.TrimFunc(trimmed[i:], unicode.IsSpace) == ""
}

func knownUnsupportedScheme(s string) bool {
	switch s {
	case "mailto", "tel", "sms", "callto", "ftp", "ftps", "file", "javascript", "data", "vbscript", "chrome", "about", "blob", "ws", "wss", "ssh", "git", "feed", "urn":
		return true
	}
	return false
}

func userinfoHost(s string) (string, bool) {
	authority := hostAuthority(s)
	at := strings.LastIndexByte(authority, '@')
	if at <= 0 || strings.IndexFunc(authority[:at], unicode.IsSpace) >= 0 || !strings.Contains(authority[:at], ":") {
		return "", false
	}
	host := authority[at+1:]
	if strings.HasPrefix(host, "[") {
		if end := strings.IndexByte(host, ']'); end >= 0 {
			return host[1:end], true
		}
	}
	if i := strings.LastIndexByte(host, ':'); i >= 0 {
		host = host[:i]
	}
	return host, true
}

func isRelativeRef(s string) bool {
	for _, p := range []string{"/", "./", "../", "?", "#"} {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func hostAuthority(s string) string {
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		return s[:i]
	}
	return s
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
		addr, _, _ := strings.Cut(h[1:end], "%")
		return net.ParseIP(addr) != nil && (rest == "" || isPort(rest))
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
