package app

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

const (
	maxCookieBytes      = 4096           // 名前と値を合わせたバイト数の上限。超えたものは受け取らない
	maxCookiesPerDomain = 100            // 同じ Domain で覚える数の上限。超えたら古いものから消す
	maxCookies          = 3000           // 全体で覚える数の上限
	maxSetCookies       = 200            // 1つの応答で受け取る数の上限。何万個も並べた応答で画面が止まらないようにする
	maxPendingCookies   = 4 * maxCookies // 保存できない間、保存待ちにする数の上限
	maxCookieFileBytes  = 32 << 20       // 保存ファイルを読む上限

	maxCookieAge = 400 * 24 * time.Hour // 期限の上限（RFC 6265bis）。何十年も先の期限を付けるサイトがある

	cookieRetryInterval = 10 * time.Second // 保存に失敗したとき、次に試すまでの時間

	cookieFileHeader = "# Netscape HTTP Cookie File"
	httpOnlyPrefix   = "#HttpOnly_"
)

// cookieKey は同じ Cookie とみなす単位。
type cookieKey struct {
	domain, path, name string
	hostOnly           bool
}

// cookieData は Cookie の中身。変わったかどうかを == で比べる。
type cookieData struct {
	value            string
	secure, httpOnly bool
	expires          int64 // UNIX 時刻（秒）。0 なら期限のないセッション Cookie
}

func (d cookieData) expired(now time.Time) bool { return d.expires != 0 && d.expires <= now.Unix() }

// cookieSet は Cookie の集まり。order は覚えた順で、送る順番と、あふれたときに消す順番に使う。
type cookieSet struct {
	data  map[cookieKey]cookieData
	order []cookieKey
	other []string // 保存ファイルにある、使えない行。書き直しても失われないよう、そのまま残す
}

func (s *cookieSet) set(k cookieKey, d cookieData) {
	if s.data == nil {
		s.data = make(map[cookieKey]cookieData)
	}
	if _, ok := s.data[k]; !ok {
		s.order = append(s.order, k)
	}
	s.data[k] = d
}

// pruneHuge は、別のプログラムが書いた極端に大きいファイルのときだけ、反映に時間がかからないよう先に減らす。
// 普段は、http の応答を受け入れるかどうかを決める前に https 用の Cookie を消さないよう、反映してから減らす。
func (s *cookieSet) pruneHuge(now time.Time) {
	if len(s.order) > 4*maxCookies {
		s.prune(now)
	}
}

func (s *cookieSet) remove(k cookieKey) {
	if _, ok := s.data[k]; ok {
		delete(s.data, k)
		s.order = slices.DeleteFunc(s.order, func(o cookieKey) bool { return o == k })
	}
}

// prune は期限切れのものと、上限を超えたものを消す。updates に挙げたもの（先に渡したものほど優先）と https 用の Cookie をなるべく残し、
// 他を古い順に消す。
// 件数の制限で消したものがあれば true を返す。ログイン Cookie が、大量の細かい Cookie や http の応答に押し出されないようにするため。
func (s *cookieSet) prune(now time.Time, updates ...[]cookieUpdate) bool {
	var priority []func(cookieKey) bool
	seen := make(map[cookieKey]bool)
	for _, list := range updates {
		recent := make(map[cookieKey]bool)
		for _, up := range list {
			if !seen[up.key] { // http の応答で置き換えたものに、保存待ちの https の優先度を使わない
				recent[up.key] = !up.insecure
			}
		}
		for _, up := range list {
			seen[up.key] = true
		}
		priority = append(priority, func(k cookieKey) bool { return recent[k] })
	}
	priority = append(priority,
		func(k cookieKey) bool { return s.data[k].secure },
		func(cookieKey) bool { return true })
	perDomain := make(map[string]int)
	keep := make(map[cookieKey]bool)
	for _, wanted := range priority {
		for _, k := range slices.Backward(s.order) {
			if keep[k] || !wanted(k) || s.data[k].expired(now) || perDomain[k.domain] >= maxCookiesPerDomain || len(keep) >= maxCookies {
				continue
			}
			keep[k] = true
			perDomain[k.domain]++
		}
	}
	evicted := false
	s.order = slices.DeleteFunc(s.order, func(k cookieKey) bool {
		if !keep[k] {
			evicted = evicted || !s.data[k].expired(now)
			delete(s.data, k)
		}
		return !keep[k]
	})
	return evicted
}

