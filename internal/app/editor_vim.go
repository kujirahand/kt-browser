package app

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

type vimMode int

const (
	vimNormal vimMode = iota
	vimInsert
	vimCommand // ":" か "/" の後の入力中
)

// maxVimCommand は、":" と "/" の後に入力できる文字数。
const maxVimCommand = 100

// vimState は、設定ファイルで editor = "vim" を選んだときの編集画面の状態。
type vimState struct {
	on      bool
	mode    vimMode
	prompt  rune   // vimCommand の入力の種類。':' か '/'
	command []rune // prompt の後に入力した文字

	// 入力途中の命令。"2d3w" なら opCount = 2, op = 'd', count = 3
	count, opCount int
	op, prefix     rune // prefix は g・Z・r のように、次のキーと組で意味を持つもの
}

func (v *vimState) resetKeys() { v.count, v.opCount, v.op, v.prefix = 0, 0, 0, 0 }

// loadEditor は設定ファイルの [ui] editor を読み込む。読めなければ既定の nano 風のままにする。
func (a *App) loadEditor() {
	src, err := a.bookmarks.read(a.bookmarks.path)
	if err != nil {
		return
	}
	if name, err := core.ParseEditor(src); err == nil {
		a.vimEditor = name == "vim"
	}
}

// toggleVim は、書きかけの文章を保ったまま、nano 風と Vim 風の操作を切り替える。次に開く textarea にも引き継ぐ。
func (a *App) toggleVim() {
	e := &a.editor
	a.vimEditor = !a.vimEditor
	e.vim = vimState{on: a.vimEditor}
	e.typing, e.cutting, e.goal = false, false, -1
	e.group++
	a.clampVimCursor()
	a.revealCursor()
}

// handleVimKey は Vim 風の編集画面のキーを処理する。挿入モードで、nano 風と同じ働きのキーなら false を返す。
func (a *App) handleVimKey(ev *tcell.EventKey) bool {
	v := &a.editor.vim
	if ev.Key() == tcell.KeyCtrlS {
		return false
	}
	if ev.Key() == tcell.KeyRune && ev.Modifiers() == tcell.ModAlt {
		// Esc のすぐ後に続けて打った文字は、端末では Alt を押しながら打ったものと区別できない。
		// nano 風の Alt+U よりも、Esc の後に急いで打った u を優先する
		a.vimEscape()
		ev = tcell.NewEventKey(tcell.KeyRune, ev.Rune(), tcell.ModNone)
	}
	switch {
	case ev.Key() == tcell.KeyEscape:
		a.vimEscape()
	case v.mode == vimInsert:
		return false
	case v.mode == vimCommand:
		a.vimCommandKey(ev)
	case ev.Key() == tcell.KeyCtrlX:
		v.resetKeys()
		return false
	default:
		a.vimNormalKey(ev)
	}
	// 命令によって編集画面を閉じたときは、もう編集中の文章がない
	if a.mode == modeEditor {
		a.clampVimCursor()
		a.revealCursor()
	}
	return true
}

func (a *App) vimEscape() {
	e := &a.editor
	if e.vim.mode == vimInsert && a.cursor > lineStart(a.input, a.cursor) {
		a.cursor = prevChar(a.input, a.cursor)
	}
	e.vim.mode, e.vim.command = vimNormal, nil
	e.vim.resetKeys()
	e.typing, e.cutting, e.goal = false, false, -1
	e.group++
}

// clampVimCursor は、ノーマルモードのカーソルを行末の文字の上までに収める。
func (a *App) clampVimCursor() {
	if v := a.editor.vim; v.on && v.mode == vimNormal && a.cursor == lineEnd(a.input, a.cursor) && a.cursor > lineStart(a.input, a.cursor) {
		a.cursor = prevChar(a.input, a.cursor)
	}
}

// ---- ":" の命令と "/" の検索 ----

