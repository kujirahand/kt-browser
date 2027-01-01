package core

import (
	"strconv"
	"strings"

	"github.com/kujirahand/kt-browser/internal/i18n"
)

// CommandKind はコマンドの種類。
type CommandKind int

const (
	CmdQuit CommandKind = iota + 1
	CmdBack
	CmdForward
	CmdReload
	CmdToggle
	// CmdWrap は <pre> の長い行の折り返しを切り替える。
	CmdWrap
	// CmdOpen は URL を開くか、検索する。
	CmdOpen
	// CmdFollow はリンク番号を辿る。
	CmdFollow
	// CmdField は欄をクリックしたときと同じ操作をする。
	CmdField
	// CmdFill は欄に値を入れる。
	CmdFill
	// CmdSubmit はフォームを送信する。
	CmdSubmit
	// CmdClearCache は保存したキャッシュを消去する。
	CmdClearCache
	// CmdHelp はキーとコマンドの一覧を表示する。
	CmdHelp
	// CmdFind はページの中を検索する。
	CmdFind
	// CmdBookmark は表示中のページをブックマークに追加する。
	CmdBookmark
	// CmdBookmarks はブックマークの一覧を表示する。
	CmdBookmarks
	// CmdUnbookmark はブックマークを削除する。
	CmdUnbookmark
	// CmdCopy はページかリンクの URL をコピーする。
	CmdCopy
	// CmdURL はリンクの URL を、開かずに表示する。
	CmdURL
	// CmdExternal はページかリンクを、OS の既定のブラウザで開く。
	CmdExternal
	// CmdDownload はページ・リンク・URL をファイルとして保存する。
	CmdDownload
	// CmdSaveMarkdown と CmdSaveText は、表示中のページを Markdown かテキストで保存する。
	CmdSaveMarkdown
	CmdSaveText
	// CmdHistory は閲覧履歴の一覧を表示する。
	CmdHistory
	// CmdClearHistory は保存した閲覧履歴を消去する。
	CmdClearHistory
	// CmdTheme は画面の配色を切り替える。
	CmdTheme
	// CmdThemeList は選べる配色の一覧を表示する。
	CmdThemeList
	// CmdImage は画像の表示を ON か OFF にする。
	CmdImage
	// CmdTOC は見出しの一覧を表示する。
	CmdTOC
	// CmdSource は表示中のページの HTML ソースを表示する。
	CmdSource
	// CmdImageShow は画像に番号を付け、選んだ画像を拡大できるようにする（付いていればやめる）。
	CmdImageShow
	// CmdWatch は表示中のページを一定の間隔で読み直す。
	CmdWatch
)

// 自動更新の間隔の範囲。短すぎると閲覧先の負担になり、読み込み中は操作もできない。
const (
	minWatchSeconds = 5
	maxWatchSeconds = 86400
)

// Command は解析済みのコマンド。
type Command struct {
	Kind  CommandKind
	URL   string // CmdOpen・CmdDownload のときの引数（未正規化）
	Link  int    // CmdFollow・CmdURL・CmdUnbookmark・CmdCopy・CmdExternal・CmdDownload のときのリンク番号（1以上。省くと 0）
	Field int    // CmdField と CmdFill のときの欄の番号（1以上）
	Value string // CmdFill のときの値、CmdFind のときの語句、CmdBookmark のときのメモ、CmdHistory のときの絞り込む語句、CmdTheme のときの名前、CmdSaveMarkdown・CmdSaveText のときの保存先（どれも省くと空）、CmdImage のときの "on" か "off"
	// Seconds は CmdWatch のときの間隔。省くか "off"（Value に入る）なら 0。
	Seconds int
	Form    int // CmdSubmit のとき、画面に出ている何番目のフォームか（1以上）
}

