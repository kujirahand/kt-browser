package core

import (
	"fmt"
	"io"
	"net/url"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// 描画の安全上限。極端に深い・大きいページで時間やメモリを使い切らないようにする。
const (
	// MaxLines は1ページの表示行数の上限。超えた分は打ち切る。
	MaxLines = 100000

	maxDepth = 512   // 要素を辿る深さの上限（超えた部分は表示しない）
	maxLinks = 10000 // リンク番号を振る数の上限（超えたリンクは通常テキスト）

	maxPreCells      = 4096    // <pre> の1行の展開後の表示幅・セル数の上限（超えた分は切り捨て）
	maxURLBytes      = 8192    // 解決後のリンクURLの最大バイト数（超えたリンクは通常テキスト）
	maxTotalURLBytes = 4 << 20 // 保持するリンクURLの総バイト数の上限（超えたリンクは通常テキスト）
)

// Page は描画済みのページ。
type Page struct {
	Title string
	Lines []Line
	Links []Link
}

// Line は表示1行分のテキストと、その行に含まれるリンク範囲。
type Line struct {
	Text  string
	Links []LinkSpan
}

// LinkSpan は行内のリンク範囲。Start/End は表示桁（0始まり、End は含まない）。
type LinkSpan struct {
	Start int
	End   int
	Index int // Link.Index に対応するリンク番号
}

// Link はページ内の辿れるリンク。Index は1始まりの表示番号。
type Link struct {
	Index int
	URL   string
	Text  string
}

// cell は描画前の1文字。link はリンク番号（0 ならリンク外）。
type cell struct {
	r    rune
	link int
}

type renderer struct {
	base        *url.URL
	width       int
	contentOnly bool

	lines    []Line
	links    []Link
	urlBytes int // links に保持している URL の総バイト数

	runs   []cell // 組み立て中の段落
	prefix string // 段落1行目の行頭文字列
	indent string // 折り返し行の行頭文字列

	skipSpace   bool // 直後の空白を捨てる（リンク番号の直後など）
	linkCur     int
	linkPending bool // リンク番号を出したがまだ本文がない
	linkText    strings.Builder

	pre       int
	inline    int // 表の行の中など、ブロック要素でも改行しない
	listDepth int
	depth     int // 辿っている要素の深さ
}

// Render は HTML を解析してテキスト表示用の Page を作る。
// 相対リンクは文書内の最初の <base href>（なければ base）を基準に解決する。
// contentOnly が true のときは <main> があればそれだけを表示し、なければ本文全体を表示する。
// どちらの場合もナビゲーション・ヘッダー・フッター・サイドバー・フォーム等は除去する。
// width が 0 以下なら折り返さない。
func Render(r io.Reader, base *url.URL, contentOnly bool, width int) (*Page, error) {
	doc, err := html.ParseWithOptions(r, html.ParseOptionEnableScripting(false))
	if err != nil {
		return nil, err
	}
	rd := &renderer{base: documentBase(doc, base), width: width, contentOnly: contentOnly}
	root := doc
	if contentOnly {
		// article は記事一覧で複数並ぶことがあるので、1つだけに絞り込むことはしない
		if n := findFirst(doc, 0, func(n *html.Node) bool { return n.DataAtom == atom.Main }, skipForMain); n != nil {
			root = n
		}
	}
	rd.walkChildren(root)
	rd.flush()

	lines := rd.lines
	if len(lines) > MaxLines {
		lines = lines[:MaxLines]
	}
	for len(lines) > 0 && lines[0].Text == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1].Text == "" {
		lines = lines[:len(lines)-1]
	}
	return &Page{Title: extractTitle(doc), Lines: lines, Links: rd.links}, nil
}