func (a *App) vimCommandKey(ev *tcell.EventKey) {
	v := &a.editor.vim
	switch ev.Key() {
	case tcell.KeyEnter:
		prompt, text := v.prompt, string(v.command)
		a.vimEscape()
		if prompt == ':' {
			a.runVimCommand(strings.TrimSpace(text))
			return
		}
		if text != "" { // 何も入力しなければ、前の語句で探す
			a.editor.search = []rune(text)
		}
		a.searchVim(1)
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if len(v.command) == 0 {
			a.vimEscape()
			return
		}
		v.command = v.command[:len(v.command)-1]
	case tcell.KeyRune:
		a.addVimCommand([]rune{ev.Rune()})
	}
}

// addVimCommand は ":" か "/" の後に text を加える。上限を超えるときは、途中で切れた語句で探さないよう、まったく加えない。
func (a *App) addVimCommand(text []rune) {
	v := &a.editor.vim
	if len(v.command)+len(text) > maxVimCommand {
		a.setError(i18n.T("入力は %d 文字までです", maxVimCommand))
		return
	}
	v.command = append(v.command, text...)
}

// searchVim は、前に入力した語句の n 個先（負なら前）の候補へ移動する。端まで探したら、反対の端から続ける。
func (a *App) searchVim(n int) {
	matches := findRunes(a.input, a.editor.search)
	if len(matches) == 0 {
		a.setError(i18n.T("見つかりません"))
		return
	}
	a.cursor = matches[nextMatch(matches, a.cursor, n)]
}

// nextMatch は、昇順の位置 matches のうち、cursor の n 個先（負なら前）の候補の番号を返す。端の次は反対の端に続く。
func nextMatch(matches []int, cursor, n int) int {
	// カーソルより後ろにある最初の候補の番号。n が負なら、カーソルより前にある最後の候補から数える
	next, found := slices.BinarySearch(matches, cursor)
	if n > 0 {
		if found {
			next++
		}
		next += n - 1
	} else {
		next += n
	}
	next %= len(matches)
	if next < 0 {
		next += len(matches)
	}
	return next
}

// findRunes は text の中で query が始まる位置をすべて返す。ページ内検索と同じく、大文字と小文字は区別しない。
func findRunes(text, query []rune) []int {
	if len(query) == 0 {
		return nil
	}
	q := make([]rune, len(query))
	for i, r := range query {
		q[i] = unicode.ToLower(r)
	}
	var found []int
	for i := 0; i+len(q) <= len(text); i++ { // 語句は maxVimCommand 文字までなので、単純に比べても遅くならない
		k := 0
		for k < len(q) && unicode.ToLower(text[i+k]) == q[k] {
			k++
		}
		if k == len(q) {
			found = append(found, i)
		}
	}
	return found
}

func (a *App) runVimCommand(text string) {
	if text == "$" {
		a.cursor = firstNonBlank(a.input, len(a.input))
		return
	}
	if text != "" && strings.Trim(text, "0123456789") == "" {
		n, err := strconv.Atoi(text)
		if err != nil { // 桁が多すぎる。最後の行より大きな番号と同じに扱う
			n = len(a.input) + 1
		}
		a.cursor = firstNonBlank(a.input, linesDown(a.input, 0, n-1))
		return
	}
	switch text {
	case "":
	case "w", "w!":
		a.saveEditor()
	case "wq", "wq!", "x", "x!":
		a.commitEditor()
	case "q":
		a.closeEditor(askLeave)
	case "q!":
		a.discardEditor()
	default:
		a.setError(i18n.T("%s には対応していません", ":"+text))
	}
}

// ---- ノーマルモード ----

// vimKeys は、文字でないキーを同じ働きの命令に置き換える。
var vimKeys = map[tcell.Key]rune{
	tcell.KeyLeft: 'h', tcell.KeyBackspace: 'h', tcell.KeyBackspace2: 'h', tcell.KeyRight: 'l',
	tcell.KeyUp: 'k', tcell.KeyDown: 'j', tcell.KeyEnter: 'j',
	tcell.KeyHome: '0', tcell.KeyEnd: '$', tcell.KeyDelete: 'x',
}

