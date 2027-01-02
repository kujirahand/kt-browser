package core

import (
	"bytes"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/kujirahand/kt-browser/internal/i18n"
)

// MaxVisits は保存する閲覧履歴の件数の上限。超えたら古いものから消す。
const MaxVisits = 2000

// ErrVisitFile は、閲覧履歴のファイルとして読めないことを表す。
var ErrVisitFile = i18n.Error("閲覧履歴のファイルの形式が正しくありません")

// Visit は閲覧履歴の1件。ファイルには1件を1行の JSON で保存する。
type Visit struct {
	Time  time.Time `json:"time"`
	URL   string    `json:"url"`
	Title string    `json:"title"`

	// Position は最後に読んでいた位置。先頭ならゼロ値
	Position Position `json:"position,omitzero"`

	// Last は、終了したときに開いていたページなら true。「戻る」で開いたページは一覧の順を変えないので、
	// 最も新しい履歴とは限らない
	Last bool `json:"last,omitempty"`
}

// ParseVisits はファイルの内容から、閲覧履歴を古い順に返す。別のファイルを間違えて指定したときに上書きしないよう、
// 読めない行が1つでもあればエラーにする。
func ParseVisits(src []byte) ([]Visit, error) {
	var list []Visit
	for line := range bytes.Lines(src) {
		if line = bytes.TrimSpace(line); len(line) == 0 {
			continue
		}
		var v Visit
		if err := json.Unmarshal(line, &v); err != nil || v.URL == "" || v.Time.IsZero() {
			return nil, ErrVisitFile
		}
		list = append(list, v)
	}
	return list, nil
}

// FormatVisits は閲覧履歴をファイルの内容にする。
func FormatVisits(list []Visit) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b) // 1件ごとに改行が付く
	enc.SetEscapeHTML(false)   // URL の "&" を読める形で残す
	for _, v := range list {
		if err := enc.Encode(v); err != nil {
			return nil, err
		}
	}
	return b.Bytes(), nil
}

// AddVisit は v を最も新しい履歴として加える。同じ URL は、一覧が同じページで埋まらないよう最後の1件だけを残し、
// 読書位置は引き継ぐ。前に終了したときの Last は消す。正常に終了できなくても、最も新しい v が前回のページになる。
func AddVisit(list []Visit, v Visit) []Visit {
	if i := slices.IndexFunc(list, func(old Visit) bool { return old.URL == v.URL }); i >= 0 {
		v.Position = list[i].Position
	}
	list = slices.DeleteFunc(list, func(old Visit) bool { return old.URL == v.URL })
	for i := range list {
		list[i].Last = false
	}
	list = append(list, v)
	return list[max(len(list)-MaxVisits, 0):]
}

// SearchVisits は、題名か URL に query の語がすべて含まれる履歴を、新しい順に返す。大文字と小文字は区別しない。
// query が空ならすべて返す。
func SearchVisits(list []Visit, query string) []Visit {
	words := strings.Fields(strings.ToLower(query))
	var found []Visit
	for _, v := range slices.Backward(list) {
		text := v.Title + "\n" + v.URL
		if s, err := url.PathUnescape(v.URL); err == nil { // "%E8%A8%80" のような URL も「言」で見つける
			text += "\n" + s
		}
		text = strings.ToLower(text)
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }) {
			found = append(found, v)
		}
	}
	return found
}

// RecordableURL は、利用者が何もしなくても保存してよい URL かどうかを返す。見分けられないものは、利用者に確認できないので
// 保存しない。CheckURLCredentials と違って送信は止めないので、広めに除いてよい。
func RecordableURL(u *url.URL) bool {
	if u.User != nil || CheckURLCredentials(u, true) != nil {
		return false
	}
	// 検索結果の「次へ」などは、利用者が送信を認めた "bob: my secret @example.com" を、ページが用意した値として引き継ぐ
	for part := range strings.SplitSeq(u.RawQuery, "&") {
		_, value, ok := strings.Cut(part, "=")
		if !ok {
			value = part
		}
		if value, err := url.QueryUnescape(value); err != nil || SuspiciousText(value) {
			return false
		}
	}
	// "?next=https%3A%2F%2Fa.test%2F%3Ftoken%3Dabc" のように、別の URL に包まれたものも調べる
	text := u.EscapedPath() + "?" + u.RawQuery + "#" + u.EscapedFragment()
	for range 3 {
		for part := range strings.FieldsFuncSeq(text, func(r rune) bool { return strings.ContainsRune("?&;#", r) }) {
			if name, value, _ := strings.Cut(part, "="); value != "" && secretName(name) {
				return false
			}
		}
		next, err := url.PathUnescape(text)
		if err != nil || next == text {
			break
		}
		text = next
	}
	return true
}

// secretName は、"access_token" "X-Amz-Signature" のような、秘密を入れる値の名前なら true を返す。
func secretName(name string) bool {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune("-_.[]", r) {
			return -1
		}
		return r
	}, strings.ToLower(name))
	switch name {
	case "pwd", "pass", "sid", "sig", "otp", "session", "ticket", "samlresponse":
		return true
	}
	for _, suffix := range []string{"token", "password", "passwd", "passphrase", "secret", "signature", "sessionid", "sessid", "apikey", "accesskey", "authcode"} {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}
