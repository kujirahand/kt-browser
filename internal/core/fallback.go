package core

import (
	"io"
	"math"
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
	scope   int32     // 通常の要素の境界（td や object など）
	table   int32     // 表の部品の境界（table と template）
	item    int32     // li・dt・dd の暗黙の終了の境界
	special int32     // span などインライン要素の境界（ブロック要素など）
	skip    bool      // 中身を表示しない
	effect  bool      // 開始時に改行などを出力したので、終了時にも対応する処理をする
	foreign bool      // SVG・MathML の要素（<svg> と <math> 自身を含む）
	anchor  bool      // 開始前の inAnchor。中で閉じ忘れた <a> の影響を、isAnchorMarker の要素の外に出さない
	ended   bool      // 終了タグは来たが、内側の要素が残っているので中身がまだ続いている（form だけ）
	out     *renderer // 中身の出力先
}

// fallbackTable は開いている表の出力。パーサーは、表の中のセルの外に書かれた文字や要素を表の前に移す。
// 同じ順に表示するため、表の中身は rd にためておき、表が閉じたときに outer へ移す。
type fallbackTable struct {
	outer  *renderer
	rd     *renderer
	prefix string // 表が始まったときの接頭辞
}

// fallbackPrefix は見出しや li の開始前の接頭辞と字下げ、見出しのレベル。
type fallbackPrefix struct {
	prefix, indent string
	level          int
}

// fallback はトークン列から本文を取り出す簡易描画の状態。
type fallback struct {
	rd          *renderer // 最も外側の出力先
	active      *renderer // 最後に使った出力先。表示幅の合計はここに引き継ぐ
	contentOnly bool

	stack    []fallbackEntry
	open     map[atom.Atom][]int32 // 開いている要素の stack 上の位置
	skips    int                   // 開いている要素のうち、中身を表示しないものの数
	formats  map[atom.Atom][]int32 // 閉じていない書式要素の、開いたときの stack の長さ
	rowCells []int                 // 開いている tr ごとのセル数
	tables   []fallbackTable       // 出力をためている表
	prefixes []fallbackPrefix      // 開いている見出しと li ごとの、開始前の接頭辞
	items    []fallbackPrefix      // リストの深さごとの li の接頭辞。項目ごとに作ると処理量が深さに比例する
	root     int                   // 表示対象の最も外側の要素の位置（<main> に絞り込むまでは 0）
	inMain   bool
	done     bool // <main> が閉じたので、以降は表示しない
	full     bool // 行数などの上限に達したので、以降は出力せずに <main> だけを探す
	inAnchor bool
	headSeen bool // head が始まったか、head なしで本文が始まった
	formSeen bool // form が始まり、まだ </form> が来ていない

	title     strings.Builder
	titleDone bool
}

// renderTokensFallback は HTML パーサーが失敗したとき（要素の入れ子が 512 段を超える場合など）の
// 描画。トークナイザーでテキストだけを取り出し、リンクは付けずに表示する。
// 深さが maxDepth に達した部分のテキストは通常描画と同じく出力しない。
func renderTokensFallback(r io.Reader, contentOnly bool, width, workBudget int) (*Page, error) {
	return renderTokens(r, RenderOptions{ContentOnly: contentOnly, Width: width}, workBudget)
}

