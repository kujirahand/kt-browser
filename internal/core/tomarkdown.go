package core

import (
	"bytes"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/kujirahand/kt-browser/internal/i18n"
)

// maxMarkdownBytes は HTMLToMarkdown の出力の上限。深い引用の中の行には、深さの分だけ "> " が付いて増えるため。
const maxMarkdownBytes = 32 << 20

var (
	errMarkdownDepth = i18n.Error("入れ子が深いため Markdown に変換できません。:save-text で保存してください")
	errMarkdownSize  = i18n.Error("ページが大きすぎるため Markdown に変換できません。:save-text で保存してください")
)

// HTMLToMarkdown は、RenderPage が表示するのと同じ範囲（opts の ContentOnly と Images で決まる）を Markdown にする。
// フォームの欄は、利用者が入れた値をファイルに残さないよう省く。途中で欠けたものを正しい内容として渡さないよう、
// 上限を超えたらエラーにする。showURL は、リンクの URL を出力する前に通す（パスワードの伏字）。
func HTMLToMarkdown(src []byte, page *url.URL, opts RenderOptions, showURL func(string) string) (string, error) {
	return htmlToMarkdown(src, page, opts, showURL, maxRenderWork)
}

func htmlToMarkdown(src []byte, page *url.URL, opts RenderOptions, showURL func(string) string, work int) (string, error) {
	doc, err := html.ParseWithOptions(bytes.NewReader(src), html.ParseOptionEnableScripting(false))
	if err != nil {
		return "", errMarkdownDepth
	}
	base := documentBase(doc, page)
	forms, refs := collectForms(src, doc, page, base)
	root := doc
	if opts.ContentOnly {
		root = contentRoot(doc, opts.Images, forms, refs)
	}
	rd := &renderer{base: base, work: &work, dataTables: map[*html.Node]bool{}, fieldRefs: refs, forms: forms, backgrounds: collectBackgrounds(doc, opts.Stylesheets)}
	if base != nil {
		rd.baseLen = len(base.String())
	}
	w := &mdWriter{images: map[string]bool{}, rd: rd, showURL: showURL, contentOnly: opts.ContentOnly, hideRuby: opts.HideRuby}
	w.children(root)
	w.flush()
	if rd.stopped || w.full {
		return "", errMarkdownSize
	}
	return w.out.String(), nil
}

// mdWriter は木を1回たどって Markdown を書く。段落の文字は text にため、段落の終わりで行頭の記号と一緒に書き出す。
type mdWriter struct {
	rd          *renderer // 処理量の上限、リンクの解決、表の種類の判定に使う
	showURL     func(string) string
	contentOnly bool
	hideRuby    bool
	images      map[string]bool // 書いた画像の URL

	out  strings.Builder
	full bool // 出力が上限に達した

	prefix      string // 行頭に付ける、引用の "> " と、リストの字下げ
	first       string // 次の行にだけ prefix の代わりに付ける "- " など。なければ空
	blank       bool   // 次の行の前を空ける
	blankPrefix string
	listDepth   int

	text     []byte
	space    bool // 次の文字の前に空白を入れる
	lead     bool // text の前に空白があった
	inline   int  // 1行にまとめる所（見出し・リンク・表のセル）の中
	inLink   bool
	inTable  bool
	marks    string // 開いている強調の記号
	lastMark string // text の markEnd までが、この記号で閉じた強調
	markEnd  int

	skipSpace bool // <ruby> を始めてから、まだ文字を書いていない
	rubyDepth int  // 辿っている <ruby> の深さ
	rubyStart int  // <ruby> を始めたときの text の長さ
	rubyEnd   int  // text の rubyEnd までが、<rt> の括弧で終わっている（0 なら終わっていない）
	inNote    bool // <rt> か <rtc> の中
}

// ---- 行の書き出し ----

func (w *mdWriter) write(s string) {
	if w.out.Len()+len(s) > maxMarkdownBytes {
		w.full = true
		return
	}
	w.out.WriteString(s)
}

// needBlank は次の行の前を空ける。引用の前後の空行に ">" を付けないよう、外側の行頭の記号を使う。
func (w *mdWriter) needBlank() {
	if !w.blank || len(w.prefix) < len(w.blankPrefix) {
		w.blankPrefix = w.prefix
	}
	w.blank = true
}

