package core

import (
	"bytes"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/kujirahand/kt-browser/internal/i18n"
)

// 描画の安全上限。極端に深い・大きいページで時間やメモリを使い切らないようにする。
const (
	// MaxLines は1ページの表示行数の上限。超えた分は打ち切る。
	MaxLines = 100000
	// MaxCells は1ページで出力する行の表示幅の合計の上限。達したら以降の出力を打ち切る。
	MaxCells = 2000000

	// MaxCombining は1つの基底文字に続けて付ける幅0の文字（結合文字など）の数の上限。超えた分は捨てる。
	MaxCombining = 100

	maxDepth          = 512     // 要素を辿る深さの上限（超えた部分は表示しない）
	maxLinks          = 10000   // リンク番号を振る数の上限（超えたリンクは通常テキスト）
	maxParagraphCells = 1000000 // 1段落（flush 単位）で折り返すセル数の上限（超えた分は切り捨て）

	maxPreCells         = 4096    // <pre> の1行の展開後の表示幅・セル数の上限（超えた分は切り捨て）
	maxURLBytes         = 8192    // 解決後のリンクURLの最大バイト数（超えたリンクは通常テキスト）
	maxTotalURLBytes    = 4 << 20 // 保持するリンクURLの総バイト数の上限（超えたリンクは通常テキスト）
	maxResolveBytes     = 4 << 20 // 相対リンクの解決に使う base と href のバイト数の累計の上限（超えたら通常テキスト）
	maxResolveBaseBytes = 8192    // base の URL がこれより長ければ相対リンクの解決を一切試みない

	maxRenderCells  = 50000000 // 再描画全体で追加するセル数の上限
	maxRenderWork   = 50000000 // 再描画全体のノード・文字・URL解決の処理量上限
	maxRenderPasses = 1000     // 番号ラベルが表示されなかったリンクを外して描き直す回数の上限（最初の描画を含む）

	// MaxImages は1ページで扱う <img> の画像の URL の種類の上限。超えた画像は説明の文字だけを表示する。
	MaxImages = 50

	maxImageTags = 1000 // URL を調べる <img> の数の上限。同じ画像を並べたページで行数と処理量を抑える

	maxFallbackTitleBytes = 4096 // フォールバック描画で <title> から取り込むバイト数の上限
)

// Page は描画済みのページ。
type Page struct {
	Title string
	Lines []Line
	Links []Link

	// LinkDigits はリンク番号の表示桁数。リンクが99個までなら 2、100個以上なら 3。
	// 1000 以降の番号は、これより長くなる。リンクを扱わない簡易表示などでは 0。
	LinkDigits int

	// Images は表示する画像。RenderWithImages で描画したときだけ入り、Line の昇順に並ぶ。
	Images []Image

	// ImageDigits は画像の番号の表示桁数。番号を付けた画像が9種類までなら 1、10種類以上なら 2。
	ImageDigits int

	// Chars は Lines の行ごとの本文の文字数。空白・行頭の記号・リンク番号・画像の説明・ルビは数えない。
	// 画像の ON/OFF で説明の行が増減しても、先頭からの合計を比べれば同じ本文の位置が分かる。
	// 簡易表示のときは nil。
	Chars []int

	// Anchors はページ内リンクの移動先（id など）から Lines の添字を引く。Anchor を使って調べる。
	Anchors map[string]int

	// Forms は文書全体のフォーム。表示の範囲によらず同じ内容になる。
	Forms []Form
	// Fields は画面に出した欄の位置。番号 "F1" の欄が Fields[0] に当たる。
	// 画面に出なかった欄は Form が -1 になるので、Field を使って調べる。
	Fields []FieldRef

	// Simplified は、HTML パーサーが失敗したためリンクなしの簡易表示になっていることを示す。
	Simplified bool
}

// Field は番号 number（1始まり）の欄の位置を返す。画面に出ていない番号なら false を返す。
func (p *Page) Field(number int) (FieldRef, bool) {
	if number < 1 || number > len(p.Fields) || p.Fields[number-1].Form < 0 {
		return FieldRef{}, false
	}
	return p.Fields[number-1], true
}

// MaxField は画面に出ている最大の欄の番号を返す。画面に出ている欄がなければ 0 を返す。
func (p *Page) MaxField() int {
	for i := len(p.Fields); i > 0; i-- {
		if p.Fields[i-1].Form >= 0 {
			return i
		}
	}
	return 0
}

// ShownForms は画面に欄が出ているフォームの位置を、出ている順に返す。
func (p *Page) ShownForms() []int {
	var forms []int
	for _, ref := range p.Fields {
		if ref.Form >= 0 && !slices.Contains(forms, ref.Form) {
			forms = append(forms, ref.Form)
		}
	}
	return forms
}

// Line は表示1行分のテキストと、その行に含まれるリンク範囲。
type Line struct {
	Text   string
	Links  []LinkSpan
	Fields []LinkSpan // フォームの欄の範囲。Index は欄の番号
	Images []LinkSpan // 画像の番号 "m1" の範囲。RenderOptions.ImageNumbers のときだけ入る

	// Heading は見出しの行のレベル（<h1> なら 1）。見出しでなければ 0。
	// 本文が "# " で始まることもあるので、Text の行頭では見分けない。
	Heading int
	// HeadingStart は、見出しの最初の行であることを示す。続けて並んだ見出しや、<br> で分けた見出しを数えるため。
	HeadingStart bool
	// HeadingMark は、HeadingStart の行の行頭に KTB が加えた "## " などの桁数。狭い画面では短くなる。
	HeadingMark int

	// Wrapped は、前の行を折り返した続きの行であることを示す。
	Wrapped   bool
	WrapSpace bool // 折り返した位置にあった空白を省いた
	Indent    int  // 続きの行の行頭に加えた字下げの桁数
}

// LinkSpan は行内のリンク範囲。Start/End は表示桁（0始まり、End は含まない）。
type LinkSpan struct {
	Start int
	End   int
	Index int // Link.Index に対応するリンク番号
	Label int // 範囲の先頭にある番号の桁数。折り返した2行目以降では 0
}

// Link はページ内の辿れるリンク。Index は1始まりの表示番号。
type Link struct {
	Index int
	URL   string
	Text  string
}

// Image はページ内の画像。画像は Lines[Line] のすぐ下に表示する。
type Image struct {
	URL    string
	Line   int
	Alt    string
	Number int // 画面に出した番号 "m1" の数。同じ URL の画像は同じ番号になる。番号が見えなければ 0
}

// imageLabel は画像の番号の表示を返す。10枚以上あるページでは "m01" のように桁をそろえ、数字だけで入力が終わるようにする。
func (rd *renderer) imageLabel(number int) string {
	return fmt.Sprintf("m%0*d", rd.imageDigits, number)
}

// NumberedImage は番号 number の画像を返す。画面に出ていない番号なら false を返す。
func (p *Page) NumberedImage(number int) (Image, bool) {
	var found Image
	for _, img := range p.Images {
		if img.Number == number && number > 0 && (found.Number == 0 || found.Alt == "") {
			found = img // 同じ画像が並ぶときは、説明のあるものを使う
		}
	}
	return found, found.Number > 0
}

// HasNumberedImage は画面に番号の出ている画像があるかどうかを返す。
func (p *Page) HasNumberedImage() bool {
	return slices.ContainsFunc(p.Images, func(img Image) bool { return img.Number > 0 })
}