// cookieUpdate は受け取った1つの Cookie（期限切れなら削除の指示）。
type cookieUpdate struct {
	key      cookieKey
	data     cookieData
	insecure bool // http の応答で受け取った
}

// cookieJar は Cookie を覚え、path があればファイルにも保存する。画像の取得と同時に使われるので mu で守る。
type cookieJar struct {
	mu      sync.Mutex
	path    string // 空ならメモリ上だけで覚える
	now     func() time.Time
	set     cookieSet
	pending []cookieUpdate // まだファイルに保存できていないもの。同じ Cookie は最後の1つだけ
	retryAt time.Time      // 保存に失敗したら、この時刻までは試さない
	err     error          // 保存や読み込みの失敗。画面に1回だけ出す
	warned  bool
}

func newCookieJar(path string) *cookieJar {
	j := &cookieJar{path: path, now: time.Now}
	if path == "" {
		return j
	}
	var set cookieSet
	target, err := resolveLink(path)
	if err == nil {
		set, err = readCookieFile(target)
	}
	if err != nil {
		j.fail(err)
	}
	set.prune(j.now())
	j.set = set
	return j
}

// loadCookies は保存先のファイルから Cookie を読み込む。設定に誤りがあれば、ログイン情報を意図しない場所に
// 保存しないよう、理由を知らせてメモリ上だけで覚える。
func (a *App) loadCookies() {
	path, err := a.cookiePath()
	a.fetcher.cookies = newCookieJar(path)
	if err != nil {
		a.fetcher.cookies.fail(err)
	}
}

// cookiePath は保存先を、環境変数 KTB_COOKIE_FILE、設定ファイルの [http] cookie_file、既定の場所の順に決める。
// 決められなければ空文字を返す（起動中だけ覚える）。
func (a *App) cookiePath() (string, error) {
	if path := os.Getenv("KTB_COOKIE_FILE"); path != "" {
		return path, nil
	}
	src, err := a.bookmarks.read(a.bookmarks.path)
	if err != nil {
		return "", err
	}
	path, err := core.ParseCookieFile(src)
	if err != nil {
		return "", err
	}
	home, homeErr := os.UserHomeDir()
	if path == "" {
		if homeErr != nil {
			return "", nil
		}
		return filepath.Join(home, ".local", "share", "ktb", "cookies.txt"), nil
	}
	expanded, ok := expandHomeDir(path)
	if !ok {
		return "", homeErr
	}
	if !filepath.IsAbs(expanded) { // FrontPage と同じく、起動したフォルダーによって保存先が変わらないようにする
		expanded = filepath.Join(filepath.Dir(a.bookmarks.path), expanded)
	}
	return expanded, nil
}

func (j *cookieJar) fail(err error) {
	if !j.warned {
		j.err, j.warned = err, true
	}
}

// takeError は、まだ利用者に知らせていない失敗を返す。
func (j *cookieJar) takeError() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	err := j.err
	j.err = nil
	return err
}

// ---- 送受信 ----

// cookieHost は Cookie の照合に使うホスト名（小文字の ASCII）を返す。Cookie を使えないホストなら空文字を返す。
func cookieHost(u *url.URL) string {
	if strings.Contains(u.Hostname(), "%") {
		return "" // "fe80::1%lanA" のようなゾーン付きの IPv6。ゾーンの比べ方が OS によって違うので使わない
	}
	return asciiHost(u.Hostname())
}