// vimAliases は、演算子と移動の組み合わせで表せる命令。
var vimAliases = map[rune][2]rune{
	'x': {'d', 'l'}, 'X': {'d', 'h'}, 'D': {'d', '$'}, 'C': {'c', '$'}, 's': {'c', 'l'}, 'S': {'c', 'c'}, 'Y': {'y', 'y'},
}

func (a *App) vimNormalKey(ev *tcell.EventKey) {
	e := &a.editor
	v := &e.vim
	e.typing, e.cutting = false, false
	r := ev.Rune()
	if v.prefix == 'r' && ev.Key() == tcell.KeyEnter {
		r = '\n'
	} else if ev.Key() != tcell.KeyRune {
		half := max(a.editorHeight()/2, 1)
		pages := map[tcell.Key]int{
			tcell.KeyPgUp: -a.editorHeight(), tcell.KeyCtrlB: -a.editorHeight(), tcell.KeyCtrlU: -half,
			tcell.KeyPgDn: a.editorHeight(), tcell.KeyCtrlF: a.editorHeight(), tcell.KeyCtrlD: half,
		}
		if n, ok := pages[ev.Key()]; ok {
			v.resetKeys()
			a.moveRows(n, -1)
			e.goal = -1
			return
		}
		if ev.Key() == tcell.KeyCtrlR {
			for range min(max(v.count, 1), len(e.redo)) {
				a.redoEditor()
			}
			v.resetKeys()
			return
		}
		var ok bool
		if r, ok = vimKeys[ev.Key()]; !ok {
			v.resetKeys()
			return
		}
	}

	prefix := v.prefix
	v.prefix = 0
	switch {
	case prefix != 0:
	case r >= '1' && r <= '9', r == '0' && v.count > 0:
		v.count = min(v.count*10+int(r-'0'), maxFieldRunes)
		return
	case r == 'g', (r == 'Z' || r == 'r') && v.op == 0:
		v.prefix = r
		return
	case v.op == 0 && strings.ContainsRune("dcy", r):
		v.op, v.opCount, v.count = r, v.count, 0
		return
	}
	counted := v.count > 0 || v.opCount > 0
	n := min(max(v.count, 1)*max(v.opCount, 1), maxFieldRunes)
	op := v.op
	v.resetKeys()
	e.group++
	a.runVimKey(op, prefix, r, n, counted)
}

// runVimKey は、入力の終わった命令を n 回分実行する。
func (a *App) runVimKey(op, prefix, r rune, n int, counted bool) {
	e := &a.editor
	goal := e.goal
	e.goal = -1
	switch prefix {
	case 'Z':
		switch r {
		case 'Z':
			a.commitEditor()
		case 'Q':
			a.discardEditor()
		}
		return
	case 'r':
		a.vimReplace(r, n)
		return
	case 'g':
		switch {
		case r == 'j' && op == 0:
			a.moveRows(n, -1)
			e.goal = -1
			return
		case r == 'k' && op == 0:
			a.moveRows(-n, -1)
			e.goal = -1
			return
		case r != 'g':
			return
		}
		if !counted {
			n = 1
		}
		r, counted = 'G', true
	}
	if alias, ok := vimAliases[r]; ok && op == 0 {
		op, r = alias[0], alias[1]
	}
	if op != 0 && r == op { // dd など
		a.vimLines(op, a.cursor, linesDown(a.input, a.cursor, n-1))
		return
	}
	if op == 'c' && r == 'w' { // cw は、単語の後ろの空白を残す
		a.vimRange(op, a.cursor, changeWordEnd(a.input, a.cursor, n))
		return
	}
	if target, kind, ok := a.vimMotion(r, n, counted, goal); kind != motionNone {
		switch {
		case !ok:
		case op == 0:
			a.cursor = target
		case kind == motionLines:
			a.vimLines(op, min(a.cursor, target), max(a.cursor, target))
			if op == 'y' {
				a.cursor = min(a.cursor, target)
			}
		default:
			if kind == motionInclusive {
				target = nextChar(a.input, target)
			}
			if r == 'w' {
				target = trimWordTarget(a.input, a.cursor, target)
			}
			a.vimRange(op, min(a.cursor, target), max(a.cursor, target))
		}
		return
	}
	if op == 0 {
		a.vimSimple(r, n)
	}
}