// lines は1つのまとまりを書き出す。リストの項目の最初のもの以外は、前の段落の続きにならないよう空行を挟む。
func (w *mdWriter) lines(lines ...string) {
	if w.first == "" {
		w.needBlank()
	}
	if w.blank && w.out.Len() > 0 {
		w.write(strings.TrimRight(w.blankPrefix, " ") + "\n")
	}
	w.blank = false
	for _, line := range lines {
		head := w.prefix
		if w.first != "" {
			head, w.first = w.first, ""
		}
		if line == "" {
			head = strings.TrimRight(head, " ")
		}
		w.write(head + line + "\n")
	}
}

// flush はためた文字を段落として書き出す。
func (w *mdWriter) flush() {
	if w.inline > 0 {
		w.space = true
		return
	}
	text := strings.TrimRight(string(w.text), "\n")
	w.text, w.space, w.lead, w.lastMark = w.text[:0], false, false, ""
	w.rubyStart, w.rubyEnd = 0, 0
	if text == "" {
		return
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = escapeLineStart(line)
		if i < len(lines)-1 {
			lines[i] += "  " // 行末の2つの空白は、段落の中の改行
		}
	}
	w.lines(lines...)
}

// nest は、中の最初の行に first、ほかの行に rest を付け足して fn を実行する。
func (w *mdWriter) nest(first, rest string, fn func()) {
	savedPrefix, savedFirst := w.prefix, w.first
	head := savedFirst
	if head == "" {
		head = savedPrefix
	}
	w.first, w.prefix = head+first, savedPrefix+rest
	fn()
	w.flush()
	w.prefix = savedPrefix
	if w.first != "" { // 中身がなかった
		w.first = savedFirst
	}
}

// ---- 文字 ----

func (w *mdWriter) put(s string) {
	if s == "" {
		return
	}
	if w.space {
		switch {
		case len(w.text) == 0:
			w.lead = true
		case w.text[len(w.text)-1] != '\n':
			w.text = append(w.text, ' ')
		}
		w.space = false
	}
	w.text = append(w.text, s...)
	w.skipSpace = false
}

