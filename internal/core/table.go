package core

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const (
	maxColspan       = 50      // colspan の上限
	maxSpanColumn    = 200     // この列より右では colspan と rowspan を無視する
	maxAlignColumns  = 200     // 列をそろえる表の列数の上限
	maxRepeatedCells = 50000   // 1つの表で、rowspan の続きとして複製するセルの数の上限
	maxTableCells    = 1000000 // 列幅を決めるためにためておく文字とセルの数の上限。超えた行からは1行ずつ出力する
)

const columnSeparator = " | "

// tableCell は表の1つのセル。
type tableCell struct {
	column, span int
	runs         []cell
	header       bool // <th>
	repeated     bool // 上の行のセルが rowspan で続いている
}

type tableRow struct {
	cells []tableCell
	head  bool // <thead> の中
}

// tableData は列幅を決めるためにためておく表。
type tableData struct {
	rows    []tableRow
	columns int
	header  int  // 先頭から何行が列名か
	aligned bool // 列の位置が分かっている
	size    int
}

// table は表を表示する。データの表は列をそろえ、画面の配置に使われている表は中身を順に普通の文章として出す。
func (rd *renderer) table(n *html.Node) {
	if rd.inline > 0 || rd.linkCur != 0 || rd.plainTables {
		// セルの中の表と、リンクで囲まれた表は、1行にまとめるか、普通の文章として出す
		rd.tableDepth++
		rd.block(n, true)
		rd.tableDepth--
		rd.placeImages()
		return
	}
	if !rd.isDataTable(n) {
		rd.flush()
		rd.blankLine()
		rd.layoutTable(n)
		rd.flush()
		rd.blankLine()
		return
	}
	rd.flush()
	rd.blankLine()
	rd.tableDepth++
	t := &tableData{aligned: true}
	carried := map[int]carriedCell{}
	repeated := 0
	flushed := false // 大きすぎるので、ためるのをやめた
	rd.eachTableChild(n, func(c *html.Node, head bool) {
		if c.DataAtom != atom.Tr {
			rd.walk(c) // caption など
			return
		}
		if flushed {
			rd.walk(c)
			return
		}
		rd.depth++
		row := rd.readRow(c, t, &carried, &repeated)
		rd.depth--
		row.head = head
		if slices.ContainsFunc(row.cells, func(c tableCell) bool { return len(c.runs) > 0 && !c.repeated }) {
			t.rows = append(t.rows, row)
		}
		if t.size > maxTableCells {
			rd.emitTable(t)
			flushed = true
		}
	})
	if !flushed {
		rd.emitTable(t)
	}
	rd.tableDepth--
	rd.flush()
	rd.blankLine()
	rd.placeImages()
}

// eachTableChild は table の行と、行以外の子要素を順に渡す。
func (rd *renderer) eachTableChild(table *html.Node, fn func(n *html.Node, head bool)) {
	for c := table.FirstChild; c != nil && rd.canWalk(); c = c.NextSibling {
		switch c.DataAtom {
		case atom.Thead, atom.Tbody, atom.Tfoot:
			if !rd.consumeWork() {
				return
			}
			rd.depth++
			for r := c.FirstChild; r != nil && rd.canWalk(); r = r.NextSibling {
				fn(r, c.DataAtom == atom.Thead)
			}
			rd.depth--
		default:
			fn(c, false)
		}
	}
}

// layoutTable は、画面の配置に使われている表のセルを、1つずつ段落として出す。
func (rd *renderer) layoutTable(n *html.Node) {
	rd.eachTableChild(n, func(c *html.Node, _ bool) {
		if c.DataAtom != atom.Tr {
			rd.walk(c)
			return
		}
		if !rd.consumeWork() {
			return
		}
		rd.depth++
		for td := c.FirstChild; td != nil && rd.canWalk(); td = td.NextSibling {
			if td.DataAtom == atom.Td || td.DataAtom == atom.Th {
				rd.depth++
				rd.block(td, false)
				rd.depth--
			} else {
				rd.walk(td)
			}
		}
		rd.depth--
	})
}

