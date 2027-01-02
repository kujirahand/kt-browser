package core

import (
	"cmp"
	"iter"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/kujirahand/kt-browser/internal/i18n"
)

const (
	maxCSSBytes      = 2 << 20   // 1ページで読む <style> の中身の合計。超える <style> は読まない
	maxCSSRules      = 5000      // <style> から覚える規則の数。背景と display を別に数える
	maxCSSNest       = 8         // "@media" などを重ねられる深さ
	maxMediaQuery    = 4096      // 読む "@media" の条件の長さ
	maxSelectorParts = 8         // ".a .b .c" のように並べられる数
	maxInlineStyle   = 16 * 1024 // 読む style 属性の長さ。画像を data: で埋め込んだ長いものを、処理量に数えない
	maxCSSWork       = 5000000   // 規則と要素を突き合わせる処理量。使い切ったら、残りの要素では <style> を使わない
	maxBackgrounds   = 20        // 1ページで表示する背景画像の種類。飾りが多くても、<img> の分（MaxImages）は減らさない
	maxBackgroundTry = 100       // 取得先を調べる背景画像の URL の数
	maxCSSLayers     = 20        // 1つの要素に重ねられる背景画像の数
)

// MaxPageImages は1ページで取得する画像の種類の上限。<img> と背景画像を合わせた数。
const MaxPageImages = MaxImages + maxBackgrounds

// cssCompound は "div.hero#top" のような、1つの要素に対する条件。
type cssCompound struct {
	tag, id string
	classes []string
}

// cssRule は背景か display の指定のある規則。
type cssRule struct {
	weight int // 強さ。display だけで比べる（cssWeight を参照）。背景では常に 0
	order  int
	path   []cssCompound // 祖先から順に並べた条件。最後が、指定の付く要素
	urls   []string      // 背景画像。空なら、"background: none" のように画像を消す指定
	none   bool          // "display: none"
}

// before は、r より other が強ければ true を返す。
func (r *cssRule) before(other *cssRule) bool {
	return cmp.Or(cmp.Compare(r.weight, other.weight), cmp.Compare(r.order, other.order)) < 0
}

// cssRules は1種類の指定の規則の集まり。
type cssRules struct {
	byKey map[string][]*cssRule // 最後の条件の "#id"・".class"・"tag" のどれか1つから引く。後のものほど強い
	count int
	limit int
}

func (rs *cssRules) full() bool { return rs.count >= rs.limit }

// sort は、規則を弱い順に並べる。読み終えた後に1回呼ぶ。
func (rs *cssRules) sort() {
	for _, rules := range rs.byKey {
		slices.SortStableFunc(rules, func(a, b *cssRule) int { return cmp.Compare(a.weight, b.weight) })
	}
}

// stylesheet は、CSS から読み取った背景画像と display の指定。
//
// 分かるのは、タグ名・クラス・id と、その子孫の組み合わせだけ。背景画像の詳細度は比べず、後に書かれたものを使う。
// ":hover" などの状態の付いた規則は、いつ働くか分からないので使わない。
type stylesheet struct {
	backgrounds, displays cssRules
}

// collectBackgrounds は、背景画像のある要素と、その URL（書かれたまま）を返す。描き直しのたびに調べずに済むよう、
// 描画の前に1回だけ調べる。処理量は描画とは別に数え、規則の多いページでもリンクが無効にならないようにする。
//
// "display: none" で隠れているものは除く。画面の幅ごとに切り抜きを変えた同じ写真を並べ、1枚だけを見せるページがあるため。
func collectBackgrounds(doc *html.Node, external Stylesheets) map[*html.Node][]string {
	s, sheets := collectStyles(doc, external)
	vis := visibility{sheets: sheets, work: maxCSSWork, hidden: map[*html.Node]bool{}}
	found := map[*html.Node][]string{}
	for n, urls := range s.allBackgrounds(doc) {
		if !vis.isHidden(n) {
			found[n] = urls
		}
	}
	return found
}

