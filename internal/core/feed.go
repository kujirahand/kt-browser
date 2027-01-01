package core

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"net/mail"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
)

const (
	maxFeedItems   = 2000 // 一覧に出す記事の数の上限
	maxFeedExcerpt = 200  // 記事の概要として出す文字数
	maxFeedTitle   = 500  // 題名の文字数の上限
)

// Feed は RSS・Atom のフィード。文字列はタグを除いた1行の文字で、URL は絶対 URL とは限らない。
type Feed struct {
	Title       string
	URL         string // サイトの URL
	Description string
	Items       []FeedItem
	More        bool // 記事が多すぎるため、残りを読んでいない
}

// FeedItem はフィードの記事。分からないものは空文字にする。
type FeedItem struct {
	Title   string
	URL     string
	Date    string
	Summary string
}

var (
	errNotFeed  = errors.New("not a feed")
	errFeedFull = errors.New("too many items")
)

const (
	dcNamespace      = "http://purl.org/dc/elements/1.1/"
	contentNamespace = "http://purl.org/rss/1.0/modules/content/"
	xmlNamespace     = "http://www.w3.org/XML/1998/namespace"
)

// ParseFeed は UTF-8 に変換した RSS（0.9x・1.0・2.0）か Atom を読む。フィードでないか、XML として壊れていれば false を返す。
func ParseFeed(src []byte) (*Feed, bool) {
	// XML で使えない文字が1つ混じっただけで、フィード全体が読めなくなるのを防ぐ
	src = bytes.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' || r == '\ufeff' || r == '\ufffe' || r == '\uffff' {
			return -1
		}
		return r
	}, src)
	d := xml.NewDecoder(bytes.NewReader(src))
	d.Strict = false // "&nbsp;" や、エスケープしていない "&" を含むフィードも読む
	d.Entity = xml.HTMLEntity
	// 本文は変換済みなので、XML 宣言の encoding では変換しない
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	p := feedParser{d: d}
	err := p.root()
	if errors.Is(err, errFeedFull) {
		p.feed.More, err = true, nil
	}
	return &p.feed, err == nil
}

type feedParser struct {
	d    *xml.Decoder
	feed Feed
}

func (p *feedParser) root() error {
	for {
		tok, err := p.d.Token()
		if err != nil {
			return err
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "rss", "RDF":
			found := false
			err := p.children(func(c xml.StartElement) error {
				switch c.Name.Local {
				case "channel":
					found = true
					return p.channel(c)
				case "item": // RSS 1.0 では、記事が channel の外にある
					found = true
					return p.item(c)
				}
				return p.d.Skip()
			})
			if err == nil && !found {
				return errNotFeed
			}
			return err
		case "feed":
			return p.atom(start)
		}
		return errNotFeed
	}
}

// children は、読み終えた開始タグの直下の要素ごとに fn を呼ぶ。fn は、その要素を終了タグまで読む。
func (p *feedParser) children(fn func(xml.StartElement) error) error {
	for {
		tok, err := p.d.Token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if err := fn(t); err != nil {
				return err
			}
		case xml.EndElement:
			return nil
		}
	}
}

func (p *feedParser) channel(parent xml.StartElement) error {
	return p.children(func(c xml.StartElement) error {
		// <itunes:title> や <atom:link rel="self"> を、題名やサイトの URL と取り違えない
		if c.Name.Space != parent.Name.Space {
			return p.d.Skip()
		}
		switch c.Name.Local {
		case "title":
			return p.setHTML(&p.feed.Title, maxFeedTitle)
		case "link":
			return p.setText(&p.feed.URL)
		case "description":
			return p.setHTML(&p.feed.Description, maxFeedExcerpt)
		case "item":
			return p.item(c)
		}
		return p.d.Skip()
	})
}