// cell は描画前の1文字。link はリンク番号（0 ならリンク外）。
type cell struct {
	r     rune
	mark  int32 // ページ内リンクの移動先の印（0 ならなし。anchorMarks を参照）
	link  int
	field int  // フォームの欄の番号（0 なら欄の外）
	label bool // リンク番号
	// fieldLabel は欄の番号。値が "F1" で始まる行と見分けるため、label とは別に印を付ける
	fieldLabel bool
	image      bool // 画像の説明（リンク内で代わりに表示する alt を含む）
	ruby       bool // ルビとその括弧。省く設定に変えても読書位置がずれないよう、本文の文字に数えない
	imageNo    int  // 画像の番号 "m1" の部分なら、その数
}

type renderer struct {
	base        *url.URL
	baseLen     int // base の URL 文字列のバイト数
	width       int
	contentOnly bool
	disableAll  bool
	linkDigits  int          // リンク番号をそろえる桁数（linkLabel を参照）
	disabled    map[int]bool // リンクとして登録しないアンカー候補の通し番号

	lines        []Line
	chars        []int // lines の行ごとの本文の文字数（Page.Chars）。末尾の 0 の行は省く
	cells        int   // lines の表示幅の合計（MaxCells に達したら以降は出力しない）
	links        []Link
	urlBytes     int // links に保持している URL の総バイト数
	resolveBytes int // 相対リンクの解決に使った base と href のバイト数の累計
	anchorSeq    int // 次のアンカー候補（href のある <a>）に振る文書順の通し番号（0始まり）
	labelCounts  []int
	labelEnds    []int
	labelRows    []int
	labelBroken  []bool
	pushed       int
	linkSeqs     []int // links[i] のアンカー候補の通し番号

	inImage     bool // 画像の説明を追加している
	showImages  bool // <img> の説明を表示し、images に記録する
	images      []Image
	numbers     bool // 画像に番号を付ける
	imageDigits int  // 画像の番号をそろえる桁数（imageLabel を参照）

	forms     []Form
	fieldRefs map[*html.Node]FieldRef
	values    FormValues
	fields    []FieldRef // 番号を付けた欄
	anchors   anchorMarks
	ruby      rubyState

	pendingImages   []Image                 // 説明を出したが、まだ下に置く行が決まっていない画像
	imageURLs       map[string]int          // 記録した画像の URL（MaxImages 種類まで）と番号
	imageTags       int                     // URL を調べた <img> の数
	backgrounds     map[*html.Node][]string // 背景画像のある要素と、その URL。画像を出さないときは nil
	backgroundCount int                     // 出した背景画像の種類
	seenBackgrounds map[string]bool         // 調べた背景画像の URL（書かれたまま）
	dataTables      map[*html.Node]bool     // 調べた表が、データの表かどうか
	plainTables     bool
	tableDepth      int // 辿っている表の深さ。0 でない間は画像の位置を決めない

	runs    []cell // 組み立て中の段落
	zeroRun int    // runs の末尾に連続する幅0の文字の数
	prefix  string // 段落1行目の行頭文字列
	indent  string // 折り返し行の行頭文字列
	level   int    // 辿っている見出しのレベル（0 なら見出しの外）
	newHead bool   // 辿っている見出しの行を、まだ出していない

	skipSpace   bool // 直後の空白を捨てる（リンク番号の直後など）
	linkCur     int
	inAnchor    int
	linkPending bool // リンク番号を出したがまだ本文がない
	linkText    strings.Builder

	pre       int
	wrapPre   bool // RenderOptions.WrapPre
	inline    int  // 表の行の中など、ブロック要素でも改行しない
	listDepth int
	depth     int  // 辿っている要素の深さ
	work      *int // パス間で共有する残り処理量。nil はフォールバック描画
	stopped   bool
}

// Render は HTML を解析してテキスト表示用の Page を作る。
// 相対リンクは文書内の最初の <base href>（なければ base）を基準に解決する。
// contentOnly が true のときは <main> があればそれだけを表示し、なければ本文全体を表示する（contentRoot を参照）。
// このときナビゲーション・ヘッダー・フッター・サイドバー・noscript は除去する。
// ただし、記事の題名が入っていることが多いので、ヘッダーの中の見出しは残す。
// contentOnly が false のときはページ全体を表示し、これらの要素も表示する
// （script・style・template と head 内の要素はどちらの場合も表示しない）。
// width が 0 以下なら折り返さない。
//
// 行数・表示幅などの上限で番号ラベルが画面に出なかったリンクは、番号入力で開けてしまわないよう
// 通常テキストとして描き直す（番号は表示されるリンクだけで振り直す）。
//
// 要素の入れ子が深すぎるなど HTML パーサーが解析に失敗した場合（入力の読み込みエラーを除く）は、
// トークナイザーでテキストだけを取り出してリンクなしで表示する。
func Render(r io.Reader, base *url.URL, contentOnly bool, width int) (*Page, error) {
	return renderWithCellBudget(r, base, contentOnly, width, maxRenderCells)
}

// RenderWithImages は Render と同じ描画に加え、画像の位置に「[画像: 説明]」を表示し、
// 画像の URL と位置を Page.Images に記録する。簡易表示になったときは画像を扱わない。
func RenderWithImages(r io.Reader, base *url.URL, contentOnly bool, width int) (*Page, error) {
	return RenderPage(r, base, RenderOptions{ContentOnly: contentOnly, Images: true, Width: width})
}

// RenderOptions は描画の設定。
type RenderOptions struct {
	ContentOnly bool // Render と同じ
	Images      bool // RenderWithImages と同じ
	Width       int
	Values      FormValues // フォームの欄に入れた値
	// ImageNumbers は、画像の説明の前に "m1" のような番号を付ける。Images も true のときだけ働く
	ImageNumbers bool
	WrapPre      bool // <pre> の長い行を Width で折り返す。false なら、画面の右端から先は見えない
	HideRuby     bool // ルビを省く。false なら「漢字(かんじ)」の形で出す

	// Stylesheets は、ページが <link> で指定した CSS。背景画像が隠れているかどうかの判定だけに使う。なくてもよい
	Stylesheets Stylesheets

	plainTables bool // 表の列をそろえない（簡易描画と比べるテスト用）
}

// RenderPage は opts に従って HTML を描画する。
func RenderPage(r io.Reader, base *url.URL, opts RenderOptions) (*Page, error) {
	return renderPage(r, base, opts, maxRenderCells, maxRenderWork)
}

func renderWithCellBudget(r io.Reader, base *url.URL, contentOnly bool, width, cellBudget int) (*Page, error) {
	return renderWithBudgets(r, base, contentOnly, width, cellBudget, maxRenderWork)
}

func renderWithBudgets(r io.Reader, base *url.URL, contentOnly bool, width, cellBudget, workBudget int) (*Page, error) {
	return renderPage(r, base, RenderOptions{ContentOnly: contentOnly, Width: width}, cellBudget, workBudget)
}

