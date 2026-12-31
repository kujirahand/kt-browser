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
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"
)

const (
	maxCookieBytes      = 4096     // 名前と値を合わせたバイト数の上限。超えたものは受け取らない
	maxCookiesPerDomain = 100      // 同じ Domain で覚える数の上限。超えたら古いものから消す
	maxCookies          = 3000     // 全体で覚える数の上限
	maxCookieFileBytes  = 32 << 20 // 保存ファイルを読む上限

	maxCookieAge = 400 * 24 * time.Hour // 期限の上限（RFC 6265bis）。何十年も先の期限を付けるサイトがある

	maxPendingCookies   = 1000             // 保存できない間、覚えておく応答の数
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

func (s *cookieSet) remove(k cookieKey) {
	if _, ok := s.data[k]; ok {
		delete(s.data, k)
		s.order = slices.DeleteFunc(s.order, func(o cookieKey) bool { return o == k })
	}
}

// prune は期限切れのものと、上限を超えた古いものを消す。
func (s *cookieSet) prune(now time.Time) {
	perDomain := make(map[string]int)
	kept := 0
	var order []cookieKey
	for _, k := range slices.Backward(s.order) {
		if s.data[k].expired(now) || perDomain[k.domain] >= maxCookiesPerDomain || kept >= maxCookies {
			delete(s.data, k)
			continue
		}
		perDomain[k.domain]++
		kept++
		order = append(order, k)
	}
	slices.Reverse(order)
	s.order = order
}

// received は1つの応答で受け取った Set-Cookie。
type received struct {
	url   *url.URL
	lines []string
	at    time.Time
}

// cookieJar は Cookie を覚え、path があればファイルにも保存する。画像の取得と同時に使われるので mu で守る。
type cookieJar struct {
	mu      sync.Mutex
	path    string // 空ならメモリ上だけで覚える
	now     func() time.Time
	set     cookieSet
	pending []received // まだファイルに保存できていないもの
	retryAt time.Time  // 保存に失敗したら、この時刻までは試さない
	err     error      // 保存や読み込みの失敗。画面に1回だけ出す
	warned  bool
}

func newCookieJar(path string) *cookieJar {
	j := &cookieJar{path: path, now: time.Now}
	if path == "" {
		return j
	}
	set, err := readCookieFile(resolveLink(path))
	if err != nil {
		j.fail(err)
	}
	set.prune(j.now())
	j.set = set
	return j
}

// cookiePath は保存先を返す。決められなければ空文字を返す（起動中だけ覚える）。
func cookiePath() string {
	if path := os.Getenv("KTB_COOKIE_FILE"); path != "" {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local", "share", "ktb", "cookies.txt")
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

// cookieHost は Cookie の照合に使うホスト名（小文字の ASCII）を返す。
func cookieHost(u *url.URL) string {
	return asciiHost(u.Hostname())
}

// asciiHost は http.Transport が接続するホスト名と同じ名前にする。先に小文字にすると、"İ.test"（U+0130）が
// 別のホスト "i.test" になってしまうので、元の文字のまま変換する。変換できなければ、接続もできないので空文字を返す。
func asciiHost(host string) string {
	if strings.ContainsFunc(host, func(r rune) bool { return r >= utf8.RuneSelf }) {
		ascii, err := idna.Lookup.ToASCII(host)
		if err != nil {
			return ""
		}
		host = ascii
	}
	return strings.TrimSuffix(strings.ToLower(host), ".")
}

// isIPHost は IP アドレスなら true を返す。"fe80::1%z.a.test" のようなゾーン付きの IPv6 は net.ParseIP が
// 受け付けないので、ドメイン名に現れない ":" で見分ける。
func isIPHost(host string) bool {
	return strings.Contains(host, ":") || net.ParseIP(host) != nil
}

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
	r := received{u, lines, j.now()}
	if j.path == "" {
		j.set.apply(r)
		return
	}
	j.pending = append(j.pending, r)
	if len(j.pending) > maxPendingCookies {
		j.pending = j.pending[1:]
	}
	if !j.now().Before(j.retryAt) {
		err := j.save()
		if err == nil {
			return // 保存した内容をメモリにも取り込んだ
		}
		j.fail(err)
		// 応答のたびに待たされないよう、しばらくはメモリ上だけで使う
		j.retryAt = j.now().Add(cookieRetryInterval)
	}
	j.set.apply(r)
}

// flush は、まだ保存できていない Cookie をもう一度保存してみる。終了するときに呼ぶ。
func (j *cookieJar) flush() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(j.pending) > 0 {
		_ = j.save()
	}
}

// apply は応答の Set-Cookie を反映し、変わったら true を返す。
func (s *cookieSet) apply(r received) bool {
	changed := false
	for _, line := range r.lines {
		c, err := http.ParseSetCookie(line)
		if err != nil {
			continue
		}
		k, d, ok := s.accept(r.url, c, r.at)
		if !ok {
			continue
		}
		old, exists := s.data[k]
		switch {
		case d.expired(r.at):
			s.remove(k)
			changed = changed || exists
		case !exists || old != d:
			s.set(k, d)
			changed = true
		}
	}
	if changed {
		s.prune(r.at)
	}
	return changed
}

// accept は受け取ってよい Cookie かどうかを調べる。
func (s *cookieSet) accept(u *url.URL, c *http.Cookie, now time.Time) (cookieKey, cookieData, bool) {
	none := func() (cookieKey, cookieData, bool) { return cookieKey{}, cookieData{}, false }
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
	if u.Scheme != "https" {
		// 盗聴・改ざんされうる http の応答で、https 用の Cookie を作ったり置き換えたりさせない
		if d.secure {
			return none()
		}
		for other, od := range s.data {
			if od.secure && !od.expired(now) && other.name == k.name && (domainMatch(other.domain, k.domain) || domainMatch(k.domain, other.domain)) && pathMatch(k.path, other.path) {
				return none()
			}
		}
	}
	return k, d, true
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
	sa, errA := publicsuffix.EffectiveTLDPlusOne(ha)
	sb, errB := publicsuffix.EffectiveTLDPlusOne(hb)
	return errA == nil && errB == nil && sa == sb
}

// ---- 保存 ----

var errNotCookieFile = errors.New("Cookie の保存ファイルの形式が正しくありません")

// readCookieFile は Netscape 形式のファイルを読む。ファイルがなければ空を返す。
// 別のファイルを間違えて指定したときに上書きしないよう、形式が違えば errNotCookieFile を返す。
func readCookieFile(path string) (cookieSet, error) {
	var set cookieSet
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return set, nil
	}
	if err != nil {
		return set, err
	}
	if !info.Mode().IsRegular() { // 名前付きパイプなどは、開くだけで止まってしまう
		return set, errNotCookieFile
	}
	f, err := os.Open(path)
	if err != nil {
		return set, err
	}
	defer f.Close()
	body, err := io.ReadAll(io.LimitReader(f, maxCookieFileBytes+1))
	if err != nil {
		return set, err
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return set, nil
	}
	first, _, _ := strings.Cut(string(body), "\n")
	if first = strings.TrimRight(first, " \r"); len(body) > maxCookieFileBytes || (first != cookieFileHeader && first != "# HTTP Cookie File") {
		return set, errNotCookieFile
	}
	for line := range strings.SplitSeq(string(body), "\n") {
		if k, d, ok := parseCookieLine(strings.TrimSuffix(line, "\r")); ok {
			set.set(k, d)
		}
	}
	return set, nil
}

