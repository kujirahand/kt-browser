package core

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// contentFinder は「本文のみ」で表示する範囲を探す。
type contentFinder struct {
	images bool // 画像だけの範囲も中身があるとみなす
	forms  []Form
	fields map[*html.Node]FieldRef // 表示する欄。フォームに属さない欄は表示しない

	seq     int // 要素の文書順の番号
	main    *html.Node
	mainSeq int
	role    *html.Node
	roleSeq int
}

// contentRoot は「本文のみ」で表示する範囲を返す。次の順に探し、中身のあるものを使う。
//
//  1. 最初の <main>
//  2. 最初の role="main"
//  3. 文書全体。<article> には絞り込まない。記事一覧では複数並び、その外にも本文があることが多いため
//
// JavaScript が後から中身を入れる空の <main> を選ぶと、何も表示されなくなるので飛ばす。CSS の背景画像は、空の <main> にも
// 飾りとして付くので、中身とみなさない。
func contentRoot(doc *html.Node, images bool, forms []Form, fields map[*html.Node]FieldRef) *html.Node {
	f := &contentFinder{images: images, forms: forms, fields: fields}
	f.walk(doc, 0)
	switch {
	case f.main != nil:
		return f.main
	case f.role != nil:
		return f.role
	}
	return doc
}

// walk は n の中に表示する中身があれば true を返す。1回の走査で済むよう、候補も同時に探す。
func (f *contentFinder) walk(n *html.Node, depth int) bool {
	if depth >= maxDepth {
		return false
	}
	switch n.Type {
	case html.TextNode:
		return strings.TrimSpace(n.Data) != ""
	case html.ElementNode, html.DocumentNode:
	default:
		return false
	}
	switch n.DataAtom {
	case atom.Head, atom.Title, atom.Script, atom.Style, atom.Template, atom.Noscript, atom.Nav, atom.Header, atom.Footer, atom.Aside:
		return false
	case atom.Img:
		return f.images
	}
	if ref, ok := f.fields[n]; ok {
		return f.forms[ref.Form].Fields[ref.Field].Type != "hidden"
	}
	f.seq++
	seq := f.seq
	content := false
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if f.walk(c, depth+1) {
			content = true
		}
	}
	if !content || n.Type != html.ElementNode || n.Namespace != "" {
		return content
	}
	if n.DataAtom == atom.Main && (f.main == nil || seq < f.mainSeq) {
		f.main, f.mainSeq = n, seq
	}
	if role, _ := attr(n, "role"); strings.EqualFold(strings.TrimSpace(role), "main") && (f.role == nil || seq < f.roleSeq) {
		f.role, f.roleSeq = n, seq
	}
	return content
}

// headerHeadings は「本文のみ」で、<header> の中の見出しだけを表示する。記事の題名が header に入っていることが多いため。
func (rd *renderer) headerHeadings(n *html.Node) {
	for c := n.FirstChild; c != nil && rd.canWalk(); c = c.NextSibling {
		if c.Type != html.ElementNode || !rd.consumeWork() {
			continue
		}
		rd.depth++
		switch {
		case headingLevel(c.DataAtom) > 0:
			rd.walkNode(c)
		case !hiddenInContent(c.DataAtom):
			rd.headerHeadings(c)
		}
		rd.depth--
	}
}

// hiddenInContent は「本文のみ」で中身を表示しない要素なら true を返す。
func hiddenInContent(a atom.Atom) bool {
	switch a {
	case atom.Head, atom.Title, atom.Script, atom.Style, atom.Template, atom.Noscript, atom.Nav, atom.Footer, atom.Aside:
		return true
	}
	return false
}