func renderPage(r io.Reader, base *url.URL, opts RenderOptions, cellBudget, workBudget int) (*Page, error) {
	contentOnly, width := opts.ContentOnly, opts.Width
	// パーサーが失敗したときに読み直せるよう、先に全体を読む。読み込みエラーはここで返るので、
	// 以降のエラーは入れ子の上限超過などパーサー内部のものに限られる。
	src, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	doc, err := html.ParseWithOptions(bytes.NewReader(src), html.ParseOptionEnableScripting(false))
	if err != nil {
		return renderTokens(bytes.NewReader(src), opts, workBudget)
	}
	page := base
	base = documentBase(doc, page)
	forms, fieldRefs := collectForms(src, doc, page, base)
	baseLen := 0
	if base != nil {
		baseLen = len(base.String())
	}
	var backgrounds map[*html.Node][]string
	if opts.Images {
		backgrounds = collectBackgrounds(doc, opts.Stylesheets)
	}
	root := doc
	if contentOnly {
		root = contentRoot(doc, opts.Images, forms, fieldRefs)
	}

	// 無効化するアンカーは単調に増えるので、不整合がなくなるまで描き直せば収束する。
	// 回数または処理量の上限に達したらリンクなしで描き直す。
	disabled := map[int]bool{}
	dataTables := map[*html.Node]bool{}
	linkDigits, imageDigits := minLinkDigits, 1
	newRenderer := func() *renderer {
		return &renderer{base: base, baseLen: baseLen, width: width, contentOnly: contentOnly, showImages: opts.Images, backgrounds: backgrounds, numbers: opts.ImageNumbers, imageDigits: imageDigits,
			linkDigits: linkDigits, disabled: disabled, forms: forms, fieldRefs: fieldRefs, values: opts.Values, dataTables: dataTables, plainTables: opts.plainTables, wrapPre: opts.WrapPre, ruby: rubyState{hide: opts.HideRuby}}
	}
	var rd *renderer
	var lines []Line
	consistent := false
	totalCells := 0
	for pass := 0; pass < maxRenderPasses; pass++ {
		rd = newRenderer()
		workBefore := workBudget
		rd.work = &workBudget
		rd.addRootAnchors(root)
		rd.walkChildren(root)
		rd.flush()
		lines = trimLines(rd.lines)
		totalCells += rd.pushed
		if rd.stopped || totalCells > cellBudget {
			break
		}
		missing := rd.hiddenLinks(lines)
		if len(missing) == 0 {
			// リンクの数は描き終えるまで分からない。桁数が変わると折り返しも変わるので、番号だけの
			// 置き換えでは済まず、3桁で描き直す。大きなページでリンクが無効にならないよう、
			// 捨てる描画の処理量は数えない（リンクと画像の番号で1回ずつまでなので、処理量は3倍までに収まる）。
			moreLinks := linkDigits == minLinkDigits && len(rd.links) > 99
			moreImages := imageDigits == 1 && rd.numbers && len(rd.imageURLs) > 9
			if moreLinks || moreImages {
				if moreLinks {
					linkDigits = 3
				}
				if moreImages {
					imageDigits = 2
				}
				workBudget = workBefore
				totalCells -= rd.pushed
				pass--
				continue
			}
			consistent = true
			break
		}
		for _, seq := range missing {
			disabled[seq] = true
		}
	}
	for !consistent {
		rd = newRenderer()
		rd.disableAll = true
		rd.addRootAnchors(root)
		rd.walkChildren(root)
		rd.flush()
		lines = trimLines(rd.lines)
		consistent = imageDigits > 1 || !rd.numbers || len(rd.imageURLs) <= 9
		imageDigits = 2
	}
	return &Page{Title: extractTitle(doc), Lines: lines, Links: rd.links, LinkDigits: linkDigits, ImageDigits: rd.imageDigits, Images: rd.placedImages(lines), Chars: rd.lineChars(lines), Anchors: rd.lineAnchors(lines),
		Forms: forms, Fields: rd.shownFields(lines)}, nil
}

// shownFields は番号を付けた欄を返す。行数の上限や <pre> の右端で切れたり、極端に狭い画面で行をまたいで
// 番号が分かれたりして、番号ラベルが1行で完全に出ない欄は、番号で操作できないよう Form を -1 にする。
func (rd *renderer) shownFields(lines []Line) []FieldRef {
	fields := make([]FieldRef, len(rd.fields))
	for i := range fields {
		fields[i].Form = -1
	}
	for _, line := range lines {
		for _, sp := range line.Fields {
			end := sp.Start + sp.Label
			if rd.width > 0 {
				end = min(end, rd.width)
			}
			if max(end-sp.Start, 0) >= len(fieldLabel(sp.Index)) {
				fields[sp.Index-1] = rd.fields[sp.Index-1]
			}
		}
	}
	return fields
}

// leadingBlanks は trimLines が除く先頭の空行の数を返す。
func (rd *renderer) leadingBlanks() int {
	n := 0
	for n < len(rd.lines) && rd.lines[n].Text == "" {
		n++
	}
	return n
}

// lineChars は trimLines で先頭の空行を除いた lines に合わせて、行ごとの本文の文字数を返す。
func (rd *renderer) lineChars(lines []Line) []int {
	chars := make([]int, len(lines))
	skipped := rd.leadingBlanks()
	if skipped < len(rd.chars) {
		copy(chars, rd.chars[skipped:])
	}
	if len(chars) > 0 { // 除いた空行に、列名としてだけ出す行の文字数を数えていることがある
		for _, n := range rd.chars[:min(skipped, len(rd.chars))] {
			chars[0] += n
		}
	}
	return chars
}

// placedImages は記録した画像の位置を、trimLines で先頭の空行を除いた lines に合わせて返す。
// 行数の上限で説明の行が残らなかった画像は除く。
func (rd *renderer) placedImages(lines []Line) []Image {
	if len(rd.images) == 0 {
		return nil
	}
	shown := map[int]bool{} // 番号が1行で完全に出ている画像。見えない番号で開けないようにする（shownFields と同じ）
	for _, line := range lines {
		for _, sp := range line.Images {
			if sp.Label >= len(rd.imageLabel(sp.Index)) && (rd.width <= 0 || sp.End <= rd.width) {
				shown[sp.Index] = true
			}
		}
	}
	skipped := rd.leadingBlanks()
	var images []Image
	for _, img := range rd.images {
		img.Line -= skipped
		if !shown[img.Number] {
			img.Number = 0
		}
		if img.Line >= 0 && img.Line < len(lines) {
			images = append(images, img)
		}
	}
	return images
}

// trimLines は行数を MaxLines までにし、先頭と末尾の空行を除く。
func trimLines(lines []Line) []Line {
	if len(lines) > MaxLines {
		lines = lines[:MaxLines]
	}
	for len(lines) > 0 && lines[0].Text == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1].Text == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// minLinkDigits はリンク番号の最小の桁数。
const minLinkDigits = 2

// linkLabel はリンク番号の表示を返す。例: "01"、リンクが100個以上あるページでは "001"。
// リンクであることは色で分かるので、括弧は付けない。
func (rd *renderer) linkLabel(idx int) string {
	return fmt.Sprintf("%0*d", max(rd.linkDigits, minLinkDigits), idx)
}

// hiddenLinks は、登録したリンクのうち、そのリンクの範囲（LinkSpan）内に番号ラベルが
// 完全な形で表示されていないもののアンカー候補の通し番号を返す。
func (rd *renderer) hiddenLinks(lines []Line) []int {
	var missing []int
	for i := range rd.links {
		if rd.labelBroken[i] || rd.labelCounts[i] != len(rd.linkLabel(i+1)) || (rd.width > 0 && rd.labelEnds[i] > rd.width) {
			missing = append(missing, rd.linkSeqs[i])
		}
	}
	return missing
}

