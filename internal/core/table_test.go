package core

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/kt-browser/internal/testenv"
)

func renderWidth(t *testing.T, src string, width int) *Page {
	t.Helper()
	page, err := RenderPage(strings.NewReader(src), mustURL(t, "https://h.test/"), RenderOptions{ContentOnly: true, Width: width})
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func TestTable(t *testing.T) {
	const wide = `<table><tr><th>商品<th>説明<th>値段<tr><td>りんご<td>青森で採れた赤くて甘いりんごです<td>100円<tr><td>みかん<td>和歌山<td></table>`
	tests := []struct {
		name, src string
		width     int
		want      string
	}{
		{"全角の列をそろえる", `<table><tr><th>名前<th>値<tr><td>りんご<td>100<tr><td>x<td>2</table>`, 40,
			"名前   │ 値\n───────┼────\nりんご │ 100\nx      │ 2"},
		{"列名のない表", `<table><tr><td>a<td>bbb<td>c<tr><td>aaa<td>b<td>c</table>`, 40, "a   │ bbb │ c\naaa │ b   │ c"},
		{"theadの列名", `<table><thead><tr><td>A<td>B</thead><tr><td>1<td>2</table>`, 40, "A │ B\n──┼──\n1 │ 2"},
		{"captionは表の上", `<table><caption>題</caption><tr><th>A<td>1<tr><th>BB<td>2</table>`, 40, "題\nA  │ 1\nBB │ 2"},
		{"colspan", `<table><tr><td colspan=2>abcdefgh<td>x<tr><td>a<td>b<td>y</table>`, 40, "abcdefgh │ x\na │ b    │ y"},
		{"rowspan", `<table><tr><td rowspan=2>a<td>1<tr><td>2<tr><td>b<td>3</table>`, 40, "a │ 1\n  │ 2\nb │ 3"},
		{"途中と行末の空のセル", `<table><tr><td>a<td>b<td>c<tr><td><td>b<td><tr><td>a<td><td></table>`, 40, "a │ b │ c\n  │ b\na"},
		{"空の行は出さない", `<table><tr><td>a<td>b<tr><td><td><tr><td>c<td>d</table>`, 40, "a │ b\nc │ d"},
		{"幅に収まらなければ列名と値", wide, 24,
			"商品: りんご\n説明: 青森で採れた赤くて\n  甘いりんごです\n値段: 100円\n\n商品: みかん\n説明: 和歌山"},
		{"左端だけが列名", `<table><tr><th>説明<td>青森で採れた赤くて甘いりんご<tr><th>値段<td>100</table>`, 20,
			"説明: 青森で採れた赤\n  くて甘いりんご\n\n値段: 100"},
		{"収まらない表のrowspanは繰り返す", `<table><tr><th>年<th>内容<tr><td rowspan=2>2024<td>aaaaaaaaaaaaaaaa<tr><td>b</table>`, 20,
			"年: 2024\n内容:\n  aaaaaaaaaaaaaaaa\n\n年: 2024\n内容: b"},
		{"theadの中がtdでも列名", `<table><thead><tr><td>名前<td>値段</thead><tr><td>abcdefgh<td>123456789</table>`, 16,
			"名前: abcdefgh\n値段: 123456789"},
		{"rowspanはtbodyをまたがない", `<table><tr><th>区分<th>値<tbody><tr><td rowspan=0>旧<td>1<tbody><tr><td>新<td>12345678901234567890</table>`, 16,
			"区分: 旧\n値: 1\n\n区分: 新\n値:\n  12345678901234\n  567890"},
		{"列名の行の欄", `<form><table><tr><th><input name=q value=abc><th>値<tr><td>abcdefghijklmnop<td>1</table></form>`, 18,
			"F1q: abc │ 値\n\n列1:\n  abcdefghijklmnop\n値: 1"},
		{"列名がなく収まらない表", `<table><tr><td>aaaaaaaa<td>bbbbbbbb<td>cccccccc</table>`, 20, "aaaaaaaa │ bbbbbbbb\n│ cccccccc"},
		{"引用符の中の表", `<ul><li><table><tr><td>a<td>b<tr><td>cc<td>d</table></ul>`, 40, "- a  │ b\n  cc │ d"},
		{"表の中に表がある配置用の表", `<table><tr><td><p>左</p><td><table><tr><td>a<td>b</table></table>`, 40, "左\n\na │ b"},
		{"presentation", `<table role=presentation><tr><td>a<td>b</table>`, 40, "a\nb"},
		{"1列だけの表", `<table><tr><td>a<tr><td>b</table>`, 40, "a\nb"},
		{"見出しや箇条書きを並べた表", `<table><tr><td><h2>題</h2><td><ul><li>x<li>y</ul></table>`, 40, "## 題\n\n- x\n- y"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pageText(renderWidth(t, tt.src, tt.width)); got != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

// 表の中のリンクと欄は、どの形で出しても番号と範囲が合う。
func TestTableLinksAndFields(t *testing.T) {
	const src = `<form><table><tr><th><a href=/sort>名前</a><th>操作<tr><td><a href=/1>りんご</a><td><input name=q value=abc><tr><td><a href=/2>みかん</a><td><button>削除</button></table></form>`
	for _, width := range []int{80, 16} { // 狭い幅で「列名: 値」の形にしても、列名の行のリンクを操作できる
		const links = 3
		page := renderWidth(t, src, width)
		if len(page.Links) != links {
			t.Errorf("幅 %d: links = %v\n%s", width, page.Links, pageText(page))
		}
		seen := map[string]bool{}
		for _, l := range page.Lines {
			for _, sp := range l.Links {
				if label := fmt.Sprintf("%02d", sp.Index); strings.HasPrefix(cutColumns(l.Text, sp.Start, sp.End), label) {
					seen[label] = true
				}
			}
			for _, sp := range l.Fields {
				if label := fmt.Sprintf("F%d", sp.Index); strings.HasPrefix(cutColumns(l.Text, sp.Start, sp.End), label) {
					seen[label] = true
				}
			}
			if width > 0 && DisplayWidth(l.Text) > width {
				t.Errorf("幅 %d を超えた: %q", width, l.Text)
			}
		}
		if len(seen) != links+2 || page.Links[links-1].URL != "https://h.test/2" {
			t.Errorf("幅 %d: seen = %v, links = %v\n%s", width, seen, page.Links, pageText(page))
		}
	}
}

func TestContentRoot(t *testing.T) {
	for name, tt := range map[string][2]string{
		"空のmainは飛ばす":       {`<main></main><main><p>本文</p></main><p>外</p>`, "本文"},
		"中身のあるmainがなければ全体": {`<main><nav>menu</nav></main><p>外</p>`, "外"},
		"role=main":          {`<div>広告</div><div role=main><p>本文</p></div>`, "本文"},
		"mainをrole=mainより優先": {`<div role=main>x</div><main>本文</main>`, "本文"},
		"formの中のmain":        {`<form><div>広告</div><main>本文</main></form>`, "本文"},
		"欄だけのmain":           {`<p>外</p><form><main><input name=q></main></form>`, "F1q: ____"},
		"フォームに属さない欄だけのrole=main": {`<div role=main><input name=q></div><p>本文</p>`, "本文"},
		"articleには絞らない":          {`<p>前</p><article>記事</article>`, "前\n記事"},
		"headerの見出しは残す":          {`<main><header><div><h1>題名</h1></div><p>日付</p><nav><h2>目次</h2></nav></header><p>本文</p></main>`, "# 題名\n\n本文"},
		"headerの見出しのリンク":         {`<header><h1><a href=/>題名</a></h1></header>`, "# 01題名"},
		"headerの中のmainは候補にしない":   {`<header><main>x</main></header><p>本文</p>`, "本文"},
	} {
		got := strings.ReplaceAll(pageText(renderWidth(t, tt[0], 40)), "\n\n記事", "\n記事")
		if got != tt[1] {
			t.Errorf("%s: got %q, want %q", name, got, tt[1])
		}
	}
}

func TestTablePerformance(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	for name, src := range map[string]string{
		"大量の行":         "<table>" + strings.Repeat("<tr><td>a<td>b", 300000) + "</table>",
		"大量の列":         "<table><tr>" + strings.Repeat("<th>a", 700000) + "</table>",
		"大きなrowspan":   "<table>" + strings.Repeat("<tr><td rowspan=65534>"+strings.Repeat("x", 100), 30000) + "</table>",
		"大きなcolspan":   "<table>" + strings.Repeat("<tr><td colspan=1000 rowspan=0>x<td>y", 100000) + "</table>",
		"長い列名の繰り返し":    "<table><tr><th>" + strings.Repeat("n", 500000) + "<th>b" + strings.Repeat("<tr><td>1<td>2", 100000) + "</table>",
		"入れ子の表":        strings.Repeat("<table><tr><td>a<td>", 120) + strings.Repeat("x ", 1<<20),
		"入れ子のmain":     strings.Repeat("<main>", 400) + strings.Repeat("<i> </i>", 200000),
		"長い列名のcolspan": "<table><thead><tr><th colspan=50>" + strings.Repeat("n", 900000) + "<th>B</thead><tr><td>a<td>b</table>",
		"大量の列名の行":      "<table><thead>" + strings.Repeat("<tr><th>"+strings.Repeat("n", 16)+"<th>b", 20000) + "</thead><tr><td>" + strings.Repeat("v", 100) + "<td>b</table>",
		"列名のリンク":       "<table><tr>" + strings.Repeat("<th><a href=/>n</a>", 3000) + strings.Repeat("<tr><td>1<td>2", 30000) + "</table>",
	} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			page := renderWidth(t, src, 80)
			d := time.Since(start)
			t.Logf("%v, %d 行", d, len(page.Lines))
			if d > 8*time.Second || len(page.Lines) > MaxLines {
				t.Errorf("%v, %d 行", d, len(page.Lines))
			}
		})
	}
}

// 画像の表示で表の形が変わっても、本文の文字数の合計は変わらない（画面の位置を保つのに使う）。
func TestTableChars(t *testing.T) {
	const table = `<table><tr><th>品名<th>値段<tr><td>a<td>b<img src=/p.png alt="これは長い画像の説明です"></table><p>後続</p>`
	for _, src := range []string{table, "<br>" + table, "<p>前</p>" + table} {
		testTableChars(t, src)
	}
}

func testTableChars(t *testing.T, src string) {
	t.Helper()
	var sums, lines []int
	for _, images := range []bool{false, true} {
		page, err := RenderPage(strings.NewReader(src), mustURL(t, "https://h.test/"), RenderOptions{Width: 20, Images: images})
		if err != nil {
			t.Fatal(err)
		}
		sum := 0
		for _, n := range page.Chars {
			sum += n
		}
		sums, lines = append(sums, sum), append(lines, len(page.Lines))
	}
	if sums[0] != sums[1] || lines[0] == lines[1] {
		t.Errorf("文字数 = %v, 行数 = %v", sums, lines)
	}
}

// 列名の行のうち、リンクのある行だけを出すときも、各行の前にある文字数は表の形によらない。
func TestTableCharsOrder(t *testing.T) {
	const src = `<table><thead><tr><th><a href=/a>A</a><th>X<tr><th>Middle<th>Z<tr><th><a href=/b>B</a><th>Y<tr><th>LongName<th>Z</thead><tr><td>x<td>y<img alt="abcdefghijklmnopqrstuvwxyz"></table>`
	for _, images := range []bool{false, true} {
		page, err := RenderPage(strings.NewReader(src), mustURL(t, "https://h.test/"), RenderOptions{Width: 20, Images: images})
		if err != nil {
			t.Fatal(err)
		}
		before := 0
		for i, l := range page.Lines {
			if strings.HasPrefix(l.Text, "02B") {
				break
			}
			before += page.Chars[i]
		}
		if before != 9 {
			t.Errorf("images=%v: B の前 = %d 文字\n%s", images, before, pageText(page))
		}
	}
}

// 表示量の上限で番号が途中で切れた欄は、操作できない。
func TestFieldNumberCut(t *testing.T) {
	src := strings.Repeat("<p>"+strings.Repeat("x", 500000)+"</p>", 3) + "<p>" + strings.Repeat("x", 499999) + "</p><form><input name=q></form>"
	page := renderWidth(t, src, 80)
	if n := len(page.Lines); !strings.HasSuffix(page.Lines[n-1].Text, "F") || page.Fields[0].Form >= 0 || page.MaxField() != 0 {
		t.Errorf("last = %q, fields = %v, maxField = %d", page.Lines[n-1].Text, page.Fields, page.MaxField())
	}
	// 行末の残り1桁に番号が来るときは、番号の途中で折り返さずに次の行へ送る
	wrapped := renderWidth(t, "<form>xx<input name=q></form>", 3)
	if _, ok := wrapped.Field(1); !ok || len(wrapped.Lines) < 2 || !strings.HasPrefix(wrapped.Lines[1].Text, "F1") {
		t.Errorf("wrapped = %v, fields = %v", wrapped.Lines, wrapped.Fields)
	}
	// 画面幅が番号より狭くて番号が2行に分かれた欄は、操作できない
	narrow := renderWidth(t, "<form><input name=q></form>", 1)
	if _, ok := narrow.Field(1); ok || narrow.MaxField() != 0 {
		t.Errorf("narrow fields = %v, maxField = %d", narrow.Fields, narrow.MaxField())
	}
}

func FuzzTable(f *testing.F) {
	f.Add("<table><tr><td rowspan=0 colspan=3>a<th>b<table><tr><td><a href=x>c", 20)
	f.Add("<table><thead><tr><th colspan=2>a<tr><td><input><td rowspan=2>b<tr>", 0)
	f.Fuzz(func(t *testing.T, src string, width int) {
		if width > 200 || width < 0 {
			return
		}
		page, err := RenderPage(strings.NewReader("<form><table><tr>"+src), mustURL(t, "https://h.test/"), RenderOptions{Images: true, Width: width})
		if err != nil {
			return
		}
		if len(page.Chars) != len(page.Lines) {
			t.Errorf("chars = %d, lines = %d", len(page.Chars), len(page.Lines))
		}
		for _, l := range page.Lines {
			for _, sp := range l.Links {
				if sp.Index < 1 || sp.Index > len(page.Links) {
					t.Errorf("リンク %d がない", sp.Index)
				}
			}
		}
	})
}