// asciiHost は http.Transport が接続するホスト名と同じ名前にする。先に小文字にすると、"İ.test"（U+0130）が
// 別のホスト "i.test" になってしまうので、元の文字のまま変換する。変換できなければ、接続もできないので空文字を返す。
// 末尾の "." は、検索ドメインの設定によって接続先が変わりうる（"a.test" が "a.test.corp.test" になる）ので除かない。
func asciiHost(host string) string {
	if strings.ContainsFunc(host, func(r rune) bool { return r >= utf8.RuneSelf }) {
		ascii, err := idna.Lookup.ToASCII(host)
		if err != nil {
			return ""
		}
		host = ascii
	}
	return strings.ToLower(host)
}

func isIPHost(host string) bool { return net.ParseIP(host) != nil }

func domainMatch(host, domain string) bool {
	return host == domain || (strings.HasSuffix(host, "."+domain) && !isIPHost(host))
}

func pathMatch(path, cookiePath string) bool {
	return path == cookiePath ||
		(strings.HasPrefix(path, cookiePath) && (strings.HasSuffix(cookiePath, "/") || path[len(cookiePath)] == '/'))
}

func requestPath(u *url.URL) string {
	if path := u.EscapedPath(); strings.HasPrefix(path, "/") {
		return path
	}
	return "/"
}

// header は u への要求に付ける Cookie ヘッダーの値を返す。なければ空文字。
func (j *cookieJar) header(u *url.URL) string {
	j.mu.Lock()
	defer j.mu.Unlock()
	host, path, now := cookieHost(u), requestPath(u), j.now()
	var keys []cookieKey
	for _, k := range j.set.order {
		d := j.set.data[k]
		if d.expired(now) || (d.secure && u.Scheme != "https") || !pathMatch(path, k.path) {
			continue
		}
		if k.domain == host || (!k.hostOnly && domainMatch(host, k.domain)) {
			keys = append(keys, k)
		}
	}
	// 同じ名前なら、パスの長い（より限定された）ものを先に送る決まり
	slices.SortStableFunc(keys, func(a, b cookieKey) int { return len(b.path) - len(a.path) })
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteString("; ")
		}
		b.WriteString(k.name + "=" + j.set.data[k].value)
	}
	return b.String()
}

