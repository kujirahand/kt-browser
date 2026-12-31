package core

// History は戻る/進むのための閲覧履歴。ゼロ値で使える。
type History struct {
	entries []string
	pos     int
}

// Visit は新しいページの訪問を記録する。現在と同じURLなら何もしない。
// 戻った位置から訪問した場合、それより先の履歴は切り捨てる。
func (h *History) Visit(u string) {
	if len(h.entries) == 0 {
		h.entries = []string{u}
		h.pos = 0
		return
	}
	if h.entries[h.pos] == u {
		return
	}
	h.entries = append(h.entries[:h.pos+1], u)
	h.pos = len(h.entries) - 1
}

// ReplaceCurrent は現在位置のエントリを u に置き換える（リダイレクト後のURLに合わせる等）。
// 前後の履歴はそのまま残す。履歴が空なら何もしない。
func (h *History) ReplaceCurrent(u string) {
	if len(h.entries) == 0 {
		return
	}
	h.entries[h.pos] = u
}

// Current は現在のURLを返す。履歴が空なら ok は false。
func (h *History) Current() (string, bool) {
	if len(h.entries) == 0 {
		return "", false
	}
	return h.entries[h.pos], true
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
	return h.entries[h.pos], true
}

// Forward は1つ進み、移動先のURLを返す。進めなければ ok は false。
func (h *History) Forward() (string, bool) {
	if !h.CanForward() {
		return "", false
	}
	h.pos++
	return h.entries[h.pos], true
}

// Len は履歴の件数を返す。
func (h *History) Len() int {
	return len(h.entries)
}