func extractTitle(doc *html.Node) string {
	n := findFirst(doc, 0, func(n *html.Node) bool { return n.DataAtom == atom.Title },
		func(n *html.Node) bool { return n.DataAtom == atom.Template })
	if n == nil {
		return ""
	}
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// DocumentBase は HTML の文書基準 URL を返す。ページ URL が無効なら false を返す。
func DocumentBase(body []byte, pageURL string) (string, bool) {
	base, err := url.Parse(pageURL)
	if err != nil || ValidateURL(base) != nil {
		return "", false
	}
	doc, err := html.ParseWithOptions(bytes.NewReader(body), html.ParseOptionEnableScripting(false))
	if err != nil {
		return "", false
	}
	return documentBase(doc, base).String(), true
}

// documentBase は相対リンクの解決基準を返す。最初の <base href> を docURL で解決したものを使い、
// <base href> がない・http/https として辿れない場合は docURL のまま返す。
func documentBase(doc *html.Node, docURL *url.URL) *url.URL {
	var n *html.Node
	for current := doc; current != nil; {
		skipChildren := false
		if current.Type == html.ElementNode && current.Namespace == "" {
			if _, ok := attr(current, "href"); current.DataAtom == atom.Base && ok {
				n = current
				break
			}
			skipChildren = current.DataAtom == atom.Template
		}
		if !skipChildren && current.FirstChild != nil {
			current = current.FirstChild
			continue
		}
		for current != doc && current.NextSibling == nil {
			current = current.Parent
		}
		if current == doc {
			break
		}
		current = current.NextSibling
	}
	if n == nil {
		return docURL
	}
	href, _ := attr(n, "href")
	u, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return docURL
	}
	if docURL != nil {
		ref := u
		u = docURL.ResolveReference(ref)
	}
	u.User = nil
	if ValidateURL(u) != nil {
		return docURL
	}
	return u
}

func findElement(n *html.Node, a atom.Atom) *html.Node {
	return findFirst(n, 0, func(n *html.Node) bool { return n.DataAtom == a }, nil)
}

// findFirst は文書順で最初に match を満たす HTML 要素を返す。maxDepth より深い部分は探さない。
// skip が nil でなければ、skip を満たす要素の子孫は探さない。
func findFirst(n *html.Node, depth int, match, skip func(*html.Node) bool) *html.Node {
	if n.Type == html.ElementNode && n.Namespace == "" {
		if match(n) {
			return n
		}
		if skip != nil && skip(n) {
			return nil
		}
	}
	if depth >= maxDepth {
		return nil
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findFirst(c, depth+1, match, skip); found != nil {
			return found
		}
	}
	return nil
}

func attr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Namespace == "" && a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

func (rd *renderer) chargeWork(n int) bool {
	if rd.stopped {
		return false
	}
	if rd.work != nil {
		if n > *rd.work {
			*rd.work = 0
			rd.stopped = true
			return false
		}
		*rd.work -= n
	}
	return true
}

func (rd *renderer) attr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if !rd.chargeWork(len(a.Key)) || !rd.chargeWork(len(a.Val)) {
			return "", false
		}
		if a.Namespace == "" && a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

func headingLevel(a atom.Atom) int {
	switch a {
	case atom.H1:
		return 1
	case atom.H2:
		return 2
	case atom.H3:
		return 3
	case atom.H4:
		return 4
	case atom.H5:
		return 5
	case atom.H6:
		return 6
	}
	return 0
}

func (rd *renderer) consumeWork() bool {
	if rd.stopped {
		return false
	}
	if rd.work != nil {
		if *rd.work <= 0 {
			rd.stopped = true
			return false
		}
		*rd.work--
	}
	return true
}

func (rd *renderer) canWalk() bool {
	if rd.work != nil && *rd.work <= 0 {
		rd.stopped = true
	}
	return !rd.stopped && rd.depth < maxDepth && len(rd.lines) < MaxLines && rd.cells < MaxCells
}

func (rd *renderer) walkChildren(n *html.Node) {
	if !rd.canWalk() {
		return
	}
	rd.background(n)
	for c := n.FirstChild; c != nil && rd.canWalk(); c = c.NextSibling {
		rd.walk(c)
	}
}

func (rd *renderer) walk(n *html.Node) {
	if !rd.canWalk() {
		return
	}
	rd.depth++
	rd.walkNode(n)
	rd.depth--
}

func (rd *renderer) walkNode(n *html.Node) {
	if !rd.consumeWork() {
		return
	}
	switch n.Type {
	case html.TextNode:
		rd.addText(n.Data)
		return
	case html.DocumentNode:
		rd.walkChildren(n)
		return
	case html.ElementNode:
	default:
		return
	}

	switch n.DataAtom {
	case atom.Head, atom.Title, atom.Script, atom.Style, atom.Template:
		return
	case atom.Noscript, atom.Nav, atom.Header, atom.Footer, atom.Aside:
		if rd.contentOnly {
			if n.DataAtom == atom.Header {
				rd.headerHeadings(n)
			}
			return
		}
	}

	rd.addAnchor(n)
	if ref, ok := rd.fieldRefs[n]; ok {
		rd.formField(ref)
		return
	}

	if rd.rubyElement(n) {
		return
	}

	if rd.pre > 0 {
		switch n.DataAtom {
		case atom.A, atom.Br, atom.Img:
		default:
			rd.walkChildren(n)
			return
		}
	}

	if level := headingLevel(n.DataAtom); level > 0 {
		rd.heading(n, level)
		return
	}

	switch n.DataAtom {
	case atom.A:
		rd.anchor(n)
	case atom.Img:
		if rd.showImages {
			rd.image(n)
		} else if rd.inAnchor > 0 {
			if alt, _ := rd.attr(n, "alt"); alt != "" {
				rd.imageText(alt)
			}
		}
	case atom.Br:
		rd.lineBreak()
	case atom.Hr:
		rd.rule()
	case atom.P, atom.Blockquote:
		rd.block(n, true)
	case atom.Address, atom.Article, atom.Aside, atom.Caption, atom.Dd, atom.Details,
		atom.Div, atom.Dl, atom.Dt, atom.Fieldset, atom.Figcaption, atom.Figure,
		atom.Footer, atom.Form, atom.Header, atom.Main, atom.Nav,
		atom.Noscript, atom.Section, atom.Summary:
		rd.block(n, false)
	case atom.Ul, atom.Ol:
		rd.list(n)
	case atom.Li:
		rd.listItem(n)
	case atom.Pre:
		rd.preformatted(n)
	case atom.Table:
		rd.tableBackgrounds(n)
		rd.table(n)
	case atom.Tr:
		rd.tableRow(n)
	default:
		rd.walkChildren(n)
	}
}

// formField はフォームの欄に番号を付けて表示する。hidden の欄は表示も番号付けもしない。
func (rd *renderer) formField(ref FieldRef) {
	f := &rd.forms[ref.Form].Fields[ref.Field]
	if f.Type == "hidden" {
		return
	}
	number := len(rd.fields) + 1
	text := []rune(f.Text(number, rd.values, ref))
	if !rd.chargeWork(len(text)) {
		return
	}
	// 前後の文字や隣の欄とくっつかないようにする
	rd.addText(" ")
	if len(rd.runs)+len(text) > maxParagraphCells {
		return
	}
	rd.fields = append(rd.fields, ref)
	labelLen := len(fieldLabel(number))
	for i, r := range text {
		rd.push(cell{r: r, field: number, fieldLabel: i < labelLen})
	}
	rd.skipSpace = false
	rd.linkPending = false // リンクの中の欄も本文なので、リンク番号の後に改行できる
	rd.addText(" ")
}