// receive は u からの応答の Set-Cookie を覚え、保存する。
func (j *cookieJar) receive(u *url.URL, h http.Header) {
	lines := h.Values("Set-Cookie")
	if len(lines) == 0 {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	now := j.now()
	var updates []cookieUpdate
	for _, line := range lines[:min(len(lines), maxSetCookies)] {
		c, err := http.ParseSetCookie(line)
		if err != nil {
			continue
		}
		if up, ok := acceptCookie(u, c, now); ok {
			updates = append(updates, up)
		}
	}
	if len(updates) == 0 {
		return
	}
	if j.path != "" && !now.Before(j.retryAt) {
		err := j.save(updates)
		if err == nil {
			return // 保存した内容をメモリにも取り込んだ
		}
		j.fail(err)
		// 応答のたびに待たされないよう、しばらくはメモリ上だけで使う
		j.retryAt = j.now().Add(cookieRetryInterval)
	}
	fresh := j.path != "" && j.refresh(now)
	var accepted []cookieUpdate
	for _, up := range updates {
		_, existed := j.set.data[up.key]
		if !j.set.apply(up, now) {
			continue // 拒否したものを保存待ちに入れると、後で状況が変わったときに保存してしまう
		}
		accepted = append(accepted, up)
		if j.path == "" {
			continue
		}
		if fresh && !existed && up.data.expired(now) {
			continue // ない Cookie の削除を大量に指示されても、保存待ちをあふれさせない
		}
		j.pending = slices.DeleteFunc(j.pending, func(p cookieUpdate) bool { return p.key == up.key })
		if len(j.pending) >= maxPendingCookies {
			// 削除の指示から捨てる。覚えている Cookie は maxCookies 個までなので、その保存は失われない
			drop := max(slices.IndexFunc(j.pending, func(p cookieUpdate) bool { return p.data.expired(now) }), 0)
			j.pending = slices.Delete(j.pending, drop, drop+1)
		}
		j.pending = append(j.pending, up)
	}
	j.set.prune(now, accepted, j.pending) // 保存するとき（save）と同じ優先度にする
	for i, p := range j.pending {
		if _, ok := j.set.data[p.key]; !ok { // 件数の制限で消えたものは、ファイルからも消す
			j.pending[i].data = cookieData{expires: 1}
		}
	}
}

// refresh は、保存できない間も別の ktb の変更に合わせて受け入れるかどうかを決められるよう、メモリの内容を
// 「最新のファイルに保存待ちのものを反映した状態」にする。ファイルの置き換えは一度に行われるので、読むだけなら
// ロックは要らない。読めなければ今の内容を使い続け、false を返す。
func (j *cookieJar) refresh(now time.Time) bool {
	path, err := resolveLink(j.path)
	if err != nil {
		return false
	}
	if _, err := os.Stat(path); err != nil {
		return false
	}
	set, err := readCookieFile(path)
	if err != nil {
		return false
	}
	set.pruneHuge(now)
	for _, up := range j.pending {
		set.apply(up, now)
	}
	j.set = set // 件数は、受け取った Cookie を反映した後で減らす
	return true
}

// flush は、まだ保存できていない Cookie をもう一度保存してみる。終了するときに呼ぶ。
func (j *cookieJar) flush() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(j.pending) > 0 {
		_ = j.save(nil)
	}
}

// apply は up を反映し、受け入れたら true を返す。http の応答で https 用の Cookie を置き換えようとしたときは、
// 何もせず false を返す。
func (s *cookieSet) apply(up cookieUpdate, now time.Time) bool {
	if up.insecure { // 盗聴・改ざんされうる応答に、https 用の Cookie を隠したり消したりさせない
		k := up.key
		for other, od := range s.data {
			if od.secure && !od.expired(now) && other.name == k.name && pathMatch(k.path, other.path) &&
				(domainMatch(other.domain, k.domain) || domainMatch(k.domain, other.domain)) {
				return false
			}
		}
	}
	if up.data.expired(now) {
		s.remove(up.key)
	} else {
		if s.data[up.key].expired(now) { // 期限切れの Cookie の順番を引き継いで、先に消されないようにする
			s.remove(up.key)
		}
		s.set(up.key, up.data)
	}
	return true
}

