package core

import (
	"bytes"
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const (
	maxStylesheets     = 30    // 1ページで取得する CSS のファイルの数
	maxStylesheetRules = 50000 // 取得した CSS から覚える display の規則の合計。ページを表示している間、メモリに残る
)

// Stylesheets は、ページが <link> で指定した CSS を解析したもの。索引は <link> の href（前後の空白を除いたもの）。
// 作った後は変えないので、複数の goroutine や描画で共有できる。
//
// 使うのは display の指定だけ。CSS にある背景画像は、ほとんどがアイコンなどの飾りなので、表示しない。
type Stylesheets map[string]*cssRules

// StylesheetLink は、取得すべき CSS。
type StylesheetLink struct {
	Href string // Stylesheets の索引
	URL  string
}

// StylesheetLinks は、body の背景画像が隠れているかどうかを知るために、取得すべき CSS を文書に出てくる順に返す。
// 表示する背景画像のないページでは、無駄な通信をしないよう、何も返さない。
func StylesheetLinks(body []byte, page *url.URL) []StylesheetLink {
	lower := bytes.ToLower(body)
	if !bytes.Contains(lower, []byte("background")) || !bytes.Contains(lower, []byte("stylesheet")) {
		return nil
	}
	doc, err := html.ParseWithOptions(bytes.NewReader(body), html.ParseOptionEnableScripting(false))
	if err != nil || !hasBackgroundURL(collectBackgrounds(doc, nil)) {
		return nil
	}
	rd := &renderer{base: documentBase(doc, page)}
	if rd.base != nil {
		rd.baseLen = len(rd.base.String())
	}
	var links []StylesheetLink
	seen := map[string]bool{}
	walkStyles(doc, func(n *html.Node) {
		href, ok := stylesheetHref(n)
		if !ok || seen[href] || len(seen) >= maxStylesheets {
			return
		}
		seen[href] = true
		if target, ok := rd.resolve(href); ok {
			links = append(links, StylesheetLink{Href: href, URL: target})
		}
	})
	return links
}

// hasBackgroundURL は、表示しうる背景画像があるなら true を返す。"data:" のものは表示しない。
func hasBackgroundURL(backgrounds map[*html.Node][]string) bool {
	for _, urls := range backgrounds {
		for _, u := range urls {
			if len(u) <= maxURLBytes && (len(u) < 5 || !strings.EqualFold(u[:5], "data:")) {
				return true
			}
		}
	}
	return false
}

// stylesheetHref は、n がページに働く CSS の <link> なら、その href を返す。
func stylesheetHref(n *html.Node) (string, bool) {
	if n.DataAtom != atom.Link {
		return "", false
	}
	rel, _ := attr(n, "rel")
	sheet := false
	for name := range strings.FieldsSeq(strings.ToLower(rel)) {
		if name == "alternate" { // 利用者が選んだときだけ働く
			return "", false
		}
		sheet = sheet || name == "stylesheet"
	}
	if _, disabled := attr(n, "disabled"); !sheet || disabled {
		return "", false
	}
	if kind, _ := attr(n, "type"); strings.TrimSpace(kind) != "" && !strings.EqualFold(strings.TrimSpace(kind), "text/css") {
		return "", false
	}
	href, _ := attr(n, "href")
	href = strings.TrimSpace(href)
	return href, href != "" && len(href) <= maxURLBytes
}

// ParseStylesheets は、links の順に bodies（索引は URL）の CSS を解析する。取得できなかったものは bodies になくてよい。
func ParseStylesheets(links []StylesheetLink, bodies map[string][]byte) Stylesheets {
	sheets := Stylesheets{}
	left := maxStylesheetRules
	for _, link := range links {
		body, ok := bodies[link.URL]
		if !ok {
			continue
		}
		s := stylesheet{displays: cssRules{limit: left}}
		s.parse(strings.TrimPrefix(string(body), "\ufeff"), 0)
		s.displays.sort()
		left -= s.displays.count
		sheets[link.Href] = &s.displays
	}
	return sheets
}

// visibility は、要素が "display: none" で隠れているかどうかを調べる。
type visibility struct {
	sheets []*cssRules // 後のものほど強い
	work   cssWork
	hidden map[*html.Node]bool // 調べた要素
}

// isHidden は、n か、その祖先が隠れているなら true を返す。分からなければ、画像を見落とさないよう false を返す。
func (v *visibility) isHidden(n *html.Node) bool {
	// <body> を隠しておいて JavaScript で見せるページがある。本文は表示しているので、画像だけを隠さない
	if n == nil || n.Type != html.ElementNode || n.DataAtom == atom.Html || n.DataAtom == atom.Body {
		return false
	}
	hidden, ok := v.hidden[n]
	if !ok {
		hidden = v.displayNone(n) || v.isHidden(n.Parent) // 木の深さは HTML パーサーが制限している
		v.hidden[n] = hidden
	}
	return hidden
}

func (v *visibility) displayNone(n *html.Node) bool {
	var best *cssRule
	for _, rs := range v.sheets {
		if rule := v.work.find(rs, n); rule != nil && (best == nil || rule.weight >= best.weight) {
			best = rule
		}
	}
	if v.work < 0 {
		best = nil
	}
	if style, _ := attr(n, "style"); len(style) <= maxInlineStyle {
		if none, important, ok := cssDisplay(style); ok && (important || best == nil || best.weight < importantWeight) {
			return none
		}
	}
	return best != nil && best.none
}
