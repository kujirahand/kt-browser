package app

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// maxCandidateRows は、コマンドの一覧に一度に出す行数。増やすと、読んでいる本文が隠れる。
const maxCandidateRows = 8

// commandInfo はコマンドの名前と説明。入力中の一覧、Tab での補完、:help で共有する。
type commandInfo struct {
	names  []string // 先頭が正式な名前で、残りは別名。番号で指定する ":12" などは空
	usage  string
	help   string
	prefix string   // 引数が必要なコマンドを選んだときに、入力欄に入れる文字
	values []string // 引数に書ける値。Tab で補う
}

// commandTable は、よく使う順のコマンドの表を返す。言語が決まった後に訳すよう、呼ばれるたびに作る。
func commandTable() []commandInfo {
	var themes []string
	for _, p := range presets {
		themes = append(themes, p.name)
	}
	return []commandInfo{
		{names: []string{"help"}, usage: ":help", help: i18n.T("キーとコマンドの一覧")},
		{names: []string{"open", "o"}, usage: ":open URL, :o URL", help: i18n.T("URL を開く（または検索する）"), prefix: "open "},
		{names: []string{"find"}, usage: ":find python", help: i18n.T("ページ内検索"), prefix: "find "},
		{names: []string{"back"}, usage: ":back", help: i18n.T("戻る")},
		{names: []string{"forward"}, usage: ":forward", help: i18n.T("進む")},
		{names: []string{"reload"}, usage: ":reload", help: i18n.T("再読込")},
		{names: []string{"watch"}, usage: ":watch 30, :watch off", help: i18n.T("表示中のページを30秒ごとに自動更新（off で停止）")},
		{names: []string{"toc"}, usage: ":toc", help: i18n.T("目次（見出しの一覧）")},
		{names: []string{"history"}, usage: ":history, :history python", help: i18n.T("閲覧履歴の一覧（題名と URL から絞り込む）")},
		{names: []string{"bookmarks"}, usage: ":bookmarks", help: i18n.T("ブックマークの一覧")},
		{names: []string{"bookmark"}, usage: ":bookmark, :bookmark memo", help: i18n.T("表示中のページを（メモを付けて）ブックマークに追加")},
		{names: []string{"unbookmark"}, usage: ":unbookmark, :unbookmark 1", help: i18n.T("表示中のページ（リンク 01）のブックマークを削除")},
		{names: []string{"toggle"}, usage: ":toggle", help: i18n.T("本文のみ / ページ全体の切り替え")},
		{names: []string{"image"}, usage: ":image on, :image off", help: i18n.T("画像の表示を ON / OFF にする"), prefix: "image ", values: []string{"on", "off"}},
		{names: []string{"image-show"}, usage: ":image-show", help: i18n.T("画像に番号 m1 などを付け、選んだ画像を拡大・保存")},
		{names: []string{"theme"}, usage: ":theme, :theme sepia", help: i18n.T("次の（指定した）配色に切り替え"), values: themes},
		{names: []string{"theme-list"}, usage: ":theme-list", help: i18n.T("選べる配色の一覧")},
		{names: []string{"wrap"}, usage: ":wrap", help: i18n.T("整形済みテキストの長い行の折り返しの切り替え")},
		{usage: ":12", help: i18n.T("リンク 12 を開く")},
		{usage: ":F1", help: i18n.T("フォームの欄 F1 の操作")},
		{names: []string{"fill"}, usage: ":fill F1 python", help: i18n.T("フォームの欄 F1 に値を入れる"), prefix: "fill F"},
		{names: []string{"submit"}, usage: ":submit, :submit 2", help: i18n.T("最初の（2番目の）フォームを送信")},
		{names: []string{"url"}, usage: ":url 1", help: i18n.T("リンク 01 の URL を、開かずに表示"), prefix: "url "},
		{names: []string{"copy"}, usage: ":copy, :copy 1", help: i18n.T("表示中のページ（リンク 01）の URL をコピー")},
		{names: []string{"browser", "external"}, usage: ":browser, :browser 1", help: i18n.T("表示中のページ（リンク 01）を、OS の既定のブラウザで開く")},
		{names: []string{"download", "dl"}, usage: ":download, :dl 1", help: i18n.T("表示中のページ・リンク 01・URL をファイルとして保存")},
		{names: []string{"save-md"}, usage: ":save-md, :save-md memo.md", help: i18n.T("表示中のページを Markdown で保存（ファイル名を指定できる）")},
		{names: []string{"save-text"}, usage: ":save-text, :save-text memo.txt", help: i18n.T("表示中のページをテキストで保存（ファイル名を指定できる）")},
		{names: []string{"source"}, usage: ":source", help: i18n.T("表示中のページのソース（HTML・JSON・XML）を表示")},
		{names: []string{"clear-history"}, usage: ":clear-history", help: i18n.T("保存した閲覧履歴をすべて消去")},
		{names: []string{"clear-cache"}, usage: ":clear-cache", help: i18n.T("保存したキャッシュをすべて消去")},
		{names: []string{"q", "quit"}, usage: ":q, :quit", help: i18n.T("終了")},
	}
}

