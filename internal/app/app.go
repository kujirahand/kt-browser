package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// Options は起動時の設定。
type Options struct {
	Start    core.Target // 最初に開く移動先（URL が空なら起動画面を出す）
	Stdin    *Result     // 標準入力（ktb -）から読み取ったページ。nil でなければ最初に表示する
	NoImages bool        // 画像を OFF にして始める
	NoCache  bool        // キャッシュを使わない
	Continue bool        // Start も Stdin もなければ、前回終了したときのページを開く
	Docs     fs.FS       // 起動画面（docs/FrontPage*.md）と、そこから開く README
	graphics graphics    // 端末に画像を表示する方法（Run が端末に問い合わせて決める）
}

type mode int

const (
	modeView mode = iota
	modeURL
	modeCommand
	modeConfirm // 認証情報を含むかもしれない入力を送信してよいか確認中
	modeField   // フォームの欄を編集中
	modeFind    // ページ内検索の語句を入力中
	modeEditor  // textarea を編集画面で編集中
	modeTOC     // 目次を表示中
	modeImage   // 選んだ画像を拡大して表示中
)

// 既定の配色（defaultTheme）のスタイル。描画では、これらではなく App.theme を使う。
//
// 背景色を付けるスタイルは、文字と背景の両方を256色の16番以降から選ぶ。基本の16色は端末の配色で変わり、
// Ghostty の Atom では紺が明るい水色になって、白い文字が読めなくなるため（Issue #90）。
// 背景が端末の色のままの styleLink と styleCandidate は、配色に合わせて変わる基本色を使う。
var (
	styleText        = tcell.StyleDefault
	styleTopBar      = tcell.StyleDefault.Background(tcell.PaletteColor(17)).Foreground(tcell.PaletteColor(231))            // 紺に白
	styleBar         = tcell.StyleDefault.Background(tcell.PaletteColor(252)).Foreground(tcell.PaletteColor(16))            // 薄い灰色に黒
	styleBarDisabled = tcell.StyleDefault.Background(tcell.PaletteColor(252)).Foreground(tcell.PaletteColor(240))           // 濃い灰色の文字
	styleBarError    = tcell.StyleDefault.Background(tcell.PaletteColor(252)).Foreground(tcell.PaletteColor(88)).Bold(true) // 濃い赤の文字
	styleLink        = tcell.StyleDefault.Foreground(tcell.ColorBlue).Underline(true)
	styleLinkLabel   = tcell.StyleDefault.Background(tcell.PaletteColor(26)).Foreground(tcell.PaletteColor(231)).Bold(true) // 青に白
	stylePrompt      = tcell.StyleDefault.Bold(true)
	styleField       = tcell.StyleDefault.Underline(true)
	styleFieldLabel  = styleLinkLabel
	styleCandidate   = tcell.StyleDefault.Foreground(tcell.ColorTeal)
)

// maxInputRunes は URL・コマンド入力欄に入力できる最大文字数。
const maxInputRunes = 4096

// MaxInputRunes は入力欄と同じ長さ上限で、起動引数の URL にも適用する。
const MaxInputRunes = maxInputRunes

// hitArea はマウスクリックに反応する画面上の範囲（y 行の [x0, x1) 桁）。
type hitArea struct {
	y, x0, x1 int
	fn        func()
}

// pageSnap は戻る・進むで即座に表示を復元するためのページ状態（bfcache）。
type pageSnap struct {
	res         *Result
	page        *core.Page
	renderWidth int
	contentOnly bool
	noImages    bool
	wrapPre     bool
	formValues  core.FormValues
}

const (
	maxSnapEntries = 16
	maxSnapBytes   = 32 << 20 // 32MB
)

// App は KTB の画面とブラウズ状態。
type App struct {
	screen     tcell.Screen
	fetcher    *Fetcher
	history    core.History
	docs       fs.FS
	stdin      *Result    // 標準入力から読み取ったページ（ktb - で起動したときだけ保持する）
	wrapPre    bool       // <pre> の長い行を折り返す
	noImages   bool       // 画像を OFF にしている（端末が対応していないときは gfx が nil）
	imageShow  bool       // 画像に番号を付けている（:image-show）
	viewing    core.Image // modeImage で拡大している画像
	noCache    bool       // キャッシュを使わない
	hideRuby   bool       // ルビを省く（設定ファイルの show_ruby = false）
	resumeLast bool       // 起動時に、前回終了したときのページを開く（--continue）
	imageCache *decodedImageCache
	snaps      map[int]*pageSnap
	snapOrder  []int
	snapBytes  int64
	pageImages
	bookmarks         bookmarkStore
	search            searchEngines
	watch             *watchState // ページの自動更新。していなければ nil
	visits            visitStore  // 閲覧履歴。戻る・進むには history を使う
	defaultCursorMode bool        // 設定ファイルの [ui] cursor_mode。ページを開いたときにカーソルモードで始める
	vimEditor         bool        // 設定ファイルの [ui] editor が "vim"。textarea の編集を Vim 風の操作にする
	pageOverlap       int         // 設定ファイルの [ui] page_overlap。ページ送りで前の画面から残す行数
	downloadDir       string
	theme             appTheme
	completion        completion // コマンドの補完
	toc               tocState
	heading           headingMark
	themeName         string           // theme の元になったプリセット
	colors            core.ColorConfig // 設定ファイルの [color]。テーマを切り替えても重ねる
	sel               *selection
	drag              mouseDrag
	link              linkInfo
	clipboard         copyFunc
	inputs            inputHistory
	browser           func(target string) error // OS の既定のブラウザで開く
	find              findState

	res         *Result
	page        *core.Page
	renderWidth int
	contentOnly bool
	scroll      int

	mode            mode
	input           []rune
	cursor          int
	inputTruncated  bool
	paste           pasteState
	queued          []tcell.Event   // 読み込み中に届いた操作
	pending         core.Target     // modeConfirm で確認中の移動先
	pendingPost     *postForm       // modeConfirm で確認中の送信が POST なら、その内容
	pendingDownload string          // modeConfirm で確認中のダウンロード先 URL
	approved        map[string]bool // 利用者が送信を認めた URL。再読込や戻る・進むで聞き直さない
	digits          string          // 入力途中のリンク番号か、"F1" のような欄の番号か、"m1" のような画像の番号（空なら入力なし）

	formValues core.FormValues // 表示中のページの欄に入れた値
	editing    core.FieldRef   // modeField で編集中の欄
	editLabel  string          // 編集行の先頭に出す欄の番号と名前
	editor     editor          // modeEditor の状態

	status    string
	statusErr bool

	drawnLinks  map[int][]core.LinkSpan
	drawnFields map[int][]core.LinkSpan
	hits        []hitArea
	prevButtons tcell.ButtonMask
	quit        bool
	spin        int // 読み込み中のアニメーションのコマ。0 なら出さない
}

// Run は端末を初期化してブラウザを起動し、終了するまで戻らない。
func Run(opts Options) error {
	opts.graphics = probeGraphics()
	s, err := tcell.NewScreen()
	if err != nil {
		return i18n.Errorf("端末を開けません（端末上で実行してください）: %w", err)
	}
	if err := s.Init(); err != nil {
		return i18n.Errorf("端末を初期化できません（端末上で実行してください）: %w", err)
	}
	defer s.Fini()
	s.EnableMouse()
	s.EnablePaste()

	a := newApp(s, opts)
	a.bookmarks.path = i18n.ConfigPath()
	a.search = readSearchEngines(a.bookmarks.path)
	a.loadVisits()
	a.loadCookies() // 保存ファイルを使うのは実際の起動だけで、テストでは使わない
	a.loadCursorMode()
	a.loadEditor()
	a.loadPageOverlap()
	a.loadShowRuby()
	a.loadColors()
	a.loadDownloadDir()
	a.clipboard = systemClipboard(s)
	a.browser = systemBrowser
	if !opts.NoCache {
		a.fetcher.cache = newHTTPCache(cacheDirPath())
	}
	a.loadHTTPConfig()
	defer a.resetImages() // 終了後の端末に画像のデータを残さない（Fini より先に動く）
	a.run(opts.Start)
	a.fetcher.cookies.flush()
	return nil
}

func newApp(s tcell.Screen, opts Options) *App {
	f := NewFetcher()
	var imgCache *decodedImageCache
	if !opts.NoCache {
		f.cache = newHTTPCache("")
		imgCache = newDecodedImageCache()
	}
	a := &App{
		screen:      s,
		fetcher:     f,
		docs:        opts.Docs,
		stdin:       opts.Stdin,
		noImages:    opts.NoImages,
		noCache:     opts.NoCache,
		resumeLast:  opts.Continue,
		imageCache:  imgCache,
		theme:       defaultTheme(),
		themeName:   presets[0].name,
		visits:      visitStore{now: time.Now},
		contentOnly: true,
		wrapPre:     true,
		pageOverlap: core.DefaultPageOverlap,
	}
	a.gfx = opts.graphics.setup(s)
	a.clipboard = terminalClipboard(s)                     // OS のクリップボードを使うのは実際の起動だけで、テストでは使わない
	a.browser = func(string) error { return errNoBrowser } // 同じく、テストでは起動しない
	return a
}

func (a *App) run(start core.Target) {
	defer a.saveReading(true)
	defer a.stopWatch()
	if a.stdin != nil {
		a.openApproved(stdinURL)
	} else if start.URL != "" {
		a.visit(start)
	} else if a.resumeLast {
		a.openLastPage()
	} else {
		a.openFrontPage()
	}
	for !a.quit {
		if !a.statusErr { // ページのエラーを隠さず、消えてから知らせる
			if err := a.fetcher.cookies.takeError(); err != nil {
				a.setError(i18n.T("Cookie を保存できません（終了するまでは使えます）: %v", err))
			}
		}
		if !a.paste.active { // 長い貼り付けで、1文字ごとに描き直さない
			a.draw()
		}
		switch ev := a.nextEvent().(type) {
		case nil:
			return
		case *tcell.EventResize:
			a.screen.Sync()
			a.resize()
		case *tcell.EventKey:
			a.handleKey(ev)
		case *tcell.EventPaste:
			a.handlePaste(ev)
		case *tcell.EventMouse:
			a.handleMouse(ev)
		}
		// 画像が届いた知らせはイベントの待ち行列があふれると失われるので、どのイベントの後でも確かめる
		a.collectImages()
		a.checkWatch()
	}
}