// allBackgrounds は、隠れているものも含めて、背景画像のある要素とその URL を文書に出てくる順に返す。
func (s *stylesheet) allBackgrounds(doc *html.Node) iter.Seq2[*html.Node, []string] {
	return func(yield func(*html.Node, []string) bool) {
		work := cssWork(maxCSSWork)
		for n := range doc.Descendants() {
			if n.Type == html.ElementNode && n.Namespace == "" {
				if urls := s.backgroundsOf(n, &work); len(urls) > 0 && !yield(n, urls) {
					return
				}
			}
		}
	}
}

// collectStyles は、文書の <style> から背景画像の指定を集める。sheets は display の指定で、external のものと合わせて
// 文書に出てくる順に並べる。
func collectStyles(doc *html.Node, external Stylesheets) (s *stylesheet, sheets []*cssRules) {
	s = &stylesheet{backgrounds: cssRules{limit: maxCSSRules}}
	size, displays := 0, 0
	walkStyles(doc, func(n *html.Node) {
		if n.DataAtom == atom.Link {
			if href, ok := stylesheetHref(n); ok && external[href] != nil {
				// <link> の前後の <style> を分けて、後に書かれたほうを強くする
				displays += s.displays.count
				s.displays.sort()
				if own := s.displays; own.count > 0 {
					sheets = append(sheets, &own)
				}
				s.displays = cssRules{}
				sheets = append(sheets, external[href])
			}
			return
		}
		s.displays.limit = maxCSSRules - displays
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if size += len(c.Data); size <= maxCSSBytes {
				s.parse(c.Data, 0)
			}
		}
	})
	s.displays.sort()
	return s, append(sheets, &s.displays)
}

// walkStyles は、ページに働く <style> と <link> を、文書に出てくる順に visit に渡す。
func walkStyles(doc *html.Node, visit func(*html.Node)) {
	var walk func(n *html.Node, depth int)
	walk = func(n *html.Node, depth int) {
		if n.DataAtom == atom.Template || depth > maxDepth { // <template> の中の指定は、ページには働かない
			return
		}
		if (n.DataAtom == atom.Style || n.DataAtom == atom.Link) && n.Namespace == "" {
			if media, _ := attr(n, "media"); len(media) <= maxMediaQuery && matchMedia(media) {
				visit(n)
			}
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode {
				walk(c, depth+1)
			}
		}
	}
	walk(doc, 0)
}

// parse は css の規則を加える。depth は "@media" などの入れ子の深さ。
func (s *stylesheet) parse(css string, depth int) {
	for i := 0; i < len(css) && !(s.backgrounds.full() && s.displays.full()); {
		start := i
		i = cssEnd(css, i, "{;}")
		if i >= len(css) {
			return
		}
		selector, opened := css[start:i], css[i] == '{'
		if i++; !opened {
			continue
		}
		start = i
		i = min(cssEnd(css, i, "}")+1, len(css))
		inner := strings.TrimSuffix(css[start:i], "}")
		if selector = trimCSS(selector); strings.HasPrefix(selector, "@") {
			if depth < maxCSSNest && activeAtRule(selector) {
				s.parse(inner, depth+1)
			}
			continue
		}
		if urls, ok := cssBackground(inner); ok && !s.backgrounds.full() {
			s.backgrounds.add(stripCSSComments(selector), cssRule{urls: urls}, false)
		}
		if none, important, ok := cssDisplay(inner); ok && !s.displays.full() {
			// 元の CSS は大きいので、その一部を指す文字列で全体をメモリに残さない
			selector = strings.Clone(stripCSSComments(selector))
			s.displays.add(selector, cssRule{none: none, weight: cssWeight(important, nil)}, true)
		}
	}
}

// activeAtRule は、中の規則をそのまま使う "@media (…)" と "@layer" なら true を返す。
func activeAtRule(s string) bool {
	n := 1
	for n < len(s) && isCSSNameByte(s[n]) {
		n++
	}
	switch strings.ToLower(s[:n]) {
	case "@media":
		return len(s) <= maxMediaQuery && matchMedia(stripCSSComments(s[n:]))
	case "@layer":
		return true
	}
	return false
}

// cssWeight は、"!important" と、path の id・クラス・タグ名の数を、この順に比べられる1つの数にする。
func cssWeight(important bool, path []cssCompound) int {
	weight := 0
	if important {
		weight = importantWeight
	}
	for _, c := range path {
		if c.id != "" {
			weight += 1 << 20
		}
		weight += min(len(c.classes), 100) << 10
		if c.tag != "" {
			weight++
		}
	}
	return weight
}

