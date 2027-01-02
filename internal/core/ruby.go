package core

import (
	"bytes"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// rubyState は、辿っている <ruby> の状態。ルビは「漢字(かんじ)」の形で出す。
//
// 括弧は <rt> の始めと終わりではなく、次の文字を出すときに付ける。空の <rt> には括弧を付けず、
// "<rb>漢</rb><rb>字</rb><rt>かん</rt><rt>じ</rt>" のように続くルビは「漢字(かんじ)」とまとめるため。
type rubyState struct {
	hide  bool       // ルビを出さない（RenderOptions.HideRuby）
	marks []rubyMark // 辿っている <ruby>
	note  int        // 辿っている <rt> と <rtc> の深さ
	open  bool       // "(" を出して、まだ ")" を出していない
}

// skips は、<ruby> の中の要素 a を表示しないなら true を返す。括弧は自分で付けるので、<rp> は使わない。
func (s *rubyState) skips(a atom.Atom) bool {
	return len(s.marks) > 0 && (a == atom.Rp || s.hide && isRubyNote(a))
}

func isRubyNote(a atom.Atom) bool {
	return a == atom.Rt || a == atom.Rtc
}

// rubyMark は、<ruby> を始めたときの状態。
type rubyMark struct {
	runs      int // 段落の文字の数。これより前は <ruby> の外
	skipSpace bool
}

// beginRuby は <ruby> を始める。ソースを読みやすくするための改行が、本文の空白にならないようにする。
func (rd *renderer) beginRuby() {
	rd.ruby.marks = append(rd.ruby.marks, rubyMark{len(rd.runs), rd.skipSpace})
	rd.skipSpace = true
}

func (rd *renderer) endRuby() {
	rd.closeNote()
	rd.trimRuby()
	last := len(rd.ruby.marks) - 1
	rd.skipSpace = rd.skipSpace && rd.ruby.marks[last].skipSpace
	rd.ruby.marks = rd.ruby.marks[:last]
}

// trimRuby は、<ruby> の中で最後に出した空白を除く。ルビを省いても "漢 <rt>かん</rt>字" が「漢 字」にならない。
func (rd *renderer) trimRuby() {
	if n := len(rd.ruby.marks); rd.pre == 0 && n > 0 && len(rd.runs) > rd.ruby.marks[n-1].runs {
		rd.runs = trimRightSpace(rd.runs)
	}
}

// beginNote は <rt> か <rtc> を始める。<rtc> は別の読みや訳なので、前のルビとまとめない。
func (rd *renderer) beginNote(tag atom.Atom) {
	if tag == atom.Rtc {
		rd.closeNote()
	}
	rd.ruby.note++
}

func (rd *renderer) endNote(tag atom.Atom) {
	if rd.ruby.open && rd.pre == 0 {
		rd.runs = trimRightSpace(rd.runs) // "<rt> かん </rt>字" の空白を、本文に残さない
	}
	rd.ruby.note--
	if tag == atom.Rtc {
		rd.closeNote()
	}
}

// beforeRuby は、<ruby> の中で文字 r を出す前に、必要な括弧を出す。
func (rd *renderer) beforeRuby(r rune) {
	space := unicode.IsSpace(r)
	switch {
	case rd.ruby.open && (r == '\n' || !space && rd.ruby.note == 0):
		spaces := rd.closeNote()
		rd.runs = append(rd.runs, spaces...) // 「漢(かん) 字(じ)」の間の空白は、括弧の外に残す
	case !rd.ruby.open && !space && rd.ruby.note > 0:
		if rd.pre == 0 {
			rd.runs = trimRightSpace(rd.runs)
		}
		rd.ruby.open = true
		rd.rubyParen('(')
	}
}

// closeNote は、開いている括弧を閉じる。括弧の前から除いた空白を返す。
func (rd *renderer) closeNote() (spaces []cell) {
	if !rd.ruby.open {
		return nil
	}
	rd.ruby.open = false
	if rd.pre == 0 {
		trimmed := trimRightSpace(rd.runs)
		spaces = append(spaces, rd.runs[len(trimmed):]...)
		rd.runs = trimmed
	}
	rd.rubyParen(')')
	return spaces
}

func (rd *renderer) rubyParen(r rune) {
	if rd.appendCell(cell{r: r, link: rd.linkCur, ruby: true}, false) && rd.linkCur != 0 {
		rd.linkText.WriteRune(r)
	}
}

// takeRuns は、組み立て中の段落を取り出して空にする。
func (rd *renderer) takeRuns() []cell {
	runs := rd.runs
	rd.runs, rd.zeroRun = nil, 0
	for i := range rd.ruby.marks {
		rd.ruby.marks[i].runs = 0
	}
	return runs
}

// rubyElement は、<ruby> と、その中の <rt> などを描画する。ほかの要素なら false を返す。
func (rd *renderer) rubyElement(n *html.Node) bool {
	switch {
	case n.DataAtom == atom.Ruby:
		rd.beginRuby()
		rd.walkChildren(n)
		rd.endRuby()
	case rd.ruby.skips(n.DataAtom):
		if n.DataAtom != atom.Rp {
			rd.trimRuby()
		}
		rd.hiddenAnchors(n)
		rd.markLastCell()
	case len(rd.ruby.marks) > 0 && isRubyNote(n.DataAtom):
		rd.beginNote(n.DataAtom)
		rd.walkChildren(n)
		rd.endNote(n.DataAtom)
	default:
		return false
	}
	return true
}

// hiddenAnchors は、表示しない n の中の id なども、ページ内リンクの移動先として覚える。
func (rd *renderer) hiddenAnchors(n *html.Node) {
	for c := n.FirstChild; c != nil && rd.canWalk() && rd.consumeWork(); c = c.NextSibling {
		rd.addAnchor(c)
		rd.depth++
		rd.hiddenAnchors(c)
		rd.depth--
	}
}

// markLastCell は、位置を待っている名前を直前の文字の位置にする。省いたルビの移動先を、次の段落にしないため。
func (rd *renderer) markLastCell() {
	if len(rd.runs) == 0 || len(rd.anchors.pending) == 0 {
		return
	}
	if c := &rd.runs[len(rd.runs)-1]; c.mark > 0 {
		rd.anchors.assign(int(c.mark))
	} else {
		rd.markCell(c)
	}
}

// ---- Markdown ----

// ruby は <ruby> を「漢字(かんじ)」の形で書く。
func (w *mdWriter) ruby(n *html.Node) {
	saved := w.rubyStart
	w.rubyStart = len(w.text)
	w.rubyDepth++
	skip := w.skipSpace
	w.skipSpace = true // 始めの改行を、本文の空白にしない
	w.children(n)
	w.skipSpace = w.skipSpace && skip
	w.rubyDepth--
	w.rubyEnd = 0
	w.space = w.space && len(w.text) <= w.rubyStart
	w.rubyStart = min(saved, len(w.text)) // 途中で段落を書き出すと、text は短くなる
}

// rubyNote は <rt> か <rtc> を括弧に入れて書く。続く <rt> は、前の括弧の中にまとめる。
func (w *mdWriter) rubyNote(n *html.Node) {
	if w.hideRuby {
		w.space = w.space && len(w.text) <= w.rubyStart
		return
	}
	if w.inNote {
		w.children(n)
		return
	}
	w.inNote = true
	text, lead, _ := w.capture(func() { w.children(n) })
	w.inNote = false
	if text == "" {
		return
	}
	if n.DataAtom == atom.Rt && w.rubyEnd > 0 && w.rubyEnd == len(w.text) {
		w.text = w.text[:len(w.text)-1]
		w.space = w.space || lead
		w.put(text + ")")
	} else {
		w.space = false
		w.put("(" + text + ")")
	}
	w.rubyEnd = 0
	if n.DataAtom == atom.Rt {
		w.rubyEnd = len(w.text)
	}
}

// rawNote は、コードの中の <rt> か <rtc> を b に書く。end は、前のルビの ")" の位置。次の end を返す。
func (w *mdWriter) rawNote(b *bytes.Buffer, n *html.Node, end int, walk func()) int {
	start := b.Len()
	if n.DataAtom == atom.Rt && end > 0 && end == start {
		b.Truncate(start - 1)
	} else {
		b.WriteByte('(')
	}
	body := b.Len()
	w.inNote = true
	walk()
	w.inNote = false
	if b.Len() == body && body > start {
		b.Truncate(start)
		return end
	}
	b.WriteByte(')')
	if n.DataAtom == atom.Rt {
		return b.Len()
	}
	return 0
}