// ---- 状態表示 ----

func (a *App) setStatus(msg string) {
	a.status, a.statusErr = msg, false
}

func (a *App) setError(msg string) {
	a.status, a.statusErr = msg, true
}

// simplifiedNotice は、簡易表示のページでリンクを使えないことの案内。

// ---- ページの取得と表示 ----

func (a *App) currentURL() *url.URL {
	if a.res == nil {
		return nil
	}
	u, err := url.Parse(a.res.FinalURL)
	if err != nil {
		return nil
	}
	return u
}

// openInput は利用者の入力 text を開く。認証情報を含むかもしれなければ、送信する前に確認する。
// 空の入力なら何もせず入力モードを抜ける。
func (a *App) openInput(text string) error {
	target, err := a.search.resolve(text, a.inputBase())
	if err != nil {
		return err
	}
	if target.URL == "" {
		a.leaveInput()
		return nil
	}
	a.visit(target)
	return nil
}

// inputBase は、利用者が入力した相対 URL の基準を返す。なければ nil。
func (a *App) inputBase() *url.URL {
	base := a.currentURL()
	if base != nil {
		if _, ok := builtinName(base.String()); ok {
			return nil // 埋め込んだページは基準にならない
		}
	}
	return base
}

func (a *App) visit(target core.Target) {
	if target.Confirm && !a.approved[canonicalURL(target.URL)] {
		a.confirm(target, nil)
		return
	}
	a.openApproved(target.URL)
}

// confirm は target へ送信してよいかを利用者に確認する。post はフォームの POST の内容（GET なら nil）。
func (a *App) confirm(target core.Target, post *postForm) {
	a.leaveInput()
	a.pending, a.pendingPost = target, post
	if !a.inputFits(modeConfirm) {
		// 見えない確認に答えさせないよう、送信せずにやめる。
		a.setError(i18n.T("画面の%sが足りず確認できないため送信しません", a.inputMissingDimension(modeConfirm)))
		a.leaveInput()
		return
	}
	a.mode = modeConfirm
	a.setStatus("")
}

// handleConfirmKey は確認への答えを処理する。既定は「送信しない」なので、y 以外のキー（Alt+y などを含む）は
// すべて取り消しとみなす。
func (a *App) handleConfirmKey(ev *tcell.EventKey) {
	target, post, dl := a.pending.URL, a.pendingPost, a.pendingDownload
	visible, missing := a.inputFits(modeConfirm), a.inputMissingDimension(modeConfirm)
	a.leaveInput()
	if !visible {
		// 画面が縮んだことを知らせるイベントより先にキーが届くと、確認が見えないまま答えることになる。
		if dl != "" {
			a.setError(i18n.T("画面の%sが足りず確認できないためダウンロードしません", missing))
			return
		}
		a.setError(i18n.T("画面の%sが足りず確認できないため送信しません", missing))
		return
	}
	if isYes(ev) {
		if dl != "" {
			a.downloadURL(dl)
			return
		}
		if post != nil {
			a.sendPost(target, post)
			return
		}
		if a.approved == nil {
			a.approved = make(map[string]bool)
		}
		a.approved[canonicalURL(target)] = true
		a.openApproved(target)
		return
	}
	if dl != "" {
		a.setStatus(i18n.T("ダウンロードを取り消しました"))
		return
	}
	a.setStatus(i18n.T("送信を取り消しました"))
}

// isYes は、確認に「はい」と答えるキーかどうかを返す。
func isYes(ev *tcell.EventKey) bool {
	return isAnswer(ev, "yYｙＹ")
}

// isAnswer は ev が keys のどれかの文字かどうかを返す。Alt+y などは答えとみなさない。
func isAnswer(ev *tcell.EventKey, keys string) bool {
	return ev.Key() == tcell.KeyRune && ev.Modifiers()&^tcell.ModShift == 0 && strings.ContainsRune(keys, ev.Rune())
}

// confirmText は確認の文言を返す。入力には認証情報が含まれうるので、送信先だけを示す。
// w 桁に収まらなければ、"(y/N)" が切れないよう短い文言にする。
func (a *App) confirmText(w int) string {
	if a.pendingDownload != "" {
		text := i18n.T("このファイルをダウンロードしますか？ (y/N)")
		if core.DisplayWidth(text) <= w {
			return text
		}
		return a.confirmShort()
	}
	dest := i18n.T("検索サービス")
	if !a.pending.Search || !strings.HasPrefix(a.pending.URL, core.SearchURLPrefix) { // 設定した検索先は、名前を示す
		dest = i18n.T("接続先")
		if u, err := url.Parse(a.pending.URL); err == nil && u.Host != "" {
			dest = i18n.T(" %s ", u.Host) // 日本語の文の中では、前後を空ける
		}
	}
	texts := []string{
		i18n.T("認証情報を含む可能性があります。%sへ送信しますか？ (y/N)", dest),
		i18n.T("認証情報の可能性あり。送信しますか？ (y/N)"),
	}
	if a.pendingPost != nil && a.pendingPost.insecure {
		texts = []string{
			i18n.T("パスワードが暗号化されずに送られます。%sへ送信しますか？ (y/N)", dest),
			i18n.T("パスワードを暗号化せずに送信しますか？ (y/N)"),
		}
	}
	for _, text := range texts {
		if core.DisplayWidth(text) <= w {
			return text
		}
	}
	return a.confirmShort()
}

// confirmShort は幅の狭い画面での確認の文言。これも出せない幅では、確認せずに送信をやめる。
func (a *App) confirmShort() string {
	if a.pendingDownload != "" {
		return i18n.T("ダウンロードする？ (y/N)")
	}
	if a.pendingPost != nil && a.pendingPost.insecure {
		return i18n.T("平文で送信する？ (y/N)")
	}
	return i18n.T("送信する？ (y/N)")
}

// confirmWidth は確認に必要な桁数を返す。訳が短い言語でも、日本語で確認できない幅では送信しない。
func (a *App) confirmWidth() int {
	least := 16
	if a.pendingDownload != "" {
		least = 24
	}
	if a.pendingPost != nil && a.pendingPost.insecure {
		least = 22
	}
	return max(core.DisplayWidth(a.confirmShort()), least)
}

// open はリンク先などの新しいページへ移動し、成功したら履歴に追加する。リンクはページが用意したものなので、
// 利用者が送信を認めた URL と同じでも、送信関門の検査を省かない。
func (a *App) open(target string) {
	f := a.fetcher
	a.navigate(target, func(ctx context.Context) (*Result, error) { return f.fetch(ctx, target, "", nil, false) })
}

// openApproved は利用者が入力した移動先を開く。送信を認めた URL なら、送信関門の検査を省く。
func (a *App) openApproved(target string) {
	a.navigate(target, a.fetchApproved(target, false))
}

// fetchApproved は、target が利用者の認めた URL なら送信関門の検査を省いて取得する関数を返す。
// 利用者の入力と、その結果を開き直す操作（再読込・戻る・進む）だけに使う。reload ならキャッシュを使わない。
// 承認は取得を始める前に確かめる。中止した取得が残っている間に、承認が変わることがあるため。
func (a *App) fetchApproved(target string, reload bool) fetchFunc {
	f := a.fetcher
	if a.approved[canonicalURL(target)] {
		return func(ctx context.Context) (*Result, error) {
			return f.fetch(ctx, target, canonicalURL(target), nil, reload)
		}
	}
	// 認めた URL のページの中で "#..." へ移動した後の、再読込など。"#" 以降は送らないので、認めた要求と同じになる
	if page := withoutFragment(target); page != target && a.approved[canonicalURL(page)] {
		return func(ctx context.Context) (*Result, error) {
			res, err := f.fetch(ctx, page, canonicalURL(page), nil, reload)
			if err == nil && res.FinalURL == page {
				res.FinalURL = target
			}
			return res, err
		}
	}
	return func(ctx context.Context) (*Result, error) { return f.fetch(ctx, target, "", nil, reload) }
}

func (a *App) navigate(target string, fetch fetchFunc) {
	a.leaveInput()
	if frag, ok := a.anchorOnly(target); ok {
		a.jump(target, frag)
		return
	}
	a.saveSnap()
	a.leavePage()
	if a.loadWith(target, fetch, loadOptions{}) {
		a.history.Visit(a.res.FinalURL)
		a.resumeReading(target, a.recordVisit(target))
		a.saveSnap()
	}
}

// anchorOnly は target が表示中のページ内のアンカー（#...）だけを指すなら、そのフラグメントをエスケープ形で返す。
// デコード済みの Fragment だと "#https://user:sec%20ret@b.example/" のパスワードが "sec ret" になり、
// 空白や "/" "?" で伏字の区切りがずれて平文で残るので、エスケープ形のまま伏字にかける。
func (a *App) anchorOnly(target string) (string, bool) {
	cur := a.currentURL()
	if cur == nil {
		return "", false
	}
	t, err := url.Parse(target)
	if err != nil || (t.Fragment == "" && !strings.HasSuffix(target, "#")) {
		return "", false
	}
	frag := t.EscapedFragment()
	t.Fragment, t.RawFragment = "", ""
	c := *cur
	c.Fragment, c.RawFragment = "", ""
	if t.String() != c.String() {
		return "", false
	}
	return frag, true
}

// load は履歴にある target を取得して表示する。
func (a *App) load(target string) bool {
	return a.loadWith(target, a.fetchApproved(target, false), loadOptions{})
}

type loadOptions struct {
	post         bool // フォームの POST
	auto         bool // 利用者の操作によらない自動更新
	reloadImages bool // 画像もキャッシュを使わずに取得する
}

