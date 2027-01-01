package app

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// サーバーが有効期限を指定しないときの既定の有効期間。
	defaultPageFreshness  = 5 * time.Minute
	defaultImageFreshness = 1 * time.Hour
	maxCacheFreshness     = 30 * 24 * time.Hour

	// メモリ上の HTTP キャッシュの上限。
	maxMemCacheEntries = 200
	maxMemCacheBytes   = 32 << 20 // 32MB

	// ディスク上の HTTP キャッシュの上限。
	maxDiskCacheEntries = 500
	maxDiskCacheBytes   = 64 << 20 // 64MB

	cacheFileMagic = "KTBC01\n"
)

// cacheEntry は HTTP の GET 応答のキャッシュ1件分。ページは UTF-8 にデコードした本文、画像は復号前のバイト列を持つ。
type cacheEntry struct {
	URL          string `json:"url"`
	FinalURL     string `json:"final_url,omitempty"`
	ContentType  string `json:"content_type"`
	StatusCode   int    `json:"status_code"`
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"last_modified,omitempty"`
	FreshUntil   int64  `json:"fresh_until"` // UNIX 秒。この時刻より前なら通信せずに使える
	StoredAt     int64  `json:"stored_at"`   // UNIX 秒
	NoCache      bool   `json:"no_cache,omitempty"`
	Private      bool   `json:"private,omitempty"` // Cookie や認証付きの応答。ディスクには保存しない
	Image        bool   `json:"image,omitempty"`
	Lang         string `json:"lang,omitempty"` // 要求に付けた Accept-Language

	Body []byte `json:"-"`
}

func (e *cacheEntry) fresh(now time.Time) bool {
	return !e.NoCache && now.Unix() < e.FreshUntil
}

func (e *cacheEntry) canRevalidate() bool {
	return e.ETag != "" || e.LastModified != ""
}

func (e *cacheEntry) clone() *cacheEntry {
	c := *e
	c.Body = slices.Clone(e.Body)
	return &c
}

// httpCache はページと画像の GET 応答をメモリとディスクにキャッシュする。画像の取得と同時に使われるので mu で守る。
type httpCache struct {
	mu    sync.Mutex
	dir   string // 空ならメモリ上だけで覚える
	lang  string // 要求に付ける Accept-Language。違う値で受け取った応答は使わない。使い始めた後は変えない
	now   func() time.Time
	mem   map[string]*cacheEntry
	order []string // 最近使った順（末尾が一番新しい）
	bytes int64
	saves int // ディスクへ書き込んだ回数。一定回数ごとに古いファイルを掃除する
}

func newHTTPCache(dir string) *httpCache {
	return &httpCache{dir: dir, now: time.Now, mem: make(map[string]*cacheEntry)}
}

// cacheDirPath はディスクキャッシュの保存先を返す。決められなければ空文字を返す（起動中だけ覚える）。
func cacheDirPath() string {
	if dir := os.Getenv("KTB_CACHE_DIR"); dir != "" {
		return dir
	}
	if dir, err := os.UserCacheDir(); err == nil && dir != "" {
		return filepath.Join(dir, "ktb")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".cache", "ktb")
}

// cacheKey はキャッシュの索引に使う正規化した URL を返す。フラグメントと認証情報は除く。
func cacheKey(image bool, rawurl string) string {
	kind := "page:"
	if image {
		kind = "img:"
	}
	scope := ""
	if strings.HasPrefix(rawurl, "cookie:") {
		i := strings.IndexByte(rawurl[len("cookie:"):], ':')
		if i >= 0 {
			end := len("cookie:") + i + 1
			scope, rawurl = rawurl[:end], rawurl[end:]
		}
	} else if strings.HasPrefix(rawurl, "nocookie:") {
		scope, rawurl = "nocookie:", rawurl[len("nocookie:"):]
	}
	u, err := url.Parse(rawurl)
	if err != nil {
		return kind + scope + rawurl
	}
	u.Fragment, u.RawFragment = "", ""
	u.User = nil
	return kind + scope + u.String()
}

// hasExplicitAuth は URL に Basic 認証の指定が含まれるなら true を返す。
func hasExplicitAuth(rawurl string) bool {
	if rest, ok := strings.CutPrefix(rawurl, "cookie:"); ok {
		_, rawurl, _ = strings.Cut(rest, ":")
	} else if rest, ok := strings.CutPrefix(rawurl, "nocookie:"); ok {
		rawurl = rest
	}
	u, err := url.Parse(rawurl)
	return err == nil && u.User != nil
}

// lookup は rawurl のキャッシュを探す。まずメモリを見て、なければディスクから読み込む。
func (c *httpCache) lookup(image bool, rawurl string) *cacheEntry {
	if c == nil || hasExplicitAuth(rawurl) {
		return nil
	}
	key := cacheKey(image, rawurl)
	c.mu.Lock()
	if e, ok := c.mem[key]; ok {
		c.touchLocked(key)
		out := e.clone()
		c.mu.Unlock()
		return out
	}
	dir := c.dir
	c.mu.Unlock()

	if dir == "" {
		return nil
	}
	e, ok := readDiskCache(c.filePath(dir, key), key)
	if !ok || e.Lang != c.lang { // 設定を変えたのに、前の言語のページを出さない
		return nil
	}
	c.mu.Lock()
	c.putMemLocked(key, e)
	c.mu.Unlock()
	return e.clone()
}

// isFresh は、有効期限内の応答がメモリにあるなら true を返す。
func (c *httpCache) isFresh(image bool, rawurl string) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.mem[cacheKey(image, rawurl)]
	return ok && e.fresh(c.now())
}

// store は HTTP の応答からキャッシュを作って保存する。no-store やエラー応答、Vary: * などは保存しない。
// 保存しないときは、前に保存した応答も消す。再読込で 404 になったページを、次に開いたとき古い内容に戻さないため。
//
// リダイレクトされた応答も保存しない。開くたびに違うページへ転送する URL が、同じページに固定されるため。
// また、転送先の ETag などを元の URL に送ると、別の内容についての 304 を受け取りうる。
func (c *httpCache) store(image bool, reqURL string, entry cacheEntry, header http.Header, hadAuthOrCookie bool) {
	if c == nil || hasExplicitAuth(reqURL) {
		return
	}
	key := cacheKey(image, reqURL)
	cc := parseCacheControl(header.Values("Cache-Control"))
	redirected := entryTargetURL(key) != entryTargetURL(cacheKey(image, entry.FinalURL))
	if entry.StatusCode != http.StatusOK || varyBlocksCache(header) || cc.noStore || redirected {
		c.delete(image, reqURL)
		return
	}
	now := c.now()
	def := defaultPageFreshness
	if image {
		def = defaultImageFreshness
	}
	fresh := freshnessDuration(cc, header, now, def)
	entry.Image, entry.Lang = image, c.lang
	entry.URL = key
	entry.ETag = strings.TrimSpace(header.Get("ETag"))
	entry.LastModified = strings.TrimSpace(header.Get("Last-Modified"))
	entry.StoredAt = now.Unix()
	entry.NoCache = cc.noCache || fresh <= 0
	if fresh > 0 {
		entry.FreshUntil = now.Add(fresh).Unix()
	} else {
		entry.FreshUntil = now.Unix()
	}
	entry.Private = entry.Private || hadAuthOrCookie || cc.private || len(header.Values("Set-Cookie")) > 0 || varyHasCookieOrAuth(header)

	// 再検証の手がかりもなく有効期間も0の応答は、覚えても次は使えない
	if entry.NoCache && !entry.canRevalidate() {
		c.delete(image, reqURL)
		return
	}
	saved := entry.clone()

	c.mu.Lock()
	c.putMemLocked(entry.URL, saved)
	dir := c.dir
	shouldPrune := false
	if dir != "" && !saved.Private {
		c.saves++
		shouldPrune = c.saves == 1 || c.saves%32 == 0
	}
	c.mu.Unlock()

	if dir != "" && saved.Private {
		_ = os.Remove(c.filePath(dir, saved.URL)) // 前は公開の応答だったかもしれない
	}
	if dir != "" && !saved.Private {
		_ = writeDiskCache(c.filePath(dir, saved.URL), saved)
		if shouldPrune {
			pruneDiskCache(dir)
		}
	}
}

// refresh304 は 304 Not Modified の応答ヘッダーで既存のキャッシュの期限などを更新する。
func (c *httpCache) refresh304(image bool, reqURL string, prev *cacheEntry, header http.Header, hadAuthOrCookie bool) *cacheEntry {
	updated := prev.clone()
	if c == nil {
		return updated
	}
	cc := parseCacheControl(header.Values("Cache-Control"))
	if cc.noStore {
		c.delete(image, reqURL)
		return updated
	}
	now := c.now()
	def := defaultPageFreshness
	if image {
		def = defaultImageFreshness
	}
	if etag := strings.TrimSpace(header.Get("ETag")); etag != "" {
		updated.ETag = etag
	}
	if lm := strings.TrimSpace(header.Get("Last-Modified")); lm != "" {
		updated.LastModified = lm
	}
	fresh := freshnessDuration(cc, header, now, def)
	updated.StoredAt = now.Unix()
	updated.NoCache = cc.noCache || fresh <= 0
	if fresh > 0 {
		updated.FreshUntil = now.Add(fresh).Unix()
	} else {
		updated.FreshUntil = now.Unix()
	}
	if hadAuthOrCookie || cc.private || len(header.Values("Set-Cookie")) > 0 || varyHasCookieOrAuth(header) {
		updated.Private = true
	}

	key := cacheKey(image, reqURL)
	updated.URL = key
	c.mu.Lock()
	c.putMemLocked(key, updated.clone())
	dir := c.dir
	c.mu.Unlock()

	if dir != "" {
		path := c.filePath(dir, key)
		if updated.Private {
			_ = os.Remove(path)
		} else {
			_ = writeDiskCache(path, updated)
		}
	}
	return updated
}

// entryTargetURL は cacheKey の文字列から元の URL 部分を取り出す。
func entryTargetURL(key string) string {
	s := strings.TrimPrefix(strings.TrimPrefix(key, "page:"), "img:")
	if strings.HasPrefix(s, "cookie:") {
		if i := strings.IndexByte(s[len("cookie:"):], ':'); i >= 0 {
			s = s[len("cookie:")+i+1:]
		}
	} else if rest, ok := strings.CutPrefix(s, "nocookie:"); ok {
		s = rest
	}
	return s
}

// invalidateHost は POST 送信後などに、同じホストのページキャッシュを消す。フォーム送信の結果が古い表示のまま残らないようにするため。
func (c *httpCache) invalidateHost(rawurl string) {
	if c == nil {
		return
	}
	u, err := url.Parse(rawurl)
	if err != nil || u.Host == "" {
		return
	}
	c.mu.Lock()
	var removed []string
	for k, e := range c.mem {
		if e.Image {
			continue
		}
		if eu, err := url.Parse(entryTargetURL(k)); err == nil && sameOrigin(u, eu) {
			removed = append(removed, k)
		} else if fu, err := url.Parse(e.FinalURL); err == nil && sameOrigin(u, fu) {
			removed = append(removed, k)
		}
	}
	dir := c.dir
	for _, k := range removed {
		c.removeMemLocked(k)
	}
	c.mu.Unlock()

	if dir == "" {
		return
	}
	// 前回の起動で保存したものなど、メモリにないページもあるので、ディスクも調べる
	files, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, d := range files {
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".ktbc") {
			continue
		}
		path := filepath.Join(dir, d.Name())
		e, ok := readDiskMeta(path)
		if !ok || e.Image {
			continue
		}
		if eu, err := url.Parse(entryTargetURL(e.URL)); err == nil && sameOrigin(u, eu) {
			_ = os.Remove(path)
		}
	}
}

// readDiskMeta はキャッシュのファイルから、本文を除いた部分だけを読む。
func readDiskMeta(path string) (*cacheEntry, bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	head := make([]byte, len(cacheFileMagic)+4)
	if _, err := io.ReadFull(f, head); err != nil || string(head[:len(cacheFileMagic)]) != cacheFileMagic {
		return nil, false
	}
	size := binary.BigEndian.Uint32(head[len(cacheFileMagic):])
	if size == 0 || size > 1<<20 {
		return nil, false
	}
	meta := make([]byte, size)
	if _, err := io.ReadFull(f, meta); err != nil {
		return nil, false
	}
	var e cacheEntry
	return &e, json.Unmarshal(meta, &e) == nil
}

func (c *httpCache) delete(image bool, rawurl string) {
	if c == nil {
		return
	}
	key := cacheKey(image, rawurl)
	c.mu.Lock()
	c.removeMemLocked(key)
	dir := c.dir
	c.mu.Unlock()
	if dir != "" {
		_ = os.Remove(c.filePath(dir, key))
	}
}

// clear はメモリとディスクの両方のキャッシュをすべて削除する。
func (c *httpCache) clear() error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	c.mem = make(map[string]*cacheEntry)
	c.order = nil
	c.bytes = 0
	dir := c.dir
	c.mu.Unlock()

	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var firstErr error
	for _, d := range entries {
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".ktbc") {
			if err := os.Remove(filepath.Join(dir, d.Name())); err != nil && !os.IsNotExist(err) && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func (c *httpCache) touchLocked(key string) {
	if i := slices.Index(c.order, key); i >= 0 {
		c.order = slices.Delete(c.order, i, i+1)
		c.order = append(c.order, key)
	}
}

func (c *httpCache) removeMemLocked(key string) {
	if old, ok := c.mem[key]; ok {
		c.bytes -= int64(len(old.Body))
		delete(c.mem, key)
		if i := slices.Index(c.order, key); i >= 0 {
			c.order = slices.Delete(c.order, i, i+1)
		}
	}
}

func (c *httpCache) putMemLocked(key string, e *cacheEntry) {
	if int64(len(e.Body)) > maxMemCacheBytes {
		return
	}
	c.removeMemLocked(key)
	for len(c.order) > 0 && (len(c.order) >= maxMemCacheEntries || c.bytes+int64(len(e.Body)) > maxMemCacheBytes) {
		c.removeMemLocked(c.order[0])
	}
	c.mem[key] = e
	c.order = append(c.order, key)
	c.bytes += int64(len(e.Body))
}

func (c *httpCache) filePath(dir, key string) string {
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(dir, hex.EncodeToString(sum[:])+".ktbc")
}

// ---- Cache-Control / Expires / Vary の解釈 ----

type cacheControl struct {
	noStore bool
	noCache bool
	private bool
	hasMax  bool
	maxAge  time.Duration
}

func parseCacheControl(values []string) cacheControl {
	var cc cacheControl
	for _, line := range values {
		for part := range strings.SplitSeq(line, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			name, val, hasVal := strings.Cut(part, "=")
			name = strings.ToLower(strings.TrimSpace(name))
			val = strings.Trim(strings.TrimSpace(val), `"`)
			switch name {
			case "no-store":
				cc.noStore = true
			case "no-cache", "must-revalidate":
				if name == "no-cache" {
					cc.noCache = true
				}
			case "private":
				cc.private = true
			case "max-age":
				if hasVal {
					if sec, err := strconv.ParseInt(val, 10, 64); err == nil {
						cc.hasMax = true
						if sec <= 0 {
							cc.maxAge = 0
						} else {
							d := time.Duration(min(sec, int64(maxCacheFreshness/time.Second))) * time.Second
							cc.maxAge = d
						}
					}
				}
			}
		}
	}
	return cc
}

