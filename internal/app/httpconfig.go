package app

import (
	"net"
	"net/http"
	"os"
	"time"

	"github.com/kujirahand/kt-browser/internal/core"
)

// loadHTTPConfig は設定ファイルの [http] の user_agent・accept_language・timeout・proxy を Fetcher に設定する。
// 読めない項目は既定のままにする。ただし proxy だけは、気付かないまま直接つないで接続元を知らせることがないよう、
// 読めなければ通信をすべてエラーにする。キャッシュを用意した後に呼ぶ。
func (a *App) loadHTTPConfig() {
	f := a.fetcher
	src, err := a.bookmarks.read(a.bookmarks.path)
	if err != nil {
		info, statErr := os.Stat(a.bookmarks.path)
		if statErr != nil || info.Mode().IsRegular() { // 権限がないなど。プロキシの指定があるかもしれない
			f.Client = &http.Client{Transport: failTransport{err}}
		}
		return // KTB_CONFIG_FILE=/dev/null のように、設定を使わない指定
	}
	if ua, err := core.ParseUserAgent(src); err == nil {
		f.UserAgent = ua
	}
	if lang, err := core.ParseAcceptLanguage(src); err == nil {
		f.AcceptLanguage = lang
		if f.cache != nil {
			f.cache.lang = lang
		}
	}
	timeout, err := core.ParseTimeout(src)
	if err != nil {
		timeout = 0
	}
	if timeout > 0 {
		f.Timeout = timeout
	}
	proxy, err := core.ParseProxy(src)
	if err != nil {
		f.Client = &http.Client{Transport: failTransport{err}}
		return
	}
	if proxy == nil && timeout == 0 {
		return // 環境変数 HTTPS_PROXY などに従う、標準の動作のまま
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	if proxy != nil {
		t.Proxy = http.ProxyURL(proxy)
	}
	if timeout > 0 {
		// 標準では接続を30秒、TLS の準備を10秒で打ち切るので、それより長い timeout が効かなくなる
		t.DialContext = (&net.Dialer{Timeout: max(timeout, 30*time.Second), KeepAlive: 30 * time.Second}).DialContext
		t.TLSHandshakeTimeout = max(timeout, t.TLSHandshakeTimeout)
	}
	f.Client = &http.Client{Transport: t}
}

// failTransport は通信せずに err を返す。
type failTransport struct{ err error }

func (t failTransport) RoundTrip(*http.Request) (*http.Response, error) { return nil, t.err }