// loadWith は target を fetch で取得して表示する。履歴は変更しない。失敗したか、利用者が中止したら、元のページのまま
// 状態欄に理由を出して false を返す。
func (a *App) loadWith(target string, fetch fetchFunc, opts loadOptions) bool {
	if a.quit { // restoreSnap の途中で終了した
		return false
	}
	res, builtin := a.builtinPage(target)
	var err error
	if !builtin {
		a.setStatus(i18n.T("読み込み中（Esc で中止）: %s", displayURL(target)))
		a.draw()
		var ok bool
		if res, err, ok = a.await(fetch); !ok {
			a.setStatus(cancelMessage(opts.post))
			return false
		}
	}
	if err != nil {
		if !opts.post && !opts.auto && (errors.Is(err, ErrUnsupportedType) || errors.Is(err, ErrAttachment)) {
			a.confirmDownload(target)
			return false
		}
		a.setError(i18n.T("読み込み失敗: %s", redactURLPasswords(err.Error())))
		return false
	}
	resCopy := *res
	res = &resCopy
	if a.imagesEnabled() {
		if a.loadStyles(res, opts.reloadImages); a.quit {
			return false
		}
	}
	w, _ := a.screen.Size()
	numbered := a.imageShow
	a.imageShow = false
	page, err := a.render(res, w, nil) // 別のページになるので、欄に入れた値は引き継がない
	if err != nil {
		a.imageShow = numbered
		a.setError(i18n.T("表示に失敗しました: %v", err))
		return false
	}
	a.resetImages()
	res.FinalURL = inheritFragment(res.FinalURL, target)
	a.res, a.page, a.renderWidth, a.scroll = res, page, w, 0
	a.drag = mouseDrag{}
	a.endFind()
	a.formValues = nil
	a.requestImagesWith(opts.reloadImages)
	a.setStatus("")
	if page.Simplified {
		a.setStatus(i18n.T("入れ子が深いため簡易表示（リンク不可）"))
	}
	if res.StatusCode >= 400 {
		msg := fmt.Sprintf("HTTP %d %s", res.StatusCode, http.StatusText(res.StatusCode))
		if page.Simplified {
			msg = i18n.T("%s・簡易表示（リンク不可）", msg)
		}
		a.setError(msg)
	}
	if frag := fragmentOf(res.FinalURL); frag != "" {
		if _, switched := a.scrollToAnchor(frag); switched && a.status == "" {
			a.showJumpStatus(true)
		}
	}
	a.enterDefaultCursorMode()
	return true
}

// cloneFormValues はフォームの入力値（パスワード以外）を複製する。パスワード欄はメモリに長く残さないため除外する。
func cloneFormValues(v core.FormValues, forms []core.Form) (out core.FormValues, droppedPassword bool) {
	if len(v) == 0 {
		return nil, false
	}
	out = make(core.FormValues, len(v))
	for ref, val := range v {
		if ref.Form >= 0 && ref.Form < len(forms) && ref.Field >= 0 && ref.Field < len(forms[ref.Form].Fields) {
			if forms[ref.Form].Fields[ref.Field].Type == "password" {
				droppedPassword = true
				continue
			}
		}
		out[ref] = val
	}
	if len(out) == 0 {
		return nil, droppedPassword
	}
	return out, droppedPassword
}

// saveSnap は現在のページの描画結果を、戻る・進むで即座に復元できるよう記録する。
func (a *App) saveSnap() {
	if a.noCache || a.fetcher.cache == nil || a.res == nil || a.page == nil {
		return
	}
	doc := a.history.Doc()
	if doc == 0 {
		return
	}
	size := int64(len(a.res.Body))
	if size > maxSnapBytes || a.res.noStore {
		a.deleteSnap(doc)
		return
	}
	resCopy := *a.res
	values, droppedPW := cloneFormValues(a.formValues, a.page.Forms)
	page := a.page
	if droppedPW || a.imageShow {
		// パスワードの伏字や画像の番号が描画済みの行にも残らないよう、除外した状態で作り直す
		opts := a.renderOptions(a.contentOnly, a.renderWidth, values)
		opts.Images, opts.ImageNumbers = a.imagesEnabled(), false
		rendered, err := renderResult(&resCopy, opts)
		if err != nil {
			return
		}
		page = rendered
	}
	snap := &pageSnap{
		res:         &resCopy,
		page:        page,
		renderWidth: a.renderWidth,
		contentOnly: a.contentOnly,
		noImages:    a.noImages,
		wrapPre:     a.wrapPre,
		formValues:  values,
	}
	if a.snaps == nil {
		a.snaps = make(map[int]*pageSnap)
	}
	a.deleteSnap(doc)
	for len(a.snapOrder) > 0 && (len(a.snapOrder) >= maxSnapEntries || a.snapBytes+size > maxSnapBytes) {
		a.deleteSnap(a.snapOrder[0])
	}
	a.snaps[doc] = snap
	a.snapOrder = append(a.snapOrder, doc)
	a.snapBytes += size
}

func (a *App) deleteSnap(doc int) {
	if old, ok := a.snaps[doc]; ok {
		a.snapBytes -= int64(len(old.res.Body))
		delete(a.snaps, doc)
		for i, id := range a.snapOrder {
			if id == doc {
				a.snapOrder = append(a.snapOrder[:i], a.snapOrder[i+1:]...)
				break
			}
		}
	}
}

func (a *App) clearSnaps() {
	a.snaps = nil
	a.snapOrder = nil
	a.snapBytes = 0
}

// restoreSnap は履歴の doc に対応するページ状態が残っていれば、通信せずに画面を復元して true を返す。
func (a *App) restoreSnap(doc int, target string, pos core.Position) bool {
	if a.noCache || a.fetcher.cache == nil || doc == 0 {
		return false
	}
	snap, ok := a.snaps[doc]
	if withoutFragment(target) == themesURL {
		return false // 別のページで配色を切り替えたかもしれないので、作り直す
	}
	if !ok || withoutFragment(target) != withoutFragment(snap.res.FinalURL) {
		return false
	}
	w, _ := a.screen.Size()
	resCopy := *snap.res
	resCopy.FinalURL = target
	values, _ := cloneFormValues(snap.formValues, snap.page.Forms)
	if a.imagesEnabled() {
		if a.loadStyles(&resCopy, false); a.quit { // 画像が OFF の間に開いたページでは、まだ取得していない
			return false
		}
		w, _ = a.screen.Size()
	}

	numbered := a.imageShow
	a.imageShow = false
	var page *core.Page
	if snap.renderWidth == w && snap.contentOnly == pos.ContentOnly && snap.noImages == a.noImages && snap.wrapPre == a.wrapPre {
		page = snap.page
	} else {
		var err error
		page, err = renderResult(&resCopy, a.renderOptions(pos.ContentOnly, w, values))
		if err != nil {
			a.imageShow = numbered
			return false
		}
	}

	a.resetImages()
	a.contentOnly = pos.ContentOnly
	a.res, a.page, a.renderWidth = &resCopy, page, w
	a.endFind()
	a.formValues = values
	a.requestImages()
	a.setStatus("")
	if page.Simplified {
		a.setStatus(i18n.T("入れ子が深いため簡易表示（リンク不可）"))
	}
	if resCopy.StatusCode >= 400 {
		msg := fmt.Sprintf("HTTP %d %s", resCopy.StatusCode, http.StatusText(resCopy.StatusCode))
		if page.Simplified {
			msg = i18n.T("%s・簡易表示（リンク不可）", msg)
		}
		a.setError(msg)
	}
	a.scrollTo(pos)
	a.enterDefaultCursorMode()
	return true
}

func (a *App) resize() {
	a.invalidateImages()
	if a.digits != "" {
		a.cancelDigits()
	}
	if a.mode == modeEditor {
		a.revealCursor() // 小さくなりすぎても、書きかけの長い文章は捨てずに、広がるのを待つ
	} else if a.mode != modeView && !a.inputFits(a.mode) {
		dimension := a.inputMissingDimension(a.mode)
		a.leaveInput()
		a.setError(i18n.T("画面の%sが足りないため入力を取り消しました", dimension))
	}
	a.rerender()
}

// rerender は取得済みの本文を現在の幅・表示モードで描画し直す。
func (a *App) rerender() {
	if a.res == nil {
		return
	}
	w, _ := a.screen.Size()
	page, err := a.render(a.res, w, a.formValues)
	if err != nil {
		a.setError(i18n.T("表示に失敗しました: %v", err))
		return
	}
	pos := a.position()
	a.page, a.renderWidth = page, w
	a.requestImages()
	a.layoutImages()
	a.scrollTo(pos)
}

func renderResult(res *Result, opts core.RenderOptions) (*core.Page, error) {
	body := res.Body
	switch {
	case res.IsHTML():
	case isJSONType(res.ContentType):
		if formatted, ok := core.FormatJSON(body); ok {
			body = formatted
		}
		return textPage(body, opts.Width), nil
	case isXMLType(res.ContentType):
		feed, ok := core.ParseFeed(body)
		if !ok {
			return textPage(body, opts.Width), nil // フィードでない XML も、元の文字のまま読めるようにする
		}
		body = []byte(feedHTML(feed))
	default:
		return textPage(body, opts.Width), nil
	}
	opts.Stylesheets = res.styles
	// 今の "#..." を、href="" のリンクなどに引き継がない
	return core.RenderPage(bytes.NewReader(body), parseURLOr(withoutFragment(res.FinalURL), nil), opts)
}

