package core

import (
	"io"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// fallbackEntry は開いている要素。scope などは、終了タグや暗黙の終了がそこを越えて
// 外側の要素を閉じてはいけない境界の位置（自分を含む。なければ -1）。
// 境界を毎回探すと「<span><div><label>…</span></span>…」で入力長の2乗かかるため、積むときに求めておく。
type fallbackEntry struct {
	tag     atom.Atom
	scope   int32 // 通常の要素の境界（td や object など）
	table   int32 // 表の部品の境界（table と template）
	item    int32 // li・dt・dd の暗黙の終了の境界
	special int32 // span などインライン要素の境界（ブロック要素など）
	effect  bool  // 開始時に改行などを出力したので、終了時にも対応する処理をする
}

// fallback はトークン列から本文を取り出す簡易描画の状態。
type fallback struct {
	rd          *renderer
	contentOnly bool

	stack    []fallbackEntry
	open     map[atom.Atom][]int32 // 開いている要素の stack 上の位置
	skips    int                   // 開いている要素のうち、中身を表示しないものの数
	rowCells []int                 // 開いている tr ごとのセル数
	root     int                   // 表示対象の最も外側の要素の位置（<main> に絞り込むまでは 0）
	inMain   bool
	inAnchor bool
	headSeen bool

	title     strings.Builder
	titleDone bool
}

// renderTokensFallback は HTML パーサーが失敗したとき（要素の入れ子が 512 段を超える場合など）の
// 描画。トークナイザーでテキストだけを取り出し、リンクは付けずに表示する。
// 深さが maxDepth に達した部分のテキストは通常描画と同じく出力しない。
func renderTokensFallback(r io.Reader, contentOnly bool, width, workBudget int) (*Page, error) {
	f := &fallback{
		rd:          &renderer{width: width, contentOnly: contentOnly, disableAll: true, work: &workBudget},
		contentOnly: contentOnly,
		open:        map[atom.Atom][]int32{},
	}
	z := html.NewTokenizer(r)
	for len(f.rd.lines) < MaxLines && f.rd.cells < MaxCells && !f.rd.stopped {
		tt := z.Next()
		if tt == html.ErrorToken {
			if err := z.Err(); err != nil && err != io.EOF {
				return nil, err
			}
			break
		}
		// 生トークン長を処理量に計上し、巨大なコメントや属性でも予算内で止める
		if !f.rd.chargeWork(max(len(z.Raw()), 1)) {
			break
		}
		switch tt {
		case html.TextToken:
			f.text(string(z.Text()))
		case html.StartTagToken, html.SelfClosingTagToken:
			f.startTag(z, tt == html.SelfClosingTagToken)
		case html.EndTagToken:
			name, _ := z.TagName()
			f.endTag(atom.Lookup(name))
		}
		if f.inMain && len(f.stack) <= f.root {
			break // <main> が閉じたので、以降は表示しない
		}
	}

	// 処理量上限に達した場合も、直前まで読み込んだ段落は確定して表示する
	f.rd.stopped = false
	f.rd.work = nil
	f.popTo(f.root)
	f.rd.flush()
	return &Page{
		Title:      strings.Join(strings.Fields(f.title.String()), " "),
		Lines:      trimLines(f.rd.lines),
		Simplified: true,
	}, nil
}

// last は開いている tag のうち最も内側の位置を返す。なければ -1。
func (f *fallback) last(tag atom.Atom) int32 {
	if s := f.open[tag]; len(s) > 0 {
		return s[len(s)-1]
	}
	return -1
}

func (f *fallback) top() fallbackEntry {
	if len(f.stack) == 0 {
		return fallbackEntry{scope: -1, table: -1, item: -1, special: -1}
	}
	return f.stack[len(f.stack)-1]
}

// foreign は SVG・MathML の中（foreignObject 内の HTML を除く）なら true を返す。
func (f *fallback) foreign() bool {
	return max(f.last(atom.Svg), f.last(atom.Math)) > f.last(atom.Foreignobject)
}

func (f *fallback) skipping() bool {
	return f.skips > 0 || len(f.stack)-f.root >= maxDepth
}

func (f *fallback) skipTag(tag atom.Atom) bool {
	switch tag {
	case atom.Head, atom.Title, atom.Script, atom.Style, atom.Template:
		return true
	case atom.Noscript, atom.Nav, atom.Header, atom.Footer, atom.Aside, atom.Form:
		return f.contentOnly
	}
	return false
}

func (f *fallback) text(s string) {
	top := f.top().tag
	if top == atom.Title && !f.titleDone && f.last(atom.Template) < 0 && !f.foreign() {
		for _, r := range s {
			if f.title.Len()+utf8.RuneLen(r) > maxFallbackTitleBytes {
				break
			}
			f.title.WriteRune(r)
		}
		return
	}
	// 「<head><title>t</title>本文」のように </head> を省略して本文の文字が始まった場合
	if (top == atom.Head || top == atom.Noscript) && f.last(atom.Template) < 0 && strings.TrimSpace(s) != "" {
		f.closeFrom(f.last(atom.Head), 0)
	}
	if !f.skipping() {
		f.rd.addText(s)
	}
}

func (f *fallback) startTag(z *html.Tokenizer, selfClosing bool) {
	name, hasAttr := z.TagName()
	tag := atom.Lookup(name)

	// 「<svg><g>」の後に p などが来たら、パーサーと同じく SVG は終わったとみなす。
	// SVG の title の中には HTML を書けるので、そこでは終わらせない。
	if f.foreign() && isForeignBreakout(tag) {
		if pos := max(f.last(atom.Svg), f.last(atom.Math)); f.last(atom.Title) < pos {
			f.closeFrom(pos, 0)
		}
	}
	foreign := f.foreign()
	// トークナイザーは noscript の中身をタグごと1つの文字列にするが、スクリプト無効なら通常の HTML。
	// SVG 内の title や style も同様に、生テキストとして扱わない。
	if tag == atom.Noscript || foreign {
		z.NextIsNotRawText()
	}
	// </head> が省略されて本文要素が始まった場合は head を閉じる。
	// template の中の要素では閉じない（閉じると template の中身が表示されてしまう）。
	if f.last(atom.Head) >= 0 && f.last(atom.Template) < 0 && !isHeadAllowedTag(tag) {
		f.closeFrom(f.last(atom.Head), 0)
	}

	switch tag {
	case 0, atom.Html, atom.Body:
		return
	case atom.Head:
		if f.headSeen {
			return
		}
		f.headSeen = true
	case atom.Br:
		if !f.skipping() {
			f.rd.lineBreak()
		}
		return
	case atom.Img:
		if f.inAnchor && !f.skipping() {
			f.imageAlt(z, hasAttr)
		}
		return
	case atom.A:
		f.inAnchor = !(foreign && selfClosing)
	}
	// 書式要素は「<b><nav>…</b>…</nav>」のように交差して閉じられ、閉じ忘れも多い。
	// 表示に影響しないので、入れ子にも深さにも数えない。
	if isFormattingTag(tag) {
		return
	}
	if !foreign && !f.closeImplied(tag) {
		return
	}
	if isVoidElement(tag) {
		if tag == atom.Hr && !f.skipping() {
			f.openEffect(tag)
		}
		return
	}
	// HTML の要素では「<script/>」の / は無視され、開始タグとして扱われる
	if selfClosing && (foreign || tag == atom.Svg || tag == atom.Math) {
		return
	}
	if tag == atom.Main && f.contentOnly && !f.inMain && !f.skipping() {
		// 通常描画と同じく最初の <main> だけを表示するため、それまでの出力を捨てる
		f.rd = &renderer{width: f.rd.width, contentOnly: true, disableAll: true, work: f.rd.work}
		f.inMain, f.root = true, len(f.stack)
		for i := range f.stack { // 外側の要素の終了処理が、新しい出力に影響しないようにする
			f.stack[i].effect = false
		}
		f.push(tag)
		return
	}
	f.push(tag)
}

func (f *fallback) imageAlt(z *html.Tokenizer, more bool) {
	for more {
		var key, val []byte
		key, val, more = z.TagAttr()
		if string(key) == "alt" {
			f.rd.addText(string(val))
			return
		}
	}
}

// closeImplied は、tag の開始によって暗黙に終わる要素を閉じる。
// 間に閉じ忘れの要素があっても（「<p><span>a<p>」など）、まとめて閉じる。
// tag 自体を無視すべきなら false を返す。
func (f *fallback) closeImplied(tag atom.Atom) bool {
	switch tag {
	case atom.Form:
		// 「<table><form><tr>」の form は、パーサーでは中身のない要素になる
		switch f.top().tag {
		case atom.Table, atom.Tbody, atom.Thead, atom.Tfoot, atom.Tr:
			return false
		}
	case atom.Li:
		f.closeFrom(f.last(atom.Li), f.top().item)
	case atom.Dt, atom.Dd:
		f.closeFrom(max(f.last(atom.Dt), f.last(atom.Dd)), f.top().item)
	case atom.Option, atom.Optgroup:
		f.closeFrom(f.last(atom.Option), f.top().special)
		if tag == atom.Optgroup {
			f.closeFrom(f.last(atom.Optgroup), f.top().special)
		}
	case atom.Td, atom.Th, atom.Tr, atom.Tbody, atom.Thead, atom.Tfoot, atom.Caption:
		if f.last(atom.Table) < 0 {
			return false // パーサーと同じく、表の外にある表の部品は無視する
		}
		f.closeFrom(f.last(atom.Caption), f.top().table)
		f.closeFrom(max(f.last(atom.Td), f.last(atom.Th)), f.top().table)
		if tag == atom.Td || tag == atom.Th {
			if f.last(atom.Tr) < max(f.top().table, 0) {
				f.push(atom.Tr) // <tr> の省略
			}
			return true
		}
		f.closeFrom(f.last(atom.Tr), f.top().table)
		if tag != atom.Tr {
			f.closeFrom(max(f.last(atom.Tbody), f.last(atom.Thead), f.last(atom.Tfoot)), f.top().table)
		}
	}
	if isFallbackBlock(tag) {
		f.closeFrom(f.last(atom.P), f.top().scope)
	}
	return true
}

func (f *fallback) endTag(tag atom.Atom) {
	pos := f.last(tag)
	top := f.top()
	switch tag {
	case atom.A:
		f.inAnchor = false
	case atom.Template, atom.Head, atom.Svg, atom.Math:
		f.closeFrom(pos, 0)
	case atom.Table, atom.Tr, atom.Td, atom.Th, atom.Tbody, atom.Thead, atom.Tfoot, atom.Caption:
		f.closeFrom(pos, top.table)
	case atom.Li:
		f.closeFrom(pos, max(top.scope, f.last(atom.Ul), f.last(atom.Ol)))
	default:
		if isFallbackSpecial(tag) {
			f.closeFrom(pos, top.scope)
		} else {
			f.closeFrom(pos, top.special)
		}
	}
}

// closeFrom は pos にある要素と、その内側の要素をすべて閉じる。
// pos が負（該当なし）か、境界 stop より外側なら何もしない。
func (f *fallback) closeFrom(pos, stop int32) {
	if pos >= 0 && pos >= stop {
		f.popTo(int(pos))
	}
}

// popTo は開いている要素が n 個になるまで内側から閉じる。
func (f *fallback) popTo(n int) {
	for len(f.stack) > n {
		e := f.top()
		f.stack = f.stack[:len(f.stack)-1]
		s := f.open[e.tag]
		f.open[e.tag] = s[:len(s)-1]
		if f.skipTag(e.tag) {
			f.skips--
		}
		if e.tag == atom.Title && f.title.Len() > 0 {
			f.titleDone = true
		}
		if e.effect {
			f.closeEffect(e.tag)
		}
	}
}

func (f *fallback) push(tag atom.Atom) {
	pos := int32(len(f.stack))
	e := f.top()
	e.tag, e.effect = tag, false
	switch tag {
	case atom.Template, atom.Table:
		e.scope, e.table = pos, pos
	case atom.Td, atom.Th, atom.Caption, atom.Object, atom.Applet, atom.Marquee, atom.Foreignobject:
		e.scope = pos
	}
	if isFallbackSpecial(tag) {
		e.special = pos
		switch tag {
		case atom.Li, atom.Dt, atom.Dd, atom.Address, atom.Div, atom.P:
		default:
			e.item = pos
		}
	}
	if f.skipTag(tag) {
		f.skips++
	}
	isRoot := f.inMain && int(pos) == f.root
	if !f.skipping() && !isRoot {
		e.effect = f.openEffect(tag)
	}
	f.stack = append(f.stack, e)
	f.open[tag] = append(f.open[tag], pos)
}

// openEffect は要素の開始に伴う改行や区切りを出力する。終了時の処理も必要なら true を返す。
func (f *fallback) openEffect(tag atom.Atom) bool {
	rd := f.rd
	if rd.pre > 0 {
		return false
	}
	switch {
	case tag == atom.Tr:
		// 行の中のブロック要素で改行すると区切りだけの行ができるため、行全体を1段落にまとめる
		if rd.inline > 0 {
			rd.addText(" ")
		} else {
			rd.flush()
		}
		rd.inline++
		f.rowCells = append(f.rowCells, 0)
	case tag == atom.Td || tag == atom.Th:
		if n := len(f.rowCells); n > 0 {
			if f.rowCells[n-1] > 0 {
				rd.cellSeparator()
			}
			f.rowCells[n-1]++
		}
		return false
	case tag == atom.Pre:
		if rd.inline > 0 {
			return false
		}
		rd.flush()
		rd.blankLine()
		rd.pre++
	case isFallbackBlock(tag):
		f.blockBreak(tag)
	default:
		return false
	}
	return true
}

func (f *fallback) closeEffect(tag atom.Atom) {
	rd := f.rd
	switch tag {
	case atom.Tr:
		rd.inline--
		f.rowCells = f.rowCells[:len(f.rowCells)-1]
		if rd.inline == 0 {
			rd.flush()
		}
	case atom.Pre:
		rd.pre--
		rd.flushPre()
		rd.blankLine()
	default:
		f.blockBreak(tag)
	}
}

func (f *fallback) blockBreak(tag atom.Atom) {
	if f.rd.inline > 0 {
		f.rd.addText(" ")
		return
	}
	f.rd.flush()
	if isFallbackBlankBlock(tag) {
		f.rd.blankLine()
	}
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

// isFormattingTag は HTML 仕様の書式要素（formatting elements）なら true を返す。
func isFormattingTag(a atom.Atom) bool {
	switch a {
	case atom.A, atom.B, atom.Big, atom.Code, atom.Em, atom.Font, atom.I, atom.Nobr,
		atom.S, atom.Small, atom.Strike, atom.Strong, atom.Tt, atom.U:
		return true
	}
	return false
}

// isFallbackSpecial は、インライン要素の終了タグが越えて閉じてはいけない要素なら true を返す。
func isFallbackSpecial(a atom.Atom) bool {
	if isFallbackBlock(a) {
		return true
	}
	switch a {
	case atom.Applet, atom.Button, atom.Center, atom.Dir, atom.Foreignobject, atom.Head,
		atom.Iframe, atom.Marquee, atom.Menu, atom.Object, atom.Script, atom.Select,
		atom.Style, atom.Tbody, atom.Td, atom.Template, atom.Textarea, atom.Tfoot,
		atom.Th, atom.Thead, atom.Title, atom.Tr:
		return true
	}
	return false
}

// isForeignBreakout は、SVG・MathML の中に現れるとそれを終わらせる HTML 要素なら true を返す。
func isForeignBreakout(a atom.Atom) bool {
	switch a {
	case atom.B, atom.Big, atom.Blockquote, atom.Body, atom.Br, atom.Center, atom.Code,
		atom.Dd, atom.Div, atom.Dl, atom.Dt, atom.Em, atom.Embed, atom.H1, atom.H2, atom.H3,
		atom.H4, atom.H5, atom.H6, atom.Head, atom.Hr, atom.I, atom.Img, atom.Li, atom.Menu,
		atom.Meta, atom.Nobr, atom.Ol, atom.P, atom.Pre, atom.Ruby, atom.S, atom.Small,
		atom.Span, atom.Strong, atom.Strike, atom.Sub, atom.Sup, atom.Table, atom.Tt,
		atom.U, atom.Ul, atom.Var:
		return true
	}
	return false
}
