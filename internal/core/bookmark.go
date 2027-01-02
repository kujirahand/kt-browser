package core

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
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
	ErrFrontPage        = i18n.Error("FrontPage の値は、引用符で囲んで1行に書いてください")
	ErrCursorMode       = i18n.Error("cursor_mode の値は true か false を書いてください")
	ErrSaveHistory      = i18n.Error("save_history の値は true か false を書いてください")
	ErrEditor           = i18n.Error("editor の値は \"nano\" か \"vim\" を書いてください")
	ErrShowRuby         = i18n.Error("show_ruby の値は true か false を書いてください")
	ErrPageOverlap      = i18n.Error("page_overlap の値は、0 から 100 までの整数で書いてください")
	ErrDownloadDir      = i18n.Error("download_dir の値は、引用符で囲んで1行に書いてください")
	ErrUserAgent        = i18n.Error("user_agent の値は、引用符で囲んで1行に書いてください")
	ErrAcceptLanguage   = i18n.Error("accept_language の値は、\"ja,en;q=0.8\" のように引用符で囲んで1行に書いてください")
	ErrTimeout          = i18n.Error("timeout の値は、1 から 3600 までの整数（秒）で書いてください")
	ErrProxy            = i18n.Error("設定ファイルの proxy を読み取れないため通信しません（例: \"http://127.0.0.1:8080\"）")
	ErrCookieFile       = i18n.Error("cookie_file の値は、引用符で囲んで1行に書いてください")
	ErrColor            = i18n.Error("色の指定は、引用符で囲んで1行に書いてください")
	ErrSearch           = i18n.Error("設定ファイルの [search] を読み取れません。検索先は \"https://example.com/?q=%s\" のように書いてください")
	ErrColorTable       = i18n.Error("設定ファイルの [color] を読み取れません")
)

// ColorConfig は設定ファイルの [color] にある色の指定。空文字は未指定を表す。
type ColorConfig struct {
	Theme                          string // 元にする配色の名前
	TextFG, TextBG                 string
	Link, LinkLabelFG, LinkLabelBG string
	HeadingFG, HeadingBG           string
	TopBarFG, TopBarBG             string
	BottomBarFG, BottomBarBG       string
	SelectionFG, SelectionBG       string
	MatchFG, MatchBG               string // 検索で見つかった語句
	CurrentMatchFG, CurrentMatchBG string // そのうち、今の候補
}

// field は設定の名前 name に対応する項目を返す。知らない名前なら nil。
func (c *ColorConfig) field(name string) *string {
	switch strings.ToLower(name) {
	case "theme":
		return &c.Theme
	case "text_fg":
		return &c.TextFG
	case "text_bg":
		return &c.TextBG
	case "link":
		return &c.Link
	case "link_label_fg":
		return &c.LinkLabelFG
	case "link_label_bg":
		return &c.LinkLabelBG
	case "heading_fg":
		return &c.HeadingFG
	case "heading_bg":
		return &c.HeadingBG
	case "top_bar_fg":
		return &c.TopBarFG
	case "top_bar_bg":
		return &c.TopBarBG
	case "bottom_bar_fg":
		return &c.BottomBarFG
	case "bottom_bar_bg":
		return &c.BottomBarBG
	case "selection_fg":
		return &c.SelectionFG
	case "selection_bg":
		return &c.SelectionBG
	case "match_fg":
		return &c.MatchFG
	case "match_bg":
		return &c.MatchBG
	case "current_match_fg":
		return &c.CurrentMatchFG
	case "current_match_bg":
		return &c.CurrentMatchBG
	}
	return nil
}

// Bookmark は設定ファイル（TOML）の [bookmark] にある `0 = {"title" = "…", "url" = "…", "memo" = "…"}` の1行。
type Bookmark struct {
	Title, URL, Memo string
}