func extractTitle(doc *html.Node) string {
	n := findElement(doc, atom.Title)
	if n == nil {
		return ""
	}
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// documentBase は相対リンクの解決基準を返す。最初の <base href> を docURL で解決したものを使い、
// <base href> がない・http/https として辿れない場合は docURL のまま返す。
func documentBase(doc *html.Node, docURL *url.URL) *url.URL {
	n := findFirst(doc, 0, func(n *html.Node) bool {
		_, ok := attr(n, "href")
		return n.DataAtom == atom.Base && ok
	}, skipForBase)
	if n == nil {
		return docURL
	}
	href, _ := attr(n, "href")
	u, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return docURL
	}
	if docURL != nil {
		u = docURL.ResolveReference(u)
	}
	if !IsNavigableScheme(u.Scheme) || u.Host == "" {
		return docURL
	}
	return u
}

func findElement(n *html.Node, a atom.Atom) *html.Node {
	return findFirst(n, 0, func(n *html.Node) bool { return n.DataAtom == a }, nil)
}

// skipForMain は本文候補（<main>）を探すときに子孫へ入らない要素なら true を返す。
func skipForMain(n *html.Node) bool {
	return n.DataAtom == atom.Head || skipForBase(n)
}

// skipForBase は <base href> を探すときに子孫へ入らない要素なら true を返す。
// base は通常 head の中にあるので、head は除外しない。
func skipForBase(n *html.Node) bool {
	switch n.DataAtom {
	case atom.Nav, atom.Header, atom.Footer, atom.Aside, atom.Script, atom.Style,
		atom.Form, atom.Template, atom.Noscript:
		return true
	}
	return false
}

// findFirst は文書順で最初に match を満たす HTML 要素を返す。maxDepth より深い部分は探さない。
// skip が nil でなければ、skip を満たす要素の子孫は探さない。
func findFirst(n *html.Node, depth int, match, skip func(*html.Node) bool) *html.Node {
	if n.Type == html.ElementNode && n.Namespace == "" {
		if match(n) {
			return n
		}
		if skip != nil && skip(n) {
			return nil
		}
	}
	if depth >= maxDepth {
		return nil
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findFirst(c, depth+1, match, skip); found != nil {
			return found
		}
	}
	return nil
}

func attr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Namespace == "" && a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

func headingLevel(a atom.Atom) int {
	switch a {
	case atom.H1:
		return 1
	case atom.H2:
		return 2
	case atom.H3:
		return 3
	case atom.H4:
		return 4
	case atom.H5:
		return 5
	case atom.H6:
		return 6
	}
	return 0
}

func (rd *renderer) walkChildren(n *html.Node) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		rd.walk(c)
	}
}

func (rd *renderer) walk(n *html.Node) {
	if rd.depth >= maxDepth || len(rd.lines) >= MaxLines {
		return
	}
	rd.depth++
	rd.walkNode(n)
	rd.depth--
}

func (rd *renderer) walkNode(n *html.Node) {
	switch n.Type {
	case html.TextNode:
		rd.addText(n.Data)
		return
	case html.DocumentNode:
		rd.walkChildren(n)
		return
	case html.ElementNode:
	default:
		return
	}

	switch n.DataAtom {
	case atom.Head, atom.Title, atom.Script, atom.Style, atom.Template:
		return
	case atom.Noscript, atom.Nav, atom.Header, atom.Footer, atom.Aside, atom.Form:
		if rd.contentOnly {
			return
		}
	}

	if rd.pre > 0 {
		switch n.DataAtom {
		case atom.A, atom.Br, atom.Img:
		default:
			rd.walkChildren(n)
			return
		}
	}

	if level := headingLevel(n.DataAtom); level > 0 {
		rd.heading(n, level)
		return
	}

	switch n.DataAtom {
	case atom.A:
		rd.anchor(n)
	case atom.Img:
		if rd.linkCur != 0 {
			if alt, _ := attr(n, "alt"); alt != "" {
				rd.addText(alt)
			}
		}
	case atom.Br:
		rd.lineBreak()
	case atom.P, atom.Blockquote:
		rd.block(n, true)
	case atom.Address, atom.Article, atom.Aside, atom.Caption, atom.Dd, atom.Details,
		atom.Div, atom.Dl, atom.Dt, atom.Fieldset, atom.Figcaption, atom.Figure,
		atom.Footer, atom.Form, atom.Header, atom.Hr, atom.Main, atom.Nav,
		atom.Noscript, atom.Section, atom.Summary:
		rd.block(n, false)
	case atom.Ul, atom.Ol:
		rd.list(n)
	case atom.Li:
		rd.listItem(n)
	case atom.Pre:
		rd.preformatted(n)
	case atom.Table:
		rd.block(n, true)
	case atom.Tr:
		rd.tableRow(n)
	default:
		rd.walkChildren(n)
	}
}