// renderTokens は opts のうち、ContentOnly・Width・WrapPre・HideRuby だけに従う。
func renderTokens(r io.Reader, opts RenderOptions, workBudget int) (*Page, error) {
	contentOnly := opts.ContentOnly
	f := &fallback{
		rd:          &renderer{width: opts.Width, wrapPre: opts.WrapPre, ruby: rubyState{hide: opts.HideRuby}, contentOnly: contentOnly, disableAll: true, work: &workBudget},
		contentOnly: contentOnly,
		open:        map[atom.Atom][]int32{},
		formats:     map[atom.Atom][]int32{},
	}
	f.active = f.rd
	z := html.NewTokenizer(r)
	for !f.active.stopped {
		if len(f.active.lines) >= MaxLines || f.active.cells >= MaxCells {
			// 通常描画は <main> に絞ってから行を作るので、<main> より前の行だけで上限に達しても <main> を探し続ける
			if !contentOnly || f.inMain {
				break
			}
			f.full = true
		}
		z.AllowCDATA(f.top().foreign) // パーサーと同じく、CDATA は SVG・MathML の要素の直下だけで文字として扱う
		tt := z.Next()
		if tt == html.ErrorToken {
			if err := z.Err(); err != nil && err != io.EOF {
				return nil, err
			}
			break
		}
		// 生トークン長を処理量に計上し、巨大なコメントや属性でも予算内で止める
		if !f.active.chargeWork(max(len(z.Raw()), 1)) {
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
		if f.done {
			break
		}
	}

	// 処理量上限に達した場合も、直前まで読み込んだ段落は確定して表示する
	workBudget = math.MaxInt
	f.rd.stopped = false
	for _, e := range f.stack {
		e.out.stopped = false
	}
	f.popTo(f.root) // 開いたままの要素を閉じ、ためておいた表も出力する
	f.use(f.rd).flush()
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
		return fallbackEntry{scope: -1, table: -1, item: -1, special: -1, out: f.rd}
	}
	return f.stack[len(f.stack)-1]
}

// use は出力先を rd に切り替える。MaxCells を全体で守るため、表示幅の合計を引き継ぐ。
func (f *fallback) use(rd *renderer) *renderer {
	if rd != f.active {
		rd.cells = f.active.cells
		f.active = rd
	}
	return rd
}

// outside は、いまの位置に書かれた文字や要素の出力先を返す。
// 「<table>文字<tr>」のようにセルの外にあるものは、表の前に出す。
func (f *fallback) outside() *renderer {
	top := f.top()
	if isTableContext(top.tag) && top.table >= 0 && f.stack[top.table].effect { // SVG 内の tr には表がない
		return f.use(f.tables[len(f.tables)-1].outer)
	}
	return f.use(top.out)
}

// foreign は SVG・MathML の中なら true を返す。foreignObject や desc など、中に HTML を書ける要素
// （isIntegrationPoint）の中では false を返す。
func (f *fallback) foreign() bool {
	svg, math := f.last(atom.Svg), f.last(atom.Math)
	if svg > math {
		return svg > max(f.last(atom.Foreignobject), f.last(atom.Desc), f.last(atom.Title))
	}
	return math > max(f.last(atom.Mi), f.last(atom.Mo), f.last(atom.Mn), f.last(atom.Ms), f.last(atom.Mtext))
}

// skipping は、いまの位置の内容を出力しないなら true を返す。
func (f *fallback) skipping() bool {
	return f.full || f.hidden()
}

// hidden は、いまの位置が表示しない要素の中か、深すぎるなら true を返す。
func (f *fallback) hidden() bool {
	return f.done || f.skips > 0 || len(f.stack)-f.root >= maxDepth
}

func (f *fallback) skipTag(tag atom.Atom) bool {
	switch tag {
	case atom.Head, atom.Title, atom.Script, atom.Style, atom.Template:
		return true
	case atom.Noscript, atom.Nav, atom.Header, atom.Footer, atom.Aside:
		return f.contentOnly
	}
	return false
}

func (f *fallback) text(s string) {
	top := f.top().tag
	if top == atom.Title && !f.titleDone && f.last(atom.Template) < 0 && !f.top().foreign {
		for _, r := range s {
			if f.title.Len()+utf8.RuneLen(r) > maxFallbackTitleBytes {
				break
			}
			f.title.WriteRune(r)
		}
		return
	}
	// 「<head><title>t</title>本文」のように </head> を省略して本文の文字が始まった場合
	blank := strings.TrimSpace(s) == ""
	if !blank {
		if (top == atom.Head || top == atom.Noscript) && f.last(atom.Template) < 0 {
			f.closeFrom(f.last(atom.Head), 0)
		}
		if top == atom.Colgroup {
			f.popTo(len(f.stack) - 1)
		}
		f.headSeen = true
	}
	if f.skipping() {
		return
	}
	if blank {
		f.use(f.top().out).addText(s) // 空白だけなら、表の中にあっても移さない
	} else {
		f.outside().addText(s)
	}
}