// acceptCookie は u からの応答で受け取ってよい Cookie かどうかを調べる。
func acceptCookie(u *url.URL, c *http.Cookie, now time.Time) (cookieUpdate, bool) {
	none := func() (cookieUpdate, bool) { return cookieUpdate{}, false }
	value := c.Value
	if c.Quoted {
		value = `"` + value + `"` // 引用符も値の一部として、受け取ったまま返す
	}
	if len(c.Name)+len(value) > maxCookieBytes {
		return none()
	}
	host := cookieHost(u)
	if host == "" {
		return none()
	}
	k := cookieKey{domain: host, path: c.Path, name: c.Name, hostOnly: true}
	if domain := strings.TrimPrefix(c.Domain, "."); domain != "" {
		if strings.HasSuffix(domain, ".") { // "a.test." はホスト名 "a.test" と一致しない
			return none()
		}
		domain = asciiHost(domain)
		suffix, _ := publicsuffix.PublicSuffix(domain)
		switch {
		case suffix == domain || isIPHost(host):
			// "co.uk" や "github.io" を指定して、他人のサイトにも送らせることはできない。
			// サイト自身がその名前（localhost など）なら、そのホストだけのものとして受け取る
			if domain != host {
				return none()
			}
		case !domainMatch(host, domain):
			return none()
		default:
			k.domain, k.hostOnly = domain, false
		}
	}
	if !strings.HasPrefix(k.path, "/") {
		path := requestPath(u)
		k.path = path[:max(strings.LastIndexByte(path, '/'), 1)]
	}
	if len(k.path) > maxCookieBytes || strings.ContainsFunc(k.path, func(r rune) bool { return r < ' ' || r == 0x7f }) {
		return none()
	}
	d := cookieData{value: value, secure: c.Secure, httpOnly: c.HttpOnly}
	switch {
	case c.MaxAge < 0:
		d.expires = 1
	case c.MaxAge > 0:
		d.expires = now.Add(time.Duration(min(int64(c.MaxAge), int64(maxCookieAge/time.Second))) * time.Second).Unix()
	case !c.Expires.IsZero():
		// 「1970年1月1日」は削除の指示によく使われる。0 はセッション Cookie の印なので 1 にする
		d.expires = min(max(c.Expires.Unix(), 1), now.Add(maxCookieAge).Unix())
	}
	if !safeCookiePrefix(k, d, c.Path) {
		return none()
	}
	insecure := u.Scheme != "https"
	if insecure && d.secure {
		return none()
	}
	// 値などは巨大なヘッダーの一部を指していることがある。ヘッダー全体がメモリに残らないよう写しを持つ
	k.domain, k.path, k.name, d.value = strings.Clone(k.domain), strings.Clone(k.path), strings.Clone(k.name), strings.Clone(d.value)
	return cookieUpdate{k, d, insecure}, true
}

// safeCookiePrefix は "__Secure-" "__Host-" で始まる名前の約束を満たすかどうかを返す。
func safeCookiePrefix(k cookieKey, d cookieData, explicitPath string) bool {
	name := strings.ToLower(k.name)
	switch {
	case strings.HasPrefix(name, "__secure-"):
		return d.secure
	case strings.HasPrefix(name, "__host-"):
		return d.secure && k.hostOnly && explicitPath == "/"
	}
	return true
}

// sameSite は a と b が同じサイト（スキームと、"example.co.uk" のような登録単位のドメインが同じ）なら true を返す。
func sameSite(a, b *url.URL) bool {
	if a == nil || b == nil || a.Scheme != b.Scheme {
		return false
	}
	ha, hb := cookieHost(a), cookieHost(b)
	if ha == hb && ha != "" {
		return true
	}
	if ha == "" || hb == "" || isIPHost(ha) || isIPHost(hb) {
		return false
	}
	// publicsuffix は "a.test." のような末尾の "." を受け付けない。片方だけにあるなら別のホストとして扱う
	da, dotA := strings.CutSuffix(ha, ".")
	db, dotB := strings.CutSuffix(hb, ".")
	sa, errA := publicsuffix.EffectiveTLDPlusOne(da)
	sb, errB := publicsuffix.EffectiveTLDPlusOne(db)
	return dotA == dotB && errA == nil && errB == nil && sa == sb
}

// ---- 保存 ----

var errLinkLoop = i18n.Error("保存先のリンクをたどれません")

var errNotCookieFile = i18n.Error("Cookie の保存ファイルの形式が正しくありません")

// readCookieFile は Netscape 形式のファイルを読む。ファイルがなければ空を返す。
// 別のファイルを間違えて指定したときに上書きしないよう、形式が違えば errNotCookieFile を返す。
func readCookieFile(path string) (cookieSet, error) {
	var set cookieSet
	body, err := readRegularFile(path, maxCookieFileBytes, errNotCookieFile)
	if errors.Is(err, os.ErrNotExist) {
		return set, nil
	}
	if err != nil {
		return set, err
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return set, nil
	}
	first, _, _ := strings.Cut(string(body), "\n")
	if first = strings.TrimRight(first, " \r"); first != cookieFileHeader && first != "# HTTP Cookie File" {
		return set, errNotCookieFile
	}
	for line := range strings.SplitSeq(string(body), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) == "" || (strings.HasPrefix(line, "#") && !strings.HasPrefix(line, httpOnlyPrefix)) {
			continue
		}
		if strings.Count(line, "\t") != 6 { // 途中で切れているなど。書き直すと元の内容が失われる
			return cookieSet{}, errNotCookieFile
		}
		if k, d, ok := parseCookieLine(line); ok {
			set.set(k, d)
		} else {
			set.other = append(set.other, line)
		}
	}
	return set, nil
}

