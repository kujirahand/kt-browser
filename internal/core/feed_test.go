package core

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/kt-browser/internal/testenv"
)

// localTime は UTC の時刻を、一覧に出る形（この端末の時刻）にする。time.Local を書き換えて固定すると、並行して動く
// goroutine の読み取りと競合する。
func localTime(t *testing.T, utc string) string {
	t.Helper()
	v, err := time.Parse(time.RFC3339, utc)
	if err != nil {
		t.Fatal(err)
	}
	return v.Local().Format("2006-01-02 15:04")
}

func TestParseFeed(t *testing.T) {
	for _, tt := range []struct {
		name, src string
		want      Feed
	}{
		{"RSS 2.0", `<?xml version="1.0" encoding="Shift_JIS"?>
<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom" xmlns:itunes="http://i.test/"><channel>
<itunes:title>x</itunes:title><atom:link href="https://h.test/rss" rel="self"/><image><title>絵</title><link>https://h.test/i</link></image>
<title>題 &amp; 名</title><link> https://h.test/ </link><description><![CDATA[<p>説明</p><p>続き</p>]]></description>
<item><title><![CDATA[<b>太字</b> List<String>&nbsp;A&amp;B]]></title><link>https://h.test/1</link><pubDate>Fri, 02 Jan 2026 15:04:05 +0900</pubDate><description>&lt;style&gt;p{}&lt;/style&gt;a&lt;br&gt;b</description></item>
<item><guid>https://h.test/2</guid><pubDate>Fri, 02 Jan 2026 15:04:05 XYZ</pubDate></item>
<item><title>三</title><guid isPermaLink="false">https://h.test/3</guid></item>
</channel></rss>`,
			Feed{Title: "題 & 名", URL: "https://h.test/", Description: "説明 続き", Items: []FeedItem{
				{Title: "太字 List<String> A&B", URL: "https://h.test/1", Date: localTime(t, "2026-01-02T06:04:05Z"), Summary: "a b"},
				{URL: "https://h.test/2", Date: "Fri, 02 Jan 2026 15:04:05 XYZ"},
				{Title: "三"}}}},
		{"RSS 1.0", `<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns="http://purl.org/rss/1.0/" xmlns:dc="http://purl.org/dc/elements/1.1/">
<channel><title>t</title><link>https://h.test/</link><items><rdf:Seq/></items></channel>
<item><title>a</title><link>/a</link><dc:date>2026-01-02T03:04:05Z</dc:date></item></rdf:RDF>`,
			Feed{Title: "t", URL: "https://h.test/", Items: []FeedItem{{Title: "a", URL: "/a", Date: localTime(t, "2026-01-02T03:04:05Z")}}}},
		{"Atom", `<feed xmlns="http://www.w3.org/2005/Atom" xml:base="https://h.test/blog/"><title>t</title><subtitle type="html">&lt;i&gt;s&lt;/i&gt;</subtitle>
<link rel="self" href="feed.xml"/><link href="./"/>
<entry><title>Use &lt;b&gt;</title><link rel="enclosure" href="x.mp3"/><link rel="alternate" href="1"/><updated>2026-02-01T00:00:00Z</updated><published>2026-01-01T00:00:00Z</published>
<content type="xhtml"><div xmlns="http://www.w3.org/1999/xhtml"><p>本<b>文</b></p><p>次</p></div></content></entry></feed>`,
			Feed{Title: "t", URL: "https://h.test/blog/", Description: "s", Items: []FeedItem{
				{Title: "Use <b>", URL: "https://h.test/blog/1", Date: localTime(t, "2026-01-01T00:00:00Z"), Summary: "本文 次"}}}},
		{"不正な文字と実体", "\n<rss><channel><title>a\x0b & b&nbsp;c &copy;</title></channel></rss>", Feed{Title: "a & b c ©"}},
	} {
		got, ok := ParseFeed([]byte(tt.src))
		if !ok || !reflect.DeepEqual(*got, tt.want) {
			t.Errorf("%s: ok=%v\n got %+v\nwant %+v", tt.name, ok, *got, tt.want)
		}
	}
}

func TestParseFeedRejects(t *testing.T) {
	for _, src := range []string{"", "text", "<svg/>", "<html><feed/></html>", "<rss/>", "<rss><channel><title>a", "<rss><channel><item>"} {
		if _, ok := ParseFeed([]byte(src)); ok {
			t.Errorf("ParseFeed(%q) が成功した", src)
		}
	}
}

func TestParseFeedLimits(t *testing.T) {
	src := "<rss><channel>" + strings.Repeat("<item><title>"+strings.Repeat("あ", 600)+"</title></item>", maxFeedItems+1) + "</channel></rss>"
	feed, ok := ParseFeed([]byte(src))
	if !ok || !feed.More || len(feed.Items) != maxFeedItems || feed.Items[0].Title != strings.Repeat("あ", maxFeedTitle)+"…" {
		t.Errorf("ok=%v more=%v items=%d", ok, feed.More, len(feed.Items))
	}
}

// 深い入れ子と、閉じていない要素の多いフィードで、スタックや時間を使いすぎない。
func TestParseFeedPerformance(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	start := time.Now()
	ParseFeed([]byte("<rss><channel><item><title>" + strings.Repeat("<a>", 1<<20) + "</title>"))
	ParseFeed([]byte("<rss><channel><item><description>" + strings.Repeat("&lt;b&gt;", 1<<19) + "</description></item></channel></rss>"))
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("%v かかった", d)
	}
}