// candidate は入力に合うコマンド。
type candidate struct {
	commandInfo
	word string // 入力に合った名前。":qu" なら、正式な名前の "q" ではなく "quit"
}

// filled は、この候補を選んだときに入力欄に入れる文字を返す。引数を続けて書けるものは、空白も付ける。
func (c candidate) filled() string {
	switch {
	case c.prefix != "" && c.word == c.names[0]:
		return c.prefix
	case c.prefix != "" || c.values != nil:
		return c.word + " "
	}
	return c.word
}

// splitCommand は入力を、先頭の空白と ":"、コマンドの名前、空白を含む残りに分ける。
func splitCommand(text string) (lead, word, rest string) {
	body := strings.TrimLeftFunc(text, unicode.IsSpace)
	body = strings.TrimPrefix(body, ":")
	body = strings.TrimLeftFunc(body, unicode.IsSpace)
	lead = text[:len(text)-len(body)]
	if i := strings.IndexFunc(body, unicode.IsSpace); i >= 0 {
		return lead, body[:i], body[i:]
	}
	return lead, body, ""
}

// findCommands は入力 text に合うコマンドを返す。名前の後に空白があれば引数の入力中なので、そのコマンドだけを返す。
func findCommands(text string) []candidate {
	_, word, rest := splitCommand(text)
	number := ""
	if cmd, err := core.ParseCommand(word); err == nil {
		switch cmd.Kind {
		case core.CmdFollow:
			number = ":12"
		case core.CmdField:
			number = ":F1"
		}
	}
	var found []candidate
	for _, c := range commandTable() {
		if c.names == nil {
			if c.usage == number {
				found = append(found, candidate{c, word})
			}
			continue
		}
		i := slices.IndexFunc(c.names, func(name string) bool {
			return name == word || rest == "" && strings.HasPrefix(name, word)
		})
		if i >= 0 {
			found = append(found, candidate{c, c.names[i]})
		}
	}
	return found
}

// completion は、Tab で候補を順に選んでいる途中の状態。
type completion struct {
	base  string   // 選び始める前の入力。一覧は、選んでいる間もこの入力で絞り込んだままにする
	texts []string // 選べる入力
	index int
}

// choosing は、候補を選んでいる途中かどうかを返す。選んだ後に入力が変わっていれば、選び終えている。
func (a *App) choosing() bool {
	c := &a.completion
	return len(c.texts) > 0 && string(a.input) == c.texts[c.index]
}

// complete はコマンドの入力を補う。候補が複数あれば共通の部分まで補い、それ以上は補えなければ step の向きに順に選ぶ。
// 補うだけで、実行はしない。
func (a *App) complete(step int) {
	if a.inputTruncated {
		return // 途中で切れた入力を、正しいコマンドに見せない
	}
	if c := &a.completion; a.choosing() {
		c.index = (c.index + step + len(c.texts)) % len(c.texts)
		a.setCommand(c.texts[c.index])
		return
	}
	text := string(a.input)
	lead, word, rest := splitCommand(text)
	found := findCommands(text)
	var words, texts []string // 候補の語と、それを選んだときの入力
	tooLong := false
	add := func(word, text string) {
		if len([]rune(text)) > maxInputRunes {
			tooLong = true // 候補に残すと、そこで止まって次の候補に進めなくなる
			return
		}
		words, texts = append(words, word), append(texts, text)
	}
	if rest == "" {
		for _, c := range found {
			if c.names != nil {
				add(c.word, lead+c.filled())
			}
		}
	} else if len(found) == 1 && found[0].values != nil {
		arg := strings.TrimLeftFunc(rest, unicode.IsSpace)
		lead = text[:len(text)-len(arg)]
		word = arg
		for _, v := range found[0].values {
			if strings.HasPrefix(v, arg) {
				add(v, lead+v)
			}
		}
	} else if len(found) > 0 {
		return // URL や語句は補わない
	}
	switch len(words) {
	case 0:
		if tooLong {
			a.setError(i18n.T("入力は %d 文字までです", maxInputRunes))
		} else if len(found) == 0 || rest != "" { // ":12" などは、補うものがないだけで正しい入力
			a.setError(i18n.T("一致する候補はありません"))
		}
		return
	case 1:
		a.setCommand(texts[0])
		return
	}
	if common := commonPrefix(words); len(common) > len(word) {
		a.setCommand(lead + common)
		return
	}
	i := slices.Index(words, word) // ":bookmark" まで入力済みなら、その次の候補から選ぶ
	switch {
	case i >= 0:
		i = (i + step + len(words)) % len(words)
	case step < 0:
		i = len(words) - 1
	default:
		i = 0
	}
	a.completion = completion{base: text, texts: texts, index: i}
	a.setCommand(texts[i])
}