// readRegularFile は path を読む。普通のファイルでないか、limit バイトを超えるなら invalid を返す。
func readRegularFile(path string, limit int64, invalid error) ([]byte, error) {
	// 名前付きパイプを開くと書き手を待って止まるので、待たずに開いてから種類を確かめる
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, invalid
	}
	body, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err == nil && int64(len(body)) > limit {
		err = invalid
	}
	return body, err
}

// parseCookieLine は「ドメイン・サブドメインにも送るか・パス・Secure・期限・名前・値」をタブで区切った行を読む。
func parseCookieLine(line string) (cookieKey, cookieData, bool) {
	line, httpOnly := strings.CutPrefix(line, httpOnlyPrefix)
	fields := strings.Split(line, "\t")
	if strings.HasPrefix(line, "#") || len(fields) != 7 {
		return cookieKey{}, cookieData{}, false
	}
	for _, flag := range []string{fields[1], fields[3]} {
		if flag != "TRUE" && flag != "FALSE" { // 壊れた Secure の欄を「http でも送ってよい」と読まない
			return cookieKey{}, cookieData{}, false
		}
	}
	domain := strings.ToLower(strings.TrimPrefix(fields[0], "."))
	k := cookieKey{domain: domain, hostOnly: fields[1] != "TRUE", path: fields[2], name: fields[5]}
	d := cookieData{value: fields[6], secure: fields[3] == "TRUE", httpOnly: httpOnly}
	if isIPHost(domain) {
		k.hostOnly = true // Python 版は IP アドレスでも TRUE と書く。"www.127.0.0.1" には送らない
	}
	if fields[4] != "" { // Python 版の ktb は、期限のない Cookie の期限を空にする
		n, err := strconv.ParseFloat(fields[4], 64)
		if err != nil || !(n >= 0 && n <= 1<<53) { // NaN もここで除く
			return cookieKey{}, cookieData{}, false
		}
		d.expires = int64(n)
	}
	// 書き換えられたファイルから、要求のヘッダーに余計な行を作らせない
	c := http.Cookie{Name: k.name, Value: strings.Trim(d.value, `"`)}
	if domain == "" || !strings.HasPrefix(k.path, "/") || c.Valid() != nil {
		return cookieKey{}, cookieData{}, false
	}
	if suffix, _ := publicsuffix.PublicSuffix(domain); suffix == domain && !k.hostOnly {
		return cookieKey{}, cookieData{}, false
	}
	return k, d, true
}

func writeCookies(w io.Writer, set *cookieSet) error {
	b := bufio.NewWriter(w)
	b.WriteString(cookieFileHeader + "\n# " + i18n.T("KTB が書き込むファイルです。ログイン情報を含むので、他人に渡さないでください。") + "\n\n")
	flag := map[bool]string{true: "TRUE", false: "FALSE"}
	for _, k := range set.order {
		d := set.data[k]
		domain, expires := k.domain, ""
		if !k.hostOnly {
			domain = "." + domain
		}
		if d.expires != 0 {
			expires = strconv.FormatInt(d.expires, 10)
		}
		if d.httpOnly {
			domain = httpOnlyPrefix + domain
		}
		b.WriteString(strings.Join([]string{domain, flag[!k.hostOnly], k.path, flag[d.secure], expires, k.name, d.value}, "\t") + "\n")
	}
	for _, line := range set.other {
		b.WriteString(line + "\n")
	}
	return b.Flush()
}

