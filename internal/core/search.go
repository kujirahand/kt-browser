package core

import (
	"net/url"
	"strings"
	"unicode"

	"github.com/kujirahand/kt-browser/internal/i18n"
)

// SearchConfig は設定ファイルの [search] にある検索先。値は "https://example.com/?q=%s" のように、語句の入る場所を
// "%s" で示した URL。ゼロ値なら、いつも DuckDuckGo Lite で検索する。
type SearchConfig struct {
	Default  string            // 空なら DuckDuckGo Lite
	Prefixes map[string]string // "w 語句" の "w" から検索先を引く
}

// ResolveInput は ResolveInput と同じ規則で入力を移動先に変え、検索になるものだけ、設定した検索先に送る。
// URL か検索語か、認証情報らしいかの判定は、検索先の設定によって変わらない。
func (c SearchConfig) ResolveInput(input string, base *url.URL) (Target, error) {
	s := strings.TrimSpace(input)
	t, err := ResolveInput(s, base)
	if err != nil || !t.Search {
		return t, err
	}
	template, query := c.Default, s
	if i := strings.IndexFunc(s, unicode.IsSpace); i > 0 {
		if prefix, ok := c.Prefixes[s[:i]]; ok {
			template, query = prefix, strings.TrimSpace(s[i:])
			// 先頭の "w " を除いた残りが、認証情報の形になることもある
			if containsDecodedCredentials(query) && clearCredentials(query) {
				return Target{}, &credentialError{clear: true}
			}
			t.Confirm = t.Confirm || SuspiciousText(query)
		}
	}
	if template == "" {
		return t, nil
	}
	u, err := url.Parse(fillSearchURL(template, query))
	if err != nil || ValidateURL(u) != nil {
		return Target{}, i18n.Error("無効なURLです")
	}
	t.URL = u.String()
	// "?q=site:example.com+%s" のように、設定した URL とつなげると送信関門で止まる形になるものは、先に確認する
	t.Confirm = t.Confirm || CheckURLCredentials(u, false) != nil
	return t, nil
}

// fillSearchURL は template の "%s" に語句を入れる。パスでは "a/b" の "/" も、区切りにならないよう変換する。
func fillSearchURL(template, query string) string {
	path, rest, found := strings.Cut(template, "?")
	path = strings.ReplaceAll(path, "%s", url.PathEscape(query))
	if !found {
		return path
	}
	return path + "?" + strings.ReplaceAll(rest, "%s", url.QueryEscape(query))
}

// validSearchURL は、検索先として使える URL かどうかを返す。"%s" は、送信されるパスかクエリになければならない。
func validSearchURL(template string) bool {
	if !strings.Contains(template, "%s") || strings.ContainsFunc(template, unicode.IsSpace) {
		return false
	}
	a, errA := url.Parse(fillSearchURL(template, "a"))
	b, errB := url.Parse(fillSearchURL(template, "b"))
	return errA == nil && errB == nil && IsNavigableScheme(a.Scheme) && a.User == nil && ValidateURL(a) == nil &&
		a.Host == b.Host && a.Fragment == b.Fragment && CheckURLCredentials(a, true) == nil
}