// configFile は設定ファイルを行に分けたもの。利用者が書いたコメントやほかの設定を壊さないよう、TOML として
// 組み立て直さずに、[bookmark] の中の行と、[color] の theme だけを書き換える。
type configFile struct {
	lines   []string // 改行を含む
	header  int      // "[bookmark]" の行。なければ -1
	entries []bookmarkLine
	next    int // 次に追加するブックマークの番号。使われている番号より大きい
	last    int // [bookmark] の最後の項目が終わる行。項目がなければ header

	frontPage      string       // [ui] の FrontPage
	badFrontPage   bool         // FrontPage が、1行に書いた文字列でない
	cursorMode     bool         // [ui] の cursor_mode
	badCursorMode  bool         // cursor_mode が true / false でない
	noHistory      bool         // [ui] の save_history が false
	badSaveHistory bool         // save_history が true / false でない
	hideRuby       bool         // [ui] の show_ruby が false
	badShowRuby    bool         // show_ruby が true / false でない
	editor         string       // [ui] の editor
	badEditor      bool         // editor が "nano" でも "vim" でもない
	pageOverlap    int          // [ui] の page_overlap
	badPageOverlap bool         // page_overlap が 0〜maxPageOverlap の整数でない
	downloadDir    string       // [ui] の download_dir
	badDownloadDir bool         // download_dir が、1行に書いた文字列でない
	userAgent      string       // [http] の user_agent
	badUserAgent   bool         // user_agent が、1行に書いた文字列でないか制御文字を含む
	acceptLanguage string       // [http] の accept_language
	badLanguage    bool         // accept_language が、1行に書いた文字列でないか、使えない文字を含む
	timeout        int          // [http] の timeout（秒）。0 は未指定
	badTimeout     bool         // timeout が 1〜maxTimeoutSeconds の整数でない
	proxy          *url.URL     // [http] の proxy
	badProxy       bool         // proxy が、1行に書いたプロキシの URL でない
	cookieFile     string       // [http] の cookie_file
	badCookieFile  bool         // cookie_file が、1行に書いた文字列でない
	search         SearchConfig // [search] の検索先
	badSearch      bool         // [search] に、検索先として使えない値がある
	colors         ColorConfig  // [color] の色の指定
	badColor       bool         // [color] の値が、1行に書いた文字列でない
	colorHeader    int          // "[color]" の行。なければ -1
	colorRoot      int          // 最初の見出しより前の `color.link = "…"` のような行。なければ -1
	badColorTable  bool         // `color = {…}` や [[color]] があり、[color] を加えると重複する
	theme          themeValue   // [color] の theme
}

// themeValue は theme の値の位置。lines[line][start:end] が、引用符を含む値。
type themeValue struct {
	line, start, end int // line はなければ -1
	bad              bool
}

type bookmarkLine struct {
	line, number int
	Bookmark
}

