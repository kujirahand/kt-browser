package app

import (
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

func isJSONType(ct string) bool {
	mt := mediaType(ct)
	return mt == "application/json" || mt == "text/json" ||
		strings.HasPrefix(mt, "application/") && strings.HasSuffix(mt, "+json") // application/ld+json など
}

// isXMLType は、フィードかもしれない XML かどうかを返す。application/xml で配信されるフィードも多い。
func isXMLType(ct string) bool {
	switch mediaType(ct) {
	case "application/rss+xml", "application/atom+xml", "application/rdf+xml", "application/xml", "text/xml":
		return true
	}
	return false
}

// xmlEncoding は XML 宣言の encoding に一致する。
var xmlEncoding = regexp.MustCompile(`^\s*<\?xml\s[^>]*?\sencoding\s*=\s*["']([A-Za-z0-9._:-]+)["']`)

// xmlCharset は本文の先頭 head の XML 宣言から、文字コードの名前を返す。なければ空文字。
func xmlCharset(head []byte) string {
	m := xmlEncoding.FindSubmatch(head)
	if m == nil {
		return ""
	}
	label := string(m[1])
	if strings.HasPrefix(strings.ToLower(label), "utf-16") {
		return "" // 宣言を ASCII として読めたなら、UTF-16 ではない
	}
	return label
}

// feedHTML はフィードを記事一覧の HTML にする。記事を見出しにするので、見出しの移動と目次も使える。
func feedHTML(feed *core.Feed) string {
	var b strings.Builder
	paragraph := func(s string) {
		if s != "" {
			fmt.Fprintf(&b, "<p>%s</p>", html.EscapeString(s))
		}
	}
	link := func(u, text string) string {
		if u == "" {
			return html.EscapeString(text)
		}
		return fmt.Sprintf(`<a href="%s">%s</a>`, html.EscapeString(u), html.EscapeString(text))
	}
	title := feed.Title
	if title == "" {
		title = i18n.T("フィード")
	}
	fmt.Fprintf(&b, "<title>%s</title><main><h1>%s</h1>", html.EscapeString(title), html.EscapeString(title))
	paragraph(feed.Description)
	if feed.URL != "" {
		fmt.Fprintf(&b, "<p>%s</p>", link(feed.URL, i18n.T("サイトを開く")))
	}
	if len(feed.Items) == 0 {
		paragraph(i18n.T("記事はありません。"))
	}
	for _, it := range feed.Items {
		title := it.Title
		if title == "" {
			title = i18n.T("（題名なし）")
		}
		fmt.Fprintf(&b, "<h2>%s</h2>", link(it.URL, title))
		switch {
		case it.Date != "" && it.Summary != "":
			fmt.Fprintf(&b, "<p>%s<br>%s</p>", html.EscapeString(it.Date), html.EscapeString(it.Summary))
		default:
			paragraph(it.Date + it.Summary)
		}
	}
	if feed.More {
		paragraph(i18n.T("記事が多いため、先頭の %d 件だけを表示しています。", len(feed.Items)))
	}
	b.WriteString("</main>")
	return b.String()
}
