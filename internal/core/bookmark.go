package core

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kujirahand/kt-browser/internal/i18n"
)

// MaxBookmarks は保存するブックマークの件数の上限。
const MaxBookmarks = 2000

var (
	ErrBookmarkExists   = i18n.Error("すでにブックマークにあります")
	ErrNoBookmark       = i18n.Error("ブックマークにありません")
	ErrTooManyBookmarks = i18n.Error("ブックマークが多すぎるため追加できません")
	ErrConfigSyntax     = i18n.Error("設定ファイルの形式が正しくありません")
	ErrBookmarkTable    = i18n.Error("設定ファイルの [bookmark] を読み取れません")
)

// Bookmark は設定ファイル（TOML）の [bookmark] にある `"URL" = "題名"` の1行。
type Bookmark struct {
	URL, Title string
}

// configFile は設定ファイルを行に分けたもの。利用者が書いたコメントやほかの設定を壊さないよう、TOML として
// 組み立て直さずに、[bookmark] の中の行だけを足し引きする。
type configFile struct {
	lines   []string // 改行を含む
	header  int      // "[bookmark]" の行。なければ -1
	entries []bookmarkLine
	last    int // [bookmark] の最後の項目が終わる行。項目がなければ header
}

type bookmarkLine struct {
	line int
	Bookmark
}

// parseConfig は src を読む。書き換えると壊すおそれのある形なら、エラーを返す。
func parseConfig(src string) (*configFile, error) {
	c := &configFile{header: -1, last: -1}
	table, root := false, true // [bookmark] の中か、最初の見出しより前か
	quote, depth := "", 0      // 行をまたいで開いている文字列の引用符と、括弧の数
	for line := range strings.Lines(src) {
		n := len(c.lines)
		c.lines = append(c.lines, line)
		text := line
		if n == 0 {
			text = strings.TrimPrefix(text, "\ufeff")
		}
		text = strings.TrimSpace(text)
		if quote != "" || depth > 0 { // 複数行の値の続き。中にある "[bookmark]" は見出しではない
			var ok bool
			if quote, depth, ok = scanValue(text, quote, depth); !ok {
				return nil, ErrConfigSyntax
			}
			if table {
				c.last = n
			}
			continue
		}
		if text == "" || text[0] == '#' {
			continue
		}
		if text[0] == '[' {
			root = false
			inner, array := strings.CutPrefix(text[1:], "[")
			keys, rest, ok := parseConfigKey(inner)
			end := "]"
			if array {
				end = "]]"
			}
			if rest, ok = cutIf(rest, end, ok); !ok || !blankOrComment(rest) {
				return nil, ErrConfigSyntax
			}
			table = keys[0] == "bookmark"
			if table {
				if array || len(keys) > 1 || c.header >= 0 {
					return nil, ErrBookmarkTable
				}
				c.header, c.last = n, n
			}
			continue
		}
		keys, rest, ok := parseConfigKey(text)
		if rest, ok = cutIf(rest, "=", ok); !ok {
			return nil, ErrConfigSyntax
		}
		if root && keys[0] == "bookmark" { // bookmark = {…} など。[bookmark] を足すと重複する
			return nil, ErrBookmarkTable
		}
		rest = strings.TrimSpace(rest)
		if quote, depth, ok = scanValue(rest, "", 0); !ok || rest == "" {
			return nil, ErrConfigSyntax
		}
		if !table {
			continue
		}
		c.last = n
		if title, after, ok := parseConfigString(rest); ok && len(keys) == 1 && blankOrComment(after) {
			c.entries = append(c.entries, bookmarkLine{n, Bookmark{URL: keys[0], Title: title}})
		}
	}
	if quote != "" || depth > 0 {
		return nil, ErrConfigSyntax
	}
	return c, nil
}

func cutIf(s, prefix string, ok bool) (string, bool) {
	rest, found := strings.CutPrefix(strings.TrimLeft(s, " \t"), prefix)
	return rest, ok && found
}

func blankOrComment(s string) bool {
	s = strings.TrimSpace(s)
	return s == "" || s[0] == '#'
}

// scanValue は値の1行を読み、行の終わりで開いている複数行の文字列の引用符と、括弧の数を返す。
func scanValue(s, quote string, depth int) (string, int, bool) {
	for {
		if quote != "" {
			end := closingQuote(s, quote)
			if end < 0 {
				return quote, depth, len(quote) == 3 // 1行の文字列は行をまたがない
			}
			s, quote = s[end:], ""
		}
		i := strings.IndexAny(s, "\"'#[]{}")
		if i < 0 || s[i] == '#' {
			return "", depth, true
		}
		switch s[i] {
		case '[', '{':
			depth++
		case ']', '}':
			if depth--; depth < 0 {
				return "", 0, false
			}
		default:
			quote = s[i : i+1]
			if triple := strings.Repeat(quote, 3); strings.HasPrefix(s[i:], triple) {
				quote = triple
			}
			i += len(quote) - 1
		}
		s = s[i+1:]
	}
}