func freshnessDuration(cc cacheControl, header http.Header, now time.Time, def time.Duration) time.Duration {
	if cc.noCache {
		return 0
	}
	if cc.hasMax {
		return cc.maxAge
	}
	if exp := strings.TrimSpace(header.Get("Expires")); exp != "" {
		t, err := http.ParseTime(exp)
		if err != nil {
			// "0" や "-1" は「すでに期限切れ」の意味でよく使われる
			return 0
		}
		d := t.Sub(now)
		if d <= 0 {
			return 0
		}
		return min(d, maxCacheFreshness)
	}
	return def
}

// varyBlocksCache は Vary: * のように、再利用できる条件が分からない応答なら true を返す。
func varyBlocksCache(header http.Header) bool {
	for _, line := range header.Values("Vary") {
		for part := range strings.SplitSeq(line, ",") {
			if strings.TrimSpace(part) == "*" {
				return true
			}
		}
	}
	return false
}

// varyHasCookieOrAuth は Vary に Cookie や Authorization が含まれるなら true を返す。
func varyHasCookieOrAuth(header http.Header) bool {
	for _, line := range header.Values("Vary") {
		for part := range strings.SplitSeq(line, ",") {
			switch strings.ToLower(strings.TrimSpace(part)) {
			case "cookie", "authorization":
				return true
			}
		}
	}
	return false
}