// isDataTable はデータの表なら true、画面の配置に使われている表なら false を返す。
// 描き直しても同じ結果になるので、1度調べた表は覚えておく。
func (rd *renderer) isDataTable(n *html.Node) bool {
	if data, ok := rd.dataTables[n]; ok {
		return data
	}
	data := rd.checkDataTable(n)
	if rd.dataTables != nil {
		rd.dataTables[n] = data
	}
	return data
}

func (rd *renderer) checkDataTable(n *html.Node) bool {
	if role, _ := attr(n, "role"); strings.EqualFold(role, "presentation") || strings.EqualFold(role, "none") {
		return false
	}
	heading, nested, columns, article := false, false, false, false
	var walk func(n *html.Node, depth, paragraphs int)
	walk = func(n *html.Node, depth, paragraphs int) {
		if depth >= maxDepth {
			return
		}
		cells := 0
		for c := n.FirstChild; c != nil && !nested && rd.consumeWork(); c = c.NextSibling {
			switch c.DataAtom {
			case atom.Table:
				nested = true
				return
			case atom.Th, atom.Td:
				heading = heading || c.DataAtom == atom.Th
				cells++
				columns = columns || cells > 1
			case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Ul, atom.Ol, atom.Dl, atom.Pre, atom.Blockquote:
				article = true
			case atom.P:
				paragraphs++
				article = article || paragraphs > 1
			}
			walk(c, depth+1, 0)
		}
	}
	walk(n, 0, 0)
	// 表の中に表があるもの、1列だけのもの、列名がなくセルに見出しや箇条書きなどの文章があるものは、
	// 列をそろえても読みにくいだけなので配置用とみなす
	return !nested && (heading || (columns && !article))
}

type carriedCell struct {
	rows int // あと何行続くか
	cell tableCell
}

// readRow は行のセルを描画し、列の位置を決める。
func (rd *renderer) readRow(tr *html.Node, t *tableData, carried *map[int]carriedCell, repeated *int) tableRow {
	var row tableRow
	if !rd.consumeWork() {
		return row
	}
	next := map[int]carriedCell{}
	occupied := map[int]bool{}
	*repeated += len(*carried)
	if *repeated > maxRepeatedCells {
		// 異常な表なので、列をそろえるのをあきらめる
		clear(*carried)
		t.aligned = false
	}
	for column, c := range *carried {
		copied := c.cell
		copied.runs, copied.repeated = plainRuns(copied.runs), true
		if !rd.chargeWork(len(c.cell.runs)) {
			return row
		}
		t.size += len(copied.runs)
		row.cells = append(row.cells, copied)
		for i := range copied.span {
			occupied[column+i] = true
		}
		if c.rows > 1 {
			next[column] = carriedCell{c.rows - 1, c.cell}
		}
	}
	column := 0
	for n := tr.FirstChild; n != nil && rd.canWalk(); n = n.NextSibling {
		if n.DataAtom != atom.Td && n.DataAtom != atom.Th {
			rd.walk(n) // 「<tr><form>」の form など。表示するものはない
			continue
		}
		for occupied[column] {
			column++
		}
		c := tableCell{column: column, span: 1, header: n.DataAtom == atom.Th}
		rows := 1
		if column < maxSpanColumn {
			c.span = min(max(spanAttr(n, "colspan"), 1), maxColspan)
			for i := 1; i < c.span; i++ {
				if occupied[column+i] {
					c.span = i
				}
			}
			if rows = spanAttr(n, "rowspan"); rows == 0 { // 0 は表の最後まで
				rows = MaxLines
			}
		}
		c.runs = rd.cellRuns(n)
		t.size += len(c.runs) + 1
		row.cells = append(row.cells, c)
		if rows > 1 {
			next[column] = carriedCell{min(rows, MaxLines) - 1, c}
		}
		column += c.span
		t.columns = max(t.columns, column)
	}
	*carried = next
	slices.SortStableFunc(row.cells, func(a, b tableCell) int { return a.column - b.column })
	return row
}

func spanAttr(n *html.Node, name string) int {
	s, ok := attr(n, name)
	if v, err := strconv.Atoi(strings.TrimSpace(s)); ok && err == nil && v >= 0 {
		return v
	}
	return 1
}