func (rd *renderer) block(n *html.Node, blank bool) {
	if rd.inline > 0 {
		rd.addText(" ")
		rd.walkChildren(n)
		rd.addText(" ")
		return
	}
	rd.flush()
	if blank {
		rd.blankLine()
	}
	rd.walkChildren(n)
	rd.flush()
	if blank {
		rd.blankLine()
	}
}

func (rd *renderer) heading(n *html.Node, level int) {
	if rd.inline > 0 {
		rd.block(n, false)
		return
	}
	rd.flush()
	rd.blankLine()
	savedPrefix, savedIndent := rd.prefix, rd.indent
	rd.prefix = strings.Repeat("#", level) + " "
	rd.indent = strings.Repeat(" ", level+1)
	rd.walkChildren(n)
	rd.flush()
	rd.prefix, rd.indent = savedPrefix, savedIndent
	rd.blankLine()
}

func (rd *renderer) list(n *html.Node) {
	if rd.inline > 0 {
		rd.block(n, false)
		return
	}
	rd.flush()
	if rd.listDepth == 0 {
		rd.blankLine()
	}
	rd.listDepth++
	rd.walkChildren(n)
	rd.flush()
	rd.listDepth--
	if rd.listDepth == 0 {
		rd.blankLine()
	}
}

func (rd *renderer) listItem(n *html.Node) {
	if rd.inline > 0 {
		rd.block(n, false)
		return
	}
	rd.flush()
	savedPrefix, savedIndent := rd.prefix, rd.indent
	depth := max(rd.listDepth, 1)
	rd.prefix = strings.Repeat("  ", depth-1) + "- "
	rd.indent = strings.Repeat("  ", depth)
	rd.walkChildren(n)
	rd.flush()
	rd.prefix, rd.indent = savedPrefix, savedIndent
}

func (rd *renderer) preformatted(n *html.Node) {
	if rd.inline > 0 {
		rd.walkChildren(n)
		return
	}
	rd.flush()
	rd.blankLine()
	rd.pre++
	rd.walkChildren(n)
	rd.pre--
	rd.flushPre()
	rd.blankLine()
}

func (rd *renderer) tableRow(n *html.Node) {
	nested := rd.inline > 0
	if nested {
		rd.addText(" ")
	} else {
		rd.flush()
	}
	rd.inline++
	count := 0
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && (c.DataAtom == atom.Td || c.DataAtom == atom.Th) {
			if count > 0 {
				rd.cellSeparator()
			}
			rd.walkChildren(c)
			count++
			continue
		}
		rd.walk(c)
	}
	rd.inline--
	if !nested {
		rd.flush()
	}
}

func (rd *renderer) cellSeparator() {
	rd.runs = trimRightSpace(rd.runs)
	for _, r := range " | " {
		rd.runs = append(rd.runs, cell{r: r})
	}
}

func (rd *renderer) anchor(n *html.Node) {
	href, ok := attr(n, "href")
	if !ok || rd.linkCur != 0 || len(rd.links) >= maxLinks {
		rd.walkChildren(n)
		return
	}
	target, ok := rd.resolve(href)
	if !ok || len(target) > maxURLBytes || rd.urlBytes+len(target) > maxTotalURLBytes {
		rd.walkChildren(n)
		return
	}
	idx := len(rd.links) + 1
	rd.links = append(rd.links, Link{Index: idx, URL: target})
	rd.urlBytes += len(target)
	for _, r := range fmt.Sprintf("[%02d]", idx) {
		rd.runs = append(rd.runs, cell{r: r, link: idx})
	}
	rd.linkCur = idx
	rd.linkPending = true
	rd.linkText.Reset()
	rd.skipSpace = true
	rd.walkChildren(n)
	rd.linkCur = 0
	rd.linkPending = false
	rd.links[idx-1].Text = strings.Join(strings.Fields(rd.linkText.String()), " ")
}