// ---- ディスク読み書き ----

// writeDiskCache はキャッシュを1つのファイル（権限 0600）に書き出して置き換える。
// 形式: magic(7 bytes) + JSON の長さ(uint32 big-endian) + JSON + 本文。
func writeDiskCache(path string, e *cacheEntry) error {
	if int64(len(e.Body)) > DefaultMaxBodySize {
		return ErrTooLarge
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	meta, err := json.Marshal(e)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".ktbc-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		if tmpName != "" {
			_ = os.Remove(tmpName)
		}
	}()
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(meta)))
	if _, err := tmp.WriteString(cacheFileMagic); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(hdr[:]); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(meta); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(e.Body); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	tmpName = ""
	return nil
}

func readDiskCache(path, wantKey string) (*cacheEntry, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > DefaultMaxBodySize+(1<<20) {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.HasPrefix(string(data[:min(len(data), len(cacheFileMagic))]), cacheFileMagic) {
		return nil, false
	}
	rest := data[len(cacheFileMagic):]
	if len(rest) < 4 {
		return nil, false
	}
	metaLen := int(binary.BigEndian.Uint32(rest[:4]))
	rest = rest[4:]
	if metaLen <= 0 || metaLen > 1<<20 || metaLen > len(rest) {
		return nil, false
	}
	var e cacheEntry
	if err := json.Unmarshal(rest[:metaLen], &e); err != nil {
		return nil, false
	}
	if e.URL != wantKey || e.Private {
		return nil, false
	}
	body := rest[metaLen:]
	if int64(len(body)) > DefaultMaxBodySize {
		return nil, false
	}
	e.Body = body
	return &e, true
}

// pruneDiskCache はディスクキャッシュの件数と合計サイズを上限内に収める（古いファイルから削除）。
func pruneDiskCache(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type diskItem struct {
		path  string
		size  int64
		mtime time.Time
	}
	var items []diskItem
	var total int64
	for _, d := range entries {
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".ktbc") {
			continue
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		items = append(items, diskItem{
			path:  filepath.Join(dir, d.Name()),
			size:  info.Size(),
			mtime: info.ModTime(),
		})
		total += info.Size()
	}
	if len(items) <= maxDiskCacheEntries && total <= maxDiskCacheBytes {
		return
	}
	slices.SortFunc(items, func(a, b diskItem) int {
		return a.mtime.Compare(b.mtime)
	})
	for len(items) > 0 && (len(items) > maxDiskCacheEntries || total > maxDiskCacheBytes) {
		_ = os.Remove(items[0].path)
		total -= items[0].size
		items = items[1:]
	}
}