func (p *feedParser) item(parent xml.StartElement) error {
	if len(p.feed.Items) >= maxFeedItems {
		return errFeedFull
	}
	var it FeedItem
	var guid, content, dcDate string
	err := p.children(func(c xml.StartElement) error {
		switch {
		case isFeedExtension(c.Name, dcNamespace, "dc", "date"):
			return p.setText(&dcDate)
		case isFeedExtension(c.Name, contentNamespace, "content", "encoded"):
			return p.setHTML(&content, maxFeedExcerpt)
		case c.Name.Space != parent.Name.Space:
			return p.d.Skip()
		}
		switch c.Name.Local {
		case "title":
			return p.setHTML(&it.Title, maxFeedTitle)
		case "link":
			return p.setText(&it.URL)
		case "guid":
			if strings.EqualFold(xmlAttr(c, "isPermaLink"), "false") {
				return p.d.Skip()
			}
			return p.setText(&guid)
		case "pubDate":
			return p.setText(&it.Date)
		case "description":
			return p.setHTML(&it.Summary, maxFeedExcerpt)
		}
		return p.d.Skip()
	})
	if it.URL == "" && (strings.HasPrefix(guid, "https://") || strings.HasPrefix(guid, "http://")) {
		it.URL = guid // 省略時も URL のはずだが、ただの番号を入れるフィードがある
	}
	if it.Date == "" {
		it.Date = dcDate
	}
	it.Date = feedDate(it.Date)
	if it.Summary == "" {
		it.Summary = content
	}
	p.feed.Items = append(p.feed.Items, it)
	return err
}

func (p *feedParser) atom(parent xml.StartElement) error {
	base := xmlBase(nil, parent)
	return p.children(func(c xml.StartElement) error {
		if c.Name.Space != parent.Name.Space {
			return p.d.Skip()
		}
		switch c.Name.Local {
		case "title":
			return p.setAtomText(&p.feed.Title, c, maxFeedTitle)
		case "subtitle", "tagline": // tagline は Atom 0.3
			return p.setAtomText(&p.feed.Description, c, maxFeedExcerpt)
		case "link":
			setAtomLink(&p.feed.URL, c, base)
		case "entry":
			return p.entry(c, base)
		}
		return p.d.Skip()
	})
}

func (p *feedParser) entry(parent xml.StartElement, base *url.URL) error {
	if len(p.feed.Items) >= maxFeedItems {
		return errFeedFull
	}
	base = xmlBase(base, parent)
	var it FeedItem
	var updated, content string
	err := p.children(func(c xml.StartElement) error {
		if c.Name.Space != parent.Name.Space {
			return p.d.Skip()
		}
		switch c.Name.Local {
		case "title":
			return p.setAtomText(&it.Title, c, maxFeedTitle)
		case "link":
			setAtomLink(&it.URL, c, base)
		case "published", "issued":
			return p.setText(&it.Date)
		case "updated", "modified":
			return p.setText(&updated)
		case "summary":
			return p.setAtomText(&it.Summary, c, maxFeedExcerpt)
		case "content":
			return p.setAtomText(&content, c, maxFeedExcerpt)
		}
		return p.d.Skip()
	})
	if it.Date == "" {
		it.Date = updated
	}
	it.Date = feedDate(it.Date)
	if it.Summary == "" {
		it.Summary = content
	}
	p.feed.Items = append(p.feed.Items, it)
	return err
}

// text は今の要素を終了タグまで読み、中の文字をつなげて返す。
func (p *feedParser) text() (string, error) {
	var b strings.Builder
	for depth := 0; ; {
		tok, err := p.d.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if feedBreaks[strings.ToLower(t.Name.Local)] {
				b.WriteByte(' ')
			}
		case xml.EndElement:
			if depth == 0 {
				return b.String(), nil
			}
			depth--
			if feedBreaks[strings.ToLower(t.Name.Local)] {
				b.WriteByte(' ')
			}
		case xml.CharData:
			b.Write(t)
		}
	}
}

// 同じ要素が2つあれば、先のものを使う。

func (p *feedParser) setText(dst *string) error {
	s, err := p.text()
	if *dst == "" {
		*dst = strings.TrimSpace(s)
	}
	return err
}

func (p *feedParser) setHTML(dst *string, limit int) error {
	s, err := p.text()
	if *dst == "" {
		*dst = shorten(htmlText(s, limit), limit)
	}
	return err
}

