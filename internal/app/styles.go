package app

import (
	"context"
	"net/url"
	"sync"
	"time"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

const (
	// stylesTimeout は、ページの CSS をすべて取得するまで待つ時間。CSS がなくても本文は読めるので、長くは待たない。
	stylesTimeout = 5 * time.Second
	// maxStylesBytes は、1ページで読む CSS の合計。1つの大きさの上限は Fetcher.MaxBodySize。
	maxStylesBytes = 16 << 20
	styleWorkers   = 4
)

// loadStyles は、res の背景画像が CSS で隠れているかどうかを調べるために、ページが <link> で指定した CSS を取得する。
// 画像を表示するときに、描画の前に呼ぶ。取得できなかったものは、ないものとして扱う。待つ間に利用者が中止したら、
// CSS なしで表示する。
//
// 待つ間に終了（Ctrl+Q）することもあるので、呼び出し側は、続ける前に a.quit を確かめる。
func (a *App) loadStyles(res *Result, reload bool) {
	if res == nil || res.stylesTried || !res.IsHTML() {
		return
	}
	res.stylesTried = true
	page := parseURLOr(withoutFragment(res.FinalURL), nil)
	links := core.StylesheetLinks(res.Body, page)
	if page == nil || len(links) == 0 {
		return
	}
	status, isErr := a.status, a.statusErr
	a.setStatus(i18n.T("読み込み中（Esc で中止）: %s", displayURL(res.FinalURL)))
	a.draw()
	f := a.fetcher
	styles, _, ok := awaitTask(a, func(ctx context.Context) (core.Stylesheets, error) {
		return f.fetchStyles(ctx, links, page, reload), nil
	})
	a.status, a.statusErr = status, isErr
	if ok {
		res.styles = styles
	}
}

// fetchStyles は links の CSS を並行して取得し、解析する。
func (f *Fetcher) fetchStyles(ctx context.Context, links []core.StylesheetLink, page *url.URL, reload bool) core.Stylesheets {
	ctx, cancel := context.WithTimeout(ctx, stylesTimeout)
	defer cancel()
	var (
		mu     sync.Mutex
		wg     sync.WaitGroup
		total  int
		bodies = map[string][]byte{}
		slots  = make(chan struct{}, styleWorkers)
	)
	started := map[string]bool{}
	for _, link := range links {
		if started[link.URL] {
			continue
		}
		started[link.URL] = true
		wg.Go(func() {
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				return
			}
			body, err := f.fetchPart(ctx, link.URL, page, styleAccept, isStyleType, reload)
			if err != nil {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			if total+len(body) > maxStylesBytes {
				cancel() // 残りも読まない
				return
			}
			total += len(body)
			bodies[link.URL] = body
		})
	}
	wg.Wait()
	return core.ParseStylesheets(links, bodies)
}

func isStyleType(ct string) bool { return mediaType(ct) == "text/css" }
