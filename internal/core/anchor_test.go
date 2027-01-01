package core

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/kujirahand/kt-browser/internal/testenv"
)

func renderAnchors(t *testing.T, src string, opts RenderOptions) *Page {
	t.Helper()
	page, err := RenderPage(strings.NewReader(src), mustURL(t, "https://h.test/"), opts)
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func TestAnchorLines(t *testing.T) {
	src := `<body id="body"><h1 id="title">Title</h1><p>one two three four five six seven eight nine ten <b id="mid">MIDDLE</b> end</p>
<a name="old"></a><p>OLD</p><ul><li id="li">ITEM</li></ul><pre>x
<span id="pre">PRE</span></pre>
<table><tr><th>K</th><th>V</th></tr><tr id="tr"><td>ROW</td><td id="td">CELL</td></tr></table>
<p id="日本 語">JAPANESE</p><p id="dup">FIRST</p><p id="dup">SECOND</p><img id="img" src="x.png"><p>AFTER</p><a id="bottom"></a></body>`
	want := map[string]string{
		"title": "Title", "mid": "MIDDLE", "old": "OLD", "li": "ITEM", "pre": "PRE", "tr": "ROW", "td": "CELL",
		"%E6%97%A5%E6%9C%AC%20%E8%AA%9E": "JAPANESE", "dup": "FIRST", "img": "AFTER", "bottom": "AFTER",
		"body": "Title", "": "Title", "top": "Title", "TOP": "Title",
	}
	for _, width := range []int{12, 30, 80} {
		page := renderAnchors(t, src, RenderOptions{Width: width})
		for frag, text := range want {
			line, ok := page.Anchor(frag)
			if !ok || !strings.Contains(page.Lines[line].Text, text) {
				t.Errorf("幅%d: Anchor(%q) = %d, %v（%q）, want %q", width, frag, line, ok, page.Lines[line].Text, text)
			}
		}
		if _, ok := page.Anchor("none"); ok {
			t.Errorf("幅%d: ない id が見つかった", width)
		}
	}
}

func TestAnchorContentOnly(t *testing.T) {
	src := `<nav id="menu">MENU</nav><main id="content"><p id="p">TEXT</p></main>`
	page := renderAnchors(t, src, RenderOptions{Width: 40, ContentOnly: true})
	if _, ok := page.Anchor("menu"); ok {
		t.Error("本文のみの表示に、範囲の外の id がある")
	}
	for _, id := range []string{"content", "p"} {
		if line, ok := page.Anchor(id); !ok || page.Lines[line].Text != "TEXT" {
			t.Errorf("Anchor(%q) = %d, %v", id, line, ok)
		}
	}
}

func TestAnchorEmptyPage(t *testing.T) {
	page := renderAnchors(t, `<a id="x"></a>`, RenderOptions{Width: 40})
	if _, ok := page.Anchor("x"); ok {
		t.Error("行のないページで見つかった")
	}
	if line, ok := page.Anchor("top"); !ok || line != 0 {
		t.Error("先頭へ移動できない")
	}
}

func TestAnchorPerformance(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	var b strings.Builder
	for i := range 100000 {
		fmt.Fprintf(&b, `<a id="a%d"></a>`, i)
	}
	for i := range 50000 {
		fmt.Fprintf(&b, `<p id="p%d">x`, i)
	}
	start := time.Now()
	page := renderAnchors(t, b.String(), RenderOptions{Width: 40})
	if len(page.Anchors) > maxAnchors {
		t.Errorf("移動先が %d 個ある", len(page.Anchors))
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("%v かかった", d)
	}
}

func TestHistoryAnchors(t *testing.T) {
	var h History
	h.Visit("a")
	first := h.Doc()
	h.SetPosition(Position{Line: 3})
	h.VisitAnchor("a#x")
	if h.Doc() != first || h.Len() != 2 {
		t.Fatalf("Doc = %d, Len = %d", h.Doc(), h.Len())
	}
	h.Visit("b")
	if h.Doc() == first {
		t.Error("別のページが同じ番号になった")
	}
	h.Back()
	h.Back()
	if h.Position().Line != 3 {
		t.Errorf("Position = %+v", h.Position())
	}
}

func TestAnchorInColumnName(t *testing.T) {
	src := `<table><tr><th id="price">Price</th><th>Note</th></tr><tr><td>100</td><td>` + strings.Repeat("x", 80) + `</td></tr></table>` + strings.Repeat("<p>after</p>", 100)
	page := renderAnchors(t, src, RenderOptions{Width: 40})
	if line, ok := page.Anchor("price"); !ok || page.Lines[line].Text != "Price: 100" {
		t.Errorf("Anchor = %d, %v（%q）", line, ok, page.Lines[line].Text)
	}
}

func TestAnchorAttributesUseBudget(t *testing.T) {
	var b strings.Builder
	b.WriteString("<p")
	for i := range 10000 {
		fmt.Fprintf(&b, ` data-k%d=""`, i)
	}
	b.WriteString(` id="x">X</p>`)
	root, err := html.Parse(strings.NewReader(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	work := 100
	rd := &renderer{work: &work}
	rd.addAnchor(findElement(root, atom.P))
	if !rd.stopped || len(rd.anchors.pending) != 0 {
		t.Errorf("属性の数が処理量に計上されていない: stopped = %v, %v", rd.stopped, rd.anchors.pending)
	}
}

func TestTopLinkKeepsHash(t *testing.T) {
	page := renderAnchors(t, `<a href="#">top</a> <a href="/other#">o</a> <a href="">self</a>`, RenderOptions{Width: 40})
	for i, want := range []string{"https://h.test/#", "https://h.test/other#", "https://h.test/"} {
		if page.Links[i].URL != want {
			t.Errorf("Links[%d] = %q, want %q", i, page.Links[i].URL, want)
		}
	}
}