// image は画像の説明を表示し、URL を記録する。
func (rd *renderer) image(n *html.Node) {
	alt, hasAlt := attr(n, "alt")
	if !rd.chargeWork(len(alt)) {
		return
	}
	// alt="" は飾りの画像なので表示しない。ただしリンクの中では、リンクそのものが見えなくなるので表示する。
	// alt=" " は飾りとみなさない。DuckDuckGo の「人間か確認する」画面では、選ぶ画像に付いている
	if alt == "" && hasAlt && rd.inAnchor == 0 {
		return
	}
	alt = strings.Join(strings.Fields(alt), " ")
	target, ok := rd.imageURL(n)
	text := i18n.T("[画像]")
	if alt != "" {
		text = i18n.T("[画像: %s]", alt)
	}
	if !ok {
		rd.imageText(text)
		return
	}
	rd.placeImage(target, alt, text)
}

// placeImage は画像の番号と説明 text を出し、画像 target をその下に置く。
func (rd *renderer) placeImage(target, alt, text string) {
	number := rd.imageURLs[target]
	if rd.numbers {
		label := rd.imageLabel(number)
		if len(rd.runs)+len(label) <= maxParagraphCells {
			for _, r := range label {
				rd.push(cell{r: r, image: true, imageNo: number})
			}
			rd.skipSpace = false
		}
	}
	rd.imageText(text)
	rd.pendingImages = append(rd.pendingImages, Image{URL: target, Alt: alt, Number: number})
}

func (rd *renderer) imageText(s string) {
	rd.inImage = true
	rd.addText(s)
	rd.inImage = false
}

// imageURL は画像の取得先を返す。遅延読み込みのページでは src が仮の画像（data:）で、
// 本物が data-src にあることが多いので、src が使えなければ data-src を使う。
func (rd *renderer) imageURL(n *html.Node) (string, bool) {
	if rd.imageTags >= maxImageTags {
		return "", false
	}
	rd.imageTags++
	for _, name := range []string{"src", "data-src"} {
		src, _ := attr(n, name)
		src = strings.TrimSpace(src)
		// 数MBの data: URL を処理量に数えると、埋め込み画像の多いページのリンクが無効になるので、
		// 辿れない長さの URL は中身を見る前に除く
		if src == "" || len(src) > maxURLBytes {
			continue
		}
		if target, ok := rd.recordImage(src, MaxImages+rd.backgroundCount); ok || target != "" {
			return target, ok
		}
	}
	return "", false
}

// recordImage は src を取得先に直し、番号を割り当てる。画像が limit 種類を超えて割り当てられなければ、取得先と false を返す。
func (rd *renderer) recordImage(src string, limit int) (string, bool) {
	target, ok := rd.resolve(src)
	if !ok {
		return "", false
	}
	if rd.imageURLs[target] == 0 {
		if len(rd.imageURLs) >= limit {
			return target, false
		}
		if rd.imageURLs == nil {
			rd.imageURLs = make(map[string]int)
		}
		rd.imageURLs[target] = len(rd.imageURLs) + 1
	}
	return target, true
}

// placeImages は説明を出し終えた画像の位置を、最後に出力した行の下に決める。
// 表の中では、行の間に画像が入って表が崩れないよう、表が終わるまで待つ。
func (rd *renderer) placeImages() {
	if len(rd.pendingImages) == 0 || rd.tableDepth > 0 || len(rd.runs) > 0 || rd.stopped {
		return
	}
	line := len(rd.lines) - 1
	for line > 0 && rd.lines[line].Text == "" { // 表の後の空行より上に置く
		line--
	}
	if line >= 0 {
		for _, img := range rd.pendingImages {
			img.Line = line
			rd.images = append(rd.images, img)
		}
	}
	rd.pendingImages = nil
}

func (rd *renderer) block(n *html.Node, blank bool) {
	if rd.inline > 0 {
		rd.addText(" ")
		rd.walkChildren(n)
		rd.addText(" ")
		return
	}
	rd.flush()
	if blank {
		rd.blankLine()
	}
	rd.walkChildren(n)
	rd.flush()
	if blank {
		rd.blankLine()
	}
}

// maxRuleWidth は、折り返さない（幅の決まっていない）描画での <hr> の罫線の桁数。
const maxRuleWidth = 80

// rule は <hr> の罫線を、字下げの後から画面の右端まで引く。本文ではないので、Chars には数えない。
func (rd *renderer) rule() {
	if rd.pre > 0 {
		return
	}
	if rd.inline > 0 { // 表の行は1行にまとめるので、線を引く場所がない
		rd.addText(" ")
		return
	}
	rd.flush()
	if rd.linkPending || !rd.canWalk() { // リンク番号と本文の間には引かない
		return
	}
	// 「<li><hr>文字」の「- 」は、後の文字に付ける
	indent, width := rd.indent, maxRuleWidth
	if rd.width > 0 {
		if DisplayWidth(indent) >= rd.width {
			indent = ""
		}
		width = rd.width - DisplayWidth(indent)
	}
	width = min(width, MaxCells-rd.cells-DisplayWidth(indent))
	if width <= 0 {
		rd.cells = MaxCells
		return
	}
	if !rd.chargeWork(width) {
		return
	}
	_, line, _ := tableLines()
	rd.lines = append(rd.lines, Line{Text: indent + strings.Repeat(line, width)}) // 見出しの中でも、見出しの行にはしない
	rd.cells += DisplayWidth(indent) + width
}

func (rd *renderer) heading(n *html.Node, level int) {
	if rd.inline > 0 {
		rd.block(n, false)
		return
	}
	rd.flush()
	rd.blankLine()
	savedPrefix, savedIndent, savedLevel := rd.prefix, rd.indent, rd.level
	rd.level, rd.newHead = level, true
	rd.prefix = strings.Repeat("#", level) + " "
	rd.indent = strings.Repeat(" ", level+1)
	rd.walkChildren(n)
	rd.flush()
	rd.prefix, rd.indent, rd.level, rd.newHead = savedPrefix, savedIndent, savedLevel, false
	rd.blankLine()
}

func (rd *renderer) list(n *html.Node) {
	if rd.inline > 0 {
		rd.block(n, false)
		return
	}
	rd.flush()
	if rd.listDepth == 0 {
		rd.blankLine()
	}
	rd.listDepth++
	rd.walkChildren(n)
	rd.flush()
	rd.listDepth--
	if rd.listDepth == 0 {
		rd.blankLine()
	}
}

func (rd *renderer) listItem(n *html.Node) {
	if rd.inline > 0 {
		rd.block(n, false)
		return
	}
	rd.flush()
	savedPrefix, savedIndent := rd.prefix, rd.indent
	depth := max(rd.listDepth, 1)
	rd.prefix = strings.Repeat("  ", depth-1) + "- "
	rd.indent = strings.Repeat("  ", depth)
	rd.walkChildren(n)
	rd.flush()
	rd.prefix, rd.indent = savedPrefix, savedIndent
}

func (rd *renderer) preformatted(n *html.Node) {
	if rd.inline > 0 {
		rd.walkChildren(n)
		return
	}
	rd.flush()
	rd.blankLine()
	rd.pre++
	rd.walkChildren(n)
	rd.pre--
	rd.flushPre()
	rd.blankLine()
}

func (rd *renderer) tableRow(n *html.Node) {
	nested := rd.inline > 0
	if nested {
		rd.addText(" ")
	} else {
		rd.flush()
	}
	rd.inline++
	count := 0
	for c := n.FirstChild; c != nil && rd.canWalk(); c = c.NextSibling {
		if c.Type == html.ElementNode && (c.DataAtom == atom.Td || c.DataAtom == atom.Th) {
			if !rd.consumeWork() {
				break
			}
			if count > 0 {
				rd.cellSeparator()
			}
			rd.addAnchor(c)
			rd.depth++
			rd.walkChildren(c)
			rd.depth--
			count++
			continue
		}
		rd.walk(c)
	}
	rd.inline--
	if !nested {
		rd.flush()
	}
}