// vimSimple は、移動でも演算子でもない命令を実行する。
func (a *App) vimSimple(r rune, n int) {
	v := &a.editor.vim
	start, end := lineStart(a.input, a.cursor), lineEnd(a.input, a.cursor)
	switch r {
	case 'i':
		v.mode = vimInsert
	case 'a':
		if a.cursor < end {
			a.cursor = nextChar(a.input, a.cursor)
		}
		v.mode = vimInsert
	case 'I':
		a.cursor, v.mode = firstNonBlank(a.input, a.cursor), vimInsert
	case 'A':
		a.cursor, v.mode = end, vimInsert
	case 'o':
		a.cursor = end
		if a.insertEditor([]rune{'\n'}) {
			v.mode = vimInsert
		}
	case 'O':
		a.cursor = start
		if a.insertEditor([]rune{'\n'}) {
			a.cursor, v.mode = start, vimInsert
		}
	case 'p', 'P':
		a.vimPut(r == 'P', n)
	case 'J':
		a.joinLines(max(n, 2))
	case 'u':
		for range min(n, len(a.editor.undo)) {
			a.undoEditor()
		}
	case 'n':
		a.searchVim(n)
	case 'N':
		a.searchVim(-n)
	case ':', '/':
		v.mode, v.prompt, v.command = vimCommand, r, nil
	default:
		a.setError(i18n.T("%s には対応していません", string(r)))
	}
}

// vimReplace はカーソルから n 文字を、それぞれ r に置き換える。Vim と同じく、行の残りが足りなければ何もせず、
// 改行に置き換えるときは n 文字を1つの改行にする。
func (a *App) vimReplace(r rune, n int) {
	start, line := a.cursor, lineEnd(a.input, a.cursor)
	end := start
	for range n {
		if end >= line {
			return
		}
		end = nextChar(a.input, end)
	}
	if r == '\n' {
		a.replaceEditor(start, end, []rune{r})
		return
	}
	a.replaceEditor(start, end, slices.Repeat([]rune{r}, n))
	a.cursor = start + n - 1
}

// vimRange は [start, end) に演算子 op を実行する。
func (a *App) vimRange(op rune, start, end int) {
	e := &a.editor
	if start < end {
		e.cut, e.cutLines = slices.Clone(a.input[start:end]), false
	}
	a.cursor = start
	if op != 'y' {
		a.replaceEditor(start, end, nil)
	}
	if op == 'c' {
		e.vim.mode = vimInsert
	}
}

// vimLines は、位置 first の行から last の行までに演算子 op を実行する。
func (a *App) vimLines(op rune, first, last int) {
	e := &a.editor
	start, end := lineStart(a.input, first), lineEnd(a.input, last)
	e.cut, e.cutLines = append(slices.Clone(a.input[start:end]), '\n'), true
	switch op {
	case 'c':
		a.replaceEditor(start, end, nil)
		a.cursor, e.vim.mode = start, vimInsert
	case 'd':
		if end < len(a.input) {
			end++
		} else if start > 0 {
			start-- // 最後の行を消すときは、前の行の改行を消す
		}
		a.replaceEditor(start, end, nil)
		a.cursor = firstNonBlank(a.input, a.cursor)
	}
}