// parseCookieLine は「ドメイン・サブドメインにも送るか・パス・Secure・期限・名前・値」をタブで区切った行を読む。
func parseCookieLine(line string) (cookieKey, cookieData, bool) {
	line, httpOnly := strings.CutPrefix(line, httpOnlyPrefix)
	fields := strings.Split(line, "\t")
	if strings.HasPrefix(line, "#") || len(fields) != 7 {
		return cookieKey{}, cookieData{}, false
	}
	domain := strings.ToLower(strings.TrimPrefix(fields[0], "."))
	k := cookieKey{domain: domain, hostOnly: fields[1] != "TRUE", path: fields[2], name: fields[5]}
	d := cookieData{value: fields[6], secure: fields[3] == "TRUE", httpOnly: httpOnly}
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
	b.WriteString(cookieFileHeader + "\n# KTB が書き込むファイルです。ログイン情報を含むので、他人に渡さないでください。\n\n")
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
	return b.Flush()
}

// save は、保存ファイルの最新の内容に、受け取った Set-Cookie を改めて反映して書く。別の ktb が保存した Cookie を
// 消さず、自分も使えるようにするため。Secure の Cookie を http の応答で置き換えられないことなども、最新の内容に対して
// 確かめる。同じ Cookie を両方が変えたら、後から受け取った方が残る。
func (j *cookieJar) save() error {
	path := resolveLink(j.path)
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
	changed := false
	for _, r := range j.pending {
		changed = merged.apply(r) || changed
	}
	merged.prune(j.now())
	if changed {
		if err := replaceCookieFile(path, &merged); err != nil {
			return err
		}
	}
	j.set, j.pending = merged, nil
	return nil
}

// resolveLink は path がシンボリックリンクなら、リンク先のパスを返す。リンクそのものを普通のファイルに
// 置き換えないため。リンク先のファイルがまだなくても（filepath.EvalSymlinks と違って）リンク先を返す。
func resolveLink(path string) string {
	for range 40 {
		target, err := os.Readlink(path)
		if err != nil {
			break
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(path), target)
		}
		path = target
	}
	return path
}

func replaceCookieFile(path string, set *cookieSet) error {
	// ログイン情報を含むので、自分だけが読める一時ファイル（権限 0600）に書いてから置き換える
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = writeCookies(tmp, set)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	return err
}