// closingQuote は文字列を閉じる quote の直後の位置を返す。なければ -1。
func closingQuote(s, quote string) int {
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && quote[0] == '"' {
			i++
		} else if strings.HasPrefix(s[i:], quote) {
			end := i + len(quote)
			for n := 0; len(quote) == 3 && n < 2 && end < len(s) && s[end] == quote[0]; n++ {
				end++ // 三重引用符の文字列は、最後に引用符を2つまで含められる
			}
			return end
		}
	}
	return -1
}

// parseConfigKey は先頭の `a."b".c` のようなキーを読み、残りの文字列を返す。
func parseConfigKey(s string) (keys []string, rest string, ok bool) {
	for {
		s = strings.TrimLeft(s, " \t")
		var key string
		if s != "" && (s[0] == '"' || s[0] == '\'') {
			if key, s, ok = parseConfigString(s); !ok {
				return nil, "", false
			}
		} else {
			n := 0
			for n < len(s) && (s[n] == '_' || s[n] == '-' || s[n] >= '0' && s[n] <= '9' || s[n]|0x20 >= 'a' && s[n]|0x20 <= 'z') {
				n++
			}
			if n == 0 {
				return nil, "", false
			}
			key, s = s[:n], s[n:]
		}
		keys = append(keys, key)
		if rest, ok = cutIf(s, ".", true); !ok {
			return keys, s, true
		}
		s = rest
	}
}

// parseConfigString は先頭の1行の文字列（"…" か '…'）を読み、残りの文字列を返す。
func parseConfigString(s string) (value, rest string, ok bool) {
	if s == "" || (s[0] != '"' && s[0] != '\'') || strings.HasPrefix(s, `"""`) || strings.HasPrefix(s, "'''") {
		return "", "", false
	}
	end := closingQuote(s[1:], s[:1])
	if end < 0 {
		return "", "", false
	}
	body, rest := s[1:end], s[end+1:]
	if s[0] == '\'' {
		return body, rest, true
	}
	var b strings.Builder
	for {
		i := strings.IndexByte(body, '\\')
		if i < 0 {
			b.WriteString(body)
			return b.String(), rest, true
		}
		b.WriteString(body[:i])
		c := body[i+1] // 閉じる引用符より前なので、"\" の後には必ず1文字ある
		body = body[i+2:]
		if n := strings.IndexByte("btnfr\"\\", c); n >= 0 {
			b.WriteByte("\b\t\n\f\r\"\\"[n])
			continue
		}
		digits := map[byte]int{'u': 4, 'U': 8}[c]
		if digits == 0 || len(body) < digits {
			return "", "", false
		}
		r, err := strconv.ParseUint(body[:digits], 16, 32)
		if err != nil || r > utf8.MaxRune || !utf8.ValidRune(rune(r)) {
			return "", "", false
		}
		b.WriteRune(rune(r))
		body = body[digits:]
	}
}

func quoteConfigString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s { // 不正な UTF-8 は U+FFFD になる
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < ' ' || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// ParseBookmarks は設定ファイルの内容 src から、ブックマークを書かれた順に返す。
func ParseBookmarks(src string) ([]Bookmark, error) {
	c, err := parseConfig(src)
	if err != nil {
		return nil, err
	}
	var list []Bookmark
	for _, e := range c.entries {
		list = append(list, e.Bookmark)
	}
	return list, nil
}

// AddBookmark は src の [bookmark] の最後に b を加えた内容を返す。[bookmark] がなければ、ファイルの末尾に作る。
func AddBookmark(src string, b Bookmark) (string, error) {
	c, err := parseConfig(src)
	if err != nil {
		return "", err
	}
	if slices.ContainsFunc(c.entries, func(e bookmarkLine) bool { return e.URL == b.URL }) {
		return "", ErrBookmarkExists
	}
	if len(c.entries) >= MaxBookmarks {
		return "", ErrTooManyBookmarks
	}
	eol := "\n"
	if len(c.lines) > 0 && strings.HasSuffix(c.lines[0], "\r\n") {
		eol = "\r\n"
	}
	if n := len(c.lines); n > 0 && !strings.HasSuffix(c.lines[n-1], "\n") {
		c.lines[n-1] += eol
	}
	entry := quoteConfigString(b.URL) + " = " + quoteConfigString(b.Title) + eol
	if c.header < 0 {
		if strings.TrimSpace(src) != "" {
			c.lines = append(c.lines, eol)
		}
		c.lines = append(c.lines, "[bookmark]"+eol, entry)
	} else {
		// 後ろの空行やコメントは次の見出しのものかもしれないので、最後の項目のすぐ後に入れる
		c.lines = slices.Insert(c.lines, c.last+1, entry)
	}
	return strings.Join(c.lines, ""), nil
}

// RemoveBookmark は src から target のブックマークを除いた内容を返す。
func RemoveBookmark(src, target string) (string, error) {
	c, err := parseConfig(src)
	if err != nil {
		return "", err
	}
	found := false
	for _, e := range c.entries {
		if e.URL == target {
			c.lines[e.line], found = "", true
		}
	}
	if !found {
		return "", ErrNoBookmark
	}
	return strings.Join(c.lines, ""), nil
}