// textPage はプレーンテキストを逐次処理し、表示資源の上限で打ち切る。
func textPage(body []byte, width int) *core.Page {
	body = bytes.TrimPrefix(body, []byte("\ufeff"))
	var lines []core.Line
	var b strings.Builder
	col, cells, zeroRun := 0, 0, 0
	wrapped := false // 今の行は、前の行を折り返した続き
	flush := func() {
		lines = append(lines, core.Line{Text: b.String(), Wrapped: wrapped})
		b.Reset()
		col, wrapped = 0, false
	}
	put := func(r rune) bool {
		w := core.RuneWidth(r)
		if width > 0 && w > width {
			return true
		}
		if w == 0 {
			if zeroRun >= core.MaxCombining {
				return true
			}
			zeroRun++
		} else {
			zeroRun = 0
		}
		if cells+w > core.MaxCells || cells >= core.MaxCells {
			return false
		}
		if width > 0 && col > 0 && col+w > width {
			flush()
			wrapped = true
			if len(lines) >= core.MaxLines {
				return false
			}
		}
		if width > 0 && col+w > width {
			return true
		}
		b.WriteRune(r)
		col += w
		cells += w
		return true
	}
	invalid := false
loop:
	for len(body) > 0 {
		r, size := utf8.DecodeRune(body)
		body = body[size:]
		if r == utf8.RuneError && size == 1 {
			if invalid {
				continue
			}
			invalid = true
		} else {
			invalid = false
		}
		switch {
		case r == '\r' || r == '\n':
			if r == '\r' && len(body) > 0 && body[0] == '\n' {
				body = body[1:]
			}
			flush()
			zeroRun = 0
			if len(lines) >= core.MaxLines || cells >= core.MaxCells {
				break loop
			}
		case r == '\t':
			for n := 8 - col%8; n > 0; n-- {
				if !put(' ') {
					break loop
				}
			}
		case unicode.IsControl(r):
		default:
			if !put(r) {
				break loop
			}
		}
	}
	if len(lines) < core.MaxLines {
		flush()
	}
	for len(lines) > 0 && lines[len(lines)-1].Text == "" {
		lines = lines[:len(lines)-1]
	}
	return &core.Page{Lines: lines}
}

// ---- 操作 ----

func (a *App) back() {
	if !a.history.CanBack() {
		a.digits = ""
		a.setStatus(i18n.T("戻れるページがありません"))
		return
	}
	a.leaveInput()
	doc := a.history.Doc()
	a.saveSnap()
	a.leavePage()
	u, _ := a.history.Back()
	if a.moveInPage(doc, u) {
		return
	}
	if a.restoreSnap(a.history.Doc(), u, a.history.Position()) {
		return
	}
	if !a.load(u) {
		a.history.Forward()
		return
	}
	a.scrollTo(a.history.Position())
	a.syncHistory()
	a.saveSnap()
}

func (a *App) forward() {
	if !a.history.CanForward() {
		a.digits = ""
		a.setStatus(i18n.T("進めるページがありません"))
		return
	}
	a.leaveInput()
	doc := a.history.Doc()
	a.saveSnap()
	a.leavePage()
	u, _ := a.history.Forward()
	if a.moveInPage(doc, u) {
		return
	}
	if a.restoreSnap(a.history.Doc(), u, a.history.Position()) {
		return
	}
	if !a.load(u) {
		a.history.Back()
		return
	}
	a.scrollTo(a.history.Position())
	a.syncHistory()
	a.saveSnap()
}

// reload は現在のページを再読込し、同じ URL の古いスナップショットを無効化する。
func (a *App) reload() {
	u, ok := a.history.Current()
	if !ok {
		a.digits = ""
		a.setStatus(i18n.T("再読込するページがありません"))
		return
	}
	a.leaveInput()
	a.reloadPage(u, a.fetchApproved(u, true), loadOptions{reloadImages: true})
}

// reloadPage は履歴の現在位置の u を fetch で読み直す。
func (a *App) reloadPage(u string, fetch fetchFunc, opts loadOptions) bool {
	base := withoutFragment(u)
	if !a.loadWith(u, fetch, opts) {
		return false
	}
	for doc, s := range a.snaps {
		if withoutFragment(s.res.FinalURL) == base {
			a.deleteSnap(doc)
		}
	}
	a.syncHistory()
	a.saveSnap()
	return true
}

func (a *App) clearCache() {
	a.digits = ""
	a.clearSnaps()
	a.imageCache.clear()
	if err := a.fetcher.cache.clear(); err != nil {
		a.setError(i18n.T("キャッシュの消去に失敗しました: %v", err))
		return
	}
	a.setStatus(i18n.T("キャッシュを消去しました"))
}

// syncHistory は読み直した後に、履歴の現在位置を、リダイレクト等で変わった表示中ページの最終URLに合わせる。
func (a *App) syncHistory() {
	a.history.NewDoc()
	if cur, ok := a.history.Current(); ok && a.res != nil && cur != a.res.FinalURL {
		a.history.ReplaceCurrent(a.res.FinalURL)
	}
}

func (a *App) toggle() {
	a.digits = ""
	atAnchor := a.position().AtAnchor
	a.contentOnly = !a.contentOnly
	a.rerender()
	a.scroll = 0
	if row, ok := a.anchorRow(); ok && atAnchor {
		a.scroll = row
	}
	if a.page != nil && a.page.Simplified {
		// リンクが使えない理由が分かるよう、切り替えても案内を残す。狭い画面で切れないよう先に書く
		if a.contentOnly {
			a.setStatus(i18n.T("簡易表示（リンク不可）・本文のみ"))
		} else {
			a.setStatus(i18n.T("簡易表示（リンク不可）・ページ全体"))
		}
		return
	}
	if a.contentOnly {
		a.setStatus(i18n.T("本文のみ表示に切り替えました"))
	} else {
		a.setStatus(i18n.T("ページ全体の表示に切り替えました"))
	}
}

// toggleWrap は <pre> の長い行を折り返すかどうかを切り替える。文字で描いた図は、折り返すと形が崩れるため。
func (a *App) toggleWrap() {
	a.digits = ""
	keep := a.keepPosition()
	a.wrapPre = !a.wrapPre
	a.rerender()
	keep()
	if a.wrapPre {
		a.setStatus(i18n.T("整形済みテキストの長い行を折り返します"))
	} else {
		a.setStatus(i18n.T("整形済みテキストの長い行を折り返しません"))
	}
}

func (a *App) follow(n int) {
	if a.page == nil || n < 1 || n > len(a.page.Links) {
		a.setError(i18n.T("リンク番号 %02d はありません", n))
		return
	}
	a.open(a.page.Links[n-1].URL)
}

func (a *App) requestQuit() {
	a.quit = true
}

func (a *App) execCommand(text string) {
	a.link = linkInfo{}
	cmd, err := core.ParseCommand(text)
	if err != nil {
		a.leaveInput()
		a.setError(err.Error())
		return
	}
	if cmd.Kind != core.CmdBack && cmd.Kind != core.CmdForward && cmd.Kind != core.CmdReload {
		a.leaveInput()
	}
	switch cmd.Kind {
	case core.CmdQuit:
		a.requestQuit()
	case core.CmdBack:
		a.back()
	case core.CmdForward:
		a.forward()
	case core.CmdReload:
		a.reload()
	case core.CmdSaveMarkdown:
		a.savePage(cmd.Value, ".md", a.pageMarkdown)
	case core.CmdSaveText:
		a.savePage(cmd.Value, ".txt", a.pageText)
	case core.CmdWatch:
		a.watchCommand(cmd)
	case core.CmdToggle:
		a.toggle()
	case core.CmdImage:
		a.setImages(cmd.Value == "on")
	case core.CmdImageShow:
		a.leaveInput()
		a.setImageNumbers(!a.imageShow)
	case core.CmdSource:
		a.openSource()
	case core.CmdTOC:
		a.openTOC()
	case core.CmdThemeList:
		a.openApproved(themesURL)
	case core.CmdTheme:
		a.switchTheme(cmd.Value)
	case core.CmdWrap:
		a.toggleWrap()
	case core.CmdBookmark:
		a.addBookmark(cmd.Value)
	case core.CmdBookmarks:
		a.openApproved(bookmarksURL)
	case core.CmdHistory:
		a.openVisits(cmd.Value)
	case core.CmdClearHistory:
		a.clearVisits()
	case core.CmdUnbookmark:
		a.removeBookmark(cmd.Link)
	case core.CmdURL:
		a.showLinkURL(cmd.Link)
	case core.CmdExternal:
		a.openExternal(cmd.Link)
	case core.CmdDownload:
		a.downloadCommand(cmd)
	case core.CmdCopy:
		a.copyURL(cmd.Link)
	case core.CmdFind:
		a.findText(cmd.Value)
	case core.CmdOpen:
		if err := a.openInput(cmd.URL); err != nil {
			a.setError(err.Error())
		}
	case core.CmdFollow:
		a.follow(cmd.Link)
	case core.CmdField:
		a.activateField(cmd.Field)
	case core.CmdFill:
		a.fillField(cmd.Field, cmd.Value)
	case core.CmdSubmit:
		a.submitForm(cmd.Form)
	case core.CmdClearCache:
		a.clearCache()
	case core.CmdHelp:
		a.openApproved(helpURL)
	}
}

// ---- スクロール ----

// layout は画面幅と本文エリアの行範囲 [top, bottom) を返す。
func (a *App) layout() (w, top, bottom int) {
	w, h := a.screen.Size()
	top = 1
	if a.mode == modeURL || a.mode == modeConfirm {
		top = 2
	}
	bottom = h - 1
	if a.mode == modeCommand {
		bottom = h - 2 - a.candidateRows()
	}
	if a.mode == modeField || a.mode == modeFind {
		bottom = h - 2
	}
	return w, top, max(bottom, top)
}

func (a *App) bodyHeight() int {
	_, top, bottom := a.layout()
	return bottom - top
}

// loadPageOverlap は設定ファイルの [ui] page_overlap を読み込む。読めなければ既定のままにする。
func (a *App) loadPageOverlap() {
	src, err := a.bookmarks.read(a.bookmarks.path)
	if err != nil {
		return
	}
	if n, err := core.ParsePageOverlap(src); err == nil {
		a.pageOverlap = n
	}
}

// loadShowRuby は設定ファイルの [ui] show_ruby を読み込む。読めなければ既定のままにする。
func (a *App) loadShowRuby() {
	src, err := a.bookmarks.read(a.bookmarks.path)
	if err != nil {
		return
	}
	if show, err := core.ParseShowRuby(src); err == nil {
		a.hideRuby = !show
	}
}