func (w *mdWriter) addText(s string) {
	if !w.rd.chargeWork(len(s)) {
		return
	}
	prev := ' '
	for i, r := range s {
		switch {
		case unicode.IsSpace(r):
			w.space = w.space || !w.skipSpace
		case unicode.IsControl(r):
			continue
		default:
			next, _ := utf8First(s[i+len(string(r)):])
			if needsEscape(r, prev, next, w.inTable) {
				w.put(`\`)
			}
			w.put(string(r))
		}
		prev = r
	}
}

func utf8First(s string) (rune, bool) {
	for _, r := range s {
		return r, true
	}
	return ' ', false
}

// needsEscape は、文字 r が Markdown の記号として働くなら true を返す。読みにくくならないよう、"snake_case" の "_" や
// "a & b" の "&" のように、記号にならないものはそのままにする。
func needsEscape(r, prev, next rune, table bool) bool {
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	switch r {
	case '\\', '`', '*', '[', ']', '<':
		return true
	case '_':
		return !word(prev) || !word(next)
	case '~':
		return prev == '~' || next == '~'
	case '&':
		return word(next) || next == '#'
	case '|':
		return table
	}
	return false
}

// escapeLineStart は、行頭にあるために見出しやリストになる記号を打ち消す。
func escapeLineStart(line string) string {
	rest := strings.TrimLeft(line, "0123456789")
	if n := len(line) - len(rest); n > 0 {
		if n <= 9 && rest != "" && (rest[0] == '.' || rest[0] == ')') && (len(rest) == 1 || rest[1] == ' ') {
			return line[:n] + `\` + rest
		}
		return line
	}
	if line == "" {
		return line
	}
	switch c := line[0]; c {
	case '>':
		return `\` + line
	case '#':
		if s := strings.TrimLeft(line, "#"); s == "" || s[0] == ' ' {
			return `\` + line
		}
	case '-', '+', '=':
		if len(line) == 1 || line[1] == ' ' || strings.Trim(line, string(c)+" ") == "" {
			return `\` + line
		}
	}
	return line
}

// capture は fn が加える文字を、1行にまとめて返す。前後の空白は、lead と trail に分ける。
func (w *mdWriter) capture(fn func()) (text string, lead, trail bool) {
	saved, savedSpace, savedLead, savedMark, savedEnd := w.text, w.space, w.lead, w.lastMark, w.markEnd
	savedStart, savedRuby := w.rubyStart, w.rubyEnd
	w.rubyStart, w.rubyEnd = 0, 0
	w.text, w.space, w.lead, w.lastMark = nil, false, false, ""
	w.inline++
	fn()
	w.inline--
	text, lead, trail = string(w.text), w.lead, w.space
	w.text, w.space, w.lead, w.lastMark, w.markEnd = saved, savedSpace, savedLead, savedMark, savedEnd
	w.rubyStart, w.rubyEnd = savedStart, savedRuby
	w.rd.chargeWork(len(text)) // 入れ子の数だけ写すので、処理量に数える
	return text, lead, trail
}

// wrap は fn が加える文字を open と end で囲む。記号の内側に空白があると効かないので、空白は外に出す。
func (w *mdWriter) wrap(open, end string, fn func()) {
	text, lead, trail := w.capture(fn)
	w.space = w.space || lead
	if text != "" {
		w.put(open + text + end)
	}
	w.space = w.space || trail
}

// emphasis は "**" などで囲む。続けて同じ記号で囲まれた "<b>a</b><b>b</b>" は、"**a****b**" とせずにつなげる。
func (w *mdWriter) emphasis(n *html.Node, mark string) {
	if strings.Contains(w.marks, "("+mark+")") || w.contains(n, isMarkdownBlock) { // 閉じ忘れた <b> がページ全体を囲むこともある
		w.children(n)
		return
	}
	saved := w.marks
	w.marks += "(" + mark + ")"
	text, lead, trail := w.capture(func() { w.children(n) })
	w.marks = saved
	w.space = w.space || lead
	if text != "" {
		if w.lastMark == mark && w.markEnd == len(w.text) && !w.space {
			w.text = append(w.text[:len(w.text)-len(mark)], text+mark...)
		} else {
			w.put(mark + text + mark)
		}
		w.lastMark, w.markEnd = mark, len(w.text)
	}
	w.space = w.space || trail
}

// contains は n の中に match に合う要素があれば true を返す。
func (w *mdWriter) contains(n *html.Node, match func(atom.Atom) bool) bool {
	return findFirst(n, w.rd.depth, func(c *html.Node) bool {
		return c != n && (match(c.DataAtom) || !w.rd.consumeWork())
	}, func(*html.Node) bool { return false }) != nil && !w.rd.stopped
}

func isMarkdownBlock(a atom.Atom) bool {
	return isFallbackBlock(a) || isFallbackBlankBlock(a) || isStructure(a) || headingLevel(a) > 0 || a == atom.Li || a == atom.Hr
}

// isStructure は、1行にまとめると読めなくなる要素なら true を返す。
func isStructure(a atom.Atom) bool {
	return a == atom.Pre || a == atom.Table || a == atom.Ul || a == atom.Ol
}

// ---- 要素 ----

func (w *mdWriter) children(n *html.Node) {
	if !w.full && w.rd.canWalk() {
		w.background(n)
	}
	for c := n.FirstChild; c != nil && !w.full && w.rd.canWalk(); c = c.NextSibling {
		w.rd.depth++
		w.node(c)
		w.rd.depth--
	}
}

func (w *mdWriter) node(n *html.Node) {
	if !w.rd.consumeWork() {
		return
	}
	switch n.Type {
	case html.TextNode:
		w.addText(n.Data)
		return
	case html.ElementNode:
	default:
		return
	}
	switch n.DataAtom {
	case atom.Head, atom.Title, atom.Script, atom.Style, atom.Template:
		return
	case atom.Noscript, atom.Nav, atom.Header, atom.Footer, atom.Aside:
		if w.contentOnly {
			if n.DataAtom == atom.Header {
				w.headerHeadings(n)
			}
			return
		}
	}
	if _, ok := w.rd.fieldRefs[n]; ok {
		w.space = true
		return
	}
	if level := headingLevel(n.DataAtom); level > 0 {
		w.heading(n, level)
		return
	}
	if w.rubyDepth > 0 {
		switch n.DataAtom {
		case atom.Rp:
			return
		case atom.Rt, atom.Rtc:
			w.rubyNote(n)
			return
		}
	}
	switch n.DataAtom {
	case atom.Ruby:
		w.ruby(n)
	case atom.A:
		w.link(n)
	case atom.Img:
		w.image(n)
	case atom.B, atom.Strong:
		w.emphasis(n, "**")
	case atom.I, atom.Em:
		w.emphasis(n, "*")
	case atom.Del, atom.S, atom.Strike:
		w.emphasis(n, "~~")
	case atom.Code, atom.Kbd, atom.Samp, atom.Tt:
		w.code(n)
	case atom.Br:
		switch {
		case w.inline > 0:
			w.space = true
		case len(w.text) > 0 && w.text[len(w.text)-1] != '\n':
			w.text, w.space = append(w.text, '\n'), false
		default: // 続けて書いた <br> は、段落の区切り
			w.flush()
		}
	case atom.Hr:
		w.flush()
		if w.inline == 0 {
			w.lines("---")
			w.needBlank()
		}
	case atom.P:
		w.flush()
		w.children(n)
		w.flush()
		if w.inline == 0 {
			w.needBlank()
		}
	case atom.Blockquote:
		w.flush()
		if w.inline > 0 {
			w.children(n)
			w.flush()
			return
		}
		if w.first == "" {
			w.needBlank()
		}
		w.nest("> ", "> ", func() { w.children(n) })
		w.needBlank()
	case atom.Ul, atom.Ol:
		w.list(n)
	case atom.Li: // リストの外にある項目
		w.item(n, "- ")
	case atom.Pre:
		w.pre(n)
	case atom.Table:
		w.table(n)
	case atom.Tr, atom.Td, atom.Th:
		w.flush()
		w.children(n)
		w.flush()
	default:
		if isFallbackBlock(n.DataAtom) {
			w.flush()
			w.children(n)
			w.flush()
			return
		}
		w.children(n)
	}
}

// headerHeadings は renderer.headerHeadings と同じく、<header> の中の見出しだけを出す。
func (w *mdWriter) headerHeadings(n *html.Node) {
	for c := n.FirstChild; c != nil && w.rd.canWalk(); c = c.NextSibling {
		if c.Type != html.ElementNode || !w.rd.consumeWork() {
			continue
		}
		w.rd.depth++
		switch {
		case headingLevel(c.DataAtom) > 0:
			w.node(c)
		case !hiddenInContent(c.DataAtom):
			w.headerHeadings(c)
		}
		w.rd.depth--
	}
}

func (w *mdWriter) heading(n *html.Node, level int) {
	w.flush()
	text, _, _ := w.capture(func() { w.children(n) })
	if w.inline > 0 {
		w.put(text)
		w.space = true
		return
	}
	if text == "" {
		return
	}
	if strings.HasSuffix(text, "#") { // "# C #" の終わりの "#" は、見出しを閉じる記号になる
		text = text[:len(text)-1] + `\#`
	}
	w.lines(strings.Repeat("#", level) + " " + text)
	w.needBlank()
}

func (w *mdWriter) list(n *html.Node) {
	w.flush()
	if w.inline > 0 {
		w.children(n)
		w.flush()
		return
	}
	w.background(n)
	w.flush()
	number := 0
	if n.DataAtom == atom.Ol {
		number = 1
		if s, ok := attr(n, "start"); ok {
			if v, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && v >= 0 && v < 1e8 {
				number = v
			}
		}
	}
	// 1 以外で始まる番号は、空行がないと前の段落の続きになる
	if w.first == "" && (w.listDepth == 0 || number != 1 && n.DataAtom == atom.Ol) {
		w.needBlank()
	}
	w.listDepth++
	for c := n.FirstChild; c != nil && !w.full && w.rd.canWalk(); c = c.NextSibling {
		w.rd.depth++
		if c.DataAtom != atom.Li {
			w.node(c)
		} else if w.rd.consumeWork() {
			marker := "- "
			if n.DataAtom == atom.Ol {
				marker = strconv.Itoa(number) + ". "
				number++
			}
			w.item(c, marker)
		}
		w.rd.depth--
	}
	w.listDepth--
	w.flush()
	if w.listDepth == 0 {
		w.needBlank()
	}
}

func (w *mdWriter) item(n *html.Node, marker string) {
	w.flush()
	if w.inline > 0 {
		w.children(n)
		w.flush()
		return
	}
	w.nest(marker, strings.Repeat(" ", len(marker)), func() { w.children(n) })
}

// target は href をリンク先として書ける形で返す。
func (w *mdWriter) target(href string) (string, bool) {
	if strings.TrimSpace(href) == "" || len(href) > maxURLBytes {
		return "", false
	}
	target, ok := w.rd.resolve(href)
	if !ok {
		return "", false
	}
	return mdURLEscaper.Replace(w.showURL(target)), true
}

// "(" などは、Markdown のリンク先の終わりと間違えられる
var mdURLEscaper = strings.NewReplacer("(", "%28", ")", "%29", "<", "%3C", ">", "%3E", " ", "%20", `\`, "%5C", "|", "%7C")

func (w *mdWriter) link(n *html.Node) {
	href, ok := w.rd.attr(n, "href")
	if !ok || w.inLink {
		w.children(n)
		return
	}
	target, ok := w.target(href)
	if !ok {
		w.children(n)
		return
	}
	w.inLink = true
	defer func() { w.inLink = false }()
	if w.inline == 0 && w.contains(n, isStructure) { // 表やリストを囲むリンクは、中身の後に URL を書く
		w.children(n)
		w.flush()
		w.lines("<" + target + ">")
		return
	}
	text, lead, trail := w.capture(func() { w.children(n) })
	if text == "" {
		text = mdLabelEscaper.Replace(target)
	}
	w.space = w.space || lead
	w.put("[" + text + "](" + target + ")")
	w.space = w.space || trail
}

var mdLabelEscaper = strings.NewReplacer("[", `\[`, "]", `\]`, "*", `\*`, "_", `\_`, "`", "\\`")

func (w *mdWriter) image(n *html.Node) {
	alt, hasAlt := attr(n, "alt")
	if alt == "" && hasAlt && !w.inLink { // 飾りの画像
		return
	}
	src := ""
	for _, name := range []string{"src", "data-src"} { // renderer.imageURL と同じ
		if s, _ := attr(n, name); src == "" {
			src, _ = w.target(s)
		}
	}
	if src == "" {
		w.addText(alt)
		return
	}
	w.images[src] = true
	text, _, _ := w.capture(func() { w.addText(alt) })
	w.put("![" + text + "](" + src + ")")
}

// rawText は <pre> や <code> の中の文字を、そのまま集める。
func (w *mdWriter) rawText(n *html.Node) string {
	var b bytes.Buffer
	ruby, noteEnd := w.rubyDepth, 0
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil && w.rd.canWalk(); c = c.NextSibling {
			if !w.rd.consumeWork() || !w.rd.chargeWork(len(c.Data)) {
				return
			}
			switch {
			case c.Type == html.TextNode:
				b.WriteString(strings.Map(func(r rune) rune {
					if unicode.IsControl(r) && r != '\n' && r != '\t' {
						return -1
					}
					return r
				}, c.Data))
			case c.DataAtom == atom.Br:
				b.WriteByte('\n')
			case c.DataAtom == atom.Script || c.DataAtom == atom.Style || c.DataAtom == atom.Template:
			case ruby > 0 && (c.DataAtom == atom.Rp || w.hideRuby && isRubyNote(c.DataAtom)):
			default:
				w.rd.depth++
				switch {
				case c.DataAtom == atom.Ruby:
					ruby++
					walk(c)
					ruby--
					noteEnd = 0
				case ruby > 0 && isRubyNote(c.DataAtom) && !w.inNote:
					noteEnd = w.rawNote(&b, c, noteEnd, func() { walk(c) })
				default:
					walk(c)
				}
				w.rd.depth--
			}
		}
	}
	walk(n)
	return b.String()
}

// codeFence は、text の中のどの "`" の並びよりも長い、least 個以上の "`" を返す。
func codeFence(text string, least int) string {
	longest, run := 0, 0
	for i := range len(text) {
		if text[i] == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	return strings.Repeat("`", max(longest+1, least))
}

func (w *mdWriter) code(n *html.Node) {
	if w.contains(n, func(a atom.Atom) bool { return a == atom.A || a == atom.Img || isMarkdownBlock(a) }) {
		w.children(n) // リンクを残すほうを優先する
		return
	}
	w.codeSpan(w.rawText(n))
}

func (w *mdWriter) codeSpan(raw string) {
	text := strings.Join(strings.Fields(raw), " ")
	if text == "" {
		w.space = w.space || raw != ""
		return
	}
	fence := codeFence(text, 1)
	if text[0] == '`' || text[len(text)-1] == '`' {
		text = " " + text + " "
	}
	if w.inTable {
		text = strings.ReplaceAll(text, "|", `\|`)
	}
	w.put(fence + text + fence)
}

func (w *mdWriter) pre(n *html.Node) {
	w.flush()
	text := w.rawText(n)
	if w.inline > 0 {
		w.codeSpan(text)
		w.space = true
		return
	}
	if strings.TrimSpace(text) == "" {
		return
	}
	w.lines(codeBlock(text, codeLanguage(n))...)
	w.needBlank()
}

func codeBlock(text, language string) []string {
	fence := codeFence(text, 3)
	lines := append([]string{fence + language}, strings.Split(strings.TrimRight(text, "\n"), "\n")...)
	return append(lines, fence)
}

// CodeBlock は text を、そのまま表示される Markdown のコードブロックにする。
func CodeBlock(text, language string) string {
	return strings.Join(codeBlock(text, language), "\n") + "\n"
}

// codeLanguage は <pre class="language-go"> か <pre><code class="language-go"> の言語名を返す。
func codeLanguage(pre *html.Node) string {
	for _, n := range []*html.Node{pre, pre.FirstChild} {
		if n == nil {
			continue
		}
		class, _ := attr(n, "class")
		for _, c := range strings.Fields(class[:min(len(class), 1000)]) {
			if lang, ok := strings.CutPrefix(c, "language-"); ok && lang != "" && !strings.ContainsFunc(lang, func(r rune) bool {
				return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("+-#.", r)
			}) {
				return lang
			}
		}
	}
	return ""
}

// table はデータの表を Markdown の表にする。配置用の表は、セルを順に普通の段落として出す。
func (w *mdWriter) table(n *html.Node) {
	w.flush()
	for _, part := range w.rd.tableParts(n) {
		w.background(part)
	}
	w.flush()
	if w.inline > 0 || !w.rd.isDataTable(n) {
		w.children(n)
		w.flush()
		return
	}
	var rows [][]string
	head := false
	columns, size := 0, 0
	carried := map[int]int{} // rowspan で続くセルの列から、残りの行数
	var group *html.Node
	w.rd.eachTableChild(n, func(c, parent *html.Node) {
		if c.DataAtom != atom.Tr {
			w.node(c) // caption など
			w.flush()
			return
		}
		if parent != group {
			group = parent
			clear(carried)
		}
		var row []string
		content, allHeads := false, true
		skip := func() {
			for carried[len(row)] > 0 {
				carried[len(row)]--
				row = append(row, "")
				size += 3
			}
		}
		for td := c.FirstChild; td != nil && w.rd.canWalk() && len(row) < maxAlignColumns; td = td.NextSibling {
			if td.DataAtom != atom.Td && td.DataAtom != atom.Th {
				continue
			}
			skip()
			w.inTable = true
			w.rd.depth++
			text, _, _ := w.capture(func() { w.children(td) })
			w.rd.depth--
			w.inTable = false
			content = content || text != ""
			allHeads = allHeads && td.DataAtom == atom.Th
			down := spanAttr(td, "rowspan")
			if down == 0 { // 表の最後まで
				down = MaxLines
			}
			for i := range min(max(spanAttr(td, "colspan"), 1), maxColspan) {
				if down > 1 {
					carried[len(row)] = down - 1
				}
				if i > 0 {
					text = ""
				}
				row = append(row, text)
				size += len(text) + 3
			}
		}
		skip()
		if !content || size > maxMarkdownBytes {
			w.full = w.full || size > maxMarkdownBytes
			return
		}
		if len(rows) == 0 {
			head = allHeads || parent.DataAtom == atom.Thead
		}
		rows = append(rows, row)
		columns = max(columns, len(row))
	})
	if len(rows) == 0 {
		return
	}
	if !head { // Markdown の表には列名の行が必要
		rows = slices.Insert(rows, 0, nil)
	}
	for len(rows[0]) < columns {
		rows[0] = append(rows[0], "")
	}
	lines := make([]string, 0, len(rows)+1)
	for i, row := range rows {
		lines = append(lines, "| "+strings.Join(row, " | ")+" |")
		if i == 0 {
			lines = append(lines, "|"+strings.Repeat(" --- |", columns))
		}
	}
	w.lines(lines...)
	w.needBlank()
}