func (rd *renderer) resolve(href string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return "", false
	}
	if rd.base != nil {
		u = rd.base.ResolveReference(u)
	}
	if !IsNavigableScheme(u.Scheme) || u.Host == "" {
		return "", false
	}
	return u.String(), true
}

func (rd *renderer) lineBreak() {
	switch {
	case rd.inline > 0:
		rd.addText(" ")
	case rd.pre > 0:
		rd.addCell('\n')
	case !rd.flush():
		rd.lines = append(rd.lines, Line{})
	}
}

func (rd *renderer) addText(s string) {
	for _, r := range s {
		if rd.pre > 0 {
			if r != '\r' {
				rd.addCell(r)
			}
			continue
		}
		if unicode.IsSpace(r) {
			if rd.skipSpace || len(rd.runs) == 0 || rd.runs[len(rd.runs)-1].r == ' ' {
				continue
			}
			rd.addCell(' ')
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		rd.skipSpace = false
		rd.addCell(r)
	}
}

func (rd *renderer) addCell(r rune) {
	rd.runs = append(rd.runs, cell{r: r, link: rd.linkCur})
	if rd.linkCur != 0 {
		rd.linkText.WriteRune(r)
		if !unicode.IsSpace(r) {
			rd.linkPending = false
		}
	}
}

// flush は組み立て中の段落を折り返して行に追加する。何か出力したら true。
func (rd *renderer) flush() bool {
	if rd.pre > 0 || rd.linkPending {
		// リンク番号と本文が別の行に分かれないようにする
		return false
	}
	cells := trimLeftSpace(trimRightSpace(rd.runs))
	rd.runs = nil
	rd.skipSpace = false
	if len(cells) == 0 {
		return false
	}
	rd.lines = append(rd.lines, wrapCells(cells, rd.width, rd.prefix, rd.indent, MaxLines-len(rd.lines))...)
	rd.prefix = rd.indent
	return true
}

// flushPre は組み立て中の整形済みテキストを改行ごとに行へ追加する。
// 1行は maxPreCells 桁まで、行数は MaxLines までの残りで打ち切る。
func (rd *renderer) flushPre() {
	budget := MaxLines - len(rd.lines)
	var rows [][]cell
	var row preRow
	for _, c := range rd.runs {
		if len(rows) >= budget {
			break
		}
		if c.r == '\n' {
			if len(rows) > 0 || len(row.cells) > 0 { // 先頭の空行は数えない
				rows = append(rows, row.cells)
			}
			row = preRow{}
			continue
		}
		row.add(c)
	}
	if len(rows) < budget {
		rows = append(rows, row.cells)
	}
	rd.runs = nil
	for len(rows) > 0 && len(rows[0]) == 0 {
		rows = rows[1:]
	}
	for len(rows) > 0 && len(rows[len(rows)-1]) == 0 {
		rows = rows[:len(rows)-1]
	}
	for _, row := range rows {
		rd.lines = append(rd.lines, toLine("", row))
	}
}

func (rd *renderer) blankLine() {
	if rd.inline > 0 || rd.listDepth > 0 || rd.pre > 0 {
		return
	}
	if n := len(rd.lines); n > 0 && rd.lines[n-1].Text != "" {
		rd.lines = append(rd.lines, Line{})
	}
}

// preRow は組み立て中の整形済みテキストの1行。タブは8桁ごとのタブ位置まで空白に展開し、
// その他の制御文字は除く。表示幅かセル数が maxPreCells を超える分は捨てる。
type preRow struct {
	cells []cell
	col   int
	full  bool // 上限に達したので以降の文字を捨てる
}

func (p *preRow) add(c cell) {
	if c.r == '\t' {
		for n := 8 - p.col%8; n > 0 && !p.full; n-- {
			p.put(cell{r: ' ', link: c.link}, 1)
		}
		return
	}
	if unicode.IsControl(c.r) {
		return
	}
	p.put(c, RuneWidth(c.r))
}

func (p *preRow) put(c cell, w int) {
	if p.full || len(p.cells) >= maxPreCells || p.col+w > maxPreCells {
		p.full = true
		return
	}
	p.cells = append(p.cells, c)
	p.col += w
}

func trimRightSpace(cells []cell) []cell {
	for len(cells) > 0 && cells[len(cells)-1].r == ' ' {
		cells = cells[:len(cells)-1]
	}
	return cells
}

func trimLeftSpace(cells []cell) []cell {
	for len(cells) > 0 && cells[0].r == ' ' {
		cells = cells[1:]
	}
	return cells
}

func cellsWidth(cells []cell) int {
	w := 0
	for _, c := range cells {
		w += RuneWidth(c.r)
	}
	return w
}

// wrapCells は cells を width 桁で折り返す。空白の位置と全角文字の前後で改行でき、
// 改行位置がない長い語は強制的に分割する。行は limit 行までしか作らず、達したら打ち切る。
func wrapCells(cells []cell, width int, first, rest string, limit int) []Line {
	if limit <= 0 {
		return nil
	}
	var rows [][]cell
	if width <= 0 {
		rows = [][]cell{cells}
	} else {
		avail := func() int {
			prefix := rest
			if len(rows) == 0 {
				prefix = first
			}
			return max(width-DisplayWidth(prefix), 1)
		}
		var line []cell
		lineW := 0
		cut, next := -1, -1 // 改行するなら line[:cut] を出力し line[next:] を次行へ送る
		for _, c := range cells {
			if len(rows) >= limit {
				break
			}
			w := RuneWidth(c.r)
			if c.r == ' ' {
				if len(line) == 0 {
					continue
				}
				if lineW+1 > avail() {
					rows = append(rows, line)
					line, lineW, cut, next = nil, 0, -1, -1
					continue
				}
				line = append(line, c)
				lineW++
				cut, next = len(line)-1, len(line)
				continue
			}
			if w == 2 && len(line) > 0 {
				cut, next = len(line), len(line)
			}
			if lineW+w > avail() && len(line) > 0 {
				if cut > 0 {
					rows = append(rows, trimRightSpace(line[:cut]))
					line = append([]cell(nil), line[next:]...)
				} else {
					rows = append(rows, trimRightSpace(line))
					line = nil
				}
				lineW, cut, next = cellsWidth(line), -1, -1
				if lineW+w > avail() && len(line) > 0 {
					rows = append(rows, line)
					line, lineW = nil, 0
				}
			}
			line = append(line, c)
			lineW += w
			if w == 2 {
				cut, next = len(line), len(line)
			}
		}
		if len(line) > 0 && len(rows) < limit {
			rows = append(rows, trimRightSpace(line))
		}
		if len(rows) > limit { // 1文字で2行確定した場合
			rows = rows[:limit]
		}
	}

	lines := make([]Line, 0, len(rows))
	for i, row := range rows {
		prefix := rest
		if i == 0 {
			prefix = first
		}
		lines = append(lines, toLine(prefix, row))
	}
	return lines
}

// toLine は行頭文字列と文字列から Line を作り、リンク範囲を表示桁で記録する。
// リンク末尾の空白は範囲に含めない。
func toLine(prefix string, cells []cell) Line {
	var b strings.Builder
	b.WriteString(prefix)
	col := DisplayWidth(prefix)
	var spans []LinkSpan
	cur := -1
	for _, c := range cells {
		w := RuneWidth(c.r)
		switch {
		case c.link != 0 && c.r != ' ':
			if cur < 0 || spans[cur].Index != c.link {
				spans = append(spans, LinkSpan{Start: col, End: col, Index: c.link})
				cur = len(spans) - 1
			}
			spans[cur].End = col + w
		case c.link == 0 || (cur >= 0 && spans[cur].Index != c.link):
			cur = -1
		}
		b.WriteRune(c.r)
		col += w
	}
	return Line{Text: b.String(), Links: spans}
}
