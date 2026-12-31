// Package core は KTB のUIに依存しない中核処理（URL正規化・HTML描画・履歴など）を提供する。
package core

import (
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kujirahand/kt-browser/internal/i18n"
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
	invalid := func() (string, error) { return "", i18n.Error("無効なURLです") }
	search := func() (string, error) {
		if containsDecodedCredentials(s) {
			return "", &credentialError{url: SearchURL(s), clear: clearCredentials(s)}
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
			if ref, err := url.Parse(s); err == nil {
				resolvedURL := base.ResolveReference(ref)
				if ref.Host == "" && ref.User == nil {
					resolvedURL.User = nil
				}
				resolved := normalizeURL(resolvedURL)
				u, err := url.Parse(resolved)
				if err != nil || ValidateURL(u) != nil {
					return invalid()
				}
				if CheckURLCredentials(u, true) != nil {
					return "", &credentialError{url: resolved, clear: clearURLCredentials(u, true)}
				}
				return resolved, nil
			}
		}
		return search()
	}
	if explicitScheme.MatchString(s) {
		// "https://example.com 宛先: alice@example.com" のように空白を含むものは URL に文章が続くとみて、
		// スキームを問わず検索語にする（認証情報らしければ search がエラーにする）。
		if strings.ContainsFunc(s, unicode.IsSpace) {
			return search()
		}
		i := strings.IndexByte(s, ':')
		if !IsNavigableScheme(s[:i]) {
			return "", i18n.Error("対応していないスキームです")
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
	// "http: connection refused" "git: command not found" のように空白を含むものは、スキーム名に見える接頭辞が
	// あっても文章とみて検索語にする（認証情報らしければ search がエラーにする）。
	if strings.ContainsFunc(s, unicode.IsSpace) {
		return search()
	}
	if i := strings.IndexByte(s, ':'); i >= 0 && !strings.Contains(s[:i], ".") && schemePrefix.MatchString(s[:i]) {
		scheme := strings.ToLower(s[:i])
		if knownUnsupportedScheme(scheme) {
			return "", i18n.Error("対応していないスキームです")
		}
		if IsNavigableScheme(scheme) {
			return invalid()
		}
		port := s[i+1:]
		if end := strings.IndexAny(port, "/?#"); end >= 0 {
			port = port[:end]
		}
		if port == "" || strings.Trim(port, "0123456789") != "" {
			return "", i18n.Error("対応していないスキームです")
		}
	}
	// "2026-12-31T10:30:00Z" "会議10:00" "(10:30)" のように時刻を含む入力は、URL として解釈できなければ検索語にする。
	invalidOrSearch := func() (string, error) {
		if containsTime(s) {
			return search()
		}
		return invalid()
	}
	authority := hostAuthority(s)
	if strings.Contains(authority, "@") {
		return search()
	}
	// "10:00" "10:30:05" "14:00-15:00" のように最初のコロンの前が数字だけのものは URL とみなさず、
	// ポート番号を検証する前に検索語にする。
	if c := strings.IndexByte(authority, ':'); c > 0 && strings.Trim(authority[:c], "0123456789") == "" {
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
				return invalidOrSearch()
			}
			host = host[:end+1]
		}
	} else if pos := strings.LastIndexByte(host, ':'); pos >= 0 {
		hasPort = true
		port = host[pos+1:]
		host = host[:pos]
	}
	if hasPort && (port == "" || !validPort(port)) {
		return invalidOrSearch()
	}
	if looksLikeHost(authority) || (hasPort && host != "") {
		return parseURL("https://" + s)
	}
	return search()
}

// ContainsDecodedCredentials reports whether input contains credentials, including percent-encoded delimiters.
func ContainsDecodedCredentials(s string) bool { return containsDecodedCredentials(s) }

// CheckURLCredentials は解決済み URL のパス・クエリ（および includeFragment が true ならフラグメント）に
// 認証情報らしい文字列が含まれるか検査する。入力ガード（相対参照・ページ内リンク）と送信関門で同じ判定を使う。
func CheckURLCredentials(u *url.URL, includeFragment bool) error {
	if u == nil {
		return nil
	}
	// "//bob：secret/@intranet" "//bob:secret＠intranet" は、全角の記号のために権限部全体がホスト名として扱われる。
	// 名前解決で送らないよう遮断する。正しいホスト名にこれらの文字は現れない。
	if hasFullwidthMarks(u.Host) {
		return i18n.Error("認証情報を含むホスト名は使用できません")
	}
	queryWithSpaces := ""
	if u.RawQuery != "" {
		queryWithSpaces = strings.ReplaceAll(u.RawQuery, "+", " ")
	}
	escapedPath := u.EscapedPath()
	paths := []string{escapedPath}
	if u.Path != escapedPath {
		paths = append(paths, u.Path)
	}
	var fragCandidates []string
	if includeFragment && (u.Fragment != "" || u.RawFragment != "") {
		ef := u.EscapedFragment()
		fragCandidates = append(fragCandidates, ef)
		if u.Fragment != ef {
			fragCandidates = append(fragCandidates, u.Fragment)
		}
	}
	for _, path := range paths {
		if containsDecodedCredentials(path) {
			return i18n.Error("認証情報を含むパスは使用できません")
		}
		// "/wiki/Special:Search?search=alice@example.com" のような通常の URL を拒否しないよう、
		// パスとクエリ（またはフラグメント）をまたぐ検査は "/user:sec?ret@host" のような認証文脈の語があるときだけ行う。
		if queryWithSpaces != "" && HasAuthContextColon(path) && containsDecodedCredentials(path+"?"+queryWithSpaces) {
			return i18n.Error("認証情報を含むパス・クエリは使用できません")
		}
		if len(fragCandidates) > 0 && HasAuthContextColon(path) {
			for _, frag := range fragCandidates {
				if containsDecodedCredentials(path + "#" + frag) {
					return i18n.Error("認証情報を含むパス・フラグメントは使用できません")
				}
			}
		}
	}
	if u.RawQuery != "" {
		for _, field := range strings.Split(u.RawQuery, "&") {
			for _, part := range strings.SplitN(field, "=", 2) {
				decoded, err := url.QueryUnescape(part)
				if err != nil {
					decoded = part
				}
				if containsDecodedCredentials(decoded) {
					return i18n.Error("認証情報を含むクエリは使用できません")
				}
			}
		}
	}
	for _, frag := range fragCandidates {
		if containsDecodedCredentials(frag) {
			return i18n.Error("認証情報を含むフラグメントは使用できません")
		}
	}
	fragment := ""
	if includeFragment {
		fragment = u.EscapedFragment()
	}
	if credentialsAcrossParts(escapedPath, u.RawQuery, fragment) {
		return i18n.Error("認証情報を含むURLは使用できません")
	}
	return nil
}