// cellRuns はセルの中身を1行の文字の並びとして描画する。
func (rd *renderer) cellRuns(td *html.Node) []cell {
	if !rd.consumeWork() {
		return nil
	}
	savedRuns, savedZero, savedSkip := rd.runs, rd.zeroRun, rd.skipSpace
	rd.runs, rd.zeroRun, rd.skipSpace = nil, 0, false
	rd.inline++
	rd.depth++
	rd.walkChildren(td)
	rd.depth--
	rd.inline--
	runs := trimLeftSpace(trimRightSpace(rd.runs))
	rd.runs, rd.zeroRun, rd.skipSpace = savedRuns, savedZero, savedSkip
	return runs
}

// plainRuns は、同じ文字をもう一度出すための写しを作る。リンク番号と欄が2か所に出ると、どちらが本物か
// 分からなくなるので除く。画像の配置で行数が変わっても本文の位置を数え違えないよう、本文の文字としても数えない。
func plainRuns(runs []cell) []cell {
	var plain []cell
	for _, c := range runs {
		if !c.label && c.field == 0 {
			plain = append(plain, cell{r: c.r, image: true})
		}
	}
	return trimLeftSpace(trimRightSpace(plain))
}

func decoration(s string) []cell {
	var cells []cell
	for _, r := range s {
		cells = append(cells, cell{r: r, image: true})
	}
	return cells
}

func isTitleRow(row tableRow, columns int) bool {
	return len(row.cells) == 1 && row.cells[0].span > 1 && row.cells[0].span == columns
}

// emitTable はためた表を出力する。
func (rd *renderer) emitTable(t *tableData) {
	if len(t.rows) == 0 || rd.stopped {
		return
	}
	hasHeading := false
	for i, row := range t.rows {
		header := true // 中身のあるセルがすべて <th>
		for _, c := range row.cells {
			hasHeading = hasHeading || (c.header && len(c.runs) > 0)
			header = header && (c.header || len(c.runs) == 0)
		}
		if i == t.header && (row.head || header) {
			t.header++
		}
	}
	onlyTitles := !slices.ContainsFunc(t.rows[:t.header], func(r tableRow) bool { return !isTitleRow(r, t.columns) })
	if t.header == len(t.rows) || onlyTitles {
		t.header = 0 // 列名だけの表では、それを中身として扱う。全列にまたがる題名だけの行は列名ではない
	}

	avail := 0
	if rd.width > 0 {
		avail = max(rd.width-max(DisplayWidth(rd.prefix), DisplayWidth(rd.indent)), 1)
	}
	switch widths := t.widths(); {
	case t.aligned && t.columns <= maxAlignColumns && (avail == 0 || spanWidth(widths, 0, len(widths)) <= avail):
		rd.emitAligned(t, widths)
	case t.aligned && hasHeading:
		rd.emitRecords(t)
	default:
		rd.emitJoined(t)
	}
}

func (t *tableData) widths() []int {
	if t.columns > maxAlignColumns {
		return nil
	}
	widths := make([]int, t.columns)
	for _, row := range t.rows {
		for _, c := range row.cells {
			if c.span == 1 && !c.repeated {
				widths[c.column] = max(widths[c.column], cellsWidth(c.runs))
			}
		}
	}
	for _, row := range t.rows {
		for _, c := range row.cells {
			if c.span > 1 && !c.repeated {
				last := c.column + c.span - 1
				widths[last] += max(cellsWidth(c.runs)-spanWidth(widths, c.column, c.span), 0)
			}
		}
	}
	return widths
}

func spanWidth(widths []int, column, count int) int {
	total := len(columnSeparator) * max(count-1, 0)
	for _, w := range widths[column : column+count] {
		total += w
	}
	return total
}

// emitCells は1行分の文字を、width 桁で折り返して出力する（0 なら折り返さない）。
func (rd *renderer) emitCells(cells []cell, width int, rest string) {
	if !rd.canWalk() || !rd.chargeWork(len(cells)) {
		return
	}
	lines, used, ok := wrapCellsTracked(cells, width, rd.prefix, rest, MaxLines-len(rd.lines), MaxCells-rd.cells,
		func(c cell, row, end int) { rd.recordCell(c, len(rd.lines)+row, end) })
	rd.lines = append(rd.lines, lines...)
	rd.cells += used
	if !ok {
		rd.cells = MaxCells
	}
	rd.prefix = rd.indent
}