func (f *fallback) startTag(z *html.Tokenizer, selfClosing bool) {
	name, hasAttr := z.TagName()
	tag := atom.Lookup(name)

	// 「<svg><g>」の後に p などが来たら、パーサーと同じく SVG は終わったとみなす。
	if isForeignBreakout(tag) {
		f.leaveForeign()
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

	if !f.headSeen && tag != atom.Html && tag != atom.Head {
		// 「<noscript>文字</noscript><p>」のように <head> を省略した場合も、head の中として扱う
		f.headSeen = true
		if isHeadAllowedTag(tag) {
			f.push(atom.Head)
		}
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
			f.outside().lineBreak()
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
		f.formats[tag] = append(f.formats[tag], int32(len(f.stack)))
		return
	}
	if !foreign && !f.closeImplied(tag) {
		return
	}
	if isVoidElement(tag) {
		if tag == atom.Hr && !f.skipping() {
			f.outside().rule()
		}
		return
	}
	// HTML の要素では「<script/>」の / は無視され、開始タグとして扱われる
	if selfClosing && (foreign || tag == atom.Svg || tag == atom.Math) {
		return
	}
	if tag == atom.Main && !foreign && f.contentOnly && !f.inMain && !f.hidden() {
		// 通常描画と同じく最初の <main> だけを表示するため、それまでの出力を捨てる
		f.rd = &renderer{width: f.rd.width, wrapPre: f.rd.wrapPre, ruby: rubyState{hide: f.rd.ruby.hide}, contentOnly: true, disableAll: true, work: f.rd.work}
		f.active = f.rd
		f.rowCells, f.tables, f.prefixes = nil, nil, nil
		f.inMain, f.root, f.full = true, len(f.stack), false
		for i := range f.stack { // 外側の要素の終了処理が、新しい出力に影響しないようにする
			f.stack[i].effect = false
			f.stack[i].out = f.rd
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
			f.outside().addText(string(val))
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
		if f.last(atom.Template) >= 0 {
			break
		}
		if f.formSeen {
			return false // form の中の form は無視される
		}
		f.formSeen = true
		if f.betweenCells() {
			// 「<table><form><tr>」の form は、パーサーでは中身のない要素になる。改行だけする
			if !f.contentOnly && !f.skipping() {
				f.openEffect(f.use(f.top().out), atom.Hr)
			}
			return false
		}
	case atom.Table:
		// 「<table><tr><table>」のようにセルの外で次の表が始まったら、前の表は終わる
		if f.betweenCells() {
			f.popTo(int(f.top().table))
		}
	case atom.Li:
		f.closeFrom(f.last(atom.Li), f.top().item)
	case atom.Dt, atom.Dd:
		f.closeFrom(max(f.last(atom.Dt), f.last(atom.Dd)), f.top().item)
	case atom.Rb, atom.Rtc, atom.Rp, atom.Rt:
		if ruby := f.last(atom.Ruby); ruby >= 0 && ruby >= f.top().scope {
			for top := f.top().tag; hasImpliedEnd(top) && !(top == atom.Rtc && (tag == atom.Rp || tag == atom.Rt)); top = f.top().tag {
				f.popTo(len(f.stack) - 1)
			}
		}
	case atom.Option, atom.Optgroup:
		f.closeFrom(f.last(atom.Option), f.top().special)
		if tag == atom.Optgroup {
			f.closeFrom(f.last(atom.Optgroup), f.top().special)
		}
	case atom.Td, atom.Th, atom.Tr, atom.Tbody, atom.Thead, atom.Tfoot, atom.Caption, atom.Colgroup:
		table := f.top().table
		if table < 0 || f.stack[table].tag != atom.Table {
			return false // パーサーと同じく、表の外にある表の部品は無視する
		}
		// 「<table><div><tr>」の div のような、間で開いたままの要素もまとめて閉じる
		parent := table
		if tag == atom.Td || tag == atom.Th || tag == atom.Tr {
			parent = max(parent, f.last(atom.Tbody), f.last(atom.Thead), f.last(atom.Tfoot))
		}
		cell := tag == atom.Td || tag == atom.Th
		if tr := f.last(atom.Tr); cell && tr > parent {
			f.popTo(int(tr) + 1)
			return true
		}
		f.popTo(int(parent) + 1)
		if cell {
			f.push(atom.Tr) // <tr> の省略
		}
		return true
	}
	if isFallbackBlock(tag) {
		f.closeFrom(f.last(atom.P), f.top().scope)
	}
	if headingLevel(tag) > 0 && headingLevel(f.top().tag) > 0 {
		f.popTo(len(f.stack) - 1)
	}
	return true
}

// betweenCells は、表の中でセルにも caption にも入っていなければ true を返す。
func (f *fallback) betweenCells() bool {
	table := f.last(atom.Table)
	return table >= 0 && table == f.top().table &&
		max(f.last(atom.Td), f.last(atom.Th), f.last(atom.Caption)) < table
}

func (f *fallback) lastHeading() int32 {
	return max(f.last(atom.H1), f.last(atom.H2), f.last(atom.H3), f.last(atom.H4), f.last(atom.H5), f.last(atom.H6))
}

// leaveForeign は、SVG・MathML の中にいれば、入れ子のものも含めて HTML に戻るまで閉じる。
func (f *fallback) leaveForeign() {
	for f.foreign() {
		f.popTo(int(max(f.last(atom.Svg), f.last(atom.Math))))
	}
}

func (f *fallback) endTag(tag atom.Atom) {
	if tag == atom.P || tag == atom.Br {
		f.leaveForeign() // 開始タグと同じく、SVG の中の「</p>」「</br>」も SVG を終わらせる
	}
	if isFormattingTag(tag) {
		f.endFormat(tag)
	}
	pos := f.last(tag)
	top := f.top()
	switch tag {
	case atom.A:
		f.inAnchor = false
	case atom.Br: // 「</br>」は <br> として扱われる
		if f.last(atom.Template) < 0 {
			f.closeFrom(f.last(atom.Head), 0)
		}
		if !f.skipping() {
			f.outside().lineBreak()
		}
	case atom.P:
		if pos < 0 || pos < top.scope {
			// 対応する <p> がない「</p>」は、空の段落として扱われる
			pos = int32(len(f.stack))
			f.push(tag)
		}
		f.popTo(int(pos))
	case atom.Form:
		f.endForm(pos)
	case atom.Head:
		f.closeFrom(pos, f.last(atom.Template)) // template の中の「</head>」は無視する
	case atom.Template, atom.Svg, atom.Math:
		f.closeFrom(pos, 0)
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		f.closeFrom(f.lastHeading(), top.scope) // 「<h1>…</h3>」でも閉じる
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

// endFormat は、"<ruby><b>漢<rt>かん</b>本文" や "<b><ruby>漢<rt>かん</b>本文" のように、書式要素の中で閉じ忘れた
// ルビを閉じる。書式要素は stack に積まないので、ここで閉じないと、後の本文までルビとして扱ってしまう。
func (f *fallback) endFormat(tag atom.Atom) {
	opened := f.formats[tag]
	for len(opened) > 0 && int(opened[len(opened)-1]) > len(f.stack) { // 外側の要素と一緒に閉じた
		opened = opened[:len(opened)-1]
	}
	f.formats[tag] = opened // 終了タグのたびに同じものを調べ直さない
	top := f.top()
	if len(opened) == 0 || opened[len(opened)-1] <= top.scope { // セルの外の <b> は、中の </b> では閉じない
		return
	}
	start := max(opened[len(opened)-1], top.special+1) // "<b><p><ruby>…</b>" では、<p> は閉じずに <ruby> だけを閉じる
	f.formats[tag] = opened[:len(opened)-1]
	if max(f.last(atom.Ruby), f.last(atom.Rt), f.last(atom.Rtc), f.last(atom.Rp)) >= start {
		f.popTo(int(start))
	}
}

// endForm は </form> を処理する。「<form><div></form>続き</div>」では、パーサーは form だけを
// 開いている要素から外し、div は form の子のまま残す。同じく div が閉じるまでは form の中として扱う。
func (f *fallback) endForm(pos int32) {
	if f.last(atom.Template) < 0 {
		if !f.formSeen {
			return
		}
		f.formSeen = false
	}
	if pos < 0 || pos < f.top().scope {
		return
	}
	// popTo は終了タグの済んだ form もまとめて閉じるので、残りの数は毎回数え直す。
	for len(f.stack)-1 > int(pos) && hasImpliedEnd(f.top().tag) {
		f.popTo(len(f.stack) - 1)
	}
	if len(f.stack) == int(pos)+1 {
		f.popTo(int(pos))
		return
	}
	f.stack[pos].ended = true
	s := f.open[atom.Form]
	f.open[atom.Form] = s[:len(s)-1]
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
	for len(f.stack) > n || (len(f.stack) > f.root && f.top().ended) {
		e := f.top()
		f.stack = f.stack[:len(f.stack)-1]
		if !e.ended {
			s := f.open[e.tag]
			f.open[e.tag] = s[:len(s)-1]
		}
		if e.skip {
			f.skips--
		}
		if isAnchorMarker(e.tag) {
			f.inAnchor = e.anchor
		}
		if e.tag == atom.Title && f.title.Len() > 0 {
			f.titleDone = true
		}
		if e.effect {
			f.closeEffect(e)
		}
	}
	f.done = f.inMain && len(f.stack) <= f.root
}

func (f *fallback) push(tag atom.Atom) {
	pos := int32(len(f.stack))
	var out *renderer
	if isTablePart(tag) {
		out = f.use(f.top().out)
	} else {
		out = f.outside()
	}
	e := f.top()
	foreign := f.foreign()
	e.tag, e.effect, e.ended, e.out = tag, false, false, out
	e.foreign = foreign || tag == atom.Svg || tag == atom.Math
	e.anchor = f.inAnchor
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
	if foreign && isIntegrationPoint(tag) {
		e.scope, e.special, e.item = pos, pos, pos
	}
	note := !foreign && out.ruby.skips(tag)
	if note && tag != atom.Rp && !f.skipping() {
		out.trimRuby()
	}
	e.skip = f.skipTag(tag) || note
	if e.skip {
		f.skips++
	}
	isRoot := f.inMain && int(pos) == f.root
	if !f.skipping() && !isRoot {
		e.effect = f.openEffect(out, tag)
		if e.effect && tag == atom.Table {
			e.out = f.openTable(out)
		}
	}
	f.stack = append(f.stack, e)
	f.open[tag] = append(f.open[tag], pos)
}

// openTable は表の中身の出力先を作る。改行などの状態は表の外から引き継ぐ。
func (f *fallback) openTable(outer *renderer) *renderer {
	rd := &renderer{
		width: outer.width, wrapPre: outer.wrapPre, ruby: rubyState{hide: outer.ruby.hide}, contentOnly: outer.contentOnly, disableAll: true, work: outer.work,
		prefix: outer.prefix, indent: outer.indent, level: outer.level, listDepth: outer.listDepth, inline: outer.inline,
	}
	if len(outer.ruby.marks) > 0 { // 表の中のルビも、ルビとして扱う
		rd.ruby.marks = []rubyMark{{}}
	}
	if len(trimLeftSpace(outer.runs)) > 0 {
		rd.prefix = rd.indent // 「<li>文字<table>」の「- 」は、先に文字のほうに付く
	}
	f.tables = append(f.tables, fallbackTable{outer: outer, rd: rd, prefix: rd.prefix})
	return rd
}

// closeTable は、ためておいた表の中身を表の外の出力に移す。
func (f *fallback) closeTable() {
	t := f.tables[len(f.tables)-1]
	f.tables = f.tables[:len(f.tables)-1]
	t.rd.closeNote()
	f.use(t.rd).flushOutside()
	outer := f.use(t.outer)
	// 閉じた表の描画先は stack や tables の空き領域から参照されたまま残るので、中身は手放す。
	// 残しておくと、深く入れ子になった表で「行数×深さ」のメモリを使う。
	defer func() { t.rd.lines, t.rd.runs = nil, nil }()
	outer.chargeWork(len(t.rd.runs) + len(t.rd.lines))
	if outer.inline > 0 {
		outer.addText(" ")
		if len(outer.runs) == 0 {
			outer.runs = t.rd.runs // 入れ子の表のたびに複製しない
		} else {
			n := min(len(t.rd.runs), max(maxParagraphCells-len(outer.runs), 0))
			outer.runs = append(outer.runs, t.rd.runs[:n]...)
		}
		outer.zeroRun = t.rd.zeroRun
		outer.addText(" ")
		return
	}
	outer.flush()
	outer.blankLine()
	if len(t.rd.lines) > 0 {
		// 表の前に移した文字が先に「- 」を使っていたら、表の1行目は字下げにする
		if rest, ok := strings.CutPrefix(t.rd.lines[0].Text, t.prefix); ok && t.prefix != outer.prefix {
			t.rd.lines[0].Text = outer.prefix + rest
		}
		n := min(len(t.rd.lines), max(MaxLines-len(outer.lines), 0))
		if len(outer.lines) == 0 {
			outer.lines = t.rd.lines
		} else {
			outer.lines = append(outer.lines, t.rd.lines[:n]...)
		}
		if t.rd.prefix != t.prefix {
			outer.prefix = t.rd.prefix
		}
	}
	outer.blankLine()
}

// flushOutside は、行の中（段落を続ける場合）を除いて、組み立て中の段落を確定する。
func (rd *renderer) flushOutside() {
	if rd.inline == 0 {
		rd.flush()
	}
}

// openEffect は要素の開始に伴う改行や区切りを出力する。終了時の処理も必要なら true を返す。
func (f *fallback) openEffect(rd *renderer, tag atom.Atom) bool {
	switch {
	case tag == atom.Ruby:
		rd.beginRuby()
		return true
	case isRubyNote(tag) && len(rd.ruby.marks) > 0:
		rd.beginNote(tag)
		return true
	case rd.pre > 0:
		return false
	case tag == atom.Table:
		// 表の前に移す文字が後から来ることがあるので、改行などは closeTable で出力する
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
	case !isFallbackBlock(tag):
		return false
	case rd.inline > 0:
		rd.addText(" ")
	default:
		rd.flush()
		if isFallbackBlankBlock(tag) {
			rd.blankLine()
		}
		switch tag {
		case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
			level := headingLevel(tag)
			f.setPrefix(rd, fallbackPrefix{strings.Repeat("#", level) + " ", strings.Repeat(" ", level+1), level})
			rd.newHead = true
		case atom.Li:
			p := f.itemPrefix(max(rd.listDepth, 1))
			p.level = rd.level // 見出しの中のリストも見出しのまま
			f.setPrefix(rd, p)
		case atom.Ul, atom.Ol:
			if rd.listDepth == 0 {
				rd.blankLine()
			}
			rd.listDepth++
		}
	}
	return true
}

func (f *fallback) closeEffect(e fallbackEntry) {
	if e.tag == atom.Table {
		f.closeTable()
		return
	}
	rd := f.use(e.out)
	switch {
	case e.tag == atom.Ruby:
		rd.endRuby()
	case isRubyNote(e.tag):
		rd.endNote(e.tag)
	case e.tag == atom.Tr:
		rd.inline--
		f.rowCells = f.rowCells[:len(f.rowCells)-1]
		if rd.inline == 0 {
			rd.flush()
		}
	case e.tag == atom.Pre:
		rd.pre--
		rd.flushPre()
		rd.blankLine()
	case rd.inline > 0:
		rd.addText(" ")
	default:
		rd.flush()
		switch e.tag {
		case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Li:
			saved := f.prefixes[len(f.prefixes)-1]
			f.prefixes = f.prefixes[:len(f.prefixes)-1]
			rd.prefix, rd.indent, rd.level = saved.prefix, saved.indent, saved.level
		case atom.Ul, atom.Ol:
			rd.listDepth--
			if rd.listDepth == 0 {
				rd.blankLine()
			}
		}
		if isFallbackBlankBlock(e.tag) {
			rd.blankLine()
		}
	}
}

// setPrefix は接頭辞を p に変え、終了時に戻せるよう元の値を保存する。
func (f *fallback) setPrefix(rd *renderer, p fallbackPrefix) {
	f.prefixes = append(f.prefixes, fallbackPrefix{rd.prefix, rd.indent, rd.level})
	rd.prefix, rd.indent, rd.level = p.prefix, p.indent, p.level
}

// itemPrefix は、深さ depth のリストの li の接頭辞を返す。
func (f *fallback) itemPrefix(depth int) fallbackPrefix {
	for n := len(f.items); n < depth; n++ {
		indent := strings.Repeat("  ", n)
		f.items = append(f.items, fallbackPrefix{prefix: indent + "- ", indent: indent + "  "})
	}
	return f.items[depth-1]
}

// isTableContext は、直下の文字や要素が表の前に移される要素なら true を返す。
func isTableContext(a atom.Atom) bool {
	switch a {
	case atom.Table, atom.Tbody, atom.Thead, atom.Tfoot, atom.Tr:
		return true
	}
	return false
}

// isTablePart は、表の直下にあっても表の前に移されない要素なら true を返す。
func isTablePart(a atom.Atom) bool {
	switch a {
	case atom.Caption, atom.Colgroup, atom.Tbody, atom.Thead, atom.Tfoot, atom.Tr, atom.Td, atom.Th:
		return true
	}
	return false
}

// hasImpliedEnd は、終了タグを省略でき、</form> で一緒に閉じる要素なら true を返す。
func hasImpliedEnd(a atom.Atom) bool {
	switch a {
	case atom.Dd, atom.Dt, atom.Li, atom.Option, atom.Optgroup, atom.P,
		atom.Rb, atom.Rp, atom.Rt, atom.Rtc:
		return true
	}
	return false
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
	case atom.Applet, atom.Button, atom.Center, atom.Colgroup, atom.Dir, atom.Foreignobject, atom.Head,
		atom.Iframe, atom.Marquee, atom.Menu, atom.Object, atom.Script, atom.Select,
		atom.Style, atom.Tbody, atom.Td, atom.Template, atom.Textarea, atom.Tfoot,
		atom.Th, atom.Thead, atom.Title, atom.Tr:
		return true
	}
	return false
}

// isIntegrationPoint は、SVG・MathML の要素のうち、中に HTML を書けるものなら true を返す。
func isIntegrationPoint(a atom.Atom) bool {
	switch a {
	case atom.Foreignobject, atom.Desc, atom.Title, atom.Mi, atom.Mo, atom.Mn, atom.Ms, atom.Mtext:
		return true
	}
	return false
}

// isAnchorMarker は、中で閉じ忘れた書式要素（<a> など）を、閉じた後に引き継がない要素なら true を返す。
func isAnchorMarker(a atom.Atom) bool {
	switch a {
	case atom.Template, atom.Td, atom.Th, atom.Caption, atom.Object, atom.Applet, atom.Marquee:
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
