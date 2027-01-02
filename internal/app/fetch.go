// Package app は KTB の端末UIとページ取得を提供する。
package app

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

const (
	// UserAgent は KTB が送る User-Agent。
	UserAgent = "ktb/0.1 (+https://github.com/kujirahand/kt-browser)"

	// DefaultTimeout は1回の Fetch 全体（リダイレクト・meta refresh の追従を含む）のタイムアウト。
	DefaultTimeout = 15 * time.Second

	// DefaultMaxBodySize は受け付ける本文の最大バイト数（5MB）。
	DefaultMaxBodySize = 5 << 20

	// DefaultDownloadTimeout は1回のダウンロード全体のタイムアウト。
	DefaultDownloadTimeout = 5 * time.Minute

	// DefaultMaxDownloadSize はダウンロードで受け付ける最大バイト数（100MB）。
	DefaultMaxDownloadSize = 100 << 20

	// DefaultMaxRefresh は meta refresh を追従する最大回数。
	DefaultMaxRefresh = 5
)

var (
	// ErrUnsupportedScheme は http/https 以外のURLを開こうとしたときのエラー。
	ErrUnsupportedScheme = i18n.Error("未対応のスキームです（http/https のみ対応）")

	// ErrUnsupportedType は HTML・テキスト・JSON・XML 以外の Content-Type のときのエラー。
	ErrUnsupportedType = i18n.Error("未対応の Content-Type です（HTML/テキスト/JSON/フィードのみ対応）")

	// ErrAttachment は Content-Disposition: attachment でダウンロードが指示されたときのエラー。
	ErrAttachment = i18n.Error("ダウンロード対象のファイルです")

	// ErrTooLarge は本文が最大サイズを超えたときのエラー。
	ErrTooLarge = i18n.Error("ページが大きすぎます")

	// ErrDownloadTooLarge はダウンロードするファイルが最大サイズを超えたときのエラー。
	ErrDownloadTooLarge = i18n.Error("ファイルが大きすぎます")
)

// Result は取得したページ。
type Result struct {
	FinalURL    string // リダイレクト・meta refresh 追従後のURL
	ContentType string
	StatusCode  int
	Body        []byte // UTF-8 にデコード済みの本文

	posted  bool // フォームの POST の応答。同じ URL を開き直しても、同じ内容になるとは限らない
	noStore bool // Cache-Control: no-store の応答。「戻る」のためにも残さない

	styles      core.Stylesheets // ページが <link> で指定した CSS（loadStyles を参照）
	stylesTried bool             // CSS の取得を試した。失敗しても、描き直すたびには試さない
}

// IsHTML は本文が HTML なら true、プレーンテキスト・JSON・XML なら false を返す。
func (r *Result) IsHTML() bool {
	return isHTMLType(r.ContentType)
}

// Fetcher はページを取得する。ゼロ値ではなく NewFetcher で作る。
type Fetcher struct {
	Client             *http.Client
	UserAgent          string        // 空なら既定の UserAgent を使う
	AcceptLanguage     string        // 空なら Accept-Language を送らない
	Timeout            time.Duration // Fetch 全体の期限（0 以下なら DefaultTimeout）
	DownloadTimeout    time.Duration // Download 全体の期限（0 以下なら DefaultDownloadTimeout）
	MaxBodySize        int64
	MaxDownloadSize    int64
	MaxRefresh         int
	parseRefreshTarget func(*Result) (string, bool)
	cookies            *cookieJar // nil なら Cookie を使わない
	cache              *httpCache // nil ならキャッシュを使わない
}

// NewFetcher は既定の設定の Fetcher を作る。リダイレクトは http.Client の標準動作に任せる。
// 期限は Fetch 全体にかけるので、http.Client 側にはタイムアウトを設定しない。
// キャッシュは App（newApp / Run）側で有効にし、単体の NewFetcher は毎回通信する。
func NewFetcher() *Fetcher {
	return &Fetcher{
		Client:             &http.Client{},
		Timeout:            DefaultTimeout,
		MaxBodySize:        DefaultMaxBodySize,
		MaxRefresh:         DefaultMaxRefresh,
		parseRefreshTarget: refreshTargetParsed,
		cookies:            newCookieJar(""),
	}
}

