package core

import (
	"bytes"
	"fmt"
	"io"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// 描画の安全上限。極端に深い・大きいページで時間やメモリを使い切らないようにする。
const (
	// MaxLines は1ページの表示行数の上限。超えた分は打ち切る。
	MaxLines = 100000
	// MaxCells は1ページで出力する行の表示幅の合計の上限。達したら以降の出力を打ち切る。
	MaxCells = 2000000

	// MaxCombining は1つの基底文字に続けて付ける幅0の文字（結合文字など）の数の上限。超えた分は捨てる。
	MaxCombining = 100

	maxDepth          = 512     // 要素を辿る深さの上限（超えた部分は表示しない）
	maxLinks          = 10000   // リンク番号を振る数の上限（超えたリンクは通常テキスト）
	maxParagraphCells = 1000000 // 1段落（flush 単位）で折り返すセル数の上限（超えた分は切り捨て）

	maxPreCells         = 4096    // <pre> の1行の展開後の表示幅・セル数の上限（超えた分は切り捨て）
	maxURLBytes         = 8192    // 解決後のリンクURLの最大バイト数（超えたリンクは通常テキスト）
	maxTotalURLBytes    = 4 << 20 // 保持するリンクURLの総バイト数の上限（超えたリンクは通常テキスト）
	maxResolveBytes     = 4 << 20 // 相対リンクの解決に使う base と href のバイト数の累計の上限（超えたら通常テキスト）
	maxResolveBaseBytes = 8192    // base の URL がこれより長ければ相対リンクの解決を一切試みない

	maxRenderCells  = 50000000 // 再描画全体で追加するセル数の上限
	maxRenderWork   = 50000000 // 再描画全体のノード・文字・URL解決の処理量上限
	maxRenderPasses = 1000     // 番号ラベルが表示されなかったリンクを外して描き直す回数の上限（最初の描画を含む）

	maxFallbackBufferBytes = 10 << 20 // 非シーク入力でフォールバック用に保持するバイト数の上限
	maxFallbackTitleBytes  = 4096     // フォールバック描画で <title> から取り込むバイト数の上限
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
	r     rune
	link  int
	label bool
}

type renderer struct {
	base        *url.URL
	baseLen     int // base の URL 文字列のバイト数
	width       int
	contentOnly bool
	disableAll  bool
	disabled    map[int]bool // リンクとして登録しないアンカー候補の通し番号

	lines        []Line
	cells        int // lines の表示幅の合計（MaxCells に達したら以降は出力しない）
	links        []Link
	urlBytes     int // links に保持している URL の総バイト数
	resolveBytes int // 相対リンクの解決に使った base と href のバイト数の累計
	anchorSeq    int // 次のアンカー候補（href のある <a>）に振る文書順の通し番号（0始まり）
	labelCounts  []int
	labelEnds    []int
	labelRows    []int
	labelBroken  []bool
	pushed       int
	linkSeqs     []int // links[i] のアンカー候補の通し番号

	runs    []cell // 組み立て中の段落
	zeroRun int    // runs の末尾に連続する幅0の文字の数
	prefix  string // 段落1行目の行頭文字列
	indent  string // 折り返し行の行頭文字列

	skipSpace   bool // 直後の空白を捨てる（リンク番号の直後など）
	linkCur     int
	inAnchor    int
	linkPending bool // リンク番号を出したがまだ本文がない
	linkText    strings.Builder

	pre       int
	inline    int // 表の行の中など、ブロック要素でも改行しない
	listDepth int
	depth     int  // 辿っている要素の深さ
	work      *int // パス間で共有する残り処理量。nil はフォールバック描画
	stopped   bool
}

// Render は HTML を解析してテキスト表示用の Page を作る。
// 相対リンクは文書内の最初の <base href>（なければ base）を基準に解決する。
// contentOnly が true のときは <main> があればそれだけを表示し、なければ本文全体を表示する。
// このときナビゲーション・ヘッダー・フッター・サイドバー・フォーム・noscript は除去する。
// contentOnly が false のときはページ全体を表示し、これらの要素も表示する
// （script・style・template と head 内の要素はどちらの場合も表示しない）。
// width が 0 以下なら折り返さない。
//
// 行数・表示幅などの上限で番号ラベルが画面に出なかったリンクは、番号入力で開けてしまわないよう
// 通常テキストとして描き直す（番号は表示されるリンクだけで振り直す）。
//
// 要素の入れ子が深すぎるなど HTML パーサーが解析に失敗した場合（入力の読み込みエラーを除く）は、
// トークナイザーでテキストだけを取り出してリンクなしで表示する。
func Render(r io.Reader, base *url.URL, contentOnly bool, width int) (*Page, error) {
	return renderWithCellBudget(r, base, contentOnly, width, maxRenderCells)
}

func renderWithCellBudget(r io.Reader, base *url.URL, contentOnly bool, width, cellBudget int) (*Page, error) {
	return renderWithBudgets(r, base, contentOnly, width, cellBudget, maxRenderWork)
}

func renderWithBudgets(r io.Reader, base *url.URL, contentOnly bool, width, cellBudget, workBudget int) (*Page, error) {
	var (
		rs       io.ReadSeeker
		startPos int64
		canSeek  bool
		fallback *limitedBuffer
	)
	parseSrc := r
	if s, ok := r.(io.ReadSeeker); ok {
		if pos, err := s.Seek(0, io.SeekCurrent); err == nil {
			rs, startPos, canSeek = s, pos, true
		}
	}
	if !canSeek {
		fallback = &limitedBuffer{limit: maxFallbackBufferBytes}
		parseSrc = io.TeeReader(r, fallback)
	}
	tr := &trackReader{r: parseSrc}
	doc, err := html.ParseWithOptions(tr, html.ParseOptionEnableScripting(false))
	if err != nil {
		if tr.err != nil {
			return nil, tr.err
		}
		var replay io.Reader
		if canSeek {
			if _, seekErr := rs.Seek(startPos, io.SeekStart); seekErr != nil {
				return nil, err
			}
			replay = rs
		} else if fallback.truncated {
			replay = bytes.NewReader(fallback.buf.Bytes())
		} else {
			replay = io.MultiReader(bytes.NewReader(fallback.buf.Bytes()), r)
		}
		return renderTokensFallback(replay, contentOnly, width, workBudget)
	}
	base = documentBase(doc, base)
	baseLen := 0
	if base != nil {
		baseLen = len(base.String())
	}
	root := doc
	if contentOnly {
		// article は記事一覧で複数並ぶことがあるので、1つだけに絞り込むことはしない
		if n := findFirst(doc, 0, func(n *html.Node) bool { return n.DataAtom == atom.Main }, skipForMain); n != nil {
			root = n
		}
	}

	// 無効化するアンカーは単調に増えるので、不整合がなくなるまで描き直せば収束する。
	// 回数または処理量の上限に達したらリンクなしで描き直す。
	disabled := map[int]bool{}
	var rd *renderer
	var lines []Line
	consistent := false
	totalCells := 0
	for pass := 0; pass < maxRenderPasses; pass++ {
		rd = &renderer{base: base, baseLen: baseLen, width: width, contentOnly: contentOnly, disabled: disabled, work: &workBudget}
		rd.walkChildren(root)
		rd.flush()
		lines = trimLines(rd.lines)
		totalCells += rd.pushed
		if rd.stopped || totalCells > cellBudget {
			break
		}
		missing := rd.hiddenLinks(lines)
		if len(missing) == 0 {
			consistent = true
			break
		}
		for _, seq := range missing {
			disabled[seq] = true
		}
	}
	if !consistent {
		rd = &renderer{base: base, baseLen: baseLen, width: width, contentOnly: contentOnly, disabled: disabled, disableAll: true}
		rd.walkChildren(root)
		rd.flush()
		lines = trimLines(rd.lines)
	}
	return &Page{Title: extractTitle(doc), Lines: lines, Links: rd.links}, nil
}

// trimLines は行数を MaxLines までにし、先頭と末尾の空行を除く。
func trimLines(lines []Line) []Line {
	if len(lines) > MaxLines {
		lines = lines[:MaxLines]
	}
	for len(lines) > 0 && lines[0].Text == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1].Text == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// hiddenLinks は、登録したリンクのうち、そのリンクの範囲（LinkSpan）内に番号ラベルが
// 完全な形で表示されていないもののアンカー候補の通し番号を返す。
func (rd *renderer) hiddenLinks(lines []Line) []int {
	var missing []int
	for i := range rd.links {
		if rd.labelBroken[i] || rd.labelCounts[i] != len(fmt.Sprintf("[%02d]", i+1)) || (rd.width > 0 && rd.labelEnds[i] > rd.width) {
			missing = append(missing, rd.linkSeqs[i])
		}
	}
	return missing
}

func extractTitle(doc *html.Node) string {
	n := findFirst(doc, 0, func(n *html.Node) bool { return n.DataAtom == atom.Title },
		func(n *html.Node) bool { return n.DataAtom == atom.Template })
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

// DocumentBase は HTML の文書基準 URL を返す。ページ URL が無効なら false を返す。
func DocumentBase(body []byte, pageURL string) (string, bool) {
	base, err := url.Parse(pageURL)
	if err != nil || ValidateURL(base) != nil {
		return "", false
	}
	doc, err := html.ParseWithOptions(bytes.NewReader(body), html.ParseOptionEnableScripting(false))
	if err != nil {
		return "", false
	}
	return documentBase(doc, base).String(), true
}

// documentBase は相対リンクの解決基準を返す。最初の <base href> を docURL で解決したものを使い、
// <base href> がない・http/https として辿れない場合は docURL のまま返す。
func documentBase(doc *html.Node, docURL *url.URL) *url.URL {
	var n *html.Node
	for current := doc; current != nil; {
		skipChildren := false
		if current.Type == html.ElementNode && current.Namespace == "" {
			if _, ok := attr(current, "href"); current.DataAtom == atom.Base && ok {
				n = current
				break
			}
			skipChildren = current.DataAtom == atom.Template
		}
		if !skipChildren && current.FirstChild != nil {
			current = current.FirstChild
			continue
		}
		for current != doc && current.NextSibling == nil {
			current = current.Parent
		}
		if current == doc {
			break
		}
		current = current.NextSibling
	}
	if n == nil {
		return docURL
	}
	href, _ := attr(n, "href")
	u, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return docURL
	}
	if docURL != nil {
		ref := u
		u = docURL.ResolveReference(ref)
	}
	u.User = nil
	if ValidateURL(u) != nil {
		return docURL
	}
	return u
}

func findElement(n *html.Node, a atom.Atom) *html.Node {
	return findFirst(n, 0, func(n *html.Node) bool { return n.DataAtom == a }, nil)
}

// skipForMain は本文候補（<main>）を探すときに子孫へ入らない要素なら true を返す。
func skipForMain(n *html.Node) bool {
	return n.DataAtom == atom.Head || skipForMainContent(n)
}

// skipForMainContent は本文候補の探索から除外する要素を返す。
func skipForMainContent(n *html.Node) bool {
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

func (rd *renderer) chargeWork(n int) bool {
	if rd.stopped {
		return false
	}
	if rd.work != nil {
		if n > *rd.work {
			*rd.work = 0
			rd.stopped = true
			return false
		}
		*rd.work -= n
	}
	return true
}

func (rd *renderer) attr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if !rd.chargeWork(len(a.Key)) || !rd.chargeWork(len(a.Val)) {
			return "", false
		}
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

func (rd *renderer) consumeWork() bool {
	if rd.stopped {
		return false
	}
	if rd.work != nil {
		if *rd.work <= 0 {
			rd.stopped = true
			return false
		}
		*rd.work--
	}
	return true
}

func (rd *renderer) canWalk() bool {
	if rd.work != nil && *rd.work <= 0 {
		rd.stopped = true
	}
	return !rd.stopped && rd.depth < maxDepth && len(rd.lines) < MaxLines && rd.cells < MaxCells
}

func (rd *renderer) walkChildren(n *html.Node) {
	if !rd.canWalk() {
		return
	}
	for c := n.FirstChild; c != nil && rd.canWalk(); c = c.NextSibling {
		rd.walk(c)
	}
}

func (rd *renderer) walk(n *html.Node) {
	if !rd.canWalk() {
		return
	}
	rd.depth++
	rd.walkNode(n)
	rd.depth--
}

func (rd *renderer) walkNode(n *html.Node) {
	if !rd.consumeWork() {
		return
	}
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
		if rd.inAnchor > 0 {
			if alt, _ := rd.attr(n, "alt"); alt != "" {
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
	for c := n.FirstChild; c != nil && rd.canWalk(); c = c.NextSibling {
		if c.Type == html.ElementNode && (c.DataAtom == atom.Td || c.DataAtom == atom.Th) {
			if !rd.consumeWork() {
				break
			}
			if count > 0 {
				rd.cellSeparator()
			}
			rd.depth++
			rd.walkChildren(c)
			rd.depth--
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
		rd.push(cell{r: r})
	}
}

func (rd *renderer) anchor(n *html.Node) {
	rd.inAnchor++
	defer func() { rd.inAnchor-- }()
	href, ok := rd.attr(n, "href")
	if !ok {
		rd.walkChildren(n)
		return
	}
	// 描き直しても同じアンカーに同じ番号が振られるよう、href のある <a> には文書順の通し番号を振る
	seq := rd.anchorSeq
	rd.anchorSeq++
	if rd.disableAll || rd.disabled[seq] || rd.linkCur != 0 || len(rd.links) >= maxLinks {
		rd.walkChildren(n)
		return
	}
	// 段落が maxParagraphCells に達して番号ラベルを表示できないなら、画面に出ないリンクを
	// 番号入力で開けてしまわないよう、リンクとして登録せず通常テキストとして描く（中身も捨てられる）
	idx := len(rd.links) + 1
	label := fmt.Sprintf("[%02d]", idx)
	if len(rd.runs)+len(label) > maxParagraphCells {
		rd.walkChildren(n)
		return
	}
	target, ok := rd.resolve(href)
	if !ok || len(target) > maxURLBytes || rd.urlBytes+len(target) > maxTotalURLBytes {
		rd.walkChildren(n)
		return
	}
	rd.links = append(rd.links, Link{Index: idx, URL: target})
	rd.linkSeqs = append(rd.linkSeqs, seq)
	rd.labelCounts = append(rd.labelCounts, 0)
	rd.labelEnds = append(rd.labelEnds, 0)
	rd.labelRows = append(rd.labelRows, 0)
	rd.labelBroken = append(rd.labelBroken, false)
	rd.urlBytes += len(target)
	for _, r := range label {
		rd.push(cell{r: r, link: idx, label: true})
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

// resolve は href を base で解決した辿れる URL を返す。相対リンクの解決は処理量に上限を設け、
// base の URL が maxResolveBaseBytes より長い場合や、解決に使った base と href のバイト数の累計が
// maxResolveBytes を超える場合は解決を試みずに false を返す。
func (rd *renderer) resolve(href string) (string, bool) {
	if !rd.consumeWork() {
		return "", false
	}
	// 走査やパースより先に href 全体を計上する。
	if !rd.chargeWork(len(href)) {
		return "", false
	}
	href = strings.TrimSpace(href)
	u, err := url.Parse(href)
	if err != nil {
		return "", false
	}
	isRel := !u.IsAbs()
	if rd.base != nil {
		if isRel { // 絶対URLの解決は base を使わないので数えない
			cost := rd.baseLen + len(href)
			if rd.baseLen > maxResolveBaseBytes || rd.resolveBytes+cost > maxResolveBytes {
				return "", false
			}
			if !rd.chargeWork(rd.baseLen) {
				return "", false
			}
			rd.resolveBytes += cost
		}
	}
	u.User = nil
	if rd.base != nil {
		ref := u
		u = rd.base.ResolveReference(ref)
	}
	u.User = nil
	if ValidateURL(u) != nil {
		return "", false
	}
	target := u.String()
	if len(target) > maxURLBytes || rd.urlBytes+len(target) > maxTotalURLBytes {
		return "", false
	}
	if isRel && containsDecodedCredentials(target) {
		return "", false
	}
	return target, true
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
		if !rd.consumeWork() {
			return
		}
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
	if !rd.push(cell{r: r, link: rd.linkCur}) {
		return
	}
	if rd.linkCur != 0 {
		rd.linkText.WriteRune(r)
		if !unicode.IsSpace(r) {
			rd.linkPending = false
		}
	}
}

// push は c を組み立て中の段落に追加する。段落（<pre> を含む）は maxParagraphCells セルまでとし、
// 達したら以降のセルは捨てる。連続する幅0の文字（結合文字など）は MaxCombining 個までとし、
// 超えた分は捨てる。追加したら true。
func (rd *renderer) push(c cell) bool {
	if rd.stopped || len(rd.runs) >= maxParagraphCells {
		return false
	}
	if !unicode.IsControl(c.r) && RuneWidth(c.r) == 0 {
		if rd.zeroRun >= MaxCombining {
			return false
		}
		rd.zeroRun++
	} else {
		rd.zeroRun = 0
	}
	rd.runs = append(rd.runs, c)
	rd.pushed++
	return true
}

// flush は組み立て中の段落を折り返して行に追加する。何か出力したら true。
// 段落が maxParagraphCells セルを超える場合は、先頭からその数までに切り詰める。
func (rd *renderer) flush() bool {
	if rd.stopped || rd.pre > 0 || rd.linkPending {
		// リンク番号と本文が別の行に分かれないようにする
		return false
	}
	runs := rd.runs
	if len(runs) > maxParagraphCells {
		runs = runs[:maxParagraphCells]
	}
	cells := trimLeftSpace(trimRightSpace(runs))
	rd.runs, rd.zeroRun = nil, 0
	rd.skipSpace = false
	if len(cells) == 0 {
		return false
	}
	lines, used, ok := wrapCellsTracked(cells, rd.width, rd.prefix, rd.indent, MaxLines-len(rd.lines), MaxCells-rd.cells, func(c cell, row, end int) { rd.recordLabel(c, len(rd.lines)+row, end) })
	rd.lines = append(rd.lines, lines...)
	rd.cells += used
	if !ok {
		rd.cells = MaxCells // 予算に収まらない行があったので、以降は出力しない
	}
	rd.prefix = rd.indent
	return true
}

// flushPre は組み立て中の整形済みテキストを改行ごとに1行ずつ確定して行に追加する。
// 1行は maxPreCells 桁まで、行数は MaxLines まで、表示幅の合計は MaxCells までで打ち切る。
// 先頭と末尾の空行は追加しない。
func (rd *renderer) flushPre() {
	if rd.stopped {
		return
	}
	runs := rd.runs
	rd.runs, rd.zeroRun = nil, 0
	start := len(rd.lines)
	var row preRow
	// emit は row を1行として追加する。打ち切ったら false。
	emit := func() bool {
		cells := row.cells
		row = preRow{}
		if len(rd.lines) >= MaxLines || rd.cells >= MaxCells {
			return false
		}
		if len(cells) == 0 && len(rd.lines) == start { // 先頭の空行は数えない
			return true
		}
		w := cellsWidth(cells)
		full := rd.cells+w > MaxCells
		if full { // 収まる分だけ残して打ち切る
			cells = truncateCells(cells, MaxCells-rd.cells)
			w = cellsWidth(cells)
		}
		rd.lines = append(rd.lines, toLineTracked("", cells, func(c cell, end int) { rd.recordLabel(c, len(rd.lines), end) }))
		rd.cells += w
		if full {
			rd.cells = MaxCells
			return false
		}
		return true
	}
	done := false
	for _, c := range runs {
		if c.r == '\n' {
			if !emit() {
				done = true
				break
			}
			continue
		}
		row.add(c)
	}
	if !done {
		emit()
	}
	for len(rd.lines) > start && rd.lines[len(rd.lines)-1].Text == "" {
		rd.lines = rd.lines[:len(rd.lines)-1]
	}
}

func (rd *renderer) blankLine() {
	if rd.stopped || rd.inline > 0 || rd.listDepth > 0 || rd.pre > 0 {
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

// truncateCells は cells を表示幅 width 以内に切り詰める。
func truncateCells(cells []cell, width int) []cell {
	w := 0
	for i, c := range cells {
		w += RuneWidth(c.r)
		if w > width {
			return cells[:i]
		}
	}
	return cells
}

// wrapCells は cells を width 桁で折り返す。空白の位置と全角文字の前後で改行でき、
// 改行位置がない長い語は強制的に分割する。行は limit 行までしか作らず、達したら打ち切る。
// 行頭文字列を含む表示幅の合計は cellLimit までとし、収まらない行が出たらそこで打ち切る。
// 作った行と、その表示幅の合計、cellLimit で打ち切らなかったら true を返す。
func wrapCells(cells []cell, width int, first, rest string, limit, cellLimit int) ([]Line, int, bool) {
	return wrapCellsTracked(cells, width, first, rest, limit, cellLimit, nil)
}

func wrapCellsTracked(cells []cell, width int, first, rest string, limit, cellLimit int, record func(cell, int, int)) ([]Line, int, bool) {
	if cellLimit <= 0 {
		return nil, 0, false
	}
	if limit <= 0 {
		return nil, 0, true
	}
	if width > 0 {
		truncatePrefix := func(prefix string) string {
			w := 0
			for i, r := range prefix {
				w += RuneWidth(r)
				if w > max(width-2, 0) {
					return prefix[:i]
				}
			}
			return prefix
		}
		first, rest = truncatePrefix(first), truncatePrefix(rest)
	}
	firstW, restW := DisplayWidth(first), DisplayWidth(rest)
	var rows [][]cell
	if width <= 0 {
		rows = [][]cell{cells}
	} else {
		avail := func() int {
			if len(rows) == 0 {
				return max(width-firstW, 1)
			}
			return max(width-restW, 1)
		}
		var line []cell
		lineW := 0
		cut, next := -1, -1 // 改行するなら line[:cut] を出力し line[next:] を次行へ送る
		for idx, c := range cells {
			if len(rows) >= limit {
				break
			}
			w := RuneWidth(c.r)
			if c.label && (idx == 0 || !cells[idx-1].label || cells[idx-1].link != c.link) && len(line) > 0 {
				labelW := 0
				for j := idx; j < len(cells) && cells[j].label && cells[j].link == c.link; j++ {
					labelW += RuneWidth(cells[j].r)
				}
				if lineW+labelW > avail() && labelW <= max(width-restW, 1) {
					rows = append(rows, trimRightSpace(line))
					line, lineW, cut, next = nil, 0, -1, -1
					if len(rows) >= limit {
						break
					}
				}
			}
			if w > width {
				continue
			}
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
	used := 0
	for i, row := range rows {
		prefix, prefixW := rest, restW
		if i == 0 {
			prefix, prefixW = first, firstW
		}
		w := prefixW + cellsWidth(row)
		if used+w > cellLimit {
			// 収まる分だけ残して打ち切る
			if room := cellLimit - used - prefixW; room > 0 {
				row = truncateCells(row, room)
				lines = append(lines, toLineTracked(prefix, row, func(c cell, end int) {
					if record != nil {
						record(c, i, end)
					}
				}))
				used += prefixW + cellsWidth(row)
			}
			return lines, used, false
		}
		lines = append(lines, toLineTracked(prefix, row, func(c cell, end int) {
			if record != nil {
				record(c, i, end)
			}
		}))
		used += w
	}
	return lines, used, true
}

// toLine は行頭文字列と文字列から Line を作り、リンク範囲を表示桁で記録する。
// リンク末尾の空白は範囲に含めない。
func (rd *renderer) recordLabel(c cell, row, end int) {
	if c.label {
		i := c.link - 1
		start := end - RuneWidth(c.r)
		if rd.labelCounts[i] == 0 {
			rd.labelRows[i] = row
		} else if rd.labelRows[i] != row || rd.labelEnds[i] != start {
			rd.labelBroken[i] = true
		}
		rd.labelCounts[i]++
		rd.labelEnds[i] = end
	}
}

func toLineTracked(prefix string, cells []cell, record func(cell, int)) Line {
	var b strings.Builder
	b.WriteString(prefix)
	col := DisplayWidth(prefix)
	var spans []LinkSpan
	cur := -1
	for _, c := range cells {
		w := RuneWidth(c.r)
		if record != nil {
			record(c, col+w)
		}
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

// trackReader は読み込み時の I/O エラー（EOF 以外）を記録する。
// HTML パーサーの内部エラー（要素の入れ子上限超過など）と入力の読み込みエラーを区別するために使う。
type trackReader struct {
	r   io.Reader
	err error
}

func (tr *trackReader) Read(p []byte) (int, error) {
	n, err := tr.r.Read(p)
	if err != nil && err != io.EOF && tr.err == nil {
		tr.err = err
	}
	return n, err
}

// limitedBuffer は上限バイト数まで書き込めるバッファ。
// 上限を超えた書き込みは捨てるが、io.TeeReader を止めないよう全バイト書いたことにして返す。
type limitedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (lb *limitedBuffer) Write(p []byte) (int, error) {
	if remain := lb.limit - lb.buf.Len(); remain > 0 {
		if len(p) > remain {
			lb.buf.Write(p[:remain])
			lb.truncated = true
		} else {
			lb.buf.Write(p)
		}
	} else if len(p) > 0 {
		lb.truncated = true
	}
	return len(p), nil
}

// renderTokensFallback は HTML パーサーが失敗したとき（要素の入れ子が 512 段を超える場合など）の
// フォールバック描画。トークナイザーでテキストだけを取り出し、リンクは付けずに表示する。
// 深さが maxDepth に達した部分のテキストは通常描画と同じく出力しない。
func renderTokensFallback(r io.Reader, contentOnly bool, width, workBudget int) (*Page, error) {
	rd := &renderer{
		width:       width,
		contentOnly: contentOnly,
		disableAll:  true,
		work:        &workBudget,
	}
	z := html.NewTokenizer(r)

	var (
		stack     []atom.Atom
		counts    = map[atom.Atom]int{}
		overflow  int
		titleBuf  strings.Builder
		titleDone bool
		inTitle   bool
		rowCells  int
	)

	pushTag := func(tag atom.Atom) {
		if overflow > 0 || len(stack) >= maxDepth {
			overflow++
			return
		}
		stack = append(stack, tag)
		counts[tag]++
	}
	popOne := func() {
		top := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		counts[top]--
		if counts[top] == 0 {
			delete(counts, top)
		}
		if top == atom.Title && inTitle {
			inTitle = false
			titleDone = true
		}
	}
	// counts を見てスタックに存在するタグだけ後ろから閉じることで、
	// 不一致な閉じタグが大量にあっても全体の計算量を線形に保つ。
	popTag := func(tag atom.Atom) {
		if counts[tag] == 0 {
			return
		}
		for len(stack) > 0 {
			top := stack[len(stack)-1]
			popOne()
			if top == tag {
				return
			}
		}
	}
	skipping := func() bool {
		if overflow > 0 || len(stack) >= maxDepth {
			return true
		}
		if counts[atom.Head] > 0 || counts[atom.Script] > 0 || counts[atom.Style] > 0 ||
			counts[atom.Template] > 0 || counts[atom.Title] > 0 {
			return true
		}
		if contentOnly && (counts[atom.Nav] > 0 || counts[atom.Header] > 0 ||
			counts[atom.Footer] > 0 || counts[atom.Aside] > 0 ||
			counts[atom.Form] > 0 || counts[atom.Noscript] > 0) {
			return true
		}
		return false
	}

	for len(rd.lines) < MaxLines && rd.cells < MaxCells && !rd.stopped {
		tt := z.Next()
		if tt == html.ErrorToken {
			if err := z.Err(); err != nil && err != io.EOF {
				return nil, err
			}
			break
		}
		// 生トークン長を処理量に計上し、巨大なコメントや属性でも予算内で止める
		if !rd.chargeWork(max(len(z.Raw()), 1)) {
			break
		}
		switch tt {
		case html.TextToken:
			if inTitle {
				for _, r := range string(z.Text()) {
					if titleBuf.Len()+utf8.RuneLen(r) > maxFallbackTitleBytes {
						break
					}
					titleBuf.WriteRune(r)
				}
				continue
			}
			if skipping() {
				continue
			}
			rd.addText(string(z.Text()))

		case html.SelfClosingTagToken:
			name, _ := z.TagName()
			tag := atom.Lookup(name)
			if !skipping() {
				switch tag {
				case atom.Br:
					rd.lineBreak()
				case atom.Hr:
					rd.flush()
				}
			}

		case html.StartTagToken:
			name, _ := z.TagName()
			tag := atom.Lookup(name)
			// </head> が省略されて本文要素が始まった場合は head を閉じる
			if overflow == 0 && counts[atom.Head] > 0 && !isHeadAllowedTag(tag) {
				popTag(atom.Head)
			}
			// 閉じタグが省略されやすい要素の暗黙クローズ
			if overflow == 0 && len(stack) > 0 {
				top := stack[len(stack)-1]
				switch {
				case top == atom.P && isFallbackBlock(tag):
					popOne()
				case tag == atom.Li && top == atom.Li:
					popOne()
				case (tag == atom.Dt || tag == atom.Dd) && (top == atom.Dt || top == atom.Dd):
					popOne()
				case (tag == atom.Td || tag == atom.Th) && (top == atom.Td || top == atom.Th):
					popOne()
				case tag == atom.Tr:
					if top == atom.Td || top == atom.Th {
						popOne()
					}
					if len(stack) > 0 && stack[len(stack)-1] == atom.Tr {
						popOne()
					}
				}
			}
			if !skipping() {
				switch {
				case tag == atom.Br:
					rd.lineBreak()
				case isFallbackBlankBlock(tag):
					rd.flush()
					rd.blankLine()
				case tag == atom.Tr:
					rd.flush()
					rowCells = 0
				case tag == atom.Td || tag == atom.Th:
					if rowCells > 0 {
						rd.cellSeparator()
					}
					rowCells++
				case isFallbackBlock(tag):
					rd.flush()
				}
			}
			if isVoidElement(tag) {
				continue
			}
			if tag == atom.Title && !titleDone && overflow == 0 && len(stack) < maxDepth && counts[atom.Template] == 0 {
				inTitle = true
			}
			pushTag(tag)

		case html.EndTagToken:
			if overflow > 0 {
				overflow--
				continue
			}
			name, _ := z.TagName()
			tag := atom.Lookup(name)
			popTag(tag)
			if !skipping() {
				switch {
				case isFallbackBlankBlock(tag):
					rd.flush()
					rd.blankLine()
				case tag == atom.Tr || isFallbackBlock(tag):
					rd.flush()
				}
			}
		}
	}

	if rd.stopped {
		// 処理量上限に達した場合も、直前まで読み込んだ段落は確定して表示する
		rd.stopped = false
	}
	rd.flush()
	return &Page{
		Title: strings.Join(strings.Fields(titleBuf.String()), " "),
		Lines: trimLines(rd.lines),
	}, nil
}

func isVoidElement(a atom.Atom) bool {
	switch a {
	case atom.Area, atom.Base, atom.Br, atom.Col, atom.Embed, atom.Hr, atom.Img,
		atom.Input, atom.Link, atom.Meta, atom.Param, atom.Source, atom.Track, atom.Wbr:
		return true
	}
	return false
}

func isHeadAllowedTag(a atom.Atom) bool {
	switch a {
	case atom.Html, atom.Head, atom.Title, atom.Base, atom.Link, atom.Meta,
		atom.Style, atom.Script, atom.Noscript, atom.Template:
		return true
	}
	return false
}

func isFallbackBlankBlock(a atom.Atom) bool {
	switch a {
	case atom.P, atom.Blockquote, atom.Table, atom.Pre,
		atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		return true
	}
	return false
}

func isFallbackBlock(a atom.Atom) bool {
	if isFallbackBlankBlock(a) {
		return true
	}
	switch a {
	case atom.Address, atom.Article, atom.Aside, atom.Caption, atom.Dd, atom.Details,
		atom.Div, atom.Dl, atom.Dt, atom.Fieldset, atom.Figcaption, atom.Figure,
		atom.Footer, atom.Form, atom.Header, atom.Hr, atom.Li, atom.Main, atom.Nav,
		atom.Noscript, atom.Ol, atom.Section, atom.Summary, atom.Ul:
		return true
	}
	return false
}