// save は、保存ファイルの最新の内容に、保存待ちのものと updates を反映して書き、メモリにも取り込む。
// 別の ktb が保存した Cookie を消さず、自分も使えるようにするため。https 用の Cookie の保護や件数の制限も、
// 古いことがあるメモリの内容ではなく、最新の内容に対して調べる。失敗したら、メモリの内容は変えない。
func (j *cookieJar) save(updates []cookieUpdate) error {
	path, err := resolveLink(j.path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	unlock, err := lockFile(path + ".lock")
	if err != nil {
		return err
	}
	defer unlock()

	merged, err := readCookieFile(path)
	if err != nil {
		return err
	}
	now, changed := j.now(), false
	merged.pruneHuge(now)
	apply := func(list []cookieUpdate) []cookieUpdate { // 受け入れたものだけを返す
		var accepted []cookieUpdate
		for _, up := range list {
			old, existed := merged.data[up.key]
			if merged.apply(up, now) {
				accepted = append(accepted, up)
			}
			d, exists := merged.data[up.key]
			changed = changed || existed != exists || old != d
		}
		return accepted
	}
	pending := apply(j.pending)
	latest := apply(updates)
	// 保存待ちのものも、受け取ったときと同じように優先して残す
	changed = merged.prune(now, latest, pending) || changed
	if changed { // 毎回同じ Cookie を返すサイトで、ファイルを書き直さない
		if err := replaceCookieFile(path, &merged); err != nil {
			return err
		}
	}
	j.set, j.pending = merged, nil
	return nil
}

// resolveLink は path がシンボリックリンクなら、リンク先のパスを返す。リンクそのものを普通のファイルに
// 置き換えないため。リンク先のファイルがまだなくても（filepath.EvalSymlinks と違って）リンク先を返す。
func resolveLink(path string) (string, error) {
	for range 40 {
		target, err := os.Readlink(path)
		if err != nil {
			return path, nil // リンクではない
		}
		if !filepath.IsAbs(target) {
			dir, _ := filepath.Split(path)
			target = dir + target
		}
		// "alias/../jar.txt" の alias がリンクなら、".." は alias のリンク先から見た親になる。
		// 文字列のまま ".." を消さないよう、フォルダーの部分は実際にたどって決める
		dir, name := filepath.Split(target)
		real, err := filepath.EvalSymlinks(dir)
		switch {
		case err == nil:
			dir = real
		case slices.Contains(strings.FieldsFunc(dir, func(r rune) bool { return r < 0x80 && os.IsPathSeparator(uint8(r)) }), ".."):
			return "", err // フォルダーがまだなく、".." の行き先が決まらない
		}
		path = filepath.Join(dir, name)
	}
	return "", errLinkLoop
}

func replaceCookieFile(path string, set *cookieSet) error {
	// 使えない行が多すぎると上限を超える。そのまま書くと、次に読めなくなる
	return replaceFile(path, 0o600, maxCookieFileBytes, errNotCookieFile, func(w io.Writer) error { return writeCookies(w, set) })
}

// replaceFile は write の内容で path を置き換え、権限を mode にする。limit バイトを超えたら、置き換えずに tooLarge を返す。
func replaceFile(path string, mode os.FileMode, limit int64, tooLarge error, write func(io.Writer) error) error {
	// ログイン情報などを含むので、自分だけが読める一時ファイル（権限 0600）に書いてから置き換える
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = write(tmp)
	if info, statErr := tmp.Stat(); err == nil && (statErr != nil || info.Size() > limit) {
		err = tooLarge
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil && mode != 0o600 {
		err = os.Chmod(tmp.Name(), mode)
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
		for i := 0; err != nil && runtime.GOOS == "windows" && i < 10; i++ {
			// Windows では、別の ktb がファイルを読んでいる間は置き換えられない
			time.Sleep(20 * time.Millisecond)
			err = os.Rename(tmp.Name(), path)
		}
	}
	return err
}