// Fetch は rawurl を GET で取得する。有効なキャッシュがあれば通信せずに返す。
// HTML 内の meta refresh は最大 MaxRefresh 回まで追従し、全体に Timeout の期限をかける。
func (f *Fetcher) Fetch(rawurl string) (*Result, error) {
	return f.fetch(context.Background(), rawurl, "", nil, false)
}

// FetchReload はキャッシュを使わずにサーバーから最新の内容を取得し、キャッシュを更新する。
func (f *Fetcher) FetchReload(rawurl string) (*Result, error) {
	return f.fetch(context.Background(), rawurl, "", nil, true)
}

// FetchApprovedReload は利用者が送信を認めた rawurl を、キャッシュを使わずに再取得する。
func (f *Fetcher) FetchApprovedReload(rawurl string) (*Result, error) {
	return f.fetch(context.Background(), rawurl, canonicalURL(rawurl), nil, true)
}

// postForm は POST で送信するフォームの内容。
type postForm struct {
	body        string
	contentType string // 空なら application/x-www-form-urlencoded
	origin      string // 送信元のページのオリジン（"https://example.com"）
	// insecure は、パスワードを暗号化せずに送るため、送信前に確認が必要なら true。
	insecure bool
}

// FetchPost はフォームの内容を rawurl へ POST して、返ってきたページを取得する。origin は送信元のページのオリジン。
// 応答の meta refresh は GET で追従する。送信先のオリジンのページキャッシュは破棄する。
func (f *Fetcher) FetchPost(rawurl, body, origin string) (*Result, error) {
	return f.fetchPost(context.Background(), rawurl, &postForm{body: body, origin: origin})
}

func (f *Fetcher) fetchPost(ctx context.Context, rawurl string, post *postForm) (*Result, error) {
	f.cache.invalidateHost(rawurl)
	res, err := f.fetch(ctx, rawurl, "", post, true)
	if err == nil && res != nil {
		f.cache.invalidateHost(res.FinalURL)
	}
	return res, err
}

// FetchApproved は、認証情報を含む可能性を承知で利用者が送信を認めた rawurl を取得する。
// 送信関門を通すのは rawurl への最初の要求だけで、リダイレクトや meta refresh の先は、rawurl に戻るものも含めて
// Fetch と同じく検査する。
func (f *Fetcher) FetchApproved(rawurl string) (*Result, error) {
	return f.fetch(context.Background(), rawurl, canonicalURL(rawurl), nil, false)
}

// cookieScopeKey は画像などを要求するときに、Cookie を送る条件（同じサイトか否か）を区別する文字を返す。
// Cookie の値はログイン情報で、":" も含みうるので、そのままではなくハッシュにする。
func (f *Fetcher) cookieScopeKey(rawurl string, rule cookieRule) string {
	u, err := url.Parse(rawurl)
	if err != nil || f.cookies == nil {
		return ""
	}
	if rule.image && !sameSite(rule.site, u) {
		return "nocookie:"
	}
	if h := f.cookies.header(u); h != "" {
		sum := sha256.Sum256([]byte(h))
		return "cookie:" + hex.EncodeToString(sum[:]) + ":"
	}
	return ""
}

// canonicalURL は送信関門が見る形（url.URL.String）に揃えた rawurl を返す。
func canonicalURL(rawurl string) string {
	if u, err := url.Parse(rawurl); err == nil {
		return u.String()
	}
	return rawurl
}

// checkFetchURL は通信前に URL のスキーム・形式・送信関門を検査する。
// キャッシュから返すときもここを通すことで、未承認の URL や不正な URL を通信時と同じ条件で遮断する。
func checkFetchURL(rawurl, approved string) (*url.URL, error) {
	u, err := url.Parse(rawurl)
	if err != nil {
		return nil, i18n.Error("URLが不正です")
	}
	if !core.IsNavigableScheme(u.Scheme) {
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedScheme, u.Scheme)
	}
	if core.ValidateURL(u) != nil {
		return nil, i18n.Error("URLが不正です")
	}
	if approved == "" || u.String() != approved {
		if err := core.CheckURLCredentials(u, false); err != nil {
			return nil, err
		}
	}
	return u, nil
}