// importantWeight は、"!important" のない、どの規則よりも強い。
const importantWeight = 1 << 28

// add は "," で並べた selectors のそれぞれに、rule の指定を加える。weigh なら詳細度を rule.weight に足す。
func (rs *cssRules) add(selectors string, rule cssRule, weigh bool) {
	for i := 0; i < len(selectors) && !rs.full(); i++ {
		start := i
		i = cssEnd(selectors, i, ",")
		path, ok := parseSelector(trimCSS(selectors[start:i]))
		if !ok {
			continue
		}
		last := path[len(path)-1]
		key := last.tag
		if last.id != "" {
			key = "#" + last.id
		} else if len(last.classes) > 0 {
			// ".icon.home" ".icon.mail" が並ぶとき、どれも ".icon" で引くと、すべてのアイコンで全部の規則を調べてしまう
			key = "." + last.classes[len(last.classes)-1]
			for _, name := range last.classes {
				if len(rs.byKey["."+name]) < len(rs.byKey[key]) {
					key = "." + name
				}
			}
		}
		if rs.byKey == nil {
			rs.byKey = map[string][]*cssRule{}
		}
		rs.count++
		added := rule
		added.order, added.path = rs.count, path
		if weigh {
			added.weight += cssWeight(false, path)
		}
		rs.byKey[key] = append(rs.byKey[key], &added)
	}
}

// parseSelector は "main .hero" のようなセレクターを読む。分からない書き方を含めば false を返す。
func parseSelector(s string) ([]cssCompound, bool) {
	var path []cssCompound
	for part := range strings.FieldsSeq(s) {
		if len(path) == maxSelectorParts {
			return nil, false
		}
		var c cssCompound
		for part != "" {
			kind := part[0]
			if kind == '.' || kind == '#' {
				part = part[1:]
			}
			n := 0
			for n < len(part) && isCSSNameByte(part[n]) {
				n++
			}
			name := part[:n]
			if part = part[n:]; n == 0 {
				return nil, false // ">" "*" "[" ":" や、"\:" のようなエスケープ
			}
			switch kind {
			case '.':
				c.classes = append(c.classes, name)
			case '#':
				if c.id != "" {
					return nil, false
				}
				c.id = name
			default:
				c.tag = strings.ToLower(name)
			}
		}
		path = append(path, c)
	}
	return path, len(path) > 0
}

func isCSSNameByte(b byte) bool {
	return b == '-' || b == '_' || b >= utf8.RuneSelf || '0' <= b && b <= '9' || 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z'
}

// cssBackground は宣言の並び decls から、背景画像の URL を読む。背景の指定がなければ false を返す。
func cssBackground(decls string) (urls []string, ok bool) {
	cssDeclarations(decls, "background", func(name, value string) {
		if name == "background" || name == "background-image" {
			urls, ok = cssLayers(value), true
		}
	})
	return urls, ok
}

// cssDisplay は decls の display が none かどうかを返す。指定がなければ ok は false。
func cssDisplay(decls string) (none, important, ok bool) {
	cssDeclarations(decls, "display", func(name, value string) {
		if name != "display" || len(value) > 1000 { // 正しい値は短い
			return
		}
		value = strings.ToLower(strings.TrimSpace(stripCSSComments(value)))
		value, flag, bang := strings.Cut(value, "!")
		strong := strings.TrimSpace(flag) == "important"
		if value = strings.TrimSpace(value); value == "" || bang != strong || important && !strong { // "!foo" の宣言は無効
			return
		}
		none, important, ok = value == "none", strong, true
	})
	return none, important, ok
}

// cssDeclarations は decls の宣言を順に visit に渡す。word がどこにもなければ、調べずに済ませる。
func cssDeclarations(decls, word string, visit func(name, value string)) {
	if !strings.Contains(strings.ToLower(decls), word) {
		return
	}
	for i := 0; i < len(decls); i++ {
		start := i
		if i = cssEnd(decls, i, ";{"); i < len(decls) && decls[i] == '{' { // "&:hover {…}" のような入れ子の規則
			i = cssEnd(decls, i+1, "}")
			continue
		}
		name, value, found := strings.Cut(trimCSS(decls[start:i]), ":")
		if !found {
			continue
		}
		name, _, _ = strings.Cut(name, "/*")
		visit(strings.ToLower(strings.TrimSpace(name)), value)
	}
}