// pageStep は1回のページ送りで動かす行数を返す。読んでいた場所を見失わないよう、前の画面の pageOverlap 行を残す。
// 残す行が画面の高さ以上でも、1行は進む。
func (a *App) pageStep() int {
	return max(a.bodyHeight()-a.pageOverlap, 1)
}

func (a *App) scrollTop() {
	a.scroll = 0
	a.heading = headingMark{}
}

// scrollPage は本文を1画面分、direction が正なら下へ、負なら上へ送る。
func (a *App) scrollPage(direction int) {
	a.heading = headingMark{} // scrollBy と同じ理由。残す行があると、動かす行数は画面の高さより小さくなる
	a.scrollBy(direction * a.pageStep())
}

func (a *App) scrollBy(n int) {
	if height := a.bodyHeight(); n <= -height || n >= height {
		a.heading = headingMark{} // 端で画面が動かなくても、見出しの移動は画面の先頭から数え直す
	}
	a.scroll += n
	a.clampScroll()
}

func (a *App) clampScroll() {
	a.scroll = min(a.scroll, a.rowCount()-a.bodyHeight())
	a.scroll = max(a.scroll, 0)
}

// ---- 入力モード ----

func (a *App) enterURLMode() {
	a.enterInput(modeURL)
}

// editURL は、表示中のページの URL を入れて URL の入力欄を開く。
func (a *App) editURL() {
	var current string
	if a.res != nil {
		if _, builtin := builtinName(a.res.FinalURL); !builtin {
			current = a.res.FinalURL
		}
	}
	if displayURL(current) != current {
		// そのまま出すとパスワードが見え、伏字にすると "****" を本物の値として送ってしまう
		a.setError(i18n.T("認証情報を含む URL は編集できません"))
		return
	}
	text := []rune(current)
	if len(text) > maxInputRunes {
		a.setError(i18n.T("入力は %d 文字までです", maxInputRunes))
		return
	}
	a.enterInput(modeURL)
	if a.mode == modeURL {
		a.input, a.cursor = text, len(text)
	}
}

func (a *App) enterCommandMode() {
	a.enterInput(modeCommand)
}

// inputFits は画面の高さが m の入力欄を描ける大きさかどうかを返す（draw の条件と揃える）。
func (a *App) inputFits(m mode) bool {
	w, h := a.screen.Size()
	switch m {
	case modeURL, modeField, modeFind, modeTOC, modeImage:
		return h > 2 && w >= 8
	case modeCommand:
		return h > 3 && w >= 4
	case modeConfirm:
		return h > 2 && w >= a.confirmWidth()
	case modeEditor:
		return h > 2 && w >= minEditorWidth
	}
	return true
}

func (a *App) inputMissingDimension(m mode) string {
	w, _ := a.screen.Size()
	if ((m == modeURL || m == modeField || m == modeFind || m == modeTOC || m == modeImage) && w < 8) || (m == modeCommand && w < 4) || (m == modeConfirm && w < a.confirmWidth()) || (m == modeEditor && w < minEditorWidth) {
		return i18n.T("幅")
	}
	return i18n.T("高さ")
}

// enterInput は入力モード m に入る。すでに m にいるなら入力内容とカーソルを保つ。
// 入力欄を描けない高さなら、見えないまま入力を受け付けないよう入力モードに入らない。
func (a *App) enterInput(m mode) {
	if a.digits != "" {
		a.cancelDigits()
	}
	if !a.inputFits(m) {
		a.setError(i18n.T("画面の%sが足りないため入力欄を表示できません", a.inputMissingDimension(m)))
		return
	}
	if a.mode == m {
		return
	}
	a.mode = m
	a.sel = nil
	a.pending, a.pendingPost = core.Target{}, nil
	a.input, a.cursor = nil, 0
	a.inputTruncated = false
	a.inputs.reset()
}

func (a *App) leaveInput() {
	a.digits = ""
	a.mode = modeView
	a.pending, a.pendingPost, a.pendingDownload = core.Target{}, nil, ""
	a.input, a.cursor = nil, 0
	a.editor = editor{}
	a.completion = completion{}
	a.toc = tocState{}
	a.viewing = core.Image{}
	a.inputs.reset()
	a.clampScroll()
}

func (a *App) submitInput() {
	if a.inputTruncated {
		a.setError(i18n.T("入力が上限を超えました。入力を消してから入力し直してください"))
		return
	}
	text := string(a.input)
	a.inputs.reset()
	a.remember(a.mode, text)
	switch a.mode {
	case modeField:
		a.commitField(text)
	case modeURL:
		if err := a.openInput(text); err != nil {
			if strings.ContainsAny(text, "@＠") || core.ContainsDecodedCredentials(text) {
				a.input, a.cursor = nil, 0
				a.setError(i18n.T("%v。入力し直してください", err))
			} else {
				a.setError(err.Error())
			}
		}
	case modeFind:
		a.leaveInput()
		a.findText(text)
	case modeCommand:
		if strings.TrimSpace(text) == "" {
			a.leaveInput()
			return
		}
		a.execCommand(text)
	}
}

// ---- キー入力 ----

func (a *App) handleKey(ev *tcell.EventKey) {
	a.link = linkInfo{}
	if a.paste.active && a.pasteKey(ev) {
		return
	}
	if a.mode == modeConfirm && ev.Key() != tcell.KeyCtrlQ {
		a.handleConfirmKey(ev)
		return
	}
	if a.mode == modeEditor {
		a.handleEditorKey(ev)
		return
	}
	if a.mode == modeImage {
		a.handleImageKey(ev)
		return
	}
	// 編集画面・画像の拡大・確認のほかは、どのモードでも有効なキー
	switch ev.Key() {
	case tcell.KeyCtrlQ:
		a.requestQuit()
		return
	case tcell.KeyCtrlL:
		a.enterURLMode()
		return
	case tcell.KeyCtrlP:
		a.back()
		return
	case tcell.KeyCtrlN:
		a.forward()
		return
	case tcell.KeyCtrlR:
		a.reload()
		return
	case tcell.KeyCtrlT:
		a.toggle()
		return
	case tcell.KeyCtrlG:
		a.digits = ""
		a.toggleImages()
		return
	case tcell.KeyEscape:
		switch {
		case a.mode == modeCommand:
			a.setStatus(i18n.T("コマンドを取り消しました"))
		case a.mode == modeURL:
			a.setStatus(i18n.T("URL入力を取り消しました")) // 無効な URL のエラー表示を残さない
		case a.mode == modeTOC:
			a.setStatus(i18n.T("目次を閉じました"))
		case a.mode == modeField:
			a.setStatus(i18n.T("欄の編集を取り消しました"))
		case a.mode == modeFind:
			a.setStatus(i18n.T("検索の入力を取り消しました"))
		case a.digits != "":
			a.cancelDigits()
		case a.selecting() != nil:
			a.cancelSelection()
		case a.find.query != "":
			a.endFind()
			a.setStatus(i18n.T("検索を終えました"))
		case a.imageShow:
			a.setImageNumbers(false)
		case a.mode == modeView && a.watch != nil:
			a.cancelWatch()
		}
		a.leaveInput()
		return
	}

	if a.mode == modeView {
		a.handleViewKey(ev)
	} else if a.mode == modeTOC {
		a.handleTOCKey(ev)
	} else {
		a.handleInputKey(ev)
	}
}

func (a *App) handleViewKey(ev *tcell.EventKey) {
	if a.digits != "" {
		if strings.HasPrefix(a.digits, "F") {
			a.handleFieldNumberKey(ev)
		} else if strings.HasPrefix(a.digits, "m") {
			a.handleImageNumberKey(ev)
		} else if d, ok := digitOf(ev); ok {
			a.inputDigit(d)
		} else {
			a.cancelDigits()
		}
		return
	}

	if a.imageShow && ev.Key() == tcell.KeyRune && (ev.Rune() == 'm' || ev.Rune() == 'ｍ') {
		a.startImageNumber()
		return
	}
	if a.selecting() != nil {
		a.handleSelectKey(ev)
		return
	}

	switch ev.Key() {
	case tcell.KeyUp:
		a.scrollBy(-1)
	case tcell.KeyDown:
		a.scrollBy(1)
	case tcell.KeyPgUp:
		a.scrollPage(-1)
	case tcell.KeyPgDn:
		a.scrollPage(1)
	case tcell.KeyHome:
		a.scrollTop()
	case tcell.KeyEnd:
		a.scrollBy(1 << 30)
	case tcell.KeyLeft:
		a.back()
	case tcell.KeyRight:
		a.forward()
	case tcell.KeyRune:
		if d, ok := digitOf(ev); ok {
			a.inputDigit(d)
			return
		}
		switch ev.Rune() {
		case 'k':
			a.scrollBy(-1)
		case 'j':
			a.scrollBy(1)
		case 'h':
			a.scrollPage(-1)
		case 'l', ' ':
			a.scrollPage(1)
		case 'g':
			a.scrollTop()
		case ']':
			a.moveHeading(1)
		case '[':
			a.moveHeading(-1)
		case 'G':
			a.scrollBy(1 << 30)
		case 'b':
			a.back()
		case 'n':
			if a.find.query != "" { // 検索中だけは、次の候補への移動に使う
				a.moveMatch(1)
			} else {
				a.forward()
			}
		case 'N':
			if a.find.query != "" {
				a.moveMatch(-1)
			}
		case '/', '／':
			a.enterInput(modeFind)
		case ':', '：':
			a.enterCommandMode()
		case 'i':
			a.enterURLMode()
		case 'u':
			a.editURL()
		case 'w':
			a.toggleWrap()
		case 'f', 'F':
			a.startFieldNumber()
		case 'a':
			a.startCursor()
		case 'v', 'V':
			a.startSelection(ev.Rune() == 'V')
		case 'q':
			a.requestQuit()
		}
	}
}