// fetch は ctx が取り消されたら中止する。その場合はキャッシュに保存しない。
func (f *Fetcher) fetch(ctx context.Context, rawurl, approved string, post *postForm, reload bool) (*Result, error) {
	scope := f.cookieScopeKey(rawurl, pageCookies(post))
	if post == nil && !reload && f.cache != nil {
		if _, err := checkFetchURL(rawurl, approved); err != nil {
			return nil, err
		}
		if cached := f.cache.lookup(false, scope+rawurl); cached != nil && cached.fresh(f.cache.now()) {
			return &Result{
				FinalURL:    inheritFragment(cached.FinalURL, rawurl),
				ContentType: cached.ContentType,
				StatusCode:  cached.StatusCode,
				Body:        cached.Body,
			}, nil
		}
	}

	timeout := f.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if post != nil && post.contentType != "" { // 大きなファイルの送信には時間がかかる
		timeout = max(timeout, f.DownloadTimeout, DefaultDownloadTimeout)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var reval *cacheEntry
	if post == nil && !reload && f.cache != nil {
		if cached := f.cache.lookup(false, scope+rawurl); cached != nil && cached.canRevalidate() {
			reval = cached
		}
	}

	// 本文を読み終えた直後に期限が切れた場合も、取得には成功しているので get はエラーにならない。
	// 期限内に終わらなかった Fetch を成功にしないよう、各 get の後と最後に期限を確かめる。
	res, respHdr, usedCookie, notMod, err := f.get(ctx, rawurl, approved, post, reval)
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	if notMod && reval != nil {
		updated := f.cache.refresh304(false, scope+rawurl, reval, respHdr, usedCookie)
		return &Result{
			FinalURL:    inheritFragment(updated.FinalURL, rawurl),
			ContentType: updated.ContentType,
			StatusCode:  updated.StatusCode,
			Body:        updated.Body,
			noStore:     parseCacheControl(respHdr.Values("Cache-Control")).noStore,
		}, nil
	}

	refreshed := false
	for i := 0; i < f.MaxRefresh; i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		next, ok, err := f.refreshTarget(ctx, res)
		if err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		refreshed = true
		res, _, _, _, err = f.get(ctx, next, "", nil, nil)
		if err == nil {
			err = ctx.Err()
		}
		if err != nil {
			return nil, i18n.Errorf("meta refresh の追従に失敗しました: %w", err)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	switch {
	case post != nil || f.cache == nil:
	case refreshed:
		// 応答は meta refresh の先のもので、元の URL の期限・Cookie・ETag とは関係がない
		f.cache.delete(false, scope+rawurl)
	default:
		f.cache.store(false, scope+rawurl, cacheEntry{
			Private:     approved != "", // 認証情報を含むかもしれない URL をディスクに残さない
			FinalURL:    withoutFragment(res.FinalURL),
			ContentType: res.ContentType,
			StatusCode:  res.StatusCode,
			Body:        res.Body,
		}, respHdr, usedCookie)
	}
	return res, nil
}

const (
	pageAccept     = "text/html,application/xhtml+xml,text/plain;q=0.9,*/*;q=0.1"
	imageAccept    = "image/png,image/jpeg,image/webp,image/gif;q=0.8"
	styleAccept    = "text/css"
	downloadAccept = "*/*"
)

// request は rawurl へ GET（post があれば POST）を送り、応答と送信関門の記録を返す。ページと画像のすべての通信はここを通す。
// approved は利用者が送信を認めた URL（なければ空）。reval があれば条件付きリクエストのヘッダーを付ける。
// リダイレクト先に元の URL を Referer で渡さない。応答の本文は呼び出し側が閉じる。
func (f *Fetcher) request(ctx context.Context, rawurl, approved, accept string, post *postForm, cookies cookieRule, reval *cacheEntry) (*http.Response, *requestTrackingTransport, error) {
	u, err := url.Parse(rawurl)
	if err != nil {
		return nil, nil, i18n.Error("URLが不正です")
	}
	if !core.IsNavigableScheme(u.Scheme) {
		return nil, nil, fmt.Errorf("%w: %q", ErrUnsupportedScheme, u.Scheme)
	}
	if core.ValidateURL(u) != nil {
		return nil, nil, i18n.Error("URLが不正です")
	}

	method, body := http.MethodGet, io.Reader(nil)
	if post != nil {
		method, body = http.MethodPost, strings.NewReader(post.body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, nil, i18n.Error("URLが不正です")
	}
	ua := f.UserAgent
	if ua == "" {
		ua = UserAgent
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", accept)
	if f.AcceptLanguage != "" {
		req.Header.Set("Accept-Language", f.AcceptLanguage)
	}
	if reval != nil && post == nil {
		if reval.ETag != "" {
			req.Header.Set("If-None-Match", reval.ETag)
		}
		if reval.LastModified != "" {
			req.Header.Set("If-Modified-Since", reval.LastModified)
		}
	}
	if post != nil {
		contentType := post.contentType
		if contentType == "" {
			contentType = "application/x-www-form-urlencoded"
		}
		req.Header.Set("Content-Type", contentType)
		if post.origin != "" {
			// Referer を送らないので、代わりに Origin がないと、別サイトからの送信とみなして拒否するサイトがある
			req.Header.Set("Origin", post.origin)
		}
	}

	client := http.Client{}
	if f.Client != nil {
		client = *f.Client
	}
	checkRedirect := client.CheckRedirect
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.Response != nil {
			ref, err := url.Parse(req.Response.Header.Get("Location"))
			if err != nil || ref.User != nil {
				return i18n.Error("認証情報を含むリダイレクト先は使用できません")
			}
		}
		req.URL.User = nil
		req.Header.Del("Authorization")
		// http.Client は直前の URL をフラグメントごと Referer に入れる。送信しないはずの
		// "https://h.test/#user:secret@host" や、利用者が元の送信先に限って認めた URL を、リダイレクト先に渡さない。
		req.Header.Del("Referer")
		// リダイレクト先が別のリソースに変わっていることがあるので、元の URL の ETag は引き継がない
		req.Header.Del("If-None-Match")
		req.Header.Del("If-Modified-Since")
		if err := core.ValidateURL(req.URL); err != nil {
			return err
		}
		if req.Method == http.MethodPost {
			// 307 と 308 では、パスワードなどを含む内容がもう一度送られる。利用者が送信したサイトの外へは渡さない
			if !sameOrigin(req.URL, via[len(via)-1].URL) {
				return i18n.Error("フォームの内容を別のサイトへ転送する応答のため中止しました")
			}
		} else {
			req.Header.Del("Origin")
			req.Header.Del("Content-Type")
		}
		if checkRedirect != nil {
			return checkRedirect(req, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	transport := client.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	tracker := &requestTrackingTransport{transport: transport, lastURL: req.URL.String(), approved: approved, jar: f.cookies, rule: cookies}
	client.Transport = tracker
	resp, err := client.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			safe := *urlErr
			safe.URL = redactURLPasswords(safe.URL)
			if hasNilURLError(&safe) {
				// カスタム RoundTripper が Err のない url.Error を返すと Error() が panic するので置き換える
				safe.Err = i18n.Error("通信に失敗しました")
			} else if strings.HasPrefix(safe.Err.Error(), "failed to parse Location header ") {
				safe.Err = i18n.Error("リダイレクト先のURLが不正です")
			} else {
				safe.Err = redactedError{safe.Err}
			}
			return nil, nil, &safe
		}
		return nil, nil, redactedError{err}
	}
	return resp, tracker, nil
}

// sameOrigin は a と b のスキーム・ホスト・ポートが同じなら true を返す。"https://h.test:443" と "https://h.test" は同じとみなす。
func sameOrigin(a, b *url.URL) bool {
	port := func(u *url.URL) string {
		if p := u.Port(); p != "" {
			return p
		}
		return map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	return a.Scheme == b.Scheme && sameHost(a.Hostname(), b.Hostname()) && port(a) == port(b)
}

// sameHost は ASCII の英字だけ、大文字と小文字を区別せずに比べる。"İ.test"（U+0130）は小文字にすると "i.test" に
// なるが、実際には別のホストに接続するので、同じとみなさない。
func sameHost(a, b string) bool {
	lower := func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		return r
	}
	return strings.Map(lower, a) == strings.Map(lower, b)
}

// get は rawurl を取得する。approved は利用者が送信を認めた URL（なければ空）。
func (f *Fetcher) get(ctx context.Context, rawurl, approved string, post *postForm, reval *cacheEntry) (*Result, http.Header, bool, bool, error) {
	resp, tracker, err := f.request(ctx, rawurl, approved, pageAccept, post, pageCookies(post), reval)
	if err != nil {
		return nil, nil, false, false, err
	}
	defer resp.Body.Close()

	if reval != nil && resp.StatusCode == http.StatusNotModified {
		return nil, resp.Header, tracker.usedCookie, true, nil
	}

	if disp := resp.Header.Get("Content-Disposition"); disp != "" {
		if kind, _, err := mime.ParseMediaType(disp); err == nil && strings.EqualFold(kind, "attachment") {
			return nil, nil, false, false, ErrAttachment
		}
	}

	ct := resp.Header.Get("Content-Type")
	if ct != "" && !isSupportedType(ct) {
		return nil, nil, false, false, fmt.Errorf("%w: %s", ErrUnsupportedType, ct)
	}
	limit := f.MaxBodySize
	if limit <= 0 {
		limit = DefaultMaxBodySize
	}
	if resp.ContentLength > limit {
		return nil, nil, false, false, i18n.Errorf("%w（%d バイト、上限 %d バイト）", ErrTooLarge, resp.ContentLength, limit)
	}
	// デコード後がほとんど空になる本文（状態切り替えのエスケープ列だけなど）でも受信量が際限なく
	// 増えないよう、受信した生のバイト数にも上限をかける。上限を1バイト超えて読めたら大きすぎる
	rawBody := &io.LimitedReader{R: resp.Body, N: limit + 1}
	raw := bufio.NewReader(rawBody)
	if ct == "" {
		// 種類はデコード前のバイト列で判定する。判定結果の charset は推測にすぎないので使わない
		head, _ := raw.Peek(512)
		ct = mediaType(http.DetectContentType(head))
		if !isSupportedType(ct) {
			return nil, nil, false, false, fmt.Errorf("%w: %s", ErrUnsupportedType, ct)
		}
	}
	decoded, err := decodeBody(raw, ct)
	if err != nil {
		return nil, nil, false, false, i18n.Errorf("本文の読み込みに失敗しました: %w", err)
	}
	body, err := io.ReadAll(io.LimitReader(decoded, limit+1))
	// 生の本文を上限で打ち切ったことによるデコードの失敗より、大きすぎることを優先して報告する
	if rawBody.N <= 0 || int64(len(body)) > limit {
		return nil, nil, false, false, i18n.Errorf("%w（上限 %d バイト）", ErrTooLarge, limit)
	}
	if err != nil {
		return nil, nil, false, false, i18n.Errorf("本文の読み込みに失敗しました: %w", err)
	}

	finalURL := tracker.lastURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	final, err := url.Parse(finalURL)
	if err != nil || core.ValidateURL(final) != nil {
		return nil, nil, false, false, i18n.Error("最終URLが不正です")
	}
	return &Result{
		FinalURL:    finalURL,
		ContentType: ct,
		StatusCode:  resp.StatusCode,
		Body:        body,
		noStore:     parseCacheControl(resp.Header.Values("Cache-Control")).noStore,
	}, resp.Header, tracker.usedCookie, false, nil
}

// imageCacheKey は、page に載っている画像 rawurl をキャッシュから引くための文字列を返す。
func (f *Fetcher) imageCacheKey(rawurl string, page *url.URL) string {
	u, err := url.Parse(rawurl)
	if err != nil {
		return rawurl
	}
	u.User = nil
	return f.cookieScopeKey(u.String(), cookieRule{site: page, image: true}) + u.String()
}

// FetchImage は画像を取得して、復号前のバイト列を返す。有効なキャッシュがあれば通信せずに返す。
// ページへの送信を利用者が認めていても、画像には引き継がず必ず送信関門で検査する。
// 閲覧先と関係のないサイトに利用者を追跡させないよう、画像を載せている page と同じサイトとだけ Cookie をやり取りする。
func (f *Fetcher) FetchImage(ctx context.Context, rawurl string, page *url.URL) ([]byte, error) {
	return f.fetchImage(ctx, rawurl, page, false)
}

func (f *Fetcher) fetchImage(ctx context.Context, rawurl string, page *url.URL, reload bool) ([]byte, error) {
	return f.fetchPart(ctx, rawurl, page, imageAccept, isImageType, reload)
}

// fetchPart は page の部品（画像と CSS）を取得する。CSS も、Cookie とキャッシュの扱いは画像と同じにする。
// accept は要求する種類、isType は受け付ける Content-Type。
func (f *Fetcher) fetchPart(ctx context.Context, rawurl string, page *url.URL, accept string, isType func(string) bool, reload bool) ([]byte, error) {
	u, err := url.Parse(rawurl)
	if err != nil {
		return nil, i18n.Error("URLが不正です")
	}
	u.User = nil // ページが指定した認証情報を、利用者の操作なしに送らない
	cleanURL := u.String()

	if _, err := checkFetchURL(cleanURL, ""); err != nil {
		return nil, err
	}
	rule := cookieRule{site: page, image: true}
	scope := f.cookieScopeKey(cleanURL, rule)
	var reval *cacheEntry
	if !reload && f.cache != nil {
		// 画像と CSS は同じ索引を使うので、同じ URL を違う種類として受け取ったものは使わない
		if cached := f.cache.lookup(true, scope+cleanURL); cached != nil && (cached.ContentType == "" || isType(cached.ContentType)) {
			if cached.fresh(f.cache.now()) {
				return cached.Body, nil
			}
			if cached.canRevalidate() {
				reval = cached
			}
		}
	}

	timeout := f.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	resp, tracker, err := f.request(ctx, cleanURL, "", accept, nil, rule, reval)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if reval != nil && resp.StatusCode == http.StatusNotModified {
		updated := f.cache.refresh304(true, scope+cleanURL, reval, resp.Header, tracker.usedCookie)
		return updated.Body, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	if ct != "" && !isType(ct) {
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedType, ct)
	}
	limit := f.MaxBodySize
	if limit <= 0 {
		limit = DefaultMaxBodySize
	}
	if resp.ContentLength > limit {
		return nil, ErrTooLarge
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if int64(len(body)) > limit {
		return nil, ErrTooLarge
	}
	if err != nil {
		return nil, err
	}
	if f.cache != nil {
		f.cache.store(true, scope+cleanURL, cacheEntry{
			FinalURL:    tracker.lastURL,
			ContentType: ct,
			StatusCode:  resp.StatusCode,
			Body:        body,
		}, resp.Header, tracker.usedCookie)
	}
	return body, nil
}

type requestTrackingTransport struct {
	transport  http.RoundTripper
	lastURL    string
	approved   string // 利用者が送信を認めた URL。最初の要求だけは検査せずに通す
	usedCookie bool   // 要求に Cookie や認証情報を付けたか、応答で Set-Cookie を受け取った

	jar  *cookieJar
	rule cookieRule
}

// cookieRule は Cookie をやり取りする条件。site は要求の元になったページ（利用者の入力なら nil）。
type cookieRule struct {
	site  *url.URL
	image bool
}

func pageCookies(post *postForm) cookieRule {
	if post == nil {
		return cookieRule{}
	}
	return cookieRule{site: parseURLOr(post.origin, nil)}
}

// allow は req に Cookie を付けてよいか（send）と、応答の Cookie を受け取ってよいか（receive）を返す。
//
// 別のサイトへの POST には付けない。"https://evil.example/" のフォームから、利用者がログイン中の
// "https://bank.example/transfer" へ送らせる攻撃（CSRF）を防ぐため。ブラウザーが SameSite の指定のない Cookie に
// 使う Lax と同じ扱いで、リンクやリダイレクトによる GET には付ける。
func (c cookieRule) allow(req *http.Request) (send, receive bool) {
	switch {
	case c.image:
		same := sameSite(c.site, req.URL)
		return same, same
	case req.Method != http.MethodGet:
		return sameSite(c.site, req.URL), true
	}
	return true, true
}

func (t *requestTrackingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	approved := t.approved
	t.approved = "" // 転送されて同じ URL に戻ってきた要求は、利用者の操作ではないので通さない
	if approved == "" || req.URL.String() != approved {
		if err := core.CheckURLCredentials(req.URL, false); err != nil {
			return nil, err
		}
	}
	if req.URL.User != nil || req.Header.Get("Authorization") != "" {
		t.usedCookie = true
	}
	t.lastURL = req.URL.String()
	if t.jar == nil {
		resp, err := t.transport.RoundTrip(req)
		if err == nil && resp != nil && len(resp.Header.Values("Set-Cookie")) > 0 {
			t.usedCookie = true
		}
		return resp, err
	}
	// Cookie はリダイレクトのたびに、その URL のものを付け直す。http.Client が次の要求へ引き継がないよう、
	// 元の req ではなく写しに付ける
	send, receive := t.rule.allow(req)
	if header := t.jar.header(req.URL); send && header != "" {
		req = req.Clone(req.Context())
		req.Header.Set("Cookie", header)
		t.usedCookie = true
	}
	resp, err := t.transport.RoundTrip(req)
	if err == nil && resp != nil {
		if len(resp.Header.Values("Set-Cookie")) > 0 {
			t.usedCookie = true
		}
		if receive {
			t.jar.receive(req.URL, resp.Header)
		}
	}
	return resp, err
}

// decodeBody は本文を UTF-8 にデコードする Reader を返す。
// HTML は Content-Type の charset（なければ BOM や HTML 内の meta から推定）でデコードする。
// テキストは HTML として扱わず、Content-Type の charset があればそのラベルで、なければ BOM に従い、
// BOM もなければ UTF-8 としてデコードする（本文中の meta タグ風の文字列には影響されない）。
// XML は、どちらもなければ XML 宣言の encoding に従う。
func decodeBody(r io.Reader, ct string) (io.Reader, error) {
	if isHTMLType(ct) {
		decoded, err := charset.NewReader(r, ct)
		if errors.Is(err, io.EOF) { // 本文が空
			return bytes.NewReader(nil), nil
		}
		return decoded, err
	}
	if _, params, err := mime.ParseMediaType(ct); err == nil {
		if label := strings.TrimSpace(params["charset"]); label != "" {
			// 未知のラベルなら、指定がない場合と同じく BOM か UTF-8 として読む
			if enc, err := htmlindex.Get(label); err == nil {
				return transform.NewReader(r, enc.NewDecoder()), nil
			}
		}
	}
	var fallback encoding.Encoding = unicode.UTF8
	if isXMLType(ct) {
		br := bufio.NewReader(r)
		head, _ := br.Peek(512)
		if enc, err := htmlindex.Get(xmlCharset(head)); err == nil {
			fallback = enc
		}
		r = br
	}
	return transform.NewReader(r, unicode.BOMOverride(fallback.NewDecoder())), nil
}

func isHTMLType(ct string) bool {
	mt := mediaType(ct)
	return mt == "text/html" || mt == "application/xhtml+xml"
}

func mediaType(ct string) string {
	if mt, _, err := mime.ParseMediaType(ct); err == nil {
		return mt
	}
	mt, _, _ := strings.Cut(ct, ";")
	return strings.ToLower(strings.TrimSpace(mt))
}

func isSupportedType(ct string) bool {
	switch mediaType(ct) {
	case "text/html", "application/xhtml+xml", "text/plain":
		return true
	}
	return isJSONType(ct) || isXMLType(ct)
}

func isImageType(ct string) bool {
	switch mediaType(ct) {
	case "image/png", "image/jpeg", "image/gif", "image/webp",
		"image/jpg": // 誤った表記だが、送ってくるサーバーがある
		return true
	}
	return false
}

// redactedError はエラーの原因を保持しつつ表示文字列から認証情報を除く。
type redactedError struct{ error }

func (e redactedError) Error() string { return redactURLPasswords(e.error.Error()) }
func (e redactedError) Unwrap() error { return e.error }

// hasNilURLError は err の連鎖に Err が nil の url.Error があるか調べる。http.Client は RoundTripper の
// エラーを url.Error で包むので、外側だけでなく内側の url.Error も確かめる。
func hasNilURLError(err error) bool {
	for err != nil {
		if urlErr, ok := err.(*url.Error); ok && (urlErr == nil || urlErr.Err == nil) {
			return true
		}
		err = errors.Unwrap(err)
	}
	return false
}

// refreshTarget は HTML の meta refresh の移動先を返す。
// 移動先がない・自分自身・http/https 以外の場合は ok が false。
// Fetch は期限内に返り、解析自体は協調的にキャンセルしない。本文はサイズ上限があり、
// 解析は短時間で終了し、期限後の結果は破棄される。
func (f *Fetcher) refreshTarget(ctx context.Context, res *Result) (string, bool, error) {
	if !res.IsHTML() {
		return "", false, nil
	}
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	type result struct {
		target string
		ok     bool
	}
	ch := make(chan result, 1)
	go func() {
		target, ok := f.parseRefreshTarget(res)
		ch <- result{target, ok}
	}()
	select {
	case <-ctx.Done():
		return "", false, ctx.Err()
	case r := <-ch:
		if err := ctx.Err(); err != nil {
			return "", false, err
		}
		return r.target, r.ok, nil
	}
}

func refreshTargetParsed(res *Result) (string, bool) {
	content, ok := findMetaRefresh(res.Body)
	if !ok {
		return "", false
	}
	_, target, ok := core.ParseMetaRefresh(content)
	if !ok || target == "" {
		return "", false
	}
	base, err := url.Parse(res.FinalURL)
	if err != nil {
		return "", false
	}
	ref, err := url.Parse(target)
	if err != nil || ref.User != nil {
		return "", false
	}
	resolveBase := base
	if !ref.IsAbs() && bytes.Contains(bytes.ToLower(res.Body), []byte("<base")) {
		if documentURL, ok := core.DocumentBase(res.Body, res.FinalURL); ok {
			resolveBase = parseURLOr(documentURL, base)
		}
	}
	next := resolveBase.ResolveReference(ref)
	if ref.Host == "" && ref.User == nil {
		next.User = nil
	}
	if core.ValidateURL(next) != nil {
		return "", false
	}
	next.Fragment, next.RawFragment = "", ""
	base.Fragment, base.RawFragment = "", ""
	baseCompare, nextCompare := *base, *next
	normalizeRefreshHost(&baseCompare)
	normalizeRefreshHost(&nextCompare)
	if baseCompare.Path == "" {
		baseCompare.Path = "/"
	}
	if nextCompare.Path == "" {
		nextCompare.Path = "/"
	}
	if nextCompare.String() == baseCompare.String() {
		return "", false
	}
	return next.String(), true
}

// parseURLOr は raw を解析した URL を返す。解析に失敗したら（nil を使わないよう）fallback を返す。
func parseURLOr(raw string, fallback *url.URL) *url.URL {
	if u, err := url.Parse(raw); err == nil {
		return u
	}
	return fallback
}

// normalizeRefreshHost は比較用 URL のホスト名と既定ポートを正規化する。
func normalizeRefreshHost(u *url.URL) {
	host, port := u.Hostname(), u.Port()
	if i := strings.IndexByte(host, '%'); i >= 0 {
		host = strings.ToLower(host[:i]) + host[i:]
	} else {
		host = strings.ToLower(host)
	}
	portNumber, err := strconv.ParseUint(port, 10, 16)
	if err == nil && ((u.Scheme == "http" && portNumber == 80) || (u.Scheme == "https" && portNumber == 443)) {
		port = ""
	}
	if port != "" {
		u.Host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		u.Host = "[" + host + "]"
	} else {
		u.Host = host
	}
}

// findMetaRefresh は HTML 名前空間の template 外にある最初の refresh を返す。
func findMetaRefresh(body []byte) (string, bool) {
	doc, err := html.ParseWithOptions(bytes.NewReader(body), html.ParseOptionEnableScripting(false))
	if err != nil {
		return "", false
	}
	// 深く入れ子になった文書でもスタックを消費しないよう、再帰せずポインタをたどって文書順に走査する
	for n := doc; n != nil; {
		skipChildren := false
		if n.Type == html.ElementNode && n.Namespace == "" {
			skipChildren = n.Data == "template"
			if n.Data == "meta" {
				if content, ok := metaRefreshContent(n); ok {
					return content, true
				}
			}
		}
		if !skipChildren && n.FirstChild != nil {
			n = n.FirstChild
			continue
		}
		for n != doc && n.NextSibling == nil {
			n = n.Parent
		}
		if n == doc {
			break
		}
		n = n.NextSibling
	}
	return "", false
}

// metaRefreshContent は meta 要素 n が refresh 指定なら、その content を返す。
func metaRefreshContent(n *html.Node) (string, bool) {
	var equiv, content string
	var hasEquiv, hasContent bool
	for _, a := range n.Attr {
		if a.Namespace != "" {
			continue
		}
		switch a.Key {
		case "http-equiv":
			if !hasEquiv {
				equiv, hasEquiv = a.Val, true
			}
		case "content":
			if !hasContent {
				content, hasContent = a.Val, true
			}
		}
	}
	if hasContent && strings.EqualFold(strings.TrimSpace(equiv), "refresh") {
		return content, true
	}
	return "", false
}
