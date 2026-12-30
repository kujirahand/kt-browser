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
			// 入力全体を判定する。空白がなければクエリ・フラグメント内のコロン（"?q=foo:bar@example.com" など）は
			// 候補から外すが、"@" は入力全体で数える（"/user:sec?ret@example.com" は認証情報らしい）。
			if credentialsIn(s, !strings.ContainsFunc(s, unicode.IsSpace)) {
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
	// "10:30" のようにホスト部が数字だけの host:port 形は URL とみなさない。
	if looksLikeHost(authority) || (hasPort && host != "" && strings.Trim(host, "0123456789") != "") {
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
		case r == '：' && i > tokenStart && isLabel(s[tokenStart:i]):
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

// looksLikeCredentials は "user:secret@host" のような認証情報らしい部分を含む入力なら true を返す。
// 候補のコロン（時刻・ポート番号・バージョン表記・メンション内を除く）の後ろに "@"（メールアドレスを除く）があり、
// コロンから次の "@" までの区間に "/" がなければ認証情報らしいとみなす。区間に "/" があっても、
// 最後の "/" から "@" までがパスワードの一部とみられれば（slashedSecret）認証情報らしいとみなす。
func looksLikeCredentials(s string) bool {
	return credentialsIn(s, false)
}

// credentialsIn は looksLikeCredentials の本体。queryColonsExempt が true なら、最初の "?" "#" より
// 後ろのコロンを候補から外す（"@" は入力全体で数える）。相対参照の判定に使う。
func credentialsIn(s string, queryColonsExempt bool) bool {
	s = fullwidthCredentialMarks.Replace(spaceAfterFullwidthLabels(s))
	exempt, portColon := exemptColons(s)
	if queryColonsExempt {
		if q := strings.IndexAny(s, "?#"); q >= 0 {
			for j := q; j < len(s); j++ {
				if s[j] == ':' {
					exempt[j], portColon[j] = true, false
				}
			}
		}
	}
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
			// ローカル部にもドメイン部にも ":" や "/" を含むものはメールアドレスとみなさない。
			if at := strings.IndexByte(token, '@'); at > 0 && !strings.ContainsAny(token, ":/") && strings.Contains(token[at+1:], ".") && !attachedColon && (colonBeforeEmail && colonHasLabel || !colonBeforeEmail && isContactWord(previous)) {
				emailAt[start+at] = true
			}
			// "/" の後や、メールアドレス・メンションの "@" の後のコロンは対象外。
			// それ以外の "@" の後（"alice@corp.com:pw" のユーザー名）は対象に含める。
			// 時刻・ポート番号・バージョン表記のコロンは認証情報の区切りとして扱わない。
			blocked, hasAt := false, false
			for i, r := range token {
				if r == '/' || (r == '@' && (i == 0 || emailAt[start+i])) {
					blocked = true
				} else if r == '@' {
					hasAt = true
				}
				if r != ':' || exempt[start+i] {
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
	// 各位置より後ろで最も近い "@"（メールアドレスを除く）・"/"・空白の位置を逆順の1パスで求める。
	// 後ろにホストがない末尾の "@"（"user:secret@"）も "@" として数える。
	nextAt := make([]int, len(s))
	nextSlash := make([]int, len(s))
	nextSpace := make([]int, len(s))
	lastAt := -1
	nearestAt, nearestSlash, nearestSpace := len(s), len(s), len(s)
	for i := len(s) - 1; i >= 0; i-- {
		nextAt[i], nextSlash[i], nextSpace[i] = nearestAt, nearestSlash, nearestSpace
		r, _ := utf8.DecodeRuneInString(s[i:])
		switch {
		case unicode.IsSpace(r):
			nearestSpace = i
		case s[i] == '/':
			nearestSlash = i
		case s[i] == '@' && !emailAt[i]:
			nearestAt = i
			if lastAt < 0 {
				lastAt = i
			}
		}
	}
	// attached は i のコロンの直後が空白でも終端でもなければ true を返す。
	attached := func(i int) bool {
		return i+1 < len(s) && nextSpace[i] != i+1
	}
	// labelBeforeMention は、i のコロンがラベル（"Note: ping @alice" の "Note:"）で、次の "@" が語頭にあり
	// そのホスト部にドットがない（"@alice" や末尾の "@"）なら true を返す。この組み合わせは認証情報とみなさない。
	labelBeforeMention := func(i, wordStart int) bool {
		at := nextAt[i]
		if attached(i) || i <= wordStart || !isLabel(s[wordStart:i]) || at >= len(s) || atHostHasDot(s, at) {
			return false
		}
		prev, _ := utf8.DecodeLastRuneInString(s[:at])
		return unicode.IsSpace(prev)
	}
	// candidate は i のコロンが認証情報の区切りの候補なら true を返す。
	// ポート番号らしいコロンでも、"/" を挟まずに続く "@" のホスト部にドットがあれば
	// （"first.last:123456 @example.com"）候補に戻す。
	// メンション（"@user:..."）の中のコロンは、空白が続かなければ候補にする（後ろに別の "@" があるかは呼び出し側で見る）。
	candidate := func(i int, inMention bool) bool {
		if exempt[i] && !(portColon[i] && nextSlash[i] > nextAt[i] && atHostHasDot(s, nextAt[i])) {
			return false
		}
		return !inMention || attached(i)
	}
	tokenStart, hasDot, inMention := true, false, false
	wordStart := 0
	for i, r := range s {
		if r == ':' && i < lastAt && candidate(i, inMention) && !labelBeforeMention(i, wordStart) {
			// コロンから次の "@" までの区間に "/" がなければ認証情報らしい。
			if nextSlash[i] > nextAt[i] && !timeFollows(s, i+1, nextAt[i]) {
				return true
			}
			// "first.last:my secret/part@example.com" のようにドットを含むユーザー名は、
			// コロンと同じ語の中に "/" がなければ認証情報らしい。
			if hasDot && nextSlash[i] > min(nextAt[i], nextSpace[i]) {
				return true
			}
			// 区間に "/" があっても、パスワードの一部とみられれば（"user:my secret/part@example.com"）認証情報らしい。
			if nextSlash[i] < nextAt[i] && slashedSecret(s, i, nextAt[i]) {
				return true
			}
		}
		if unicode.IsSpace(r) {
			tokenStart, hasDot, inMention = true, false, false
			wordStart = i + utf8.RuneLen(r)
			continue
		}
		if tokenStart {
			tokenStart, inMention = false, r == '@'
		}
		if r == '.' {
			hasDot = true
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
// 既知のラベル語（大文字小文字を問わない）か、漢字・かな・カナ（長音符を含む）を含み、それと数字だけからなる
// 日本語ラベル（"第1章"）を認める。大文字始まりなだけの語（"User:" "Admin:"）は認めない。
func isLabel(label string) bool {
	if isKnownLabel(label) {
		return true
	}
	japanese := false
	for _, r := range label {
		switch {
		case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) || r == 'ー':
			japanese = true
		case unicode.IsDigit(r):
		default:
			return false
		}
	}
	return japanese
}

// isKnownLabel は既知のラベル語（大文字小文字を問わない）なら true を返す。
func isKnownLabel(label string) bool {
	switch strings.ToLower(label) {
	case "from", "to", "cc", "bcc", "re", "fw", "fwd", "subject", "note", "notes", "memo", "error", "warning", "info", "tip", "todo", "contact", "email", "e-mail", "mail", "address", "件名", "宛先", "差出人", "メール", "連絡先", "備考":
		return true
	}
	return false
}

// exemptColons は認証情報の区切りとみなさないコロンの位置（exempt）と、そのうちポート番号のコロンの位置（port）を返す。
// 対象は時刻（"10:30" など）、ホストのポート番号（"localhost:8080" "example.com:8080/api" "[::1]:8080"）、
// 角括弧で囲まれた IPv6 リテラルの内部、連絡語が続く列挙・バージョン表記（"1.2: contact" "1: email"）、
// URL のパス内部（"https://host/wiki/Help:Contents"）のコロン。
func exemptColons(s string) (exempt, port []bool) {
	exempt = make([]bool, len(s))
	port = make([]bool, len(s))
	wordStart := 0
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case unicode.IsSpace(r) || r == '/' || r == '@':
			wordStart = i + size
		case r == '[':
			if end := ipv6LiteralEnd(s, i); end >= 0 {
				for j := i; j < end; j++ {
					exempt[j] = exempt[j] || s[j] == ':'
				}
				// 閉じ括弧の位置から続ける（直後の ":8080" はポート番号として下で扱う）。
				i = end
				continue
			}
		case r == ':':
			word := s[wordStart:i]
			next, _ := utf8.DecodeRuneInString(s[i+1:])
			if isPortHost(word) && numericTokenEnd(s[i+1:]) {
				exempt[i], port[i] = true, true
			} else if isVersionWord(word) && unicode.IsSpace(next) && isContactWord(firstWord(s[i+1:])) {
				exempt[i] = true
			}
		}
		if end := timeEnd(s, i); end >= 0 {
			for j := i; j < end; j++ {
				exempt[j] = exempt[j] || s[j] == ':'
			}
			i = end
			continue
		}
		i += size
	}
	exemptURLPathColons(s, exempt)
	return exempt, port
}

// ipv6LiteralEnd は s[i:] が "[::1]" のような角括弧で囲まれた IPv6 リテラル（ゾーン付きを含む）で始まるなら
// 閉じ括弧の位置を、そうでなければ -1 を返す。
func ipv6LiteralEnd(s string, i int) int {
	end := strings.IndexByte(s[i:], ']')
	if end < 0 {
		return -1
	}
	addr, _, _ := strings.Cut(s[i+1:i+end], "%")
	if !strings.Contains(addr, ":") || net.ParseIP(addr) == nil {
		return -1
	}
	return i + end
}

// isPortHost はコロンの直前の語がポート番号を付けるホストらしい（ドットを含む、localhost、
// 角括弧で囲まれた IPv6 リテラル）なら true を返す。先頭の "(" などの括弧・引用符は無視する。
func isPortHost(word string) bool {
	word = strings.TrimLeft(word, "(<\"'")
	if strings.HasPrefix(word, "[") {
		return ipv6LiteralEnd(word, 0) == len(word)-1
	}
	return strings.Contains(word, ".") || strings.EqualFold(word, "localhost")
}

// firstWord は s の先頭の空白を飛ばした後の、最初の空白までの語を返す。
func firstWord(s string) string {
	s = strings.TrimLeftFunc(s, unicode.IsSpace)
	if end := strings.IndexFunc(s, unicode.IsSpace); end >= 0 {
		return s[:end]
	}
	return s
}

// atHostHasDot は s[at] の "@" のホスト部（空白・"/" "?" "#" の手前まで、末尾の句読点を除く）に
// ドットがあれば true を返す。at が範囲外なら false を返す。
func atHostHasDot(s string, at int) bool {
	if at < 0 || at >= len(s) {
		return false
	}
	host := s[at+1:]
	if end := strings.IndexFunc(host, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("/?#", r) }); end >= 0 {
		host = host[:end]
	}
	return strings.Contains(strings.TrimRight(host, ".,;:!)"), ".")
}

// slashedSecret は s[i] のコロンから s[at] の "@" までの区間に "/" があっても、最後の "/" の後ろから "@" までが
// 空白を含まず、"@" のホスト部にドットがあれば（"user:my secret/part@example.com" "user:sec/ret@example.com"）true を返す。
// スキームの区切り（"https://"）や、ホストらしい語に続くパス（"see example.com/a/b@c.com"）は除く。
func slashedSecret(s string, i, at int) bool {
	if at >= len(s) || !atHostHasDot(s, at) {
		return false
	}
	region := s[i+1 : at]
	if strings.HasPrefix(region, "//") || strings.Contains(region, "://") {
		return false
	}
	first, last := strings.IndexByte(region, '/'), strings.LastIndexByte(region, '/')
	if first < 0 || strings.ContainsFunc(region[last+1:], unicode.IsSpace) {
		return false
	}
	head := region[:first]
	if n := strings.LastIndexFunc(head, unicode.IsSpace); n >= 0 {
		_, size := utf8.DecodeRuneInString(head[n:])
		head = head[n+size:]
	}
	return !strings.Contains(head, ".")
}

// exemptURLPathColons は "://" を含む語の中で、"://" の後ろで最初に現れる "/" より後ろのコロン
// （"https://en.wikipedia.org/wiki/Help:Contents" の "Help:"）を exempt に加える。
// 権限部のコロン（"https://user:secret@example.com" の "user:"）は候補のまま残す。
// 語の中に2つ目の "://" があれば、そこから先を新しい権限部として同様に扱う
// （"https://a.example/go?next=https://user:secret@b.example/" の "user:" は候補）。
// パス内のコロンでも、"/" "?" "#" を挟まずに続く "@" のホスト部にドットがあれば
// （"https://a.example/user:secret@b.example"）候補のまま残す。
func exemptURLPathColons(s string, exempt []bool) {
	for start := 0; start < len(s); {
		end := len(s)
		if n := strings.IndexFunc(s[start:], unicode.IsSpace); n >= 0 {
			end = start + n
		}
		for pos := start; ; {
			sep := strings.Index(s[pos:end], "://")
			if sep < 0 {
				break
			}
			authority := pos + sep + 3
			slash := strings.IndexByte(s[authority:end], '/')
			if slash < 0 {
				break
			}
			path := authority + slash + 1
			next := end
			if n := strings.Index(s[path:end], "://"); n >= 0 {
				next = path + n
			}
			query := next
			if q := strings.IndexAny(s[path:next], "?#"); q >= 0 {
				query = path + q
			}
			for j := path; j < next; j++ {
				if s[j] != ':' {
					continue
				}
				if j < query {
					if at := strings.IndexByte(s[j+1:query], '@'); at >= 0 && !strings.Contains(s[j+1:j+1+at], "/") && atHostHasDot(s[:query], j+1+at) {
						continue
					}
				}
				exempt[j] = true
			}
			pos = next
		}
		if end == len(s) {
			break
		}
		_, size := utf8.DecodeRuneInString(s[end:])
		start = end + size
	}
}

// isVersionWord は "1.2" "v2.0" "1" のように "." を含み数字で終わる語か、数字だけの語なら true を返す。
func isVersionWord(word string) bool {
	if word == "" || word[len(word)-1] < '0' || word[len(word)-1] > '9' {
		return false
	}
	return strings.Contains(word, ".") || strings.Trim(word, "0123456789") == ""
}

// numericTokenEnd は s が数字の並びで始まり、その直後が終端・空白・"/" "?" "#" "," ")" なら true を返す。
func numericTokenEnd(s string) bool {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return false
	}
	if i == len(s) || strings.IndexByte("/?#,)", s[i]) >= 0 {
		return true
	}
	r, _ := utf8.DecodeRuneInString(s[i:])
	return unicode.IsSpace(r)
}

// timeEnd は s[p:] が有効な時刻（"10:30" "10:30:00" "10:30am" "14:00-15:00" など）で始まり、
// その後ろが終端・空白・句読点・"("・漢字やかななどの非ASCII文字（"から" "集合" "頃"）・全角チルダなら
// 時刻の終わりの位置を、そうでなければ -1 を返す。前は ASCII の英数字・"@" ":" "." と数字以外を境界とする（"会議10:30"）。
func timeEnd(s string, p int) int {
	if p > 0 {
		prev, _ := utf8.DecodeLastRuneInString(s[:p])
		if unicode.IsDigit(prev) || prev < utf8.RuneSelf && (unicode.IsLetter(prev) || strings.ContainsRune("@:.", prev)) {
			return -1
		}
	}
	end := clockEnd(s, p)
	if end < 0 {
		return -1
	}
	// "14:00-15:00" のような範囲
	if r, size := utf8.DecodeRuneInString(s[end:]); strings.ContainsRune("-~〜～", r) {
		if e := clockEnd(s, end+size); e >= 0 {
			end = e
		}
	}
	if end == len(s) {
		return end
	}
	r, _ := utf8.DecodeRuneInString(s[end:])
	if r < utf8.RuneSelf {
		if unicode.IsSpace(r) || strings.ContainsRune(",.;!?()]}\"'", r) {
			return end
		}
		return -1
	}
	if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsLetter(r) || r == '～' {
		return end
	}
	return -1
}

// clockEnd は s[p:] が HH:MM または HH:MM:SS（HH は 0〜23、MM・SS は 00〜59）と省略可能な am/pm で
// 始まるなら、その終わりの位置を返す。そうでなければ -1 を返す。
func clockEnd(s string, p int) int {
	i := p
	for i < len(s) && i-p <= 2 && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == p || i-p > 2 {
		return -1
	}
	if h, _ := strconv.Atoi(s[p:i]); h > 23 {
		return -1
	}
	end := i
	for n := 0; n < 2 && sexagesimalAt(s, end); n++ {
		end += 3
	}
	if end == i {
		return -1
	}
	if end+2 <= len(s) && (strings.EqualFold(s[end:end+2], "am") || strings.EqualFold(s[end:end+2], "pm")) {
		end += 2
	}
	return end
}

// sexagesimalAt は s[i:] が ":00"〜":59" で始まり、その直後が数字でなければ true を返す。
func sexagesimalAt(s string, i int) bool {
	return i+3 <= len(s) && s[i] == ':' && s[i+1] >= '0' && s[i+1] <= '5' && s[i+2] >= '0' && s[i+2] <= '9' &&
		(i+3 == len(s) || s[i+3] < '0' || s[i+3] > '9')
}

// timeFollows は s[from:to] が空白・時刻・空白だけからなる（"time: 10:30 @station" のコロンの後ろ）なら true を返す。
func timeFollows(s string, from, to int) bool {
	p := from
	for p < to {
		r, size := utf8.DecodeRuneInString(s[p:])
		if !unicode.IsSpace(r) {
			break
		}
		p += size
	}
	if p == from || p == to {
		return false
	}
	end := timeEnd(s, p)
	if end < 0 || end > to {
		return false
	}
	return strings.TrimLeftFunc(s[end:to], unicode.IsSpace) == ""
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