// cancelDigits はリンクや欄の番号の入力をやめる。
func (a *App) cancelDigits() {
	if strings.HasPrefix(a.digits, "F") {
		a.setStatus(i18n.T("欄の番号の入力を取り消しました"))
	} else if strings.HasPrefix(a.digits, "m") {
		a.setStatus(i18n.T("画像の番号の入力を取り消しました"))
	} else {
		a.setStatus(i18n.T("リンク番号の入力を取り消しました"))
	}
	a.digits = ""
}

// inputDigit はリンク番号の数字を1つ受け取り、画面の番号と同じ桁数がそろったらリンクを開く。
func (a *App) inputDigit(d rune) {
	a.digits += string(d)
	want := 2
	if a.page != nil {
		want = max(want, a.page.LinkDigits)
	}
	if len(a.digits) < want {
		a.setStatus(i18n.T("リンク番号: %s_", a.digits))
		return
	}
	n, _ := strconv.Atoi(a.digits) // digitOf が返すのは '0'〜'9' だけなので失敗しない
	a.digits = ""
	a.follow(n)
}

// digitOf は数字キー（全角数字を含む）なら '0'〜'9' を返す。
func digitOf(ev *tcell.EventKey) (rune, bool) {
	if ev.Key() != tcell.KeyRune {
		return 0, false
	}
	r := ev.Rune()
	switch {
	case r >= '0' && r <= '9':
		return r, true
	case r >= '０' && r <= '９':
		return r - '０' + '0', true
	}
	return 0, false
}

func (a *App) handleInputKey(ev *tcell.EventKey) {
	if a.mode == modeCommand {
		switch ev.Key() {
		case tcell.KeyTab:
			a.complete(1)
			return
		case tcell.KeyBacktab:
			a.complete(-1)
			return
		}
	}
	a.completion = completion{}
	switch ev.Key() {
	case tcell.KeyEnter:
		a.submitInput()
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if a.cursor > 0 {
			a.input = append(a.input[:a.cursor-1], a.input[a.cursor:]...)
			a.cursor--
		}
	case tcell.KeyDelete:
		if a.cursor < len(a.input) {
			a.input = append(a.input[:a.cursor], a.input[a.cursor+1:]...)
		}
	case tcell.KeyLeft:
		a.cursor = max(a.cursor-1, 0)
	case tcell.KeyRight:
		a.cursor = min(a.cursor+1, len(a.input))
	case tcell.KeyUp:
		a.recall(1)
	case tcell.KeyDown:
		a.recall(-1)
	case tcell.KeyHome, tcell.KeyCtrlA:
		a.cursor = 0
	case tcell.KeyEnd, tcell.KeyCtrlE:
		a.cursor = len(a.input)
	case tcell.KeyCtrlU:
		a.input, a.cursor = nil, 0
	case tcell.KeyRune:
		a.insertInput([]rune{ev.Rune()})
	}
	if len(a.input) == 0 {
		a.inputTruncated = false
	}
}

// ---- マウス ----

func (a *App) handleMouse(ev *tcell.EventMouse) {
	btn := ev.Buttons()
	pressed := btn&tcell.Button1 != 0 && a.prevButtons&tcell.Button1 == 0
	if btn&(tcell.WheelUp|tcell.WheelDown) != 0 {
		btn |= a.prevButtons & tcell.Button1 // ホイールの知らせには、押したままのボタンが含まれない
	}
	a.prevButtons = btn
	if a.paste.active {
		return // 貼り付けた文字を入れる先が、途中で変わらないようにする
	}
	if a.mode == modeEditor {
		a.handleEditorMouse(ev, pressed)
		return
	}
	if a.mode == modeImage {
		a.drag = mouseDrag{}
		if pressed {
			a.clickHit(ev.Position())
		}
		return
	}
	if a.mode == modeTOC {
		a.drag = mouseDrag{}
		a.handleTOCMouse(ev, pressed)
		return
	}
	if btn != tcell.ButtonNone {
		a.link = linkInfo{}
	}
	switch {
	case btn&tcell.WheelUp != 0:
		a.scrollBy(-3)
	case btn&tcell.WheelDown != 0:
		a.scrollBy(3)
	case pressed:
		x, y := ev.Position()
		if _, top, bottom := a.layout(); a.page != nil && len(a.page.Lines) > 0 && y >= top && y < bottom {
			a.pressBody(x, y)
		} else {
			a.drag = mouseDrag{}
			a.click(x, y)
		}
	case a.drag.down && btn&tcell.Button1 != 0:
		a.dragBody(ev.Position())
	case a.drag.down:
		a.releaseBody()
	case btn == tcell.ButtonNone:
		a.hover(ev.Position())
	}
}

// clickHit は画面の (x, y) にあるボタンなどを働かせる。なければ false を返す。
func (a *App) clickHit(x, y int) bool {
	for _, h := range a.hits {
		if y == h.y && x >= h.x0 && x < h.x1 {
			h.fn()
			return true
		}
	}
	return false
}

func (a *App) click(x, y int) {
	if a.clickHit(x, y) {
		return
	}
	if n := a.imageAt(x, y); n > 0 {
		a.openImage(n)
		return
	}
	if n := a.linkAt(x, y); n > 0 {
		a.follow(n)
		return
	}
	if n := a.fieldAt(x, y); n > 0 {
		a.activateField(n)
	}
}

// lineAt は画面の y 行目に出ている本文の行を返す。本文の外や画像の上なら false を返す。
func (a *App) lineAt(y int) (int, bool) {
	_, top, bottom := a.layout()
	if a.page == nil || y < top || y >= bottom {
		return 0, false
	}
	i, place, _ := a.rowAt(a.scroll + y - top)
	return i, place < 0 && i < len(a.page.Lines)
}

// linkAt は画面の (x, y) にあるリンクの番号を返す。なければ 0。
func (a *App) linkAt(x, y int) int {
	i, ok := a.lineAt(y)
	if !ok {
		return 0
	}
	spans, ok := a.drawnLinks[y]
	if !ok {
		spans = a.page.Lines[i].Links
	}
	for _, sp := range spans {
		if x >= sp.Start && x < sp.End {
			return sp.Index
		}
	}
	return 0
}

// fieldAt は画面の (x, y) にあるフォームの欄の番号を返す。なければ 0。
func (a *App) fieldAt(x, y int) int {
	i, ok := a.lineAt(y)
	if !ok {
		return 0
	}
	spans, ok := a.drawnFields[y]
	if !ok {
		spans = a.page.Lines[i].Fields
	}
	for _, sp := range spans {
		if x >= sp.Start && x < sp.End {
			return sp.Index
		}
	}
	return 0
}

// ---- 描画 ----

func (a *App) draw() {
	s := a.screen
	// 何も描かない場所も、テーマの背景にする。Clear は端末の色で消すので使わない
	s.SetStyle(a.theme.text) // 大きさが変わって端末の画面を消すときの色
	s.Fill(' ', a.theme.text)
	s.HideCursor()
	a.hits = a.hits[:0]
	a.drawnLinks = make(map[int][]core.LinkSpan)
	a.drawnFields = make(map[int][]core.LinkSpan)
	a.regions = nil
	a.clampScroll()

	w, top, bottom := a.layout()
	_, h := s.Size()

	if a.mode == modeEditor {
		a.drawEditor(w, h)
		a.show()
		return
	}
	if a.mode == modeImage {
		a.drawImageView(w, h)
		a.show()
		return
	}

	a.fillRow(0, w, a.theme.topBar)
	a.drawText(0, 0, w, a.loadingMark()+a.topBarText(), a.theme.topBar)

	if a.mode == modeURL && a.inputFits(modeURL) {
		a.drawInput(1, w, "URL> ")
	}
	if a.mode == modeConfirm && a.inputFits(modeConfirm) {
		a.drawText(0, 1, w, a.confirmText(w), a.theme.prompt)
	}
	if a.mode == modeTOC {
		a.drawTOC(top, bottom, w)
	} else {
		a.drawBody(top, bottom, w)
	}
	a.showSelectionCursor(top, bottom, w)
	if a.mode == modeCommand && a.inputFits(modeCommand) {
		a.drawCandidates(h-2-a.candidateRows(), w)
		a.drawInput(h-2, w, ":")
	}
	if a.mode == modeField && a.inputFits(modeField) {
		a.drawInput(h-2, w, a.fieldPrompt(w))
	}
	if a.mode == modeFind && a.inputFits(modeFind) {
		a.drawInput(h-2, w, "/")
	}
	if h > 1 {
		a.drawBottomBar(h-1, w)
	}
	a.show()
}

func (a *App) topBarText() string {
	if a.onStartPage() {
		return "kt-browser" // 入力の案内は、ページの中にある
	}
	if a.res == nil {
		return "kt-browser | " + i18n.T("URLか検索語句を入力してください")
	}
	if name, ok := builtinName(a.res.FinalURL); ok {
		switch name {
		case helpName:
			name = i18n.T("ヘルプ")
		case bookmarksName:
			name = i18n.T("ブックマーク")
		case themesName:
			name = i18n.T("配色の一覧")
		case stdinName:
			if a.page != nil && a.page.Title != "" {
				return redactAuthorities(a.page.Title) + " | " + i18n.T("標準入力")
			}
			name = i18n.T("標準入力")
		}
		if a.onVisits() {
			name = i18n.T("閲覧履歴")
		}
		return "kt-browser | " + name
	}
	title := "KTB"
	if a.page != nil && a.page.Title != "" {
		title = a.page.Title
	}
	return redactAuthorities(title) + " | " + displayURL(a.res.FinalURL)
}

