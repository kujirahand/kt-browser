package core

import (
	"net/url"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const maxAnchors = 50000 // 1ページで覚えるページ内リンクの移動先の数の上限

// anchorMarks は、ページ内リンクの移動先（id と <a name>）が何行目に出たかを調べる。
//
// 折り返しや表の整形が済むまで行番号は決まらないので、要素の次に出る文字に印（cell.mark）を付け、
// その文字が行に出力されたときに行番号を記録する。
type anchorMarks struct {
	pending []string       // 次に出る文字を待っている名前
	mark    map[string]int // 名前から印の番号（1始まり）
	rows    []int          // 印の番号-1 の文字が出た行。出ていなければ -1
}

// addAnchor は n の id などを、次に出る文字の位置として覚える。
func (rd *renderer) addAnchor(n *html.Node) {
	if n.Type != html.ElementNode {
		return
	}
	for _, a := range n.Attr {
		if !rd.chargeWork(len(a.Key) + 1) {
			return
		}
		if a.Namespace != "" || a.Val == "" || (a.Key != "id" && !(a.Key == "name" && n.DataAtom == atom.A)) {
			continue
		}
		if len(rd.anchors.mark)+len(rd.anchors.pending) < maxAnchors {
			rd.anchors.pending = append(rd.anchors.pending, a.Val)
		}
	}
}

// addRootAnchors は、表示の範囲 root とその外側の要素の id を、先頭の位置として覚える。
// 「本文へ移動」のリンクは、<main> そのものの id を指すことが多い。
func (rd *renderer) addRootAnchors(root *html.Node) {
	for n := root; n != nil; n = n.Parent {
		rd.addAnchor(n)
	}
}

// markCell は、位置を待っている名前があれば c に印を付ける。
func (rd *renderer) markCell(c *cell) {
	m := &rd.anchors
	if len(m.pending) == 0 || unicode.IsSpace(c.r) || unicode.IsControl(c.r) || RuneWidth(c.r) == 0 {
		return // 行の端で除かれるかもしれない文字には付けない
	}
	if m.mark == nil {
		m.mark = make(map[string]int)
	}
	m.rows = append(m.rows, -1)
	c.mark = int32(len(m.rows))
	m.assign(len(m.rows))
}

func (m *anchorMarks) assign(mark int) {
	for _, name := range m.pending {
		if _, ok := m.mark[name]; !ok { // 同じ id が複数あれば、最初のものへ移動する
			m.mark[name] = mark
		}
	}
	m.pending = nil
}

// lineAnchors は名前から lines の添字を返す。
func (rd *renderer) lineAnchors(lines []Line) map[string]int {
	m := &rd.anchors
	if len(m.pending) > 0 { // 後ろに文字がないもの（ページの最後の <a id="bottom"> など）
		if m.mark == nil {
			m.mark = make(map[string]int)
		}
		m.rows = append(m.rows, -1)
		m.assign(len(m.rows))
	}
	if len(m.mark) == 0 || len(lines) == 0 {
		return nil
	}
	// 文字が出力されなかったもの（「列名: 値」で列名になったセルなど）は、次に出力されたものの位置とみなす
	skipped := rd.leadingBlanks()
	next := len(lines) - 1
	for i := len(m.rows) - 1; i >= 0; i-- {
		if m.rows[i] >= 0 {
			next = min(max(m.rows[i]-skipped, 0), len(lines)-1)
		}
		m.rows[i] = next
	}
	anchors := make(map[string]int, len(m.mark))
	for name, mark := range m.mark {
		anchors[name] = m.rows[mark-1]
	}
	return anchors
}

// Anchor は URL の "#" より後ろ（エスケープされたまま）が指す行を返す。見つからなければ false を返す。
func (p *Page) Anchor(fragment string) (int, bool) {
	if line, ok := p.Anchors[fragment]; ok {
		return line, true
	}
	if name, err := url.PathUnescape(fragment); err == nil {
		if line, ok := p.Anchors[name]; ok {
			return line, true
		}
	}
	return 0, fragment == "" || strings.EqualFold(fragment, "top") // "#" と "#top" はページの先頭
}