// parseConfig は src を読む。書き換えると壊すおそれのある形なら、エラーを返す。
func parseConfig(src string) (*configFile, error) {
	c := &configFile{header: -1, last: -1, pageOverlap: DefaultPageOverlap, colorHeader: -1, colorRoot: -1, theme: themeValue{line: -1}}
	table, root := false, true                // [bookmark] の中か、最初の見出しより前か
	ui, color, httpSec := false, false, false // [ui]・[color]・[http] の中か
	search := false                           // [search] の中か
	quote, depth := "", 0                     // 行をまたいで開いている文字列の引用符と、括弧の数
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
			ui = keys[0] == "ui" && len(keys) == 1 && !array
			color = keys[0] == "color" && len(keys) == 1 && !array
			if color {
				c.colorHeader = n
			} else if keys[0] == "color" && len(keys) == 1 {
				c.badColorTable = true
			}
			httpSec = keys[0] == "http" && len(keys) == 1 && !array
			search = keys[0] == "search" && len(keys) == 1 && !array
			if keys[0] == "search" && !search {
				c.badSearch = true
			}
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
		if name := keys[len(keys)-1]; strings.EqualFold(name, "FrontPage") && (ui && len(keys) == 1 || root && len(keys) == 2 && keys[0] == "ui") {
			value, after, ok := parseConfigString(rest)
			c.frontPage, c.badFrontPage = strings.TrimSpace(value), !ok || !blankOrComment(after)
		}
		if name := keys[len(keys)-1]; strings.EqualFold(name, "cursor_mode") && (ui && len(keys) == 1 || root && len(keys) == 2 && keys[0] == "ui") {
			value, ok := parseConfigBool(rest)
			c.cursorMode, c.badCursorMode = value, !ok
		}
		if name := keys[len(keys)-1]; strings.EqualFold(name, "save_history") && (ui && len(keys) == 1 || root && len(keys) == 2 && keys[0] == "ui") {
			value, ok := parseConfigBool(rest)
			c.noHistory, c.badSaveHistory = !value, !ok
		}
		if name := keys[len(keys)-1]; strings.EqualFold(name, "show_ruby") && (ui && len(keys) == 1 || root && len(keys) == 2 && keys[0] == "ui") {
			value, ok := parseConfigBool(rest)
			c.hideRuby, c.badShowRuby = !value, !ok
		}
		if name := keys[len(keys)-1]; strings.EqualFold(name, "editor") && (ui && len(keys) == 1 || root && len(keys) == 2 && keys[0] == "ui") {
			value, after, ok := parseConfigString(rest)
			c.editor = strings.ToLower(strings.TrimSpace(value))
			c.badEditor = !ok || !blankOrComment(after) || c.editor != "nano" && c.editor != "vim"
		}
		if name := keys[len(keys)-1]; strings.EqualFold(name, "page_overlap") && (ui && len(keys) == 1 || root && len(keys) == 2 && keys[0] == "ui") {
			value, _, _ := strings.Cut(rest, "#")
			n, err := strconv.ParseUint(strings.TrimSpace(value), 10, 31)
			c.pageOverlap, c.badPageOverlap = int(n), err != nil || n > maxPageOverlap
		}
		if name := keys[len(keys)-1]; strings.EqualFold(name, "download_dir") && (ui && len(keys) == 1 || root && len(keys) == 2 && keys[0] == "ui") {
			value, after, ok := parseConfigString(rest)
			c.downloadDir, c.badDownloadDir = strings.TrimSpace(value), !ok || !blankOrComment(after)
		}
		if name := keys[len(keys)-1]; strings.EqualFold(name, "user_agent") && (httpSec && len(keys) == 1 || root && len(keys) == 2 && keys[0] == "http") {
			value, after, ok := parseConfigString(rest)
			trimmed := strings.TrimSpace(value)
			if !ok || !blankOrComment(after) || hasHeaderControl(trimmed) {
				c.userAgent, c.badUserAgent = "", true
			} else {
				c.userAgent, c.badUserAgent = trimmed, false
			}
		}
		if name := keys[len(keys)-1]; strings.EqualFold(name, "accept_language") && (httpSec && len(keys) == 1 || root && len(keys) == 2 && keys[0] == "http") {
			value, after, ok := parseConfigString(rest)
			c.acceptLanguage = strings.TrimSpace(value)
			c.badLanguage = !ok || !blankOrComment(after) || strings.ContainsFunc(c.acceptLanguage, notLanguageChar)
		}
		if name := keys[len(keys)-1]; strings.EqualFold(name, "timeout") && (httpSec && len(keys) == 1 || root && len(keys) == 2 && keys[0] == "http") {
			value, _, _ := strings.Cut(rest, "#")
			n, err := strconv.ParseUint(strings.TrimSpace(value), 10, 31)
			c.timeout, c.badTimeout = int(n), err != nil || n < 1 || n > maxTimeoutSeconds
		}
		if name := keys[len(keys)-1]; strings.EqualFold(name, "proxy") && (httpSec && len(keys) == 1 || root && len(keys) == 2 && keys[0] == "http") {
			value, after, ok := parseConfigString(rest)
			var err error
			c.proxy, err = parseProxyURL(strings.TrimSpace(value))
			c.badProxy = !ok || !blankOrComment(after) || err != nil
		}
		if root && len(keys) == 1 && keys[0] == "http" && strings.Contains(strings.ToLower(rest), "proxy") {
			c.badProxy = true // http = {proxy = "…"} の形は読まない。黙って直接つながないよう、誤りとして扱う
		}
		if name := keys[len(keys)-1]; strings.EqualFold(name, "cookie_file") && (httpSec && len(keys) == 1 || root && len(keys) == 2 && keys[0] == "http") {
			value, after, ok := parseConfigString(rest)
			c.cookieFile, c.badCookieFile = strings.TrimSpace(value), !ok || !blankOrComment(after)
		}
		if search || root && keys[0] == "search" {
			c.addSearch(keys, rest, search)
		}
		if root && keys[0] == "color" {
			if len(keys) == 1 || quote != "" || depth > 0 { // 値が次の行に続くなら、すぐ後に行を加えられない
				c.badColorTable = true
			} else {
				c.colorRoot = n
			}
		}
		if color && len(keys) == 1 || root && len(keys) == 2 && keys[0] == "color" {
			if dst := c.colors.field(keys[len(keys)-1]); dst != nil {
				value, after, ok := parseConfigString(rest)
				if !ok || !blankOrComment(after) {
					*dst, c.badColor = "", true
				} else {
					*dst = strings.TrimSpace(value)
				}
				if dst == &c.colors.Theme {
					start := len(strings.TrimRightFunc(line, unicode.IsSpace)) - len(rest) // rest は行末の空白を除いた残り
					c.theme = themeValue{line: n, start: start, end: start + len(rest) - len(after), bad: !ok || !blankOrComment(after)}
				}
			}
		}
		if !table {
			continue
		}
		c.last = n
		number, err := strconv.ParseUint(keys[0], 10, 31)
		if err != nil {
			continue
		}
		c.next = max(c.next, int(number)+1) // ブックマークとして読めない行の番号とも、重ならないようにする
		if b, ok := parseBookmarkTable(rest); ok && len(keys) == 1 {
			c.entries = append(c.entries, bookmarkLine{n, int(number), b})
		}
	}
	if quote != "" || depth > 0 {
		return nil, ErrConfigSyntax
	}
	return c, nil
}

