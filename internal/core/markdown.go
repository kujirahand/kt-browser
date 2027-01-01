package core

import (
	"fmt"
	"html"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MarkdownToHTML は Markdown を HTML に変換する。KTB に埋め込んだ README を表示するためのもので、
// README で使う記法（見出し、段落、入れ子のない箇条書き、表、``` のコード、`コード`、**太字**、[文字](URL)）だけを扱う。
// link はリンク先の書き換えで、nil ならそのまま使う。
func MarkdownToHTML(src string, link func(string) string) string {
	return MarkdownTemplateToHTML(src, link, nil)
}

// MarkdownTemplateToHTML は MarkdownToHTML と同じ変換をし、{{$名前}} とだけ書かれた行を vars が返す HTML に置き換える。
// 書き誤りに気付けるよう、vars にない名前は文字のまま残す。
func MarkdownTemplateToHTML(src string, link func(string) string, vars map[string]func() string) string {
	if link == nil {
		link = func(s string) string { return s }
	}
	m := &markdown{link: link}
	// Windows でチェックアウトしてビルドすると、改行が CRLF になっている
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if v := mdVariable.FindStringSubmatch(trimmed); v != nil && vars[v[1]] != nil {
			m.closeList()
			m.out.WriteString(vars[v[1]]() + "\n")
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "```"):
			m.closeList()
			m.out.WriteString("<pre>")
			for i++; i < len(lines) && strings.TrimSpace(lines[i]) != "```"; i++ {
				m.out.WriteString(html.EscapeString(lines[i]) + "\n")
			}
			m.out.WriteString("</pre>\n")
		case trimmed == "":
			m.flush()
		case mdHeading.MatchString(line):
			m.closeList()
			h := mdHeading.FindStringSubmatch(line)
			fmt.Fprintf(&m.out, "<h%d id=\"%s\">%s</h%d>\n", len(h[1]), html.EscapeString(headingID(h[2])), m.inline(h[2]), len(h[1]))
		case strings.HasPrefix(trimmed, "|") && i+1 < len(lines) && mdTableRule.MatchString(lines[i+1]):
			m.closeList()
			m.out.WriteString("<table>")
			m.row(trimmed, "th")
			for i += 2; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|"); i++ {
				m.row(strings.TrimSpace(lines[i]), "td")
			}
			i--
			m.out.WriteString("</table>\n")
		case mdItem.MatchString(line):
			item := mdItem.FindStringSubmatch(line)
			tag := "ul"
			if item[1] != "-" && item[1] != "*" {
				tag = "ol"
			}
			m.flush()
			if m.list != tag {
				m.closeList()
				m.out.WriteString("<" + tag + ">\n")
				m.list = tag
			}
			m.item = true
			if tag == "ol" { // KTB は ol の番号を表示しないので、文字として残す
				m.text.WriteString(item[1])
				m.text.WriteByte(' ')
			}
			m.text.WriteString(item[2])
		default:
			if m.text.Len() == 0 && !strings.HasPrefix(line, " ") {
				m.closeList() // 空行の後の、字下げのない段落
			}
			m.joinLine(trimmed)
		}
	}
	m.closeList()
	return m.out.String()
}

var (
	mdVariable  = regexp.MustCompile(`^\{\{\s*\$([a-z]+)\s*\}\}$`)
	mdHeading   = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*$`)
	mdTableRule = regexp.MustCompile(`^\s*\|(\s*:?-+:?\s*\|)+\s*$`)
	mdItem      = regexp.MustCompile(`^([-*]|[0-9]+\.)\s+(.+)$`)
	// 記号を文字として見せる `コード` の中を、太字やリンクとみなさないよう、最初に書く
	mdInline = regexp.MustCompile("`([^`]+)`" + `|\*\*(.+?)\*\*|\[((?:[^\[\]` + "`" + `]|` + "`[^`]*`" + `)+)\]\(([^()\s]+)\)`)
)

type markdown struct {
	out  strings.Builder
	link func(string) string
	text strings.Builder // 長い段落でも、行を足すたびに全体をコピーしない
	item bool            // text は箇条書きの項目
	list string          // 開いている箇条書きの要素名
}

func (m *markdown) flush() {
	if m.text.Len() != 0 {
		tag := "p"
		if m.item {
			tag = "li"
		}
		fmt.Fprintf(&m.out, "<%s>%s</%s>\n", tag, m.inline(m.text.String()), tag)
	}
	m.text.Reset()
	m.item = false
}

func (m *markdown) closeList() {
	m.flush()
	if m.list != "" {
		m.out.WriteString("</" + m.list + ">\n")
		m.list = ""
	}
}

func (m *markdown) row(line, tag string) {
	const bar = "\x00" // "\|" は区切りではない
	line = strings.ReplaceAll(line, `\|`, bar)
	m.out.WriteString("<tr>")
	for _, cell := range strings.Split(strings.TrimSuffix(strings.TrimPrefix(line, "|"), "|"), "|") {
		fmt.Fprintf(&m.out, "<%s>%s</%s>", tag, m.inline(strings.ReplaceAll(strings.TrimSpace(cell), bar, "|")), tag)
	}
	m.out.WriteString("</tr>\n")
}

func (m *markdown) inline(s string) string {
	var b strings.Builder
	last := 0
	for _, at := range mdInline.FindAllStringSubmatchIndex(s, -1) {
		b.WriteString(html.EscapeString(s[last:at[0]]))
		last = at[1]
		switch {
		case at[2] >= 0:
			b.WriteString("<code>" + html.EscapeString(s[at[2]:at[3]]) + "</code>")
		case at[4] >= 0:
			b.WriteString("<strong>" + m.inline(s[at[4]:at[5]]) + "</strong>")
		default:
			fmt.Fprintf(&b, `<a href="%s">%s</a>`, html.EscapeString(m.link(s[at[8]:at[9]])), m.inline(s[at[6]:at[7]]))
		}
	}
	b.WriteString(html.EscapeString(s[last:]))
	return b.String()
}

// joinLine は段落の途中の改行をつなぐ。全角文字の間に空白を入れると、日本語の文の途中が空いて見える。
func (m *markdown) joinLine(line string) {
	if m.text.Len() != 0 {
		last, _ := utf8.DecodeLastRuneInString(m.text.String())
		first, _ := utf8.DecodeRuneInString(line)
		if RuneWidth(last) != 2 || RuneWidth(first) != 2 {
			m.text.WriteByte(' ')
		}
	}
	m.text.WriteString(line)
}

// headingID は GitHub と同じ規則で見出しの id を作る。例: "Main content and tables" は "main-content-and-tables"。
func headingID(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}