func (rd *renderer) cellSeparator() {
	rd.closeNote()
	rd.runs = trimRightSpace(rd.runs)
	for _, r := range columnSeparator() {
		rd.push(cell{r: r})
	}
}

func (rd *renderer) anchor(n *html.Node) {
	rd.inAnchor++
	defer func() { rd.inAnchor-- }()
	href, ok := rd.attr(n, "href")
	if !ok {
		rd.walkChildren(n)
		return
	}
	// 描き直しても同じアンカーに同じ番号が振られるよう、href のある <a> には文書順の通し番号を振る
	seq := rd.anchorSeq
	rd.anchorSeq++
	if rd.disableAll || rd.disabled[seq] || rd.linkCur != 0 || len(rd.links) >= maxLinks {
		rd.walkChildren(n)
		return
	}
	// 段落が maxParagraphCells に達して番号ラベルを表示できないなら、画面に出ないリンクを
	// 番号入力で開けてしまわないよう、リンクとして登録せず通常テキストとして描く（中身も捨てられる）
	idx := len(rd.links) + 1
	label := rd.linkLabel(idx)
	if len(rd.runs)+len(label) > maxParagraphCells {
		rd.walkChildren(n)
		return
	}
	target, ok := rd.resolve(href)
	// URL の文字列化で末尾の "#" が消えると、「先頭へ」のリンクがページの読み直しになる
	if ok && strings.HasSuffix(strings.TrimSpace(href), "#") && !strings.Contains(target, "#") {
		target += "#"
	}
	if !ok || len(target) > maxURLBytes || rd.urlBytes+len(target) > maxTotalURLBytes {
		rd.walkChildren(n)
		return
	}
	rd.links = append(rd.links, Link{Index: idx, URL: target})
	rd.linkSeqs = append(rd.linkSeqs, seq)
	rd.labelCounts = append(rd.labelCounts, 0)
	rd.labelEnds = append(rd.labelEnds, 0)
	rd.labelRows = append(rd.labelRows, 0)
	rd.labelBroken = append(rd.labelBroken, false)
	rd.urlBytes += len(target)
	for _, r := range label {
		rd.push(cell{r: r, link: idx, label: true})
	}
	rd.linkCur = idx
	rd.linkPending = true
	rd.linkText.Reset()
	rd.skipSpace = true
	rd.walkChildren(n)
	rd.linkCur = 0
	rd.linkPending = false
	rd.links[idx-1].Text = strings.Join(strings.Fields(rd.linkText.String()), " ")
}

// resolve は href を base で解決した辿れる URL を返す。相対リンクの解決は処理量に上限を設け、
// base の URL が maxResolveBaseBytes より長い場合や、解決に使った base と href のバイト数の累計が
// maxResolveBytes を超える場合は解決を試みずに false を返す。
func (rd *renderer) resolve(href string) (string, bool) {
	if !rd.consumeWork() {
		return "", false
	}
	// 走査やパースより先に href 全体を計上する。
	if !rd.chargeWork(len(href)) {
		return "", false
	}
	href = strings.TrimSpace(href)
	u, err := url.Parse(href)
	if err != nil {
		return "", false
	}
	isRel := !u.IsAbs()
	if rd.base != nil {
		if isRel { // 絶対URLの解決は base を使わないので数えない
			cost := rd.baseLen + len(href)
			if rd.baseLen > maxResolveBaseBytes || rd.resolveBytes+cost > maxResolveBytes {
				return "", false
			}
			if !rd.chargeWork(rd.baseLen) {
				return "", false
			}
			rd.resolveBytes += cost
		}
	}
	u.User = nil
	if rd.base != nil {
		ref := u
		u = rd.base.ResolveReference(ref)
	}
	u.User = nil
	if ValidateURL(u) != nil {
		return "", false
	}
	target := u.String()
	if len(target) > maxURLBytes || rd.urlBytes+len(target) > maxTotalURLBytes {
		return "", false
	}
	if isRel && CheckURLCredentials(u, true) != nil {
		return "", false
	}
	return target, true
}

func (rd *renderer) lineBreak() {
	switch {
	case rd.inline > 0:
		rd.addText(" ")
	case rd.pre > 0:
		rd.addCell('\n')
	case !rd.flush():
		rd.lines = append(rd.lines, Line{})
	}
}