// setAtomText は type 属性に従って読む。省略時は "text" で、"<b>" も題名の文字そのもの。
func (p *feedParser) setAtomText(dst *string, start xml.StartElement, limit int) error {
	switch strings.ToLower(xmlAttr(start, "type")) {
	case "html", "text/html":
		return p.setHTML(dst, limit)
	}
	s, err := p.text()
	if *dst == "" {
		*dst = shorten(s, limit)
	}
	return err
}

func setAtomLink(dst *string, start xml.StartElement, base *url.URL) {
	rel := xmlAttr(start, "rel")
	if *dst != "" || rel != "" && !strings.EqualFold(rel, "alternate") {
		return // rel="self" はフィード自身、"enclosure" は音声など
	}
	href := strings.TrimSpace(xmlAttr(start, "href"))
	if u, err := url.Parse(href); err == nil && base != nil && len(href) <= maxURLBytes {
		href = base.ResolveReference(u).String()
	}
	*dst = href
}

// xmlBase は xml:base 属性があれば、それを反映した基準の URL を返す。
func xmlBase(base *url.URL, start xml.StartElement) *url.URL {
	for _, a := range start.Attr {
		if a.Name.Local != "base" || a.Name.Space != xmlNamespace && a.Name.Space != "xml" || len(a.Value) > maxResolveBaseBytes {
			continue
		}
		u, err := url.Parse(strings.TrimSpace(a.Value))
		if err != nil {
			continue
		}
		if base != nil {
			u = base.ResolveReference(u)
		}
		return u
	}
	return base
}

func xmlAttr(start xml.StartElement, name string) string {
	for _, a := range start.Attr {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// isFeedExtension は拡張の要素かどうかを返す。xmlns の宣言がないフィードでは、接頭辞がそのまま Space に入る。
func isFeedExtension(name xml.Name, namespace, prefix, local string) bool {
	return name.Local == local && (name.Space == namespace || name.Space == prefix)
}

// feedBreaks は、前後の文字をつなげない要素。
var feedBreaks = map[string]bool{
	"p": true, "div": true, "br": true, "hr": true, "li": true, "ul": true, "ol": true, "dt": true, "dd": true, "tr": true,
	"td": true, "th": true, "table": true, "pre": true, "blockquote": true, "section": true, "article": true, "figure": true,
	"figcaption": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
}

// htmlText は HTML の断片から文字を取り出す。limit 文字を十分に超えたら、残りは読まない。
// "List<String>" のように、HTML にない名前のタグは文字として残す。
func htmlText(s string, limit int) string {
	if !strings.ContainsAny(s, "<&") {
		return s
	}
	var b strings.Builder
	z := html.NewTokenizer(strings.NewReader(s))
	hidden := false
	size := 0 // 空白を除いたバイト数。1文字は4バイト以下なので、limit の4倍までは読む
	for size <= limit*utf8.UTFMax {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		raw := string(z.Raw())
		tok := z.Token()
		switch tt {
		case html.TextToken:
			if !hidden {
				b.WriteString(tok.Data)
				for _, word := range strings.Fields(tok.Data) {
					size += len(word)
				}
			}
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			switch {
			case tok.DataAtom == 0:
				b.WriteString(raw)
			case tok.Data == "script" || tok.Data == "style":
				hidden = tt == html.StartTagToken
			case feedBreaks[tok.Data]:
				b.WriteByte(' ')
			}
		}
	}
	return b.String()
}

// shorten は空白をまとめて1行にし、limit 文字を超える分を省く。
func shorten(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	n := 0
	for i := range s {
		if n == limit {
			return s[:i] + "…"
		}
		n++
	}
	return s
}

// feedDate は日時を、この端末の時刻の "2026-01-02 15:04" にする。読み取れなければ元の文字を返す。
func feedDate(s string) string {
	const layout = "2006-01-02 15:04"
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Local().Format(layout)
	}
	if t, err := mail.ParseDate(s); err == nil {
		// "EST" などの略称は、この端末の時間帯でなければ時差が分からず、0 とみなされる。誤った時刻に直さない
		name, offset := t.Zone()
		if offset != 0 || name == "" || name == "UTC" || name == "GMT" || name == "UT" || name == "Z" {
			return t.Local().Format(layout)
		}
	}
	return shorten(s, 40)
}