// cssLayers は、"," で重ねた背景のそれぞれから、最初の url(…) を取り出す。image-set(…) は、解像度の違う
// 同じ画像を並べたものなので、1つだけでよい。
func cssLayers(value string) []string {
	var urls []string
	for i := 0; i < len(value) && len(urls) < maxCSSLayers; i++ {
		start := i
		i = cssEnd(value, i, ",")
		if u := cssURL(value[start:i]); u != "" && u[0] != '#' { // "#…" は SVG の部品
			urls = append(urls, u)
		}
	}
	return urls
}

// cssURL は s の最初の url(…) の中身を返す。image-set("a.webp" 1x) のように、文字列で書いたものも読む。なければ空文字。
func cssURL(s string) string {
	const imageSet = "image-set("
	set := false
	for i := 0; i < len(s); {
		if len(s)-i >= len(imageSet) && strings.EqualFold(s[i:i+len(imageSet)], imageSet) {
			set = true
			i += len(imageSet)
			continue
		}
		if set && (s[i] == '"' || s[i] == '\'') {
			return cssString(s[i:])
		}
		if isURLFunc(s, i) {
			inner := strings.TrimLeft(s[i+4:cssURLEnd(s, i)], cssSpaces)
			if inner != "" && (inner[0] == '"' || inner[0] == '\'') {
				return cssString(inner)
			}
			return cssUnescape(strings.TrimRight(strings.TrimSuffix(inner, ")"), cssSpaces))
		}
		i = cssNext(s, i)
	}
	return ""
}

// cssString は、引用符で始まる s の、最初の文字列の中身を返す。
func cssString(s string) string {
	return strings.TrimSpace(cssUnescape(strings.TrimSuffix(s[1:cssStringEnd(s, 0)], s[:1])))
}

const cssSpaces = " \t\r\n\f"

// isURLFunc は s[i:] が "url(" で始まるなら true を返す。"my-url(" は別の関数。
func isURLFunc(s string, i int) bool {
	return len(s)-i >= 4 && strings.EqualFold(s[i:i+4], "url(") && (i == 0 || !isCSSNameByte(s[i-1]))
}

// cssURLEnd は、s[i:] の url(…) の次の位置を返す。引用符のない URL は、";" や "/*" を含むことがある。
func cssURLEnd(s string, i int) int {
	i += 4
	for i < len(s) && strings.IndexByte(cssSpaces, s[i]) >= 0 {
		i++
	}
	if i < len(s) && (s[i] == '"' || s[i] == '\'') {
		i = cssStringEnd(s, i)
	}
	for ; i < len(s); i++ {
		if s[i] == '\\' {
			i++
		} else if s[i] == ')' {
			return i + 1
		}
	}
	return len(s)
}

// cssStringEnd は、s[i] の引用符で始まる文字列の次の位置を返す。閉じ忘れた文字列は、行の終わりまで。
func cssStringEnd(s string, i int) int {
	quote := s[i]
	for i++; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case quote:
			return i + 1
		case '\n':
			return i
		}
	}
	return len(s)
}

// cssNext は、s[i] から始まる文字・コメント・文字列・url(…) の、次の位置を返す。
func cssNext(s string, i int) int {
	switch c := s[i]; {
	case c == '\\':
		return min(i+2, len(s))
	case c == '"' || c == '\'':
		return cssStringEnd(s, i)
	case c == '/' && strings.HasPrefix(s[i:], "/*"):
		if end := strings.Index(s[i+2:], "*/"); end >= 0 {
			return i + 2 + end + 2
		}
		return len(s)
	case (c == 'u' || c == 'U') && isURLFunc(s, i):
		return cssURLEnd(s, i)
	}
	return i + 1
}

// cssEnd は s[i:] の中で、括弧の外にある stops のどれかの位置を返す。なければ len(s)。
func cssEnd(s string, i int, stops string) int {
	depth := 0
	for i < len(s) {
		if depth == 0 && strings.IndexByte(stops, s[i]) >= 0 {
			return i
		}
		next := cssNext(s, i)
		if next == i+1 {
			switch s[i] {
			case '(', '[', '{':
				depth++
			case ')', ']', '}':
				depth = max(depth-1, 0)
			}
		}
		i = next
	}
	return len(s)
}

