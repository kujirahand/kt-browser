// Package i18n は画面の文言を利用者の言語に翻訳する。
//
// 文言は日本語の原文をそのままキーにする（i18n.T("戻る") のように書く）。コードを読むときに文言が分かり、
// 訳し忘れても原文が出るだけで済むようにするため。訳は messages.go にある。
package i18n

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
)

// 対応する言語。messages の訳は、この順（日本語を除く）に並べる。
var languages = []string{"ja", "en", "zh", "ko"}

// current は languages の添字。画像の取得など、別の goroutine からも読まれる。
// 起動時に Set するまでは原文の日本語なので、テストは実行する環境の言語に左右されない。
var current atomic.Int32

// Set は表示する言語を lang（"ja_JP.UTF-8" のような値も可）にする。対応していなければ英語にする。
func Set(lang string) {
	code := normalize(lang)
	if code == "" {
		code = "en"
	}
	current.Store(int32(slices.Index(languages, code)))
}

// Language は表示している言語を返す。
func Language() string { return languages[current.Load()] }

func lookup(text string) string {
	if n := current.Load(); n > 0 {
		if tr, ok := messages[text]; ok {
			return tr[n-1]
		}
	}
	return text
}

// T は日本語の原文 format の訳を返す。args があれば fmt.Sprintf と同じように埋め込む。
func T(format string, args ...any) string {
	if false {
		_ = fmt.Sprintf(format, args...) // go vet に、引数の数と種類を調べさせる
	}
	if len(args) == 0 {
		return lookup(format)
	}
	return fmt.Sprintf(lookup(format), args...)
}

// Errorf は訳した文言のエラーを返す。fmt.Errorf と同じく %w を使える。
func Errorf(format string, args ...any) error {
	if false {
		_ = fmt.Errorf(format, args...) // go vet に、引数の数と種類を調べさせる
	}
	return fmt.Errorf(lookup(format), args...)
}

// Error は文言が固定のエラー。表示するときに訳すので、言語を決める前に作られるパッケージ変数にも使える。
type Error string

func (e Error) Error() string { return lookup(string(e)) }

// 主言語、"_" か "-" で区切った地域など、".UTF-8" のような文字コード、"@modifier"
var localeName = regexp.MustCompile(`^([A-Za-z]{2,3})(?:[_-][A-Za-z0-9]+)*(?:\.[A-Za-z0-9_-]+)?(?:@[A-Za-z0-9_-]+)?$`)

// normalize は "ja_JP.UTF-8" や "zh-Hans-CN" を "ja"・"zh" にする。"C" や対応していない言語、
// "ja_JP:ko_KR" のようにロケール名でない値なら空文字を返す。
func normalize(value string) string {
	m := localeName.FindStringSubmatch(strings.TrimSpace(value))
	if m == nil {
		return ""
	}
	if code := strings.ToLower(m[1]); slices.Contains(languages, code) {
		return code
	}
	return ""
}