func (rd *renderer) addText(s string) {
	for _, r := range s {
		if !rd.consumeWork() {
			return
		}
		if rd.pre > 0 {
			if r != '\r' {
				rd.addCell(r)
			}
			continue
		}
		if unicode.IsSpace(r) {
			if rd.skipSpace || rd.ruby.note > 0 && !rd.ruby.open || len(rd.runs) == 0 || rd.runs[len(rd.runs)-1].r == ' ' {
				continue
			}
			rd.addCell(' ')
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		rd.skipSpace = false
		rd.addCell(r)
	}
}

func (rd *renderer) addCell(r rune) {
	if !rd.push(cell{r: r, link: rd.linkCur, image: rd.inImage}) {
		return
	}
	if rd.linkCur != 0 {
		rd.linkText.WriteRune(r)
		if !unicode.IsSpace(r) {
			rd.linkPending = false
		}
	}
}

// push は c を組み立て中の段落に追加する。段落（<pre> を含む）は maxParagraphCells セルまでとし、
// 達したら以降のセルは捨てる。連続する幅0の文字（結合文字など）は MaxCombining 個までとし、
// 超えた分は捨てる。追加したら true。
func (rd *renderer) push(c cell) bool {
	if len(rd.ruby.marks) > 0 {
		rd.beforeRuby(c.r)
	}
	c.ruby = rd.ruby.note > 0
	return rd.appendCell(c, true)
}

// appendCell は c を段落に加える。mark が true なら、ページ内リンクの移動先の印を付ける。
func (rd *renderer) appendCell(c cell, mark bool) bool {
	if rd.stopped || len(rd.runs) >= maxParagraphCells {
		return false
	}
	if !unicode.IsControl(c.r) && RuneWidth(c.r) == 0 {
		if rd.zeroRun >= MaxCombining {
			return false
		}
		rd.zeroRun++
	} else {
		rd.zeroRun = 0
	}
	if mark { // 捨てる文字に付けないよう、加えると決まってから付ける
		rd.markCell(&c)
	}
	rd.runs = append(rd.runs, c)
	rd.pushed++
	return true
}

// appendLines は本文の行を、見出しのレベルを付けて追加する。
func (rd *renderer) appendLines(lines ...Line) {
	for i := range lines {
		lines[i].Heading = rd.level
	}
	if rd.level > 0 && rd.newHead && len(lines) > 0 {
		lines[0].HeadingStart, rd.newHead = true, false
	}
	rd.lines = append(rd.lines, lines...)
}

// flush は組み立て中の段落を折り返して行に追加する。何か出力したら true。
// 段落が maxParagraphCells セルを超える場合は、先頭からその数までに切り詰める。
func (rd *renderer) flush() bool {
	if rd.stopped || rd.pre > 0 || rd.linkPending {
		// リンク番号と本文が別の行に分かれないようにする
		return false
	}
	rd.closeNote() // "かん</rt><br>" の ")" が、次の行に出ないようにする
	runs := rd.takeRuns()
	if len(runs) > maxParagraphCells {
		runs = runs[:maxParagraphCells]
	}
	cells := trimLeftSpace(trimRightSpace(runs))
	rd.skipSpace = false
	if len(cells) == 0 {
		return false
	}
	lines, used, ok := wrapCellsTracked(cells, rd.width, rd.prefix, rd.indent, MaxLines-len(rd.lines), MaxCells-rd.cells, func(c cell, row, end int) { rd.recordCell(c, len(rd.lines)+row, end) })
	if rd.newHead && len(lines) > 0 {
		lines[0].HeadingMark = DisplayWidth(truncatePrefix(rd.prefix, rd.width))
	}
	rd.appendLines(lines...)
	rd.cells += used
	if !ok {
		rd.cells = MaxCells // 予算に収まらない行があったので、以降は出力しない
	}
	rd.prefix = rd.indent
	rd.placeImages()
	return true
}

// flushPre は組み立て中の整形済みテキストを改行ごとに1行ずつ確定して行に追加する。
// 1行は maxPreCells 桁まで、行数は MaxLines まで、表示幅の合計は MaxCells までで打ち切る。
// 先頭と末尾の空行は追加しない。
func (rd *renderer) flushPre() {
	if rd.stopped {
		return
	}
	rd.closeNote()
	runs := rd.takeRuns()
	start := len(rd.lines)
	var row preRow
	// add は cells を画面の1行として追加する。wrapped は、折り返した続きの行であることを示す。打ち切ったら false。
	add := func(cells []cell, wrapped bool) bool {
		if len(rd.lines) >= MaxLines || rd.cells >= MaxCells {
			return false
		}
		prefix := ""
		if wrapped {
			prefix = preIndent(rd.width)
		}
		w := DisplayWidth(prefix) + cellsWidth(cells)
		full := rd.cells+w > MaxCells
		if full { // 収まる分だけ残して打ち切る
			cells = truncateCells(cells, MaxCells-rd.cells-DisplayWidth(prefix))
		}
		line := toLineTracked(prefix, cells, func(c cell, end int) { rd.recordCell(c, len(rd.lines), end) })
		line.Wrapped, line.Indent = wrapped, DisplayWidth(prefix)
		rd.appendLines(line)
		rd.cells += w
		if full {
			rd.cells = MaxCells
		}
		return !full
	}
	// emit は row を、必要なら折り返して追加する。打ち切ったら false。
	emit := func() bool {
		cells := row.cells
		row = preRow{}
		if len(cells) == 0 && len(rd.lines) == start { // 先頭の空行は数えない
			return len(rd.lines) < MaxLines && rd.cells < MaxCells
		}
		if !rd.wrapPre || rd.width <= 0 || cellsWidth(cells) <= rd.width {
			return add(cells, false)
		}
		for i, part := range splitPre(trimRightSpace(cells), rd.width) { // 幅をそろえるための行末の空白だけで、行を増やさない
			if !add(part, i > 0) {
				return false
			}
		}
		return true
	}
	done := false
	for _, c := range runs {
		if c.r == '\n' {
			if !emit() {
				done = true
				break
			}
			continue
		}
		row.add(c)
	}
	if !done {
		emit()
	}
	for len(rd.lines) > start && rd.lines[len(rd.lines)-1].Text == "" {
		rd.lines = rd.lines[:len(rd.lines)-1]
	}
	rd.placeImages()
}

// preIndent は、<pre> の行を折り返した続きの行の先頭に付ける印を返す。コードなどで、元の改行と見分けられるようにする。
// Line.Indent に桁数を入れるので、検索とコピーの対象にはならない。狭い画面では、文字の場所を残すため付けない。
func preIndent(width int) string {
	if width < 16 {
		return ""
	}
	return "↳ "
}

// splitPre は整形済みテキストの1行を、width 桁に収まる長さに分ける。空白にも意味があるので、語の途中かどうかに
// かかわらず、端まで詰めて分ける。リンクと欄の番号は、途中で分けない。
func splitPre(cells []cell, width int) [][]cell {
	var rows [][]cell
	room := width // 今の行に入る桁数
	start, used := 0, 0
	for i, c := range cells {
		w := RuneWidth(c.r)
		need := w
		if label := unbrokenLabelWidth(cells, i); label <= width-DisplayWidth(preIndent(width)) {
			need = max(need, label)
		}
		if w > 0 && i > start && used+need > room { // 幅0の結合文字は、前の文字と離さない
			rows = append(rows, cells[start:i])
			start, used, room = i, 0, width-DisplayWidth(preIndent(width))
		}
		used += w
	}
	return append(rows, cells[start:])
}

func (rd *renderer) blankLine() {
	if rd.stopped || rd.inline > 0 || rd.listDepth > 0 || rd.pre > 0 {
		return
	}
	if n := len(rd.lines); n > 0 && rd.lines[n-1].Text != "" {
		rd.lines = append(rd.lines, Line{})
	}
}

// preRow は組み立て中の整形済みテキストの1行。タブは8桁ごとのタブ位置まで空白に展開し、
// その他の制御文字は除く。表示幅かセル数が maxPreCells を超える分は捨てる。
type preRow struct {
	cells []cell
	col   int
	full  bool // 上限に達したので以降の文字を捨てる
}

func (p *preRow) add(c cell) {
	if c.r == '\t' {
		for n := 8 - p.col%8; n > 0 && !p.full; n-- {
			p.put(cell{r: ' ', link: c.link}, 1)
		}
		return
	}
	if unicode.IsControl(c.r) {
		return
	}
	p.put(c, RuneWidth(c.r))
}

func (p *preRow) put(c cell, w int) {
	if p.full || len(p.cells) >= maxPreCells || p.col+w > maxPreCells {
		p.full = true
		return
	}
	p.cells = append(p.cells, c)
	p.col += w
}

func trimRightSpace(cells []cell) []cell {
	for len(cells) > 0 && cells[len(cells)-1].r == ' ' {
		cells = cells[:len(cells)-1]
	}
	return cells
}

func trimLeftSpace(cells []cell) []cell {
	for len(cells) > 0 && cells[0].r == ' ' {
		cells = cells[1:]
	}
	return cells
}

func cellsWidth(cells []cell) int {
	w := 0
	for _, c := range cells {
		w += RuneWidth(c.r)
	}
	return w
}

// truncateCells は cells を表示幅 width 以内に切り詰める。
// unbrokenLabelWidth は cells[idx] がリンク番号か欄の番号の先頭なら、その番号全体の表示幅を返す。
// 番号の途中で折り返すと読みづらく、番号が分かれたリンクや欄は操作できなくなるため、先に改行する判定に使う。
func unbrokenLabelWidth(cells []cell, idx int) int {
	c := cells[idx]
	switch {
	case c.label && (idx == 0 || !cells[idx-1].label || cells[idx-1].link != c.link):
		w := 0
		for j := idx; j < len(cells) && cells[j].label && cells[j].link == c.link; j++ {
			w += RuneWidth(cells[j].r)
		}
		return w
	case c.fieldLabel && (idx == 0 || !cells[idx-1].fieldLabel || cells[idx-1].field != c.field):
		w := 0
		for j := idx; j < len(cells) && cells[j].fieldLabel && cells[j].field == c.field; j++ {
			w += RuneWidth(cells[j].r)
		}
		return w
	case c.imageNo != 0 && (idx == 0 || cells[idx-1].imageNo != c.imageNo):
		w := 0
		for j := idx; j < len(cells) && cells[j].imageNo == c.imageNo; j++ {
			w += RuneWidth(cells[j].r)
		}
		return w
	}
	return 0
}

func truncateCells(cells []cell, width int) []cell {
	w := 0
	for i, c := range cells {
		w += RuneWidth(c.r)
		if w > width {
			return cells[:i]
		}
	}
	return cells
}

// truncatePrefix は行頭文字列を、width 桁の行に本文を2桁は置ける長さに縮める。width が 0 なら、そのまま返す。
func truncatePrefix(prefix string, width int) string {
	if width <= 0 {
		return prefix
	}
	w := 0
	for i, r := range prefix {
		w += RuneWidth(r)
		if w > max(width-2, 0) {
			return prefix[:i]
		}
	}
	return prefix
}

// wrapCells は cells を width 桁で折り返す。空白の位置と全角文字の前後で改行でき、
// 改行位置がない長い語は強制的に分割する。行は limit 行までしか作らず、達したら打ち切る。
// 行頭文字列を含む表示幅の合計は cellLimit までとし、収まらない行が出たらそこで打ち切る。
// 作った行と、その表示幅の合計、cellLimit で打ち切らなかったら true を返す。
func wrapCells(cells []cell, width int, first, rest string, limit, cellLimit int) ([]Line, int, bool) {
	return wrapCellsTracked(cells, width, first, rest, limit, cellLimit, nil)
}

func wrapCellsTracked(cells []cell, width int, first, rest string, limit, cellLimit int, record func(cell, int, int)) ([]Line, int, bool) {
	if cellLimit <= 0 {
		return nil, 0, false
	}
	if limit <= 0 {
		return nil, 0, true
	}
	first, rest = truncatePrefix(first, width), truncatePrefix(rest, width)
	firstW, restW := DisplayWidth(first), DisplayWidth(rest)
	var rows [][]cell
	var gaps []bool // その行の前で空白を省いたか
	gap := false
	if width <= 0 {
		rows = [][]cell{cells}
	} else {
		avail := func() int {
			if len(rows) == 0 {
				return max(width-firstW, 1)
			}
			return max(width-restW, 1)
		}
		// emit は行を確定する。末尾に空白があれば省く。
		emit := func(row []cell) {
			trimmed := trimRightSpace(row)
			rows, gaps = append(rows, trimmed), append(gaps, gap)
			gap = len(trimmed) < len(row)
		}
		var line []cell
		lineW := 0
		cut, next := -1, -1 // 改行するなら line[:cut] を出力し line[next:] を次行へ送る
		for idx, c := range cells {
			if len(rows) >= limit {
				break
			}
			w := RuneWidth(c.r)
			if labelW := unbrokenLabelWidth(cells, idx); labelW > 0 && len(line) > 0 {
				if lineW+labelW > avail() && labelW <= max(width-restW, 1) {
					emit(line)
					line, lineW, cut, next = nil, 0, -1, -1
					if len(rows) >= limit {
						break
					}
				}
			}
			if w > width {
				continue
			}
			if c.r == ' ' {
				if len(line) == 0 {
					gap = true
					continue
				}
				if lineW+1 > avail() {
					emit(line)
					gap = true
					line, lineW, cut, next = nil, 0, -1, -1
					continue
				}
				line = append(line, c)
				lineW++
				cut, next = len(line)-1, len(line)
				continue
			}
			if w == 2 && len(line) > 0 {
				cut, next = len(line), len(line)
			}
			if lineW+w > avail() && len(line) > 0 {
				if cut > 0 {
					emit(line[:cut])
					gap = gap || next > cut
					line = append([]cell(nil), line[next:]...)
				} else {
					emit(line)
					line = nil
				}
				lineW, cut, next = cellsWidth(line), -1, -1
				if lineW+w > avail() && len(line) > 0 {
					emit(line)
					line, lineW = nil, 0
				}
			}
			line = append(line, c)
			lineW += w
			if w == 2 {
				cut, next = len(line), len(line)
			}
		}
		if len(line) > 0 && len(rows) < limit {
			emit(line)
		}
		if len(rows) > limit { // 1文字で2行確定した場合
			rows = rows[:limit]
		}
	}

	lines := make([]Line, 0, len(rows))
	used := 0
	for i, row := range rows {
		prefix, prefixW := rest, restW
		if i == 0 {
			prefix, prefixW = first, firstW
		}
		w := prefixW + cellsWidth(row)
		if used+w > cellLimit {
			// 収まる分だけ残して打ち切る
			if room := cellLimit - used - prefixW; room > 0 {
				row = truncateCells(row, room)
				lines = append(lines, toLineTracked(prefix, row, func(c cell, end int) {
					if record != nil {
						record(c, i, end)
					}
				}))
				used += prefixW + cellsWidth(row)
				markWrapped(lines, gaps, restW)
			}
			return lines, used, false
		}
		lines = append(lines, toLineTracked(prefix, row, func(c cell, end int) {
			if record != nil {
				record(c, i, end)
			}
		}))
		used += w
	}
	markWrapped(lines, gaps, restW)
	return lines, used, true
}

// markWrapped は、折り返した2行目以降に続きの行の印を付ける。
func markWrapped(lines []Line, gaps []bool, indent int) {
	for i := 1; i < len(lines); i++ {
		lines[i].Wrapped, lines[i].WrapSpace, lines[i].Indent = true, gaps[i], indent
	}
}

// toLine は行頭文字列と文字列から Line を作り、リンク範囲を表示桁で記録する。
// リンク末尾の空白は範囲に含めない。
func (rd *renderer) recordCell(c cell, row, end int) {
	if c.mark > 0 && rd.anchors.rows[c.mark-1] < 0 {
		rd.anchors.rows[c.mark-1] = row
	}
	if c.r != ' ' && !c.label && !c.image && !c.ruby {
		rd.countChars(row, 1)
	}
	if c.label {
		i := c.link - 1
		start := end - RuneWidth(c.r)
		if rd.labelCounts[i] == 0 {
			rd.labelRows[i] = row
		} else if rd.labelRows[i] != row || rd.labelEnds[i] != start {
			rd.labelBroken[i] = true
		}
		rd.labelCounts[i]++
		rd.labelEnds[i] = end
	}
}

func (rd *renderer) countChars(row, n int) {
	for len(rd.chars) <= row {
		rd.chars = append(rd.chars, 0)
	}
	rd.chars[row] += n
}

func toLineTracked(prefix string, cells []cell, record func(cell, int)) Line {
	var b strings.Builder
	b.WriteString(prefix)
	col := DisplayWidth(prefix)
	var links, fields, images spanBuilder
	for _, c := range cells {
		w := RuneWidth(c.r)
		if record != nil {
			record(c, col+w)
		}
		links.add(c.r, c.link, col, w, c.label)
		fields.add(c.r, c.field, col, w, c.fieldLabel)
		images.add(c.r, c.imageNo, col, w, true)
		b.WriteRune(c.r)
		col += w
	}
	return Line{Text: b.String(), Links: links.spans, Fields: fields.spans, Images: images.spans}
}

// spanBuilder は1行の中の、同じ番号が続く範囲を集める。範囲の末尾の空白は含めない。
type spanBuilder struct {
	spans []LinkSpan
	open  bool // 最後の範囲が続いている
}

func (b *spanBuilder) add(r rune, index, col, w int, label bool) {
	last := len(b.spans) - 1
	switch {
	case index != 0 && r != ' ':
		if !b.open || b.spans[last].Index != index {
			b.spans = append(b.spans, LinkSpan{Start: col, End: col, Index: index})
			b.open = true
			last++
		}
		b.spans[last].End = col + w
		if label {
			b.spans[last].Label += w
		}
	case index == 0 || (b.open && b.spans[last].Index != index):
		b.open = false
	}
}