// parseBookmarkTable は `{"title" = "…", "url" = "…"}` を読む。"url" がないか、文字列でない値があれば false を返す。
// TOML では "=" で区切るが、JSON のように ":" で書いたものも読む。
func parseBookmarkTable(s string) (Bookmark, bool) {
	var b Bookmark
	s, ok := cutIf(s, "{", true)
	for ok {
		if rest, end := cutIf(s, "}", true); end {
			return b, b.URL != "" && blankOrComment(rest)
		}
		keys, rest, valid := parseConfigKey(s)
		if !valid || len(keys) > 1 {
			break
		}
		if s, ok = cutIf(rest, "=", true); !ok {
			if s, ok = cutIf(rest, ":", true); !ok {
				break
			}
		}
		value, rest, valid := parseConfigString(strings.TrimLeft(s, " \t"))
		if !valid {
			break
		}
		switch keys[0] {
		case "title":
			b.Title = value
		case "url":
			b.URL = value
		case "memo":
			b.Memo = value
		}
		if s, ok = cutIf(rest, ",", true); !ok {
			_, ok = cutIf(rest, "}", true)
			s = rest
		}
	}
	return Bookmark{}, false
}

func cutIf(s, prefix string, ok bool) (string, bool) {
	rest, found := strings.CutPrefix(strings.TrimLeft(s, " \t"), prefix)
	return rest, ok && found
}

func blankOrComment(s string) bool {
	s = strings.TrimSpace(s)
	return s == "" || s[0] == '#'
}

