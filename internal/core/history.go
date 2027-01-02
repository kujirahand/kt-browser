package core

// Position は画面の先頭にある本文の位置。画面の幅や画像の表示が変わっても同じ場所を指せるよう、文字数でも覚える。
// 閲覧履歴のファイルにも、読書位置として保存する（Visit.Position）。
type Position struct {
	Line  int  `json:"line"`
	Chars int  `json:"chars"`           // その行より前にある本文の文字数（Page.Chars の合計）
	Blank bool `json:"blank,omitempty"` // 空行だった

	// 次の5つが同じ表示なら、Line がそのまま使える
	Width       int  `json:"width"`
	Images      bool `json:"images,omitempty"`
	WrapPre     bool `json:"wrap_pre,omitempty"`     // <pre> の長い行を折り返す表示だった
	HideRuby    bool `json:"hide_ruby,omitempty"`    // ルビを省く表示だった
	ContentOnly bool `json:"content_only,omitempty"` // 「本文のみ」の表示だった。範囲が違うと、Chars も別の場所を指す

	AtAnchor bool `json:"-"` // URL の "#..." が指す位置だった
}

type historyEntry struct {
	url string
	doc int // 同じ番号なら、同じページの中の別の場所
	pos Position
}

// History は戻る/進むのための閲覧履歴。ゼロ値で使える。
type History struct {
	entries []historyEntry
	pos     int
	lastDoc int
}

// Visit は新しいページの訪問を記録する。現在と同じURLなら件数は増やさない。
// 戻った位置から訪問した場合、それより先の履歴は切り捨てる。
func (h *History) Visit(u string) {
	h.lastDoc++
	h.visit(u, h.lastDoc)
}

// VisitAnchor は表示中のページの中での移動を記録する。
func (h *History) VisitAnchor(u string) { h.visit(u, h.Doc()) }

func (h *History) visit(u string, doc int) {
	if len(h.entries) == 0 {
		h.entries = []historyEntry{{url: u, doc: doc}}
		h.pos = 0
		return
	}
	if h.entries[h.pos].url == u {
		h.entries[h.pos].doc = doc
		return
	}
	h.entries = append(h.entries[:h.pos+1], historyEntry{url: u, doc: doc})
	h.pos = len(h.entries) - 1
}

// ReplaceCurrent は現在位置のエントリを u に置き換える（リダイレクト後のURLに合わせる等）。
// 前後の履歴はそのまま残す。履歴が空なら何もしない。
func (h *History) ReplaceCurrent(u string) {
	if len(h.entries) == 0 {
		return
	}
	h.entries[h.pos].url = u
}

// Current は現在のURLを返す。履歴が空なら ok は false。
func (h *History) Current() (string, bool) {
	if len(h.entries) == 0 {
		return "", false
	}
	return h.entries[h.pos].url, true
}

// Doc は現在のページの番号を返す。番号が同じ履歴は、読み直さずに移動できる。
func (h *History) Doc() int {
	if len(h.entries) == 0 {
		return 0
	}
	return h.entries[h.pos].doc
}

// NewDoc は、現在のページを読み直したことを記録する。前の内容での移動とは、別のページとして扱う。
func (h *History) NewDoc() {
	if len(h.entries) > 0 {
		h.lastDoc++
		h.entries[h.pos].doc = h.lastDoc
	}
}

// SetPosition は現在の履歴に、読んでいた位置を記録する。
func (h *History) SetPosition(p Position) {
	if len(h.entries) > 0 {
		h.entries[h.pos].pos = p
	}
}

// Position は現在の履歴に記録した位置を返す。
func (h *History) Position() Position {
	if len(h.entries) == 0 {
		return Position{}
	}
	return h.entries[h.pos].pos
}

// CanBack は戻れるなら true を返す。
func (h *History) CanBack() bool {
	return len(h.entries) > 0 && h.pos > 0
}

// CanForward は進めるなら true を返す。
func (h *History) CanForward() bool {
	return h.pos < len(h.entries)-1
}

// Back は1つ戻り、移動先のURLを返す。戻れなければ ok は false。
func (h *History) Back() (string, bool) {
	if !h.CanBack() {
		return "", false
	}
	h.pos--
	return h.entries[h.pos].url, true
}

// Forward は1つ進み、移動先のURLを返す。進めなければ ok は false。
func (h *History) Forward() (string, bool) {
	if !h.CanForward() {
		return "", false
	}
	h.pos++
	return h.entries[h.pos].url, true
}

// Len は履歴の件数を返す。
func (h *History) Len() int {
	return len(h.entries)
}