// setCommand は入力を text に置き換える。上限を超えないことは、呼び出し側で確かめる。
func (a *App) setCommand(text string) {
	a.input = []rune(text)
	a.cursor = len(a.input)
	a.inputTruncated = false
}

// commonPrefix は words に共通する先頭の部分を返す。コマンドの名前と引数の値は ASCII なので、バイト単位で比べる。
func commonPrefix(words []string) string {
	common := words[0]
	for _, w := range words[1:] {
		for !strings.HasPrefix(w, common) {
			common = common[:len(common)-1]
		}
	}
	return common
}

// ---- 一覧の表示 ----

// shownCommands は一覧に出すコマンドと、選んでいるものの位置（なければ -1）を返す。
func (a *App) shownCommands() ([]candidate, int) {
	if a.inputTruncated {
		return findCommands(""), -1 // 途中で切れた入力は実行できないので、一覧から選び直せるようにする
	}
	if !a.choosing() {
		return findCommands(string(a.input)), -1
	}
	found := findCommands(a.completion.base)
	lead, _, _ := splitCommand(a.completion.base)
	// 長すぎて選べない候補も一覧には出すので、位置ではなく入力で探す。引数の値を選んでいる間は、どれにも合わない
	return found, slices.IndexFunc(found, func(c candidate) bool { return lead+c.filled() == string(a.input) })
}

// candidateLimit は一覧に出せるコマンドの行数を返す。低い画面では 1 を返し、名前だけを横に並べる。
func (a *App) candidateLimit() int {
	_, h := a.screen.Size()
	return max(min(maxCandidateRows, (h-4)/2), 1)
}

// candidateRows は、罫線を含む一覧の行数を返す。
func (a *App) candidateRows() int {
	limit := a.candidateLimit()
	if limit == 1 {
		return 1
	}
	found, _ := a.shownCommands()
	return 1 + max(min(limit, len(found)), 1)
}

// drawCandidates は、入力に合うコマンドの一覧を画面の y 行目から描く。
func (a *App) drawCandidates(y, w int) {
	found, selected := a.shownCommands()
	limit := a.candidateLimit()
	if limit == 1 {
		x := 0
		for i := max(selected, 0); i < len(found) && x < w; i++ {
			style := a.theme.candidate
			if i == selected {
				style = a.theme.selection
			}
			label := found[i].usage
			if found[i].names != nil {
				label = found[i].word
			}
			x0 := x
			x = a.drawText(x, y, w, "["+label+"]", style)
			a.addHit(y, x0, x, func() { a.choose(found[i]) })
			x = a.drawText(x, y, w, " ", a.theme.text)
		}
		return
	}

	start := max(selected-limit+1, 0)
	end := min(start+limit, len(found))
	a.drawText(0, y, w, strings.Repeat("─", w), a.theme.candidate)
	if len(found) > limit {
		count := fmt.Sprintf(" %d-%d/%d ", start+1, end, len(found))
		if left := w - len(count) - 1; left > 0 {
			a.drawText(left, y, w, count, a.theme.candidate)
		}
	}
	if len(found) == 0 {
		a.drawText(1, y+1, w, i18n.T("一致する候補はありません"), a.theme.text)
		return
	}
	column := 0
	for _, c := range found {
		column = max(column, core.DisplayWidth(c.usage))
	}
	column = 1 + min(column, w/2)
	for i := start; i < end; i++ {
		y++
		usage, help := a.theme.candidate, a.theme.text
		if i == selected {
			usage, help = a.theme.selection, a.theme.selection
			a.fillRow(y, w, usage)
		}
		a.drawText(1, y, column, found[i].usage, usage)
		a.drawText(column+2, y, w, found[i].help, help)
		a.addHit(y, 0, w, func() { a.choose(found[i]) })
	}
}

// choose は、クリックしたコマンドを実行する。引数が必要なら、続きを入力できるようにする。
func (a *App) choose(c candidate) {
	text := string(a.input)
	if a.choosing() {
		text = a.completion.base // 名前を選んでいる間の "open " などの空白を、引数の入力とみなさない
	}
	_, _, rest := splitCommand(text)
	switch {
	case c.names == nil || rest != "" && !a.inputTruncated:
		// 引数を書いている途中。書いた引数を捨てて実行しない
	case c.prefix != "":
		a.setCommand(c.filled())
	default:
		a.execCommand(c.word)
	}
}