// hasFullwidthMarks は s に全角の "：" "＠" があれば true を返す。
func hasFullwidthMarks(s string) bool { return strings.ContainsAny(s, "\uff1a\uff20") }

// credentialsAcrossParts は "/bob:sec?ret@example.com" "?q=bob:sec#ret@intranet" "?q=bob:s&t@intranet" のように、
// パスワード内の "?" "#" "&" で URL の部品が分かれた認証情報があれば true を返す。
// "bob" のような普通のユーザー名は語のリストでは見分けられないので、後ろの部品の形で判断する。
// "search=alice@example.com" のように "@" より前に "キー=" がある部品は独立した項目とみなし、
// 前の部品（"/wiki/Special:Search"）とつなげない。それ以外の部品は前の続きとしてつなげて調べる。
// 各部品はちょうど1つのまとまりに入るので、部品が多くても線形時間で済む。
func credentialsAcrossParts(escapedPath, rawQuery, escapedFragment string) bool {
	var b strings.Builder
	parts := 1
	// 部品が1つだけのまとまりは、CheckURLCredentials が個別に調べている。
	check := func() bool { return parts > 1 && containsDecodedCredentials(b.String()) }
	b.WriteString(escapedPath)
	add := func(sep byte, part string) bool {
		key, value, ok := strings.Cut(part, "=")
		if ok && key != "" && !containsDecodedAt(key) {
			if check() {
				return true
			}
			b.Reset()
			b.WriteString(value)
			parts = 1
			return false
		}
		b.WriteByte(sep)
		b.WriteString(part)
		parts++
		return false
	}
	if rawQuery != "" {
		sep := byte('?')
		for field := range strings.SplitSeq(strings.ReplaceAll(rawQuery, "+", " "), "&") {
			if add(sep, field) {
				return true
			}
			sep = '&'
		}
	}
	if escapedFragment != "" && add('#', escapedFragment) {
		return true
	}
	return check()
}

// containsDecodedAt は s に "@"（全角・パーセントエンコードを含む）があれば true を返す。
// デコードの回数は containsDecodedCredentials に合わせる。
func containsDecodedAt(s string) bool {
	for round := 0; ; round++ {
		if strings.ContainsAny(s, "@\uff20") {
			return true
		}
		next := decodePercentOnce(s)
		if round == 3 || next == s {
			return false
		}
		s = next
	}
}

// containsDecodedCredentials checks both the original and percent-decoded input (up to 3 rounds until stable).
func containsDecodedCredentials(s string) bool {
	if looksLikeCredentials(s) {
		return true
	}
	cur := s
	for range 3 {
		if !strings.Contains(cur, "%") {
			return false
		}
		next := decodePercentOnce(cur)
		if next == cur {
			return false
		}
		if looksLikeCredentials(next) {
			return true
		}
		cur = next
	}
	return false
}

func decodePercentOnce(s string) string {
	first := -1
	for i := 0; i+2 < len(s); i++ {
		if s[i] == '%' && isHexDigit(s[i+1]) && isHexDigit(s[i+2]) {
			first = i
			break
		}
	}
	if first < 0 {
		return s
	}
	var decoded strings.Builder
	decoded.Grow(len(s))
	decoded.WriteString(s[:first])
	for i := first; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			if hi, ok1 := hexVal(s[i+1]); ok1 {
				if lo, ok2 := hexVal(s[i+2]); ok2 {
					decoded.WriteByte(hi<<4 | lo)
					i += 2
					continue
				}
			}
		}
		decoded.WriteByte(s[i])
	}
	return decoded.String()
}