// emitAligned は列をそろえて出力する。
func (rd *renderer) emitAligned(t *tableData, widths []int) {
	pad := func(cells []cell, n int) []cell {
		for range n {
			cells = append(cells, cell{r: ' '})
		}
		return cells
	}
	for i, row := range t.rows {
		if !rd.canWalk() {
			return
		}
		var line []cell
		column := 0
		fill := func(until int) { // 足りないセルを空白で埋める
			for ; column < until; column++ {
				if column > 0 {
					line = append(line, decoration(columnSeparator)...)
				}
				line = pad(line, widths[column])
			}
		}
		last := len(row.cells) // 行末の空のセルには、区切りも出さない
		for last > 0 && (row.cells[last-1].repeated || len(row.cells[last-1].runs) == 0) {
			last--
		}
		for _, c := range row.cells[:last] {
			fill(c.column)
			if column > 0 {
				line = append(line, decoration(columnSeparator)...)
			}
			size := spanWidth(widths, c.column, c.span)
			if !c.repeated { // 続きのセルは、同じ値が並んで見えないよう空けておく
				line = append(line, c.runs...)
				size -= cellsWidth(c.runs)
			}
			line = pad(line, size)
			column = c.column + c.span
		}
		rd.emitCells(trimRightSpace(line), 0, rd.indent)
		if i == t.header-1 {
			rules := make([]string, len(widths))
			for i, w := range widths {
				rules[i] = strings.Repeat("-", w)
			}
			rd.emitCells(decoration(strings.Join(rules, "-+-")), 0, rd.indent)
		}
	}
}

// emitRecords は幅に収まらない表を、1つのセルごとに「列名: 値」の形で出力する。行の間は空ける。
func (rd *renderer) emitRecords(t *tableData) {
	names := map[int][]cell{}
	var body []tableRow
	for _, row := range t.rows[:t.header] {
		if isTitleRow(row, t.columns) {
			body = append(body, row)
			continue
		}
		for _, c := range row.cells {
			if c.repeated || len(c.runs) == 0 {
				continue
			}
			name := plainRuns(c.runs)
			for column := c.column; column < c.column+c.span; column++ {
				if len(names[column]) > 0 {
					names[column] = append(names[column], cell{r: ' '})
				}
				names[column] = append(slices.Clip(names[column]), name...)
			}
		}
	}
	body = append(body, t.rows[t.header:]...)
	rest := rd.indent + "  "
	for i, row := range body {
		if i > 0 {
			rd.lines = append(rd.lines, Line{})
		}
		var cells []tableCell
		for _, c := range row.cells {
			if len(c.runs) > 0 {
				cells = append(cells, c)
			}
		}
		var rowName []cell
		if len(names) == 0 && len(cells) == 2 && cells[0].header && !cells[1].header {
			// 列名がなく左端が <th> の表では、その <th> が値の名前になっている
			rowName, cells = cells[0].runs, cells[1:]
		}
		for _, c := range cells {
			if !rd.canWalk() {
				return
			}
			var line []cell
			if !isTitleRow(row, t.columns) {
				name := rowName
				if name == nil {
					name = names[c.column]
				}
				if name == nil {
					name = decoration(fmt.Sprintf("列%d", c.column+1))
				}
				line = append(append(line, name...), decoration(": ")...)
			}
			rd.emitCells(append(line, c.runs...), rd.width, rest)
		}
	}
}

// emitJoined は、列名がなく幅に収まらない表を、1行ごとにセルを区切ってつなげて出力する。
func (rd *renderer) emitJoined(t *tableData) {
	for _, row := range t.rows {
		var line []cell
		for i, c := range row.cells {
			if c.repeated {
				continue
			}
			if i > 0 {
				line = append(trimRightSpace(line), decoration(columnSeparator)...)
			}
			line = append(line, c.runs...)
		}
		rd.emitCells(trimLeftSpace(trimRightSpace(line)), rd.width, rd.indent)
	}
}