// parseConfigBool は先頭の真偽値（true か false）を読み、後ろに余分な文字がなければ ok=true を返す。
func parseConfigBool(s string) (bool, bool) {
	if rest, ok := strings.CutPrefix(s, "true"); ok && (rest == "" || rest[0] == ' ' || rest[0] == '\t' || rest[0] == '#') {
		return true, blankOrComment(rest)
	}
	if rest, ok := strings.CutPrefix(s, "false"); ok && (rest == "" || rest[0] == ' ' || rest[0] == '\t' || rest[0] == '#') {
		return false, blankOrComment(rest)
	}
	return false, false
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

// ParseBookmarks は設定ファイルの内容 src から、ブックマークを番号の順に返す。
func ParseBookmarks(src string) ([]Bookmark, error) {
	c, err := parseConfig(src)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(c.entries, func(a, b bookmarkLine) int { return a.number - b.number })
	var list []Bookmark
	for _, e := range c.entries {
		list = append(list, e.Bookmark)
	}
	return list, nil
}

// ParseFrontPage は設定ファイルの内容 src から、起動直後に開くページ（[ui] の FrontPage）を返す。なければ空文字。
func ParseFrontPage(src string) (string, error) {
	c, err := parseConfig(src)
	if err == nil && c.badFrontPage {
		err = ErrFrontPage
	}
	if err != nil {
		return "", err
	}
	return c.frontPage, nil
}

// ParseCursorMode は設定ファイルの内容 src から、カーソルモードを既定にするか（[ui] の cursor_mode）を返す。なければ false。
func ParseCursorMode(src string) (bool, error) {
	c, err := parseConfig(src)
	if err == nil && c.badCursorMode {
		err = ErrCursorMode
	}
	if err != nil {
		return false, err
	}
	return c.cursorMode, nil
}

// ParseSaveHistory は設定ファイルの内容 src から、閲覧履歴をファイルに残すか（[ui] の save_history）を返す。なければ true。
// 残さない指定を読めないまま保存しないよう、ファイル全体を読めないときも、save_history を書いた形跡があればエラーにする。
func ParseSaveHistory(src string) (bool, error) {
	c, err := parseConfig(src)
	if err != nil {
		if strings.Contains(strings.ToLower(src), "save_history") {
			return false, err
		}
		return true, nil
	}
	if c.badSaveHistory {
		return false, ErrSaveHistory
	}
	return !c.noHistory, nil
}

// ParseShowRuby は設定ファイルの内容 src から、ルビを表示するか（[ui] の show_ruby）を返す。なければ true。
func ParseShowRuby(src string) (bool, error) {
	c, err := parseConfig(src)
	if err == nil && c.badShowRuby {
		err = ErrShowRuby
	}
	if err != nil {
		return true, err
	}
	return !c.hideRuby, nil
}

// ParseEditor は設定ファイルの内容 src から、textarea の編集の操作（[ui] の editor）を返す。"nano" か "vim" で、なければ "nano"。
func ParseEditor(src string) (string, error) {
	c, err := parseConfig(src)
	if err == nil && c.badEditor {
		err = ErrEditor
	}
	if err != nil {
		return "", err
	}
	if c.editor == "" {
		return "nano", nil
	}
	return c.editor, nil
}

const (
	// DefaultPageOverlap は、ページ送りで前の画面から残す行数の既定値。
	DefaultPageOverlap = 1

	maxPageOverlap = 100
)

// ParsePageOverlap は設定ファイルの内容 src から、ページ送りで前の画面から残す行数（[ui] の page_overlap）を返す。
// なければ DefaultPageOverlap。
func ParsePageOverlap(src string) (int, error) {
	c, err := parseConfig(src)
	if err == nil && c.badPageOverlap {
		err = ErrPageOverlap
	}
	if err != nil {
		return 0, err
	}
	return c.pageOverlap, nil
}

// ParseDownloadDir は設定ファイルの内容 src から、ダウンロード先（[ui] の download_dir）を返す。なければ空文字。
func ParseDownloadDir(src string) (string, error) {
	c, err := parseConfig(src)
	if err == nil && c.badDownloadDir {
		err = ErrDownloadDir
	}
	if err != nil {
		return "", err
	}
	return c.downloadDir, nil
}

// ParseUserAgent は設定ファイルの内容 src から、[http] の user_agent を返す。なければ空文字。
func ParseUserAgent(src string) (string, error) {
	c, err := parseConfig(src)
	if err == nil && c.badUserAgent {
		err = ErrUserAgent
	}
	if err != nil {
		return "", err
	}
	return c.userAgent, nil
}

// maxTimeoutSeconds は timeout に指定できる最大の秒数。
const maxTimeoutSeconds = 3600

// notLanguageChar は "ja,en-US;q=0.8, *;q=0.1" のような Accept-Language の値に使わない文字なら true を返す。
func notLanguageChar(r rune) bool {
	return r > unicode.MaxASCII || !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("-,;=.* ", r)
}

// parseProxyURL は proxy の値を読む。空なら nil を返す。値はパスワードを含みうるので、エラーに入れない。
func parseProxyURL(value string) (*url.URL, error) {
	if value == "" {
		return nil, nil
	}
	u, err := url.Parse(value)
	if err != nil {
		return nil, ErrProxy
	}
	check := *u
	switch u.Scheme {
	case "socks5", "socks5h":
		check.Scheme = "http" // ホストとポートの調べ方は同じ
	case "http", "https":
	default: // "127.0.0.1:8080" のような、スキームのないものも含む
		return nil, ErrProxy
	}
	if ValidateURL(&check) != nil {
		return nil, ErrProxy
	}
	return u, nil
}

// ParseAcceptLanguage は設定ファイルの内容 src から、[http] の accept_language を返す。なければ空文字。
func ParseAcceptLanguage(src string) (string, error) {
	c, err := parseConfig(src)
	if err == nil && c.badLanguage {
		err = ErrAcceptLanguage
	}
	if err != nil {
		return "", err
	}
	return c.acceptLanguage, nil
}

// ParseTimeout は設定ファイルの内容 src から、ページの取得の期限（[http] の timeout）を返す。なければ 0。
func ParseTimeout(src string) (time.Duration, error) {
	c, err := parseConfig(src)
	if err == nil && c.badTimeout {
		err = ErrTimeout
	}
	if err != nil {
		return 0, err
	}
	return time.Duration(c.timeout) * time.Second, nil
}

// proxyLine は proxy を指定する行。TOML として読めないファイルに、指定があるかどうかを調べるのに使う。
var proxyLine = regexp.MustCompile(`(?im)^[ \t]*(["']?http["']?[ \t]*\.[ \t]*)?["']?proxy["']?[ \t]*=`)

// ParseProxy は設定ファイルの内容 src から、プロキシの URL（[http] の proxy）を返す。なければ nil。
// ParseCookieFile と同じく、ファイル全体を読めないときは、proxy を書いた形跡があるときだけエラーにする。
func ParseProxy(src string) (*url.URL, error) {
	c, err := parseConfig(src)
	if err != nil {
		if proxyLine.MatchString(src) {
			return nil, ErrProxy
		}
		return nil, nil
	}
	if c.badProxy {
		return nil, ErrProxy
	}
	return c.proxy, nil
}

// addSearch は [search] の1行を読む。inside は [search] の中なら true、"search.w = …" の形なら false。
func (c *configFile) addSearch(keys []string, rest string, inside bool) {
	if !inside {
		keys = keys[1:]
	}
	value, after, ok := parseConfigString(rest)
	value = strings.TrimSpace(value)
	if !ok || !blankOrComment(after) || len(keys) != 1 || keys[0] == "" || strings.ContainsFunc(keys[0], unicode.IsSpace) || !validSearchURL(value) {
		c.badSearch = true
		return
	}
	if keys[0] == "default" {
		c.search.Default = value
		return
	}
	if c.search.Prefixes == nil {
		c.search.Prefixes = map[string]string{}
	}
	c.search.Prefixes[keys[0]] = value
}

// searchLine は [search] を指定する行。proxyLine と同じく、TOML として読めないファイルを調べるのに使う。
var searchLine = regexp.MustCompile(`(?im)^[ \t]*\[?[ \t]*["']?search["']?[ \t]*[\].=]`)

// ParseSearch は設定ファイルの内容 src から、検索先（[search]）を返す。既定と違う検索先に語句を送ってしまわないよう、
// 1つでも読めない値があればエラーにする。ファイル全体を読めないときは、ParseProxy と同じく扱う。
func ParseSearch(src string) (SearchConfig, error) {
	c, err := parseConfig(src)
	if err != nil {
		if searchLine.MatchString(src) {
			return SearchConfig{}, ErrSearch
		}
		return SearchConfig{}, nil
	}
	if c.badSearch {
		return SearchConfig{}, ErrSearch
	}
	return c.search, nil
}

// ParseCookieFile は設定ファイルの内容 src から、Cookie の保存先（[http] の cookie_file）を返す。なければ空文字。
// ほかの設定と違い、指定を読めないまま既定の場所に保存すると、ログイン情報が意図しない場所に残る。そこで、
// ファイル全体を読めないときも、cookie_file を書いた形跡があればエラーにする。形跡がなければ、今までどおり既定の場所を使わせる。
func ParseCookieFile(src string) (string, error) {
	c, err := parseConfig(src)
	if err != nil {
		if strings.Contains(strings.ToLower(src), "cookie_file") {
			return "", err
		}
		return "", nil
	}
	if c.badCookieFile {
		return "", ErrCookieFile
	}
	return c.cookieFile, nil
}

// hasHeaderControl は HTTP ヘッダー値に含められない制御文字があれば true を返す。
func hasHeaderControl(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

// ParseColors は設定ファイルの内容 src から、[color] の色の指定を返す。
// 文字列でない項目があるときは、読めた項目とともに ErrColor を返す。
func ParseColors(src string) (ColorConfig, error) {
	c, err := parseConfig(src)
	if err != nil {
		return ColorConfig{}, err
	}
	if c.badColor {
		return c.colors, ErrColor
	}
	return c.colors, nil
}

// endLastLine は、行を加えられるよう最後の行に改行を付け、このファイルの改行文字を返す。
func (c *configFile) endLastLine() string {
	eol := "\n"
	if len(c.lines) > 0 && strings.HasSuffix(c.lines[0], "\r\n") {
		eol = "\r\n"
	}
	if n := len(c.lines); n > 0 && !strings.HasSuffix(c.lines[n-1], "\n") {
		c.lines[n-1] += eol
	}
	return eol
}

// SetTheme は src の [color] の theme を name にした内容を返す。同じ行のコメントと、ほかの行は変えない。
func SetTheme(src, name string) (string, error) {
	c, err := parseConfig(src)
	if err != nil {
		return "", err
	}
	value := quoteConfigString(name)
	if t := c.theme; t.line >= 0 {
		if t.bad {
			return "", ErrColor
		}
		line := c.lines[t.line]
		c.lines[t.line] = line[:t.start] + value + line[t.end:]
		return strings.Join(c.lines, ""), nil
	}
	if c.badColorTable {
		return "", ErrColorTable
	}
	eol := c.endLastLine()
	switch {
	case c.colorHeader >= 0:
		c.lines = slices.Insert(c.lines, c.colorHeader+1, "theme = "+value+eol)
	case c.colorRoot >= 0: // `color.link = "…"` があるのに [color] を加えると、TOML として重複する
		c.lines = slices.Insert(c.lines, c.colorRoot+1, "color.theme = "+value+eol)
	default:
		if strings.TrimSpace(src) != "" {
			c.lines = append(c.lines, eol)
		}
		c.lines = append(c.lines, "[color]"+eol, "theme = "+value+eol)
	}
	return strings.Join(c.lines, ""), nil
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
	eol := c.endLastLine()
	entry := fmt.Sprintf(`%d = {"title" = %s, "url" = %s, "memo" = %s}`, c.next,
		quoteConfigString(b.Title), quoteConfigString(b.URL), quoteConfigString(b.Memo)) + eol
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

// RemoveBookmark は src から target のブックマークを除いた内容を返す。残りの番号は変えない。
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