// trimCSS は、前後の空白・コメント・"<!--" を除く。
func trimCSS(s string) string {
	for {
		s = strings.TrimSpace(s)
		switch {
		case strings.HasPrefix(s, "/*"):
			s = s[cssNext(s, 0):]
		case strings.HasPrefix(s, "<!--"), strings.HasPrefix(s, "-->"):
			s = s[strings.IndexByte(s, '-')+2:]
			s = strings.TrimPrefix(s, ">")
		default:
			return s
		}
	}
}

func stripCSSComments(s string) string {
	if !strings.Contains(s, "/*") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		next := cssNext(s, i)
		if !strings.HasPrefix(s[i:], "/*") {
			b.WriteString(s[i:next])
		}
		i = next
	}
	return b.String()
}

// cssUnescape は "\26 " や "\(" のようなエスケープを戻す。
func cssUnescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			continue
		}
		if i++; i == len(s) {
			break
		}
		n := 0
		for n < 6 && i+n < len(s) && strings.IndexByte("0123456789abcdefABCDEF", s[i+n]) >= 0 {
			n++
		}
		switch {
		case n > 0:
			code, _ := strconv.ParseUint(s[i:i+n], 16, 32)
			b.WriteRune(rune(code)) // 範囲外なら U+FFFD になる
			if i += n - 1; i+1 < len(s) && strings.IndexByte(cssSpaces, s[i+1]) >= 0 {
				i++
			}
		case s[i] != '\n': // 行末の "\" は、行をつなぐ
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// ---- 要素との対応 ----

// cssWork は、規則と要素を突き合わせる残りの処理量。
type cssWork int

// spend は処理量 n を使う。足りなければ false を返す。
func (w *cssWork) spend(n int) bool {
	*w -= cssWork(n)
	return *w >= 0
}

// backgroundsOf は n の背景画像の URL を、書かれたまま返す。
func (s *stylesheet) backgroundsOf(n *html.Node, work *cssWork) []string {
	if style, _ := attr(n, "style"); len(style) <= maxInlineStyle {
		if urls, ok := cssBackground(style); ok {
			return urls
		}
	}
	if rule := work.find(&s.backgrounds, n); rule != nil {
		return rule.urls
	}
	return nil
}

// find は rs のうち、n に当てはまる一番強い規則を返す。なければ nil。
func (w *cssWork) find(rs *cssRules, n *html.Node) *cssRule {
	if rs.count == 0 || !w.spend(len(n.Attr)) {
		return nil
	}
	var best *cssRule
	look := func(key string) {
		for _, rule := range slices.Backward(rs.byKey[key]) { // 後のものほど強い
			if best != nil && rule.before(best) || !w.spend(1) {
				return
			}
			if w.matches(n, rule.path) {
				best = rule
				return
			}
		}
	}
	look(n.Data)
	if id, _ := attr(n, "id"); id != "" && w.spend(len(id)) {
		look("#" + id)
	}
	if class, _ := attr(n, "class"); class != "" && w.spend(len(class)) {
		for name := range strings.FieldsSeq(class) {
			look("." + name)
		}
	}
	if *w < 0 { // 調べ終えていなければ、"background: none" などを見落としているかもしれない
		return nil
	}
	return best
}

// matches は n が path に合うなら true を返す。祖先は、近いものから順に当てはめる。
func (w *cssWork) matches(n *html.Node, path []cssCompound) bool {
	last := len(path) - 1
	if !w.matchesOne(n, path[last]) {
		return false
	}
	for last--; last >= 0; last-- {
		for n = n.Parent; n != nil && !w.matchesOne(n, path[last]); n = n.Parent {
		}
		if n == nil {
			return false
		}
	}
	return true
}

func (w *cssWork) matchesOne(n *html.Node, c cssCompound) bool {
	if n.Type != html.ElementNode || !w.spend(1+len(n.Attr)) || c.tag != "" && c.tag != n.Data {
		return false
	}
	if c.id != "" {
		if id, _ := attr(n, "id"); id != c.id {
			return false
		}
	}
	if len(c.classes) == 0 {
		return true
	}
	class, _ := attr(n, "class")
	for _, want := range c.classes {
		if !w.spend(len(class)) || !hasClass(class, want) {
			return false
		}
	}
	return true
}

func hasClass(class, want string) bool {
	for name := range strings.FieldsSeq(class) {
		if name == want {
			return true
		}
	}
	return false
}

// newBackgrounds は、n の背景画像のうち、まだ出していないものの取得先を返す。箇条書きの印のように、同じ飾りが
// 何度も使われることが多いので、同じ画像は1ページに1回だけ出す。
func (rd *renderer) newBackgrounds(n *html.Node, resolve func(string) (string, bool)) []string {
	var targets []string
	for _, src := range rd.backgrounds[n] {
		if len(src) > maxURLBytes || rd.seenBackgrounds[src] || len(rd.seenBackgrounds) >= maxBackgroundTry || rd.backgroundCount >= maxBackgrounds {
			continue
		}
		if len(src) >= 5 && strings.EqualFold(src[:5], "data:") { // 小さな飾りに多い。調べる数に入れない
			continue
		}
		if rd.seenBackgrounds == nil {
			rd.seenBackgrounds = map[string]bool{}
		}
		rd.seenBackgrounds[src] = true
		used := rd.resolveBytes
		if target, ok := resolve(src); ok {
			targets = append(targets, target)
			rd.backgroundCount++
		}
		rd.resolveBytes = used // 数を限っているので、リンクを解決する分を減らさない
	}
	return targets
}

// background は n の背景画像を、<img> と同じように表示する。取得できないものは、飾りとみなして出さない。
func (rd *renderer) background(n *html.Node) {
	if rd.pre > 0 { // 桁をそろえた文字を崩さない
		return
	}
	targets := rd.newBackgrounds(n, func(src string) (string, bool) {
		known := len(rd.imageURLs)
		target, ok := rd.recordImage(src, MaxPageImages)
		return target, ok && len(rd.imageURLs) > known // <img> で出したものは、もう出さない
	})
	if len(targets) == 0 {
		return
	}
	label := backgroundLabel(n)
	if !rd.chargeWork(len(label)) {
		return
	}
	for _, target := range targets {
		text := i18n.T("[背景画像]")
		if label != "" {
			text = i18n.T("[背景画像: %s]", label)
		}
		rd.placeImage(target, label, text)
		rd.addText(" ")
	}
}

// backgroundLabel は、role="img" の要素などに付いている説明を返す。
func backgroundLabel(n *html.Node) string {
	label, _ := attr(n, "aria-label")
	return strings.Join(strings.Fields(label), " ")
}

// tableParts は、表 n と、その行と行のまとまりのうち、背景画像のあるものを返す。
func (rd *renderer) tableParts(n *html.Node) []*html.Node {
	if len(rd.backgrounds) == 0 {
		return nil
	}
	var parts []*html.Node
	add := func(n *html.Node) {
		if len(rd.backgrounds[n]) > 0 {
			parts = append(parts, n)
		}
	}
	add(n)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.DataAtom {
		case atom.Tr:
			add(c)
		case atom.Thead, atom.Tbody, atom.Tfoot:
			add(c)
			for tr := c.FirstChild; tr != nil; tr = tr.NextSibling {
				if tr.DataAtom == atom.Tr {
					add(tr)
				}
			}
		}
	}
	return parts
}

// tableBackgrounds は、表と行の背景画像を、列が崩れないよう表の前に出す。
func (rd *renderer) tableBackgrounds(n *html.Node) {
	parts := rd.tableParts(n)
	if len(parts) > 0 && rd.inline == 0 {
		rd.flush()
	}
	for _, part := range parts {
		rd.background(part)
	}
}

// background は n の背景画像を、画像の記法で書く。
func (w *mdWriter) background(n *html.Node) {
	targets := w.rd.newBackgrounds(n, func(src string) (string, bool) {
		target, ok := w.target(src)
		if !ok || w.images[target] {
			return "", false
		}
		w.images[target] = true
		return target, true
	})
	for _, target := range targets {
		text, _, _ := w.capture(func() { w.addText(backgroundLabel(n)) })
		w.put("![" + text + "](" + target + ")")
		w.space = true
	}
}