// ParseCommand は ":q" ":open URL" ":12" などのコマンド文字列を解析する。
// 先頭の ":" は省略できる。
func ParseCommand(s string) (Command, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), ":")
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return Command{}, i18n.Errorf("コマンドが空です")
	}
	name, args := fields[0], fields[1:]

	noArgs := func(kind CommandKind) (Command, error) {
		if len(args) > 0 {
			return Command{}, i18n.Errorf(":%s に引数は指定できません", name)
		}
		return Command{Kind: kind}, nil
	}

	switch name {
	case "q", "quit":
		return noArgs(CmdQuit)
	case "back":
		return noArgs(CmdBack)
	case "forward":
		return noArgs(CmdForward)
	case "reload":
		return noArgs(CmdReload)
	case "toggle":
		return noArgs(CmdToggle)
	case "wrap":
		return noArgs(CmdWrap)
	case "clear-cache":
		return noArgs(CmdClearCache)
	case "help":
		return noArgs(CmdHelp)
	case "bookmark":
		return Command{Kind: CmdBookmark, Value: strings.TrimSpace(strings.TrimPrefix(s, name))}, nil
	case "bookmarks":
		return noArgs(CmdBookmarks)
	case "history":
		return Command{Kind: CmdHistory, Value: strings.TrimSpace(strings.TrimPrefix(s, name))}, nil
	case "theme":
		if len(args) > 1 {
			return Command{}, i18n.Errorf(":theme には配色の名前を1つ指定してください（例: :theme sepia）")
		}
		return Command{Kind: CmdTheme, Value: strings.Join(args, "")}, nil
	case "source":
		return noArgs(CmdSource)
	case "toc":
		return noArgs(CmdTOC)
	case "save-md":
		return Command{Kind: CmdSaveMarkdown, Value: strings.TrimSpace(strings.TrimPrefix(s, name))}, nil
	case "save-text":
		return Command{Kind: CmdSaveText, Value: strings.TrimSpace(strings.TrimPrefix(s, name))}, nil
	case "watch":
		if len(args) == 0 {
			return Command{Kind: CmdWatch}, nil
		}
		if len(args) == 1 && args[0] == "off" {
			return Command{Kind: CmdWatch, Value: "off"}, nil
		}
		n, err := strconv.Atoi(args[0])
		if len(args) > 1 || !isDigits(args[0]) || err != nil || n < minWatchSeconds || n > maxWatchSeconds {
			return Command{}, i18n.Errorf(":watch には %d から %d までの秒数か off を指定してください（例: :watch 30）", minWatchSeconds, maxWatchSeconds)
		}
		return Command{Kind: CmdWatch, Seconds: n}, nil
	case "theme-list":
		return noArgs(CmdThemeList)
	case "image-show":
		return noArgs(CmdImageShow)
	case "image":
		if len(args) != 1 || args[0] != "on" && args[0] != "off" {
			return Command{}, i18n.Errorf(":image には on か off を指定してください（例: :image off）")
		}
		return Command{Kind: CmdImage, Value: args[0]}, nil
	case "clear-history":
		return noArgs(CmdClearHistory)
	case "open", "o":
		if len(args) == 0 {
			return Command{}, i18n.Errorf(":%s には URL か検索語句を指定してください", name)
		}
		// 検索語句は空白を含むので、残り全体を URL の入力欄と同じ1つの入力として渡す
		return Command{Kind: CmdOpen, URL: strings.TrimSpace(strings.TrimPrefix(s, name))}, nil
	}

	switch name {
	case "find":
		if len(args) == 0 {
			return Command{}, i18n.Errorf(":find には検索する語句を指定してください")
		}
		return Command{Kind: CmdFind, Value: strings.TrimSpace(strings.TrimPrefix(s, name))}, nil
	case "fill":
		n, ok := 0, false
		if len(args) > 0 {
			n, ok = fieldNumber(args[0])
		}
		if !ok {
			// 番号を忘れて値だけを書いた場合に備え、入力の内容は出さない
			return Command{}, i18n.Errorf(":fill には欄の番号と値を指定してください（例: :fill F1 python）")
		}
		// 値の中の連続した空白を保つため、分割した args ではなく元の文字列から取り出す
		_, rest, _ := strings.Cut(s, name)
		_, value, _ := strings.Cut(rest, args[0])
		return Command{Kind: CmdFill, Field: n, Value: strings.TrimSpace(value)}, nil
	case "unbookmark":
		if len(args) == 0 {
			return Command{Kind: CmdUnbookmark}, nil
		}
		n, err := strconv.Atoi(args[0])
		if len(args) > 1 || !isDigits(args[0]) || err != nil || n < 1 {
			return Command{}, i18n.Errorf(":unbookmark にはリンク番号を指定してください（例: :unbookmark 1）")
		}
		return Command{Kind: CmdUnbookmark, Link: n}, nil
	case "copy":
		if len(args) == 0 {
			return Command{Kind: CmdCopy}, nil
		}
		n, err := strconv.Atoi(args[0])
		if len(args) > 1 || !isDigits(args[0]) || err != nil || n < 1 {
			return Command{}, i18n.Errorf(":copy にはリンク番号を指定してください（例: :copy 1）")
		}
		return Command{Kind: CmdCopy, Link: n}, nil
	case "browser", "external":
		if len(args) == 0 {
			return Command{Kind: CmdExternal}, nil
		}
		n, err := strconv.Atoi(args[0])
		if len(args) > 1 || !isDigits(args[0]) || err != nil || n < 1 {
			return Command{}, i18n.Errorf(":%s にはリンク番号を指定してください（例: :%s 1）", name, name)
		}
		return Command{Kind: CmdExternal, Link: n}, nil
	case "download", "dl":
		if len(args) == 0 {
			return Command{Kind: CmdDownload}, nil
		}
		if len(args) == 1 && isDigits(args[0]) {
			n, err := strconv.Atoi(args[0])
			if err != nil || n < 1 {
				return Command{}, i18n.Errorf(":%s にはリンク番号か URL を指定してください（例: :%s 1）", name, name)
			}
			return Command{Kind: CmdDownload, Link: n}, nil
		}
		return Command{Kind: CmdDownload, URL: strings.TrimSpace(strings.TrimPrefix(s, name))}, nil
	case "url":
		n, err := 0, error(nil)
		if len(args) == 1 && isDigits(args[0]) {
			n, err = strconv.Atoi(args[0])
		}
		if err != nil || n < 1 {
			return Command{}, i18n.Errorf(":url にはリンク番号を指定してください（例: :url 1）")
		}
		return Command{Kind: CmdURL, Link: n}, nil
	case "submit":
		if len(args) == 0 {
			return Command{Kind: CmdSubmit, Form: 1}, nil
		}
		n, err := strconv.Atoi(args[0])
		if len(args) > 1 || !isDigits(args[0]) || err != nil || n < 1 {
			return Command{}, i18n.Errorf(":submit にはフォームの番号を指定してください（例: :submit 2）")
		}
		return Command{Kind: CmdSubmit, Form: n}, nil
	}
	if n, ok := fieldNumber(name); ok && !isDigits(name) {
		if len(args) > 0 {
			return Command{}, i18n.Errorf(":F%d に引数は指定できません。値を入れるには :fill F%d 値 を使ってください", n, n)
		}
		return Command{Kind: CmdField, Field: n}, nil
	}

	if isDigits(name) {
		n, err := strconv.Atoi(name)
		if err != nil || n < 1 {
			return Command{}, i18n.Errorf("リンク番号が不正です: %s", name)
		}
		if len(args) > 0 {
			return Command{}, i18n.Errorf(":%s に引数は指定できません", name)
		}
		return Command{Kind: CmdFollow, Link: n}, nil
	}
	return Command{}, i18n.Errorf("不明なコマンドです")
}

// fieldNumber は "F1" "f1" "1" の形の欄の番号を返す。
func fieldNumber(s string) (int, bool) {
	if s != "" && (s[0] == 'F' || s[0] == 'f') {
		s = s[1:]
	}
	n, err := strconv.Atoi(s)
	return n, isDigits(s) && err == nil && n > 0
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
