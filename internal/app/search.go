package app

import (
	"net/url"
	"os"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// searchEngines は入力を移動先に変える。設定を読めなかったときは、利用者が選んでいない検索サービスに語句を送らないよう、
// 検索だけをエラーにする。URL は今までどおり開ける。
type searchEngines struct {
	config core.SearchConfig
	err    error
}

func (s searchEngines) resolve(input string, base *url.URL) (core.Target, error) {
	target, err := s.config.ResolveInput(input, base)
	if err == nil && target.Search && s.err != nil {
		return core.Target{}, s.err
	}
	return target, err
}

// readSearchEngines は設定ファイル path の [search] を読む。
func readSearchEngines(path string) searchEngines {
	src, err := (&bookmarkStore{}).read(path)
	if err != nil {
		if info, statErr := os.Stat(path); statErr == nil && !info.Mode().IsRegular() {
			err = nil // KTB_CONFIG_FILE=/dev/null のように、設定を使わない指定
		}
		return searchEngines{err: err}
	}
	config, err := core.ParseSearch(src)
	return searchEngines{config, err}
}

// ResolveArgument は起動引数を、設定ファイルの検索先を使って移動先に変える。
func ResolveArgument(arg string) (core.Target, error) {
	return readSearchEngines(i18n.ConfigPath()).resolve(arg, nil)
}