// vimPut は、切り取ったかコピーした文字を n 回入れる。行単位のものは、カーソルのある行の下（before なら上）に入れる。
func (a *App) vimPut(before bool, n int) {
	e := &a.editor
	if len(e.cut) == 0 {
		return
	}
	if len(e.cut)*n > maxFieldRunes { // 大きな回数を指定されても、先に長い文章を作らない
		a.setError(i18n.T("入力は %d 文字までです", maxFieldRunes))
		return
	}
	old, end := a.cursor, lineEnd(a.input, a.cursor)
	if !e.cutLines {
		if !before && a.cursor < end {
			a.cursor = nextChar(a.input, a.cursor)
		}
		if a.insertEditor(slices.Repeat(e.cut, n)) {
			a.cursor = prevChar(a.input, a.cursor)
		} else {
			a.cursor = old
		}
		return
	}
	line := e.cut
	if line[len(line)-1] != '\n' { // 挿入モードの Ctrl+K で、改行のない最後の行を切り取った
		line = append(slices.Clone(line), '\n')
	}
	text := slices.Repeat(line, n)
	pos := end + 1
	first := pos
	switch {
	case before:
		pos = lineStart(a.input, a.cursor)
		first = pos
	case end == len(a.input): // 最後の行には改行がないので、前に補う
		pos = end
		text = append([]rune{'\n'}, text[:len(text)-1]...)
	}
	a.cursor = pos
	if a.insertEditor(text) {
		a.cursor = firstNonBlank(a.input, first)
	} else {
		a.cursor = old
	}
}

// joinLines は n 行を、行頭の空白を除いて、空白1つでつなぐ。
func (a *App) joinLines(n int) {
	start := lineEnd(a.input, a.cursor)
	var out []rune
	end, at := start, -1
	for range n - 1 {
		if end >= len(a.input) {
			break
		}
		from := firstNonBlank(a.input, end+1)
		to := lineEnd(a.input, from)
		at = start + len(out)
		last := '\n'
		if len(out) > 0 {
			last = out[len(out)-1]
		} else if start > 0 {
			last = a.input[start-1]
		}
		if from < to && !unicode.IsSpace(last) {
			out = append(out, ' ')
		}
		out = append(out, a.input[from:to]...)
		end = to
	}
	if at >= 0 {
		a.replaceEditor(start, end, out)
		a.cursor = at
	}
}

// ---- 移動 ----

type motionKind int

const (
	motionNone      motionKind = iota // 移動の命令ではない
	motionExclusive                   // 移動先の文字は、演算子の範囲に含まない
	motionInclusive                   // 移動先の文字も含む
	motionLines                       // 行単位
)

// vimMotion は移動の命令 r の移動先を返す。動けないときは ok が false。goal は目指す桁（-1 なら今の桁）。
func (a *App) vimMotion(r rune, n int, counted bool, goal int) (target int, kind motionKind, ok bool) {
	text, pos := a.input, a.cursor
	start, end := lineStart(text, pos), lineEnd(text, pos)
	switch r {
	case 'h':
		for ; n > 0 && pos > start; n-- {
			pos = prevChar(text, pos)
		}
		return pos, motionExclusive, true
	case 'l', ' ':
		for ; n > 0 && pos < end; n-- {
			pos = nextChar(text, pos)
		}
		return pos, motionExclusive, true
	case '0':
		return start, motionExclusive, true
	case '^':
		return firstNonBlank(text, pos), motionExclusive, true
	case '$':
		a.editor.goal = 1 << 30 // 続けて j や k を押したら、長さの違う行でも行末に動く
		return lineEnd(text, linesDown(text, pos, n-1)), motionExclusive, true
	case 'j', 'k':
		if goal < 0 {
			goal = 0
			for _, c := range text[start:pos] {
				goal += editorRuneWidth(c, goal)
			}
		}
		a.editor.goal = goal
		to := start
		if r == 'j' {
			to = linesDown(text, start, n)
		}
		for ; r == 'k' && n > 0 && to > 0; n-- {
			to = lineStart(text, to-1)
		}
		return a.editorPos(editorRow{start: to, end: lineEnd(text, to)}, goal), motionLines, to != start
	case 'G':
		to := lineStart(text, len(text))
		if counted {
			to = linesDown(text, 0, n-1)
		}
		return firstNonBlank(text, to), motionLines, true
	case 'w':
		for ; n > 0 && pos < len(text); n-- {
			pos = nextWord(text, pos)
		}
		return pos, motionExclusive, true
	case 'b':
		for ; n > 0 && pos > 0; n-- {
			pos = prevWord(text, pos)
		}
		return pos, motionExclusive, true
	case 'e':
		for ; n > 0 && pos < len(text); n-- {
			pos = wordEnd(text, pos)
		}
		return pos, motionInclusive, true
	}
	return pos, motionNone, false
}

