package core

import (
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/kujirahand/kt-browser/internal/i18n"
)

// Target は入力から決めた移動先。
type Target struct {
	URL string // 開くURL（空入力なら空）
	// Confirm は、認証情報を含むかどうかを自動では決められず、送信前に利用者の確認が必要なら true。
	Confirm bool
	// Search は URL が入力を検索する URL なら true。
	Search bool
}

// credentialError は入力が認証情報らしいために NormalizeInput が拒否したことを表す。
// url には認証情報が含まれうるので、Error の文言には出さない。
type credentialError struct {
	url   string // 利用者が送信を認めた場合に開くURL
	clear bool   // 確認するまでもなく認証情報とみなすなら true
}

func (e *credentialError) Error() string { return i18n.T("無効なURLです") }

// ResolveInput はアドレス欄・コマンド・起動引数の入力を移動先に変換する。NormalizeInput と違い、
// 認証情報かどうか曖昧な入力はエラーにせず、Confirm を true にして利用者の判断に任せる。
//
//   - 空白なしの "user:secret@host" のように明らかなものはエラーにする。
//   - "bob: my secret @example.com" のように空白を含むもの、"/bob:sec?ret@example.com" のように URL の部品を
//     またぐものは確認する。
//   - NormalizeInput が通すものでも、"bob::secret @intranet"（"std::vector @ cppreference" と同じ形）と
//     "/bob:sec?r=et@example.com"（"/Special:Search?search=alice@example.com" と同じ形）は、
//     形だけでは見分けられないので確認する。
func ResolveInput(input string, base *url.URL) (Target, error) {
	s := strings.TrimSpace(input)
	raw, err := NormalizeInput(s, base)
	if err != nil {
		var ce *credentialError
		if errors.As(err, &ce) && !ce.clear {
			return Target{URL: ce.url, Confirm: true, Search: ce.url == SearchURL(s)}, nil
		}
		return Target{}, err
	}
	if raw == "" {
		return Target{}, nil
	}
	if raw == SearchURL(s) {
		return Target{URL: raw, Confirm: ambiguousScope(s), Search: true}, nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return Target{}, i18n.Error("無効なURLです")
	}
	// 絶対 URL は NormalizeInput では調べないので、送信関門で止まる前にここで同じ判定をする。
	if err := CheckURLCredentials(u, false); err != nil {
		if clearURLCredentials(u, false) {
			return Target{}, err
		}
		return Target{URL: raw, Confirm: true}, nil
	}
	return Target{URL: raw, Confirm: ambiguousURL(u)}, nil
}

// spacedUserinfo は "https://user:my secret@example.com/" のような、権限部のパスワードに空白を含む URL に一致する。
var spacedUserinfo = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*://[^/?#:@]*:[^/?#@]*@`)

// clearCredentials は、s の空白で区切った1つの語だけで "user:secret@host" の形になっていれば true を返す。
// "https://user:my secret@example.com/" は空白を含むが、URL の正規の位置に書いた認証情報の書き損じで、
// 検索したいはずがないので、これも明らかとみなす。
func clearCredentials(s string) bool {
	if spacedUserinfo.MatchString(fullwidthCredentialMarks.Replace(s)) {
		return true
	}
	for round := 0; ; round++ {
		for word := range strings.FieldsSeq(s) {
			if looksLikeCredentials(word) {
				return true
			}
		}
		next := decodePercentOnce(s)
		if round == 3 || next == s {
			return false
		}
		s = next
	}
}

// clearURLCredentials は、CheckURLCredentials が拒否した URL が、確認するまでもなく認証情報を含むなら true を返す。
// パス・クエリの項目・フラグメントのどれか1つの中で clearCredentials を満たすか、"/user:sec?ret@host" のように
// 認証文脈の語から始まるものを明らかとみなす。
func clearURLCredentials(u *url.URL, includeFragment bool) bool {
	if hasFullwidthMarks(u.Host) || clearCredentials(u.Path) {
		return true
	}
	fragment := ""
	if includeFragment {
		fragment = u.Fragment
	}
	if HasAuthContextColon(u.Path) && containsDecodedCredentials(joinURLParts(u, fragment)) {
		return true
	}
	for field := range strings.SplitSeq(u.RawQuery, "&") {
		for _, part := range strings.SplitN(field, "=", 2) {
			if decoded, err := url.QueryUnescape(part); err == nil {
				part = decoded
			}
			if clearCredentials(part) {
				return true
			}
		}
	}
	return clearCredentials(fragment)
}

// ambiguousURL は CheckURLCredentials を通った URL でも、パス・クエリ・フラグメントをつなげると認証情報の形になるなら
// true を返す。フラグメントは送信しないので、フラグメントの中だけで完結するものは数えない。
func ambiguousURL(u *url.URL) bool {
	// "https://h.test/bob::secret%20%40intranet" も、検索語の "bob::secret @intranet" と同じく確認する。
	suspicious := func(s string) bool { return containsDecodedCredentials(s) || ambiguousScope(s) }
	if suspicious(joinURLParts(u, "")) {
		return true
	}
	fragment := u.EscapedFragment()
	return fragment != "" && !suspicious(fragment) && suspicious(joinURLParts(u, fragment))
}

func joinURLParts(u *url.URL, fragment string) string {
	s := u.EscapedPath()
	if u.RawQuery != "" {
		s += "?" + strings.ReplaceAll(u.RawQuery, "+", " ")
	}
	if fragment != "" {
		s += "#" + fragment
	}
	return s
}

var scopeSeparator = regexp.MustCompile(`([A-Za-z0-9_])::([A-Za-z_])`)

// ambiguousScope は、名前空間の区切りとして免除した "::" を ":" とみなすと認証情報の形になるなら true を返す。
func ambiguousScope(s string) bool {
	for round := 0; ; round++ {
		half := fullwidthCredentialMarks.Replace(s)
		if single := scopeSeparator.ReplaceAllString(half, "$1:$2"); single != half && looksLikeCredentials(single) {
			return true
		}
		next := decodePercentOnce(s)
		if round == 3 || next == s {
			return false
		}
		s = next
	}
}