// rowWriter は1行に左から文字を描く。幅0の文字（結合濁点 U+3099 など）は捨てずに、
// 直前のセルへ結合文字として付ける。行頭の結合文字は次に描く文字のセルに付けるので、
// 描画位置は core 側の表示幅（結合文字は幅0）と一致する。
// 例外として、結合文字だけの行（付ける先の文字がないまま行が終わる場合）は空白を土台にして
// 1桁使うので、その行に限り描画位置が core 側の表示幅より1桁ずれる。
// 1セルに付ける結合文字は core.MaxCombining 個までとし、超えた分は描かない。
//
// 結合文字を足すたびにセルを描き直すと、tcell が結合文字列全体をコピーするため結合文字の多い
// セルで二乗時間になる。そこで描画中のセル（主文字・結合文字・スタイル）を手元に保持し、
// 次のセルへ進むときと finish のときに一度だけ SetContent する。描き終えたら finish を呼ぶ。
type rowWriter struct {
	screen tcell.Screen
	x, y   int // 次に描く位置
	maxX   int // この桁の手前まで描く

	// 描画中でまだ SetContent していないセル。hasMain が false のときの comb は、
	// 行頭にあってまだ付ける先のない結合文字（style は最初の結合文字のスタイル）。
	hasMain bool
	cellX   int
	main    rune
	comb    []rune
	style   tcell.Style
}

func (a *App) newRowWriter(x, y, maxX int) *rowWriter {
	return &rowWriter{screen: a.screen, x: x, y: y, maxX: maxX}
}

// put は r を描く。右端に収まらないときは描かずに false を返す。
func (w *rowWriter) put(r rune, style tcell.Style) bool {
	if unicode.IsControl(r) {
		return true
	}
	if r == placeholder {
		r = unicode.ReplacementChar // ページの文字で画像の表示を偽装させない（幅は同じ）
	}
	rw := core.RuneWidth(r)
	if rw == 0 {
		if len(w.comb) >= core.MaxCombining {
			return true // 1セルに付ける結合文字は core.MaxCombining 個まで
		}
		if w.hasMain {
			w.comb = append(w.comb, r)
			return true
		}
		if !unicode.In(r, unicode.Mn, unicode.Me) {
			return true // 行頭のゼロ幅スペースなどの書式文字は描かない
		}
		// 行頭の結合文字は付ける先がないので、次に描く文字のセルに付けるまで保留する。
		// tcell は幅0の文字をセルの主文字にすると空白として扱うため、主文字にはしない。
		if len(w.comb) == 0 {
			w.style = style
		}
		w.comb = append(w.comb, r)
		return true
	}
	if w.x+rw > w.maxX {
		w.flushCell()
		w.comb = nil // 付ける先の文字を描けないので、保留中の結合文字も描かない
		return false
	}
	w.flushCell()
	// 保留中の結合文字（行頭の場合）はこの文字のセルに付く
	w.hasMain, w.cellX, w.main, w.style = true, w.x, r, style
	w.x += rw
	return true
}

// flushCell は描画中のセルがあれば SetContent して、次のセルに備える。
func (w *rowWriter) flushCell() {
	if !w.hasMain {
		return
	}
	w.screen.SetContent(w.cellX, w.y, w.main, w.comb, w.style)
	w.hasMain, w.comb = false, nil
}

// finish は描画中のセルを描く。保留中の結合文字が残っていれば（行が結合文字だけで終わる場合）、
// 空白を土台にして1桁で描く。
func (w *rowWriter) finish() {
	if w.hasMain {
		w.flushCell()
		return
	}
	if len(w.comb) > 0 && w.x+1 <= w.maxX {
		w.hasMain, w.cellX, w.main = true, w.x, ' '
		w.x++
		w.flushCell()
	}
	w.comb = nil
}

// drawText は s を (x, y) から maxX 桁の手前まで描き、描き終えた桁を返す。収まらない部分は省略する。
func (a *App) drawText(x, y, maxX int, s string, style tcell.Style) int {
	w := a.newRowWriter(x, y, maxX)
	for _, r := range s {
		if !w.put(r, style) {
			break
		}
	}
	w.finish()
	return w.x
}

func (a *App) fillRow(y, w int, style tcell.Style) {
	for x := 0; x < w; x++ {
		a.screen.SetContent(x, y, ' ', nil, style)
	}
}

func (a *App) addHit(y, x0, x1 int, fn func()) {
	if x1 > x0 {
		a.hits = append(a.hits, hitArea{y: y, x0: x0, x1: x1, fn: fn})
	}
}

func (a *App) drawBody(top, bottom, w int) {
	if a.page == nil {
		return
	}
	a.updateFind()
	for y := top; y < bottom; y++ {
		i, place, row := a.rowAt(a.scroll + y - top)
		if place >= 0 {
			a.drawImageRow(y, place, row)
			continue
		}
		if i >= len(a.page.Lines) {
			break
		}
		marks := a.findMarks(i)
		if mark, ok := a.selectionMark(i); ok {
			marks = append([]findMark{mark}, marks...)
		}
		a.drawLine(y, w, a.page.Lines[i], marks...)
	}
}

// headingStyle は既定の配色での、見出しの行のスタイルを返す。基本の16色は端末の配色によって地の色に埋もれるので、
// 配色の影響を受けにくい256色のほうから選ぶ。上部バーの紺とも見分けられる色にする。
func headingStyle(level int) tcell.Style {
	color := tcell.PaletteColor(240) // <h3> 以降は灰色
	switch level {
	case 1:
		color = tcell.PaletteColor(125) // 赤紫
	case 2:
		color = tcell.PaletteColor(30) // 青緑
	}
	return tcell.StyleDefault.Background(color).Foreground(tcell.PaletteColor(231)).Bold(true)
}

// drawLine は1行を描く。リンク範囲は青＋下線、先頭のリンク番号 "01" は強調表示にする。
// 見出しの行は太字にし、レベルごとの背景色を右端まで付ける。
// drawLine は line を描く。marks は検索で見つかった範囲で、選択範囲があれば先頭に入れる。
func (a *App) drawLine(y, w int, line core.Line, marks ...findMark) {
	var sel findMark
	if len(marks) > 0 && marks[0].selected {
		sel, marks = marks[0], marks[1:]
	}
	text, link, linkLabel, inputField, inputLabel := a.theme.text, a.theme.link, a.theme.linkLabel, a.theme.field, a.theme.fieldLabel
	if line.Heading > 0 {
		level := headingIndex(line.Heading)
		text = a.theme.heading[level]
		link = text.Foreground(a.theme.headingLink[level]).Underline(true)
		inputField = text.Underline(true)
		inputLabel = a.theme.fieldLabel.Reverse(true) // <h2> の帯と見分けやすくするため反転する
	}
	rw := a.newRowWriter(0, y, w)
	image := 0 // 次に描画する可能性のある画像の番号の範囲
	field := 0 // 次に描画する可能性のある欄の範囲
	fieldLabelEnd := -1
	span := 0      // 次に描画する可能性のあるリンク範囲
	labelEnd := -1 // リンク番号部分の終わりの桁
	for _, r := range line.Text {
		if core.RuneWidth(r) == 0 {
			// 結合文字は直前のセルのスタイルを引き継ぐ。
			if !rw.put(r, text) {
				break
			}
			continue
		}
		col := rw.x
		for span < len(line.Links) && col >= line.Links[span].End {
			span++
			labelEnd = -1
		}
		active := span < len(line.Links) && col >= line.Links[span].Start
		if active && col == line.Links[span].Start {
			sp := line.Links[span]
			labelEnd = sp.Start + sp.Label // 本文が番号と同じ数字で始まることもあるので、文字では見分けない
		}
		for field < len(line.Fields) && col >= line.Fields[field].End {
			field++
			fieldLabelEnd = -1
		}
		inField := field < len(line.Fields) && col >= line.Fields[field].Start
		if inField && col == line.Fields[field].Start {
			sp := line.Fields[field]
			fieldLabelEnd = col + sp.Label
		}
		for image < len(line.Images) && col >= line.Images[image].End {
			image++
		}
		inImage := image < len(line.Images) && col >= line.Images[image].Start
		style := text
		switch {
		case inField && col < fieldLabelEnd || inImage:
			style = inputLabel
		case inField:
			style = inputField
		case active && col < labelEnd:
			style = linkLabel
		case active:
			style = link
		}
		for len(marks) > 0 && col >= marks[0].end {
			marks = marks[1:]
		}
		if len(marks) > 0 && col >= marks[0].start {
			style = a.theme.match
			if marks[0].current {
				style = a.theme.currentMatch
			}
		}
		// 番号はコピーしないので、選択しているようには見せない
		if label := inImage || inField && col < fieldLabelEnd || active && col < labelEnd; !label && col >= sel.start && col < sel.end {
			style = a.theme.selection
		}
		if !rw.put(r, style) {
			break
		}
	}
	rw.finish()
	if line.Heading > 0 {
		for x := rw.x; x < w; x++ {
			a.screen.SetContent(x, y, ' ', nil, text)
		}
	}
	if a.drawnLinks == nil {
		a.drawnLinks = make(map[int][]core.LinkSpan)
	}
	if a.drawnFields == nil {
		a.drawnFields = make(map[int][]core.LinkSpan)
	}
	a.drawnLinks[y] = clipSpans(line.Links, rw.x)
	a.drawnFields[y] = clipSpans(line.Fields, rw.x)
}

// clipSpans は x 桁の手前まで描けた範囲だけを残す。
func clipSpans(spans []core.LinkSpan, x int) []core.LinkSpan {
	var drawn []core.LinkSpan
	for _, sp := range spans {
		sp.End = min(sp.End, x)
		if sp.Start < sp.End {
			drawn = append(drawn, sp)
		}
	}
	return drawn
}