func hexVal(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func isHexDigit(c byte) bool {
	_, ok := hexVal(c)
	return ok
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
		return i18n.Error("無効なURLです")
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
	// kana・others は語のここまでに漢字・かな・カナ（長音符を含む）と、それ以外の数字でない文字があるか。
	// isLabel の日本語ラベルの条件を語の先頭から持ち回り、全角コロンごとに語を調べ直さない。
	kana, others := false, false
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case unicode.IsSpace(r):
			tokenStart, kana, others = i+size, false, false
		case r == '：' && i > tokenStart && (kana && !others || isKnownLabel(s[tokenStart:i])):
			b.WriteString(": ")
			i += size
			tokenStart, kana, others = i, false, false
			continue
		case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) || r == 'ー':
			kana = true
		case !unicode.IsDigit(r):
			others = true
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

const (
	colonFlagExempt uint8 = 1 << iota
	colonFlagPort
	colonFlagAtPort
	colonFlagWeak
	colonFlagFirstPath
	colonFlagScope
)

type nextPos struct {
	at       int
	slash    int
	space    int
	nonSpace int
}

// credentialsIn は looksLikeCredentials の本体。queryColonsExempt が true なら、最初の "?" "#" より
// 後ろのコロンを候補から外す（"@" は入力全体で数える）。ただし "//" に続く権限部のコロン
// （"/go?next=https://user:secret@b.example/" の "user:"）は候補のまま残す。相対参照の判定に使う。
func credentialsIn(s string, queryColonsExempt bool) bool {
	if !strings.ContainsAny(s, ":\uff1a") || !strings.ContainsAny(s, "@\uff20") {
		return false
	}
	s = fullwidthCredentialMarks.Replace(spaceAfterFullwidthLabels(s))
	flags := exemptColons(s)
	if queryColonsExempt {
		if q := strings.IndexAny(s, "?#"); q >= 0 {
			// delim は直前の "/?#&=" の位置。それが "//" の2文字目なら、コロンは "//" に続く権限部にある
			// （"//" の後ろに "/?#&=" がない）。コロンごとに遡らず、1パスで判定する。
			delim := q
			for j := q + 1; j < len(s); j++ {
				switch s[j] {
				case '/', '?', '#', '&', '=':
					delim = j
				case ':':
					if s[delim] == '/' && delim-1 > q && s[delim-1] == '/' {
						continue
					}
					flags[j] = colonFlagExempt
				}
			}
		}
	}
	var emailAt map[int]bool
	if strings.ContainsFunc(s, unicode.IsSpace) {
		emailAt = make(map[int]bool)
		start := 0
		previous := ""
		// 候補のコロン（免除のもの・スキームの区切りを除く）が前にあったか（sawColon）と、それらがすべて
		// ラベルのコロンか（labelsOnly）。ラベルかどうかはコロンごとに、そのコロンを含む語だけで判定する
		// （"/user:" "@user:" "foo/user:" はラベルでない候補のコロン）。
		sawColon, labelsOnly := false, true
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
			// 前に候補のコロンがなければ連絡語の後ろの、あればそれがすべてラベルのコロンのときだけメールアドレスとみなす。
			// "," ";" "、" で区切って並べたもの（"alice@example.com,bob@example.com"）はそれぞれをメールアドレスとみなす。
			// ローカル部にもドメイン部にも ":" や "/" を含むものはメールアドレスとみなさない。
			if strings.Contains(token, "@") && !strings.ContainsAny(token, ":/") && (sawColon && labelsOnly || !sawColon && isContactWord(previous)) {
				markEmails(token, start, emailAt)
			}
			// ラベルのコロンは、ラベル語の直後にあり空白が続くもの（"Note: " "宛先: "）。
			for i := 0; i < len(token); i++ {
				if token[i] != ':' || flags[start+i]&colonFlagExempt != 0 || schemeColonAt(s, start+i) {
					continue
				}
				sawColon = true
				labelsOnly = labelsOnly && i > 0 && i+1 == len(token) && isLabel(token[:i])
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
	// 各位置より後ろで最も近い "@"（メールアドレスを除く）・"/"・空白・非空白の位置を逆順の1パスで求める。
	// 後ろにホストがない末尾の "@"（"user:secret@"）も "@" として数える。
	n := len(s)
	next := make([]nextPos, n)
	lastAt := -1
	nearestAt, nearestSlash, nearestSpace, nearestNonSpace := n, n, n, n
	for i := n - 1; i >= 0; i-- {
		next[i] = nextPos{at: nearestAt, slash: nearestSlash, space: nearestSpace, nonSpace: nearestNonSpace}
		if !utf8.RuneStart(s[i]) {
			continue
		}
		r, _ := utf8.DecodeRuneInString(s[i:])
		if !unicode.IsSpace(r) {
			nearestNonSpace = i
		}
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
	// 必要なときだけ遅延構築する補助テーブル。
	var nextDelim []int
	getNextDelim := func() []int {
		if nextDelim == nil {
			nextDelim = make([]int, n)
			nearestDelim := n
			for i := n - 1; i >= 0; i-- {
				nextDelim[i] = nearestDelim
				if strings.IndexByte("/?#=&", s[i]) >= 0 {
					nearestDelim = i
				}
			}
		}
		return nextDelim
	}
	var schemeSepFrom, prevSlash, prevSpace, spaceRun []int
	ensureSlashTables := func() {
		if schemeSepFrom != nil {
			return
		}
		schemeSepFrom = make([]int, n+1)
		schemeSepFrom[n] = n
		for i := n - 1; i >= 0; i-- {
			schemeSepFrom[i] = schemeSepFrom[i+1]
			if strings.HasPrefix(s[i:], "://") {
				schemeSepFrom[i] = i
			}
		}
		prevSlash = make([]int, n+1)
		prevSpace = make([]int, n+1)
		spaceRun = make([]int, n+1)
		lastSlash, lastSpace, run := -1, -1, 0
		for x := 0; x < n; {
			r, size := utf8.DecodeRuneInString(s[x:])
			for k := x; k < x+size; k++ {
				prevSlash[k], prevSpace[k], spaceRun[k] = lastSlash, lastSpace, run
			}
			switch {
			case unicode.IsSpace(r):
				lastSpace = x
			case r == '/':
				lastSlash = x
			}
			x += size
			if !unicode.IsSpace(r) {
				run = x
			}
		}
		prevSlash[n], prevSpace[n], spaceRun[n] = lastSlash, lastSpace, run
	}
	// atHost は s[at] の "@" のホスト部にドットがあるか（hostDot）、IPv6 リテラルか（hostLiteral）を返す。
	// 同じ "@" を多くのコロンから調べるので、結果をキャッシュする。
	const hostKnown, hostDot, hostLiteral uint8 = 1, 2, 4
	var hostCache map[int]uint8
	atHost := func(at int) uint8 {
		if at < 0 || at >= n {
			return hostKnown
		}
		if hostCache == nil {
			hostCache = make(map[int]uint8)
		}
		if h, ok := hostCache[at]; ok {
			return h
		}
		h := hostKnown
		if atHostHasDot(s, at) {
			h |= hostDot
		}
		if ipv6LiteralEnd(s, at+1) >= 0 {
			h |= hostLiteral
		}
		hostCache[at] = h
		return h
	}
	dotHost := func(at int) bool { return atHost(at)&hostDot != 0 }
	// attached は i のコロンの直後が空白でも終端でもなければ true を返す。
	attached := func(i int) bool {
		return i+1 < n && next[i].space != i+1
	}
	// atWordStart は s[at] の "@" が語頭（空白の直後）にあれば true を返す。
	atWordStart := func(at int) bool {
		if at <= 0 || at >= n {
			return false
		}
		prev, _ := utf8.DecodeLastRuneInString(s[:at])
		return unicode.IsSpace(prev)
	}
	// labelColon は i のコロンが、wordStart から始まる語のラベル（"Note: " "宛先: "）のコロンなら true を返す。
	// 空白か終端が続くコロンは語に1つしかないので、isLabel は語ごとに高々1回しか呼ばれない。
	labelColon := func(i, wordStart int) bool {
		return !attached(i) && i > wordStart && isLabel(s[wordStart:i])
	}
	// labelBeforeMention は、i のコロンがラベル（"Note: ping @alice" の "Note:"）で、次の "@" が語頭にあり
	// そのホスト部にドットがない（"@alice" や末尾の "@"）なら true を返す。この組み合わせは認証情報とみなさない。
	labelBeforeMention := func(i, wordStart int) bool {
		at := next[i].at
		if !labelColon(i, wordStart) || at >= n || dotHost(at) {
			return false
		}
		return atWordStart(at)
	}
	// emptyColonBeforeMention は "css: @media query" "python: @property decorator" "npm install: @types/node" のように
	// コロンと "@" の間に空白しかなく（パスワード文字列が存在しない）、"@" が語頭のドットなし語（@media 等）で、
	// コロン前の語が認証文脈語でも "@" を含む語でもないとき true を返す。後ろに別の "@" があれば、最初の "@" は
	// パスワードの一部かもしれないので（"bob: @secret@intranet" "bob: @secret @example.com"）対象外とする。
	emptyColonBeforeMention := func(i, wordStart int, hasAt bool) bool {
		if attached(i) || hasAt || i <= wordStart {
			return false
		}
		// "/user: @intranet" "?q=user: @intranet" のように、語の途中から始まる認証文脈の語も見る。
		word := s[wordStart:i]
		if isAuthContextWord(word[strings.LastIndexAny(word, "/?#&=")+1:]) {
			return false
		}
		at := next[i].at
		if at >= n || next[i].nonSpace != at || next[at].at < n {
			return false
		}
		if at+1 >= n || next[at].space == at+1 {
			return false
		}
		return atHost(at)&(hostDot|hostLiteral) == 0
	}
	// searchOperatorBeforeMention は "site:x.com @alice" のように検索演算子の後ろに別の語のメンション（ドットなし）が
	// 続くとき true を返す。"site:secret@example.com" や "site:secret @example.com" は対象外。
	// "site" は普通のユーザー名でもありうるので、値がホストらしいときだけ認める（"site:secret @intranet" は対象外）。
	// 後ろに別の "@" があるもの（"site:x.com @secret@intranet"）も対象外とする。
	searchOperatorBeforeMention := func(i, wordStart int, hasAt bool) bool {
		if !attached(i) || hasAt || i <= wordStart || !isSearchOperator(s[wordStart:i]) {
			return false
		}
		at := next[i].at
		if at >= n || at <= next[i].space || !atWordStart(at) || next[at].at < n {
			return false
		}
		if strings.EqualFold(s[wordStart:i], "site") && !looksLikeHost(hostPart(s[i+1:next[i].space])) {
			return false
		}
		if at+1 >= n || next[at].space == at+1 {
			return false
		}
		return atHost(at)&(hostDot|hostLiteral) == 0
	}
	// revoked は免除の i のコロンを、次の "@" によって候補に戻すなら true を返す。
	// URL のパス・クエリ内のコロン（weak）は、"@" が同じ語の中にあるか、第1パスセグメントが
	// 認証文脈の語（user/login/auth 等）であれば戻す（"https://a.example/user:secret@intranet"
	// "https://a.example/user:my secret@b.example"）。
	// 別の語のメールアドレス（"https://en.wikipedia.org/wiki/Help:Contents alice@example.com"、
	// "https://example.test/docs:stable alice@example.com"）では戻さない。
	// 名前空間区切りの "::"（scope、例: "std::vector @ cppreference"）は、"@" が語頭でないか
	// ホスト部にドット・IPv6 リテラルがあるときだけ戻す。
	// ポート番号らしいコロンは、"@" が語頭にあり、そのホスト部にドットがあるか IPv6 リテラルであるか
	// （"first.last:1234/secret @example.com" "first.last:8080 @[::1]/"）、コロンの前のホストが "@" の直後にある
	// （"alice@corp.com:8080 @intranet"）なら戻す（"connect to localhost:8080 @team" は戻さない）。"@" が同じ語の中にあれば、
	// ポート番号の直後の "/" か "?" から "@" までに "/?#=&" がないとき（"first.last:1234/secret@example.com"
	// "first.last:1234?secret@example.com"）だけ戻す（"example.com:8080/users/bob@example.com" は戻さない）。
	// 別の語の "@" が語の途中にあるもの（"localhost:8080 alice@example.com"）は戻さない。
	revoked := func(i int) bool {
		at := next[i].at
		f := flags[i]
		switch {
		case at >= n:
			return false
		case f&colonFlagWeak != 0:
			return at < next[i].space || f&colonFlagFirstPath != 0
		case f&colonFlagScope != 0:
			return !atWordStart(at) || atHost(at)&(hostDot|hostLiteral) != 0
		case f&colonFlagPort == 0:
			return false
		case atWordStart(at):
			return f&colonFlagAtPort != 0 || atHost(at)&(hostDot|hostLiteral) != 0
		case at < next[i].space:
			d := i + 1
			for d < n && s[d] >= '0' && s[d] <= '9' {
				d++
			}
			return d < n && (s[d] == '/' || s[d] == '?') && getNextDelim()[d] >= at
		}
		return false
	}
	// candidate は i のコロンが認証情報の区切りの候補なら true を返す。免除のコロンは revoked のときだけ候補に戻す。
	// メンション（"@user:..."）の中のコロンは、空白が続かないか、次の "@" が語の途中にあれば
	// （"@user: contact secret@example.com"）候補にする（"@alice: ping @bob" は候補にしない）。
	candidate := func(i int, inMention bool) bool {
		if flags[i]&colonFlagExempt != 0 && !revoked(i) {
			return false
		}
		return !inMention || attached(i) || !atWordStart(next[i].at)
	}
	// slashedSecret は i のコロンから at の "@" までの区間に "/" があっても、パスワードの一部とみられれば true を返す。
	// コロンから最初の "/" まで空白がなければ（"user:sec/ret@intranet" "user:my.sec/ret@example.com"
	// "user://secret@example.com" "user:a://b@example.com"）、最後の "/" の後ろから "@" までが（"@" の直前の空白を除いて）
	// 空白を含まなければ true とする（"user:sec/ret @example.com"）。ただし URL パス内の非認証セグメントの後ろに
	// "/@緯度,経度" のセグメントが続く場合（"/maps/place/Cafe:Bar/@35.6,139.7,15z"）は除く。
	// コロンと最初の "/" の間に空白があれば、区間に "://" がなく、最後の "/" の後ろから "@" までが同様に空白を含まないとき
	// true とする（"user:my secret/part @example.com" "user: my.secret/part@example.com"）。ただしラベルのコロンでは、
	// 最初の "/" の手前の語がホストらしければ（"Note: see example.com/a/b@c.com" "Note: see localhost:8080/users/alice@example.com"）
	// 除く。スキームの区切り（"https://"）は除く。区間は事前に求めた表で調べ、"/" の手前の語がホストらしいかは
	// "/" ごとに一度だけ調べるので、コロンが多くても線形時間で済む。
	var hostWords map[int]bool
	slashedSecret := func(i, at, wordStart int) bool {
		if at >= n || schemeColonAt(s, i) {
			return false
		}
		first := next[i].slash
		if first >= at {
			return false
		}
		if next[i].space > first {
			// "/maps/place/Cafe:Bar/@35.6,139.7,15z" のように URL パス内の ":" の後ろに
			// "/@緯度,経度" のセグメントがある場合は認証情報とみなさない（認証文脈語 "/user:sec/@host" や
			// ":/@", "://@" は除く）。座標に限るのは、"/" で終わるパスワード（"/bob:secret/@example.com"
			// "/bob:secret/@intranet"）と見分けるため。
			if s[at-1] == '/' && at-1 > i+1 && s[at-2] != '/' && next[at].at >= n && coordinatesFollow(s[at+1:]) {
				ensureSlashTables()
				if ps := prevSlash[i]; ps >= wordStart && !isAuthContextWord(s[ps+1:i]) {
					return false
				}
			}
			return true
		}
		ensureSlashTables()
		last := prevSlash[at]
		if e := spaceRun[at]; e > last+1 && prevSpace[e] > last {
			return false
		}
		space := prevSpace[first]
		if space <= i {
			return true
		}
		if schemeSepFrom[i+1]+len("://") <= at {
			return false
		}
		if !labelColon(i, wordStart) {
			return true
		}
		if hostWords == nil {
			hostWords = make(map[int]bool)
		}
		host, ok := hostWords[first]
		if !ok {
			_, size := utf8.DecodeRuneInString(s[space:])
			word := s[space+size : first]
			host = strings.Contains(word, ".") || looksLikeHost(word)
			hostWords[first] = host
		}
		return !host
	}
	tokenStart, hasDot, hasAt, inMention := true, false, false, false
	wordStart := 0
	for i, r := range s {
		if r == ':' && i < lastAt && candidate(i, inMention) && !labelBeforeMention(i, wordStart) && !emptyColonBeforeMention(i, wordStart, hasAt) && !searchOperatorBeforeMention(i, wordStart, hasAt) {
			at := next[i].at
			// コロンから次の "@" までの区間に "/" がなければ認証情報らしい。
			if next[i].slash > at && !timeFollows(s, i+1, at) {
				return true
			}
			// "first.last:my secret/part@example.com" のようにドットを含むユーザー名は、
			// コロンと同じ語の中に "/" がなければ認証情報らしい。
			if hasDot && next[i].slash > min(at, next[i].space) {
				return true
			}
			// 区間に "/" があっても、パスワードの一部とみられれば（"user:my secret/part@example.com"）認証情報らしい。
			if next[i].slash < at && slashedSecret(i, at, wordStart) {
				return true
			}
		}
		if unicode.IsSpace(r) {
			tokenStart, hasDot, hasAt, inMention = true, false, false, false
			wordStart = i + utf8.RuneLen(r)
			continue
		}
		if tokenStart {
			tokenStart, inMention = false, r == '@'
		}
		if r == '.' {
			hasDot = true
		}
		if r == '@' {
			hasAt = true
		}
	}
	return false
}

// markEmails は s[start:] にある語 token を "," ";" "、" で区切った各部分のうち、メールアドレスらしいもの
// （"@" の前が空でなく、ドメイン部にドットを含む）の "@" の位置を emailAt に加える。
func markEmails(token string, start int, emailAt map[int]bool) {
	for token != "" {
		n := strings.IndexFunc(token, func(r rune) bool { return r == ',' || r == ';' || r == 0x3001 }) // 0x3001 は「、」
		part, size := token, 0
		if n >= 0 {
			part = token[:n]
			_, size = utf8.DecodeRuneInString(token[n:])
		} else {
			n = len(token)
		}
		if at := strings.IndexByte(part, '@'); at > 0 && strings.Contains(part[at+1:], ".") {
			emailAt[start+at] = true
		}
		start += n + size
		token = token[n+size:]
	}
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
// 既知のラベル語はどれも 16 バイト以下なので、長い語は小文字にせずに除く（長い語でコロンごとに呼ばれても線形時間で済む）。
func isKnownLabel(label string) bool {
	if len(label) > 16 {
		return false
	}
	switch strings.ToLower(label) {
	case "from", "to", "cc", "bcc", "re", "fw", "fwd", "subject", "note", "notes", "memo", "error", "warning", "info", "tip", "todo", "contact", "email", "e-mail", "mail", "address", "件名", "宛先", "差出人", "メール", "連絡先", "備考":
		return true
	}
	return false
}

// isSearchOperator は DuckDuckGo / Google 等の標準的な検索演算子なら true を返す。
func isSearchOperator(op string) bool {
	if len(op) == 0 || len(op) > 16 {
		return false
	}
	switch strings.ToLower(op) {
	case "site", "inurl", "intitle", "intext", "inbody", "filetype", "ext", "related", "define", "cache", "lang", "region":
		return true
	}
	return false
}

// mapCoordinates は地図の URL の "35.6,139.7,15z" のような緯度・経度に一致する。
var mapCoordinates = regexp.MustCompile(`^[+-]?[0-9]{1,3}(?:\.[0-9]+)?(?:,|%2[Cc])[+-]?[0-9]{1,3}(?:\.[0-9]+)?(?:,|%2[Cc]|[/?#]|$)`)

// coordinatesFollow は s が緯度・経度で始まるなら true を返す。
// 同じ "@" が多くのコロンから調べられても線形時間で済むよう、先頭だけを調べる。
func coordinatesFollow(s string) bool {
	return mapCoordinates.MatchString(s[:min(len(s), 64)])
}

func isASCIIIdentStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_'
}

func isASCIIIdentPart(c byte) bool {
	return isASCIIIdentStart(c) || c >= '0' && c <= '9'
}

// exemptColons は認証情報の区切りとみなさないコロンの属性フラグ（colonFlag*）を返す。
// 対象は時刻（"10:30" など）、ホストのポート番号（"localhost:8080" "example.com:8080/api" "[::1]:8080"）、
// 角括弧で囲まれた IPv6 リテラルの内部、連絡語が続く列挙・バージョン表記（"1.2: contact" "1: email"）、
// 名前空間区切り（"std::vector"）、URL のパス・クエリ内部（"https://host/wiki/Help:Contents"）のコロン。
// ポート番号は 1〜65535 に限る（"first.last:123456" は対象外）。"@" の直後のホストのポート番号でも、
// 同じ語の後ろに別の "@" があれば（"alice@corp.com:8080/secret@b.example"）対象外とする。
func exemptColons(s string) []uint8 {
	n := len(s)
	flags := make([]uint8, n)
	wordStart, afterAt := 0, false
	identStart, identOK := 0, true
	lastDot := -1
	// 同じ語内の最後の "@" の位置を語単位でキャッシュし、線形時間を保つ。
	wordEnd, wordLastAt := -1, -1
	hasAtInWord := func(i int) bool {
		if i >= wordEnd {
			wordLastAt = -1
			j := i + 1
			for j < n {
				r, size := utf8.DecodeRuneInString(s[j:])
				if unicode.IsSpace(r) {
					break
				}
				if r == '@' {
					wordLastAt = j
				}
				j += size
			}
			wordEnd = j
		}
		return wordLastAt > i
	}
	// hostStart は cached から始まる語の先頭の "(" などの括弧・引用符を除いた位置、literalEnd はそこから始まる
	// IPv6 リテラルの閉じ括弧の位置（なければ -1）。語の最初のコロンで求め、同じ語の後のコロンでは使い回す。
	cached, hostStart, literalEnd := -1, 0, -1
	labelHost := false
	for i := 0; i < n; {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case unicode.IsSpace(r) || r == '/' || r == '@':
			wordStart, afterAt = i+size, r == '@'
			identStart, identOK = i+size, true
		case r == '.':
			lastDot = i
			identOK = false
		case r == '[':
			identOK = false
			if end := ipv6LiteralEnd(s, i); end >= 0 {
				for j := i; j < end; j++ {
					if s[j] == ':' {
						flags[j] |= colonFlagExempt
					}
				}
				// 閉じ括弧の位置から続ける（直後の ":8080" はポート番号として下で扱う）。
				i = end
				continue
			}
		case r == ':':
			// "std::vector" のような名前空間区切り（"::"）。認証文脈語（"user::..."）や "@" の直後は対象外。
			if !afterAt && i+1 < n && s[i+1] == ':' && i > identStart && identOK && !isAuthContextWord(s[identStart:i]) && i+2 < n && isASCIIIdentStart(s[i+2]) {
				flags[i] |= colonFlagExempt | colonFlagScope
				flags[i+1] |= colonFlagExempt | colonFlagScope
				identStart, identOK = i+2, true
				i += 2
				continue
			}
			identOK = false
			if cached != wordStart {
				cached, hostStart, literalEnd = wordStart, wordStart, -1
				for hostStart < i && strings.IndexByte("(<\"'", s[hostStart]) >= 0 {
					hostStart++
				}
				if hostStart < i && s[hostStart] == '[' {
					literalEnd = ipv6LiteralEnd(s, hostStart)
				}
				labelHost = singleLabelHost(s[hostStart:i])
			}
			// コロンの直前の語がポート番号を付けるホストらしい（ドットを含む、localhost、角括弧で囲まれた IPv6 リテラル）か。
			var portHost bool
			if hostStart < i && s[hostStart] == '[' {
				portHost = literalEnd == i-1
			} else {
				portHost = lastDot >= wordStart || labelHost
			}
			labelHost = false // 以後の同じ語の候補にはこのコロンが含まれる。
			next, _ := utf8.DecodeRuneInString(s[i+1:])
			if portHost && portFollows(s[i+1:]) && !(afterAt && hasAtInWord(i)) {
				flags[i] |= colonFlagExempt | colonFlagPort
				if afterAt {
					flags[i] |= colonFlagAtPort
				}
			} else if unicode.IsSpace(next) && isVersionWord(s[wordStart:i]) && isContactWord(firstWord(s[i+1:])) {
				flags[i] |= colonFlagExempt
			}
		default:
			if identOK {
				if size != 1 || (i == identStart && !isASCIIIdentStart(s[i])) || (i > identStart && !isASCIIIdentPart(s[i])) {
					identOK = false
				}
			}
		}
		if end := timeEnd(s, i); end >= 0 {
			for j := i; j < end; j++ {
				if s[j] == ':' {
					flags[j] |= colonFlagExempt
				}
			}
			identOK = false
			i = end
			continue
		}
		i += size
	}
	exemptURLPathColons(s, flags)
	return flags
}

// ipv6LiteralEnd は s[i:] が "[::1]" のような角括弧で囲まれた IPv6 リテラル（ゾーン付きを含む）で始まるなら
// 閉じ括弧の位置を、そうでなければ -1 を返す。ゾーン部（"%" の後ろ）は英数字と "._~-"、"%25" だけからなるものに限る
// （"[::1%user:secret@example.com]" "[::1% user:secret@example.com]" はリテラルとみなさない）。
// 閉じ括弧はリテラルに使える文字の並びの中だけで探し、"[" や空白で走査を止めるので、閉じ括弧のない "[" が
// 続いても入力全体で線形時間で済む。
func ipv6LiteralEnd(s string, i int) int {
	if i >= len(s) || s[i] != '[' {
		return -1
	}
	end := i + 1
	for end < len(s) && s[end] != ']' {
		if !isIPv6LiteralByte(s[end]) {
			return -1
		}
		end++
	}
	if end == len(s) {
		return -1
	}
	addr, zone, hasZone := strings.Cut(s[i+1:end], "%")
	if !strings.Contains(addr, ":") || net.ParseIP(addr) == nil || hasZone && !validZone(zone) {
		return -1
	}
	return end
}

// isIPv6LiteralByte は c が角括弧内の IPv6 リテラル（ゾーン付きを含む）に使える文字なら true を返す。
func isIPv6LiteralByte(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || strings.IndexByte(":.%_~-", c) >= 0
}

// validZone は IPv6 のゾーン部が空でなく、英数字と "._~-"、"%25" だけからなるなら true を返す。
func validZone(zone string) bool {
	if zone == "" {
		return false
	}
	for j := 0; j < len(zone); j++ {
		switch c := zone[j]; {
		case c == '%':
			if !strings.HasPrefix(zone[j:], "%25") {
				return false
			}
			j += len("%25") - 1
		case c == ':' || !isIPv6LiteralByte(c):
			return false
		}
	}
	return true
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

// schemeColonAt は s[i] のコロンが "https://" のようなスキームの区切りなら true を返す。
// "//" に続く権限部のコロン（"https://user://secret@example.com" の "user:"）はスキームの区切りとみなさない。
// 一方で "/web/2020/https://medium.com/@user/post" のように単一の "/" の直後に埋め込まれた http/https スキームは認める。
func schemeColonAt(s string, i int) bool {
	if !strings.HasPrefix(s[i:], "://") {
		return false
	}
	j := i
	for j > 0 && (s[j-1] < utf8.RuneSelf && (unicode.IsLetter(rune(s[j-1])) || unicode.IsDigit(rune(s[j-1]))) || strings.IndexByte("+.-", s[j-1]) >= 0) {
		j--
	}
	if !schemePrefix.MatchString(s[j:i]) {
		return false
	}
	if j == 0 || s[j-1] != '/' {
		return true
	}
	return IsNavigableScheme(s[j:i]) && (j < 2 || s[j-2] != '/')
}

// isAuthContextWord は URL の第1パスセグメントで空白をまたぐ認証情報とみなす語（user/login/auth 等）なら true を返す。
func isAuthContextWord(word string) bool {
	if len(word) == 0 || len(word) > 16 {
		return false
	}
	switch strings.ToLower(word) {
	case "user", "username", "uid", "usr",
		"login", "logon", "signin", "account", "acct",
		"auth", "oauth", "bearer", "basic",
		"admin", "root", "guest", "operator", "service", "svc",
		"pass", "passwd", "password", "pwd", "secret", "token",
		"key", "apikey", "api-key", "api_key", "cred", "creds", "credential", "credentials",
		"id", "client", "client_id", "client-id", "member":
		return true
	}
	return false
}

// HasAuthContextColon は、パスのいずれかのセグメントが "user:" のように認証文脈の語とコロンで始まるなら
// true を返す。パーセントエンコードは containsDecodedCredentials と同じく最大3回までデコードして調べる。
func HasAuthContextColon(path string) bool {
	for round := 0; ; round++ {
		for segment := range strings.SplitSeq(path, "/") {
			if i := strings.IndexAny(segment, ":\uff1a"); i >= 0 && isAuthContextWord(segment[:i]) {
				return true
			}
		}
		next := decodePercentOnce(path)
		if round == 3 || next == path {
			return false
		}
		path = next
	}
}

// exemptURLPathColons は "://" を含む語の中で、"://" の後ろで最初に現れる "/" "?" "#" より後ろのコロン
// （"https://en.wikipedia.org/wiki/Help:Contents" の "Help:"、クエリ・フラグメント内のコロンを含む）を
// exempt と weak に加える。weak のコロンは、同じ語の中の "@" か、第1パスセグメントが認証文脈の語の場合の
// 後続 "@" によって候補に戻る（credentialsIn の revoked）。
// 権限部のコロン（"https://user:secret@example.com" の "user:"）は候補のまま残す。
// 語の中に2つ目の "://" があれば、そこから先を新しい権限部として同様に扱う
// （"https://a.example/go?next=https://user:secret@b.example/" の "user:" は候補）。
func exemptURLPathColons(s string, flags []uint8) {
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
			slash := strings.IndexAny(s[authority:end], "/?#")
			if slash < 0 {
				break
			}
			path := authority + slash + 1
			next := end
			if n := strings.Index(s[path:end], "://"); n >= 0 {
				next = path + n
			}
			firstSegment := s[authority+slash] == '/'
			for j := path; j < next; j++ {
				if strings.ContainsRune("/?#", rune(s[j])) {
					firstSegment = false
				}
				if s[j] == ':' {
					flags[j] |= colonFlagExempt | colonFlagWeak
					if firstSegment && isAuthContextWord(s[path:j]) {
						flags[j] |= colonFlagFirstPath
					}
					firstSegment = false
				}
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

func singleLabelHost(s string) bool {
	if s == "" {
		return false
	}
	hasLetter := false
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
			hasLetter = true
		case c >= '0' && c <= '9', c == '-':
		default:
			return false
		}
	}
	return hasLetter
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

// portFollows は s が 1〜65535 のポート番号で始まり、その直後が numericTokenEnd と同じ境界なら true を返す。
func portFollows(s string) bool {
	digits := s[:len(s)-len(strings.TrimLeft(s, "0123456789"))]
	return numericTokenEnd(s) && validPort(digits)
}

// timeEnd は s[p:] が有効な時刻（"10:30" "10:30:00" "10:30am" "14:00-15:00" "10:30/11:30" "10:30:00Z" "10:30:00+09:00"
// "10:30:00Z-11:30:00Z" など）で始まり、
// その後ろが終端・空白・句読点（"!" "?" は空白か終端が続くときだけ）・"("・空白か終端が続く "-" "~"（"10:30- "）・
// 漢字やかななどの非ASCII文字（"から" "集合" "頃"）・全角チルダなら時刻の終わりの位置を、そうでなければ -1 を返す。
// 前は ASCII の英数字・"@" ":" "." と数字以外を境界とする（"会議10:30"）。ただし数字に続く "T"
// （"2026-12-31T10:30"）は境界とする。
func timeEnd(s string, p int) int {
	if p > 0 {
		prev, _ := utf8.DecodeLastRuneInString(s[:p])
		isoDate := prev == 'T' && p >= 2 && s[p-2] >= '0' && s[p-2] <= '9'
		if !isoDate && (unicode.IsDigit(prev) || prev < utf8.RuneSelf && (unicode.IsLetter(prev) || strings.ContainsRune("@:.", prev))) {
			return -1
		}
	}
	end := clockEnd(s, p)
	if end < 0 {
		return -1
	}
	end = zoneEnd(s, end)
	// "14:00-15:00" "10:30/11:30" "10:30:00Z-11:30:00Z" のような範囲
	if r, size := utf8.DecodeRuneInString(s[end:]); strings.ContainsRune("-~/〜～", r) {
		if e := clockEnd(s, end+size); e >= 0 {
			end = zoneEnd(s, e)
		}
	}
	if end == len(s) {
		return end
	}
	r, size := utf8.DecodeRuneInString(s[end:])
	if r < utf8.RuneSelf {
		if unicode.IsSpace(r) || strings.ContainsRune(",.;()]}\"'", r) {
			return end
		}
		// "10:30?secret@example.com" "10:30!my secret@example.com" は時刻とみなさない。
		if strings.ContainsRune("!?-~", r) {
			if next, _ := utf8.DecodeRuneInString(s[end+size:]); end+size == len(s) || unicode.IsSpace(next) {
				return end
			}
		}
		return -1
	}
	if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsLetter(r) || r == '～' {
		return end
	}
	return -1
}

// zoneEnd は s[end:] が UTC を表す "Z"（"10:30:00Z"）か "+09:00" のような UTC からの時差で始まれば、その後ろの位置を、
// そうでなければ end を返す（"-09:00" は timeEnd が範囲として扱う）。
func zoneEnd(s string, end int) int {
	if end < len(s) && s[end] == 'Z' {
		return end + 1
	}
	if end < len(s) && s[end] == '+' {
		if e := clockEnd(s, end+1); e >= 0 {
			return e
		}
	}
	return end
}

// containsTime は s のどこかに timeEnd が時刻とみなす部分があれば true を返す。
func containsTime(s string) bool {
	for p := 0; p < len(s); p++ {
		if timeEnd(s, p) >= 0 {
			return true
		}
	}
	return false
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