// linesDown は n 行下の行の先頭を返す。下の行が足りなければ、最後の行で止まる。
func linesDown(text []rune, i, n int) int {
	for ; n > 0; n-- {
		end := lineEnd(text, i)
		if end == len(text) {
			break // 大きな回数で、長い最後の行を何度も調べ直さない
		}
		i = end + 1
	}
	return i
}

func isBlank(r rune) bool { return r != '\n' && unicode.IsSpace(r) }

func firstNonBlank(text []rune, i int) int {
	i = lineStart(text, i)
	for i < len(text) && isBlank(text[i]) {
		i++
	}
	return i
}

// wordClass は、単語の区切りを決める文字の種類を返す。日本語は単語の間に空白がないので、字の種類の変わり目で区切る。
func wordClass(r rune) int {
	switch {
	case unicode.IsSpace(r):
		return 0
	case unicode.Is(unicode.Hiragana, r):
		return 2
	case unicode.Is(unicode.Katakana, r), r == 'ー':
		return 3
	case unicode.Is(unicode.Han, r):
		return 4
	case r == '_', unicode.IsLetter(r), unicode.IsDigit(r):
		return 5
	}
	return 1 // 記号
}

func emptyLine(text []rune, i int) bool {
	return text[i] == '\n' && (i == 0 || text[i-1] == '\n')
}

// skipWord は、i の文字と同じ種類の文字が続く終わりの位置を返す。
func skipWord(text []rune, i int) int {
	if i >= len(text) {
		return i
	}
	for class := wordClass(text[i]); i < len(text) && wordClass(text[i]) == class; {
		i = nextChar(text, i)
	}
	return i
}

func nextWord(text []rune, i int) int {
	start := i
	if wordClass(text[i]) != 0 {
		i = skipWord(text, i)
	}
	for i < len(text) && wordClass(text[i]) == 0 && (i == start || !emptyLine(text, i)) {
		i++
	}
	return i
}

func prevWord(text []rune, i int) int {
	i = prevChar(text, i)
	for i > 0 && wordClass(text[i]) == 0 && !emptyLine(text, i) {
		i = prevChar(text, i)
	}
	for class := wordClass(text[i]); i > 0 && class != 0; {
		p := prevChar(text, i)
		if wordClass(text[p]) != class {
			break
		}
		i = p
	}
	return i
}

func wordEnd(text []rune, i int) int {
	i = nextChar(text, i)
	for i < len(text) && wordClass(text[i]) == 0 {
		i++
	}
	if i >= len(text) {
		return i
	}
	return prevChar(text, skipWord(text, i))
}

// changeWordEnd は、cw で書き換える範囲の終わりを返す。
func changeWordEnd(text []rune, i, n int) int {
	for k := range n {
		if k > 0 {
			for i < len(text) && wordClass(text[i]) == 0 {
				i++
			}
		}
		if i < len(text) && wordClass(text[i]) == 0 {
			for i < len(text) && isBlank(text[i]) {
				i++
			}
			continue
		}
		i = skipWord(text, i)
	}
	return i
}

// trimWordTarget は、行の最後の単語への dw が、次の行までつなげないようにする。
func trimWordTarget(text []rune, from, to int) int {
	if start := lineStart(text, to); start > from && to <= firstNonBlank(text, to) {
		return start - 1
	}
	return to
}