func (a *App) drawInput(y, w int, prompt string) {
	x := a.drawText(0, y, w, prompt, a.theme.prompt)
	input := a.shownInput()
	avail := w - x - 1 // 末尾にカーソル分の1桁を残す
	if avail < 1 {
		return
	}
	// カーソルから逆向きに1回たどり、カーソルまでが avail 桁に収まる最も前の位置から表示する
	start, used := a.cursor, 0
	for start > 0 {
		cw := core.RuneWidth(input[start-1])
		if used+cw > avail {
			break
		}
		used += cw
		start--
	}
	// 開始位置が結合文字（幅0）だと、付ける先の基底文字を描かないまま後ろの文字に付いてしまうので、
	// 次の基底文字の境界まで進める
	for start > 0 && start < len(input) && core.RuneWidth(input[start]) == 0 {
		start++
	}
	rw := a.newRowWriter(x, y, w)
	cursorX := -1
	if a.cursor < start {
		cursorX = x // カーソルが読み飛ばした結合文字の位置にあるなら表示の先頭に置く
	}
	for i, r := range input[start:] {
		if start+i == a.cursor {
			cursorX = rw.x
		}
		if !rw.put(r, a.theme.text) {
			break
		}
	}
	rw.finish()
	if cursorX < 0 {
		cursorX = rw.x
	}
	a.screen.ShowCursor(min(cursorX, w-1), y)
}

// 下部バーの幅による描き分け。narrowBarWidth 未満の幅では、状態メッセージの領域を残すため
// ボタンを短縮形で描く。さらに tinyBarWidth 未満で状態メッセージがあるときは、ボタン列を描かず
// 状態メッセージとモード表示を先頭から描く。
const (
	narrowBarWidth = 110
	tinyBarWidth   = 56
)

func (a *App) drawBottomBar(y, w int) {
	a.fillRow(y, w, a.theme.bar)
	if (a.status != "" || a.shownLink() > 0) && w < tinyBarWidth {
		x := a.drawStatus(0, y, w)
		a.addHit(y, 0, x, func() {
			a.digits = ""
			a.link = linkInfo{}
			a.setStatus("")
		})
		x = a.drawText(x, y, w, " ", a.theme.bar)
		x = a.drawModeLabel(x, y, w)
		a.drawPosition(x, y, w)
		return
	}
	cursorLabel := i18n.T("[a]カーソル")
	if s := a.selecting(); s != nil && !s.active {
		cursorLabel = i18n.T("[a]カーソルON")
	}
	buttons := []struct {
		label, short string
		enabled      bool
		fn           func()
	}{
		{i18n.T("[←]戻る"), "[←]", a.history.CanBack(), a.back},
		{i18n.T("[i]URL"), "[i]", true, a.enterURLMode},
		{cursorLabel, "[a]", true, a.toggleCursorMode},
		{i18n.T("[:]コマンド"), "[:]", true, a.enterCommandMode},
		{i18n.T("[q]終了"), "[q]", true, a.requestQuit},
	}
	narrow := w < narrowBarWidth
	x := 0
	for i, b := range buttons {
		if i > 0 {
			x = a.drawText(x, y, w, " ", a.theme.bar)
		}
		style := a.theme.bar
		if !b.enabled {
			style = a.theme.barDisabled
		}
		label := b.label
		if narrow {
			label = b.short
		}
		x0 := x
		x = a.drawText(x, y, w, label, style)
		if b.enabled {
			a.addHit(y, x0, x, b.fn)
		}
	}

	x = a.drawText(x, y, w, " ", a.theme.bar)
	x = a.drawModeLabel(x, y, w)
	if a.status != "" || a.shownLink() > 0 {
		x = a.drawText(x, y, w, " ", a.theme.bar)
		x = a.drawStatus(x, y, w)
	}
	a.drawPosition(x, y, w)
}

// drawPosition は読んでいる位置を "35%" のように右端に描く。x より左は描画済みで、空きがなければ描かない。
// 1画面に収まるページでは、どこを読んでいるかは明らかなので描かない。
func (a *App) drawPosition(x, y, w int) {
	last := a.rowCount() - a.bodyHeight() // 末尾まで進めたときの scroll
	if a.page == nil || last <= 0 {
		return
	}
	text := fmt.Sprintf("%d%%", a.scroll*100/last)
	if left := w - len(text); left > x {
		a.drawText(left, y, w, text, a.theme.bar)
	}
}

// drawModeLabel は表示モード（クリックで切り替え）を x から描き、描き終えた桁を返す。
func (a *App) drawModeLabel(x, y, w int) int {
	label := i18n.T("[ページ全体]")
	if a.contentOnly {
		label = i18n.T("[本文のみ]")
	}
	x0 := x
	x = a.drawText(x, y, w, label, a.theme.bar)
	a.addHit(y, x0, x, a.toggle)
	if a.gfx != nil && a.noImages {
		x0 = x
		x = a.drawText(x, y, w, i18n.T("[画像OFF]"), a.theme.bar)
		a.addHit(y, x0, x, a.toggleImages)
	}
	if a.watch != nil {
		x0 = x
		x = a.drawText(x, y, w, a.watchLabel(), a.theme.bar)
		a.addHit(y, x0, x, a.cancelWatch)
	}
	return x
}

// drawStatus は状態メッセージ（リンクの URL を見せる間は URL）を x から右端まで描く。収まらない部分は省略する。
func (a *App) drawStatus(x, y, w int) int {
	if n := a.shownLink(); n > 0 {
		return a.drawText(x, y, w, a.linkText(n, w-x), a.theme.bar)
	}
	style := a.theme.bar
	if a.statusErr {
		style = a.theme.barError
	}
	return a.drawText(x, y, w, a.status, style)
}

// displayURL は通信に使う URL を変えずにパスワードを隠す。
func displayURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return redactURLPasswords(raw)
	}
	if u.Host == "" && u.User == nil {
		return redactAuthorities(raw) // 先頭にオーソリティがないので全体を走査する
	}
	return redactLeadingAuthority(raw)
}

func redactURLPasswords(s string) string {
	if u, err := url.Parse(s); err == nil && u.Host != "" && u.User != nil {
		if _, ok := u.User.Password(); ok {
			return redactLeadingAuthority(s)
		}
	}
	return redactAuthorities(s)
}

// redactLeadingAuthority はオーソリティを持つ URL 文字列の先頭のオーソリティのパスワードだけを "****" に置き換え、
// クエリなどそれより後ろに埋め込まれた URL の認証情報も伏せる。url.URL で組み立て直すと伏字が
// "%2A%2A%2A%2A" のようにエスケープされるので、元の文字列を直接書き換える。
func redactLeadingAuthority(s string) string {
	i := strings.Index(s, "//")
	if i < 0 {
		return redactAuthorities(s)
	}
	i += len("//")
	end := strings.IndexAny(s[i:], "/?#")
	if end < 0 {
		end = len(s)
	} else {
		end += i
	}
	authority := s[i:end]
	at := strings.LastIndexByte(authority, '@')
	if at < 0 {
		return redactAuthorities(s)
	}
	if colon := strings.IndexByte(authority[:at], ':'); colon >= 0 {
		authority = authority[:colon+1] + "****" + authority[at:]
	}
	return s[:i] + authority + redactAuthorities(s[end:])
}

// maxRedactRounds は伏字の判定でパーセントエンコードをデコードする回数の上限。core の判定は3回までデコードし、
// 検索 URL にするときにもう1回エンコードされるので、"bob%3A my secret %40host" の検索 URL を伏せるには1回多く要る。
const maxRedactRounds = 4

// redactAuthorities は空白で区切られた範囲内の認証情報を伏せる。
// 引用符などもパスワードに含まれうるため、伏せ漏れを避けて範囲を広めに取る。
func redactAuthorities(s string) string {
	// デコード後の各バイトが、元の文字列のどこからどこまでに当たるかを starts と ends に残す。
	decoded := []byte(s)
	starts, ends := make([]int, len(s)), make([]int, len(s))
	for i := range len(s) {
		starts[i], ends[i] = i, i+1
	}
	diff := make([]int, len(s)+1)
	hidden := false
	for round := 1; round <= maxRedactRounds; round++ {
		n := 0
		for i := 0; i < len(decoded); n++ {
			b, start, size := decoded[i], starts[i], 1
			if b == '%' && i+2 < len(decoded) {
				if v, err := strconv.ParseUint(string(decoded[i+1:i+3]), 16, 8); err == nil {
					b, size = byte(v), 3
				}
			}
			decoded[n], starts[n], ends[n] = b, start, ends[i+size-1]
			i += size
		}
		if n == len(decoded) && round > 1 {
			break // これ以上デコードするものがない
		}
		decoded, starts, ends = decoded[:n], starts[:n], ends[:n]
		if markCredentials(s, decoded, starts, ends, diff) {
			hidden = true
		}
	}
	if !hidden {
		return s
	}
	var out strings.Builder
	depth := 0
	for i := 0; i < len(s); i++ {
		prev := depth
		depth += diff[i]
		if depth == 0 {
			out.WriteByte(s[i])
		} else if prev == 0 {
			out.WriteString("****")
		}
	}
	return out.String()
}

// markCredentials は decoded の中の認証情報を探し、伏せるべき s の範囲を diff に加える（始まりを +1、終わりを -1）。
// 1つでもあれば true を返す。
func markCredentials(s string, decoded []byte, starts, ends, diff []int) bool {
	colon := -1
	hidden := false
	afterAt := false
	seenScheme := false
	for i := 0; i < len(decoded); {
		start := i
		r, size := utf8.DecodeRune(decoded[i:])
		i += size
		switch {
		case unicode.IsSpace(r):
			seenScheme = false
			if afterAt {
				colon, afterAt = -1, false
			}
		case colon < 0 && (r == '?' || r == '&' || r == '='):
			seenScheme = false
		case r == ':' || r == '\uFF1A':
			if colon < 0 {
				if i < len(decoded) {
					next, _ := utf8.DecodeRune(decoded[i:])
					if unicode.IsSpace(next) && s[starts[i]] != '%' {
						continue
					}
				}
				if !seenScheme && r == ':' && s[starts[start]] == ':' && i+1 < len(decoded) && decoded[i] == '/' && decoded[i+1] == '/' && s[starts[i]] == '/' && s[starts[i+1]] == '/' {
					seenScheme = true
					continue
				}
				colon = ends[i-1]
			}
		case r == '@' || r == '\uFF20':
			if colon >= 0 && colon < starts[start] {
				diff[colon]++
				diff[starts[start]]--
				hidden = true
			}
			afterAt = true
		}
	}
	return hidden
}
