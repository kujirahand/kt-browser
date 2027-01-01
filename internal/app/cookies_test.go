package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/testenv"
)

func cookieURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func receive(t *testing.T, j *cookieJar, from string, lines ...string) {
	t.Helper()
	j.receive(cookieURL(t, from), http.Header{"Set-Cookie": lines})
}

func TestCookieScope(t *testing.T) {
	tests := []struct {
		from, line, to, want string
	}{
		{"https://a.test/", "n=v", "https://a.test/x", "n=v"},
		{"https://a.test/", "n=v", "https://sub.a.test/", ""},                         // Domain がなければそのホストだけ
		{"https://www.a.test/", "n=v; Domain=a.test", "https://x.a.test/", "n=v"},     // サブドメインにも送る
		{"https://www.a.test/", "n=v; Domain=.a.test", "https://a.test/", "n=v"},      // 先頭の点は無視する
		{"https://a.test/", "n=v; Domain=b.test", "https://b.test/", ""},              // 他人のドメイン
		{"https://a.test/", "n=v; Domain=sub.a.test", "https://sub.a.test/", ""},      // 自分のサブドメインは指定できない
		{"https://nota.test/", "n=v; Domain=a.test", "https://a.test/", ""},           // 文字列の末尾だけの一致
		{"https://x.co.uk/", "n=v; Domain=co.uk", "https://y.co.uk/", ""},             // 公開サフィックス
		{"https://x.github.io/", "n=v; Domain=github.io", "https://y.github.io/", ""}, // 個人ごとに配るドメイン
		{"https://x.com/", "n=v; Domain=com", "https://x.com/", ""},
		{"http://localhost/", "n=v; Domain=localhost", "http://localhost:8080/", "n=v"}, // ポートは区別しない
		{"http://127.0.0.1/", "n=v; Domain=0.0.1", "http://127.0.0.1/", ""},
		{"http://127.0.0.1/", "n=v", "http://127.0.0.1/", "n=v"},
		{"https://日本.test/", "n=v; Domain=xn--wgv71a.test", "https://www.日本.test/", "n=v"},
		{"https://A.TEST/", "n=v", "https://a.test/", "n=v"},
		{"https://a.test/dir/page", "n=v", "https://a.test/dir/other", "n=v"}, // Path の既定は今いるフォルダー
		{"https://a.test/dir/page", "n=v", "https://a.test/", ""},
		{"https://a.test/", "n=v; Path=/dir", "https://a.test/dir/x", "n=v"},
		{"https://a.test/", "n=v; Path=/dir", "https://a.test/directory", ""},
		{"https://a.test/", "n=v; Secure", "http://a.test/", ""},
		{"https://a.test/", "n=v; Secure", "https://a.test/", "n=v"},
		{"http://a.test/", "n=v; Secure", "https://a.test/", ""}, // http から https 用の Cookie は作れない
		{"https://a.test/", "__Host-n=v; Secure; Path=/", "https://a.test/", "__Host-n=v"},
		{"https://a.test/", "__Host-n=v; Secure; Path=/; Domain=a.test", "https://a.test/", ""},
		{"https://a.test/login", "__Host-n=v; Secure", "https://a.test/", ""}, // Path=/ の明示が必要
		{"http://[fe80::1%25lanA]/", "n=v", "http://[fe80::1%25lana]/", ""},   // ゾーンは大文字と小文字を区別する
		{"http://[::1]/", "n=v", "http://[::1]:8080/", "n=v"},
		{"https://a.test/", "n=v; Domain=a.test.", "https://sub.a.test/", ""},
		{"http://a.test/", "n=v", "http://a.test./", ""}, // 検索ドメインによっては別のサーバー
		{"http://a.test./", "n=v", "http://a.test./", "n=v"},
		{"https://i.test/", "n=v", "https://İ.test/", ""}, // 小文字にすると同じになる別のホスト
		{"http://a.test/", "n=v; Domain=a.test", "http://[fe80::1%25z.a.test]/", ""},
		{"https://a.test/", "__Secure-n=v", "https://a.test/", ""},
		{"https://a.test/", "n=v; Max-Age=60", "https://a.test/", "n=v"},
		{"https://a.test/", "n=v; Max-Age=0", "https://a.test/", ""},
		{"https://a.test/", "n=v; Max-Age=9223372036", "https://a.test/", "n=v"},
		{"https://a.test/", "n=v; Expires=Thu, 01 Jan 1970 00:00:00 GMT", "https://a.test/", ""},
		{"https://a.test/", `n="q v"`, "https://a.test/", `n="q v"`},
		{"https://a.test/", "n=" + strings.Repeat("x", maxCookieBytes), "https://a.test/", ""},
	}
	for _, tt := range tests {
		j := newCookieJar("")
		receive(t, j, tt.from, tt.line)
		if got := j.header(cookieURL(t, tt.to)); got != tt.want {
			t.Errorf("%s が %.60q → %s: %q, want %q", tt.from, tt.line, tt.to, got, tt.want)
		}
	}
}

func TestCookieOrderAndReplace(t *testing.T) {
	j := newCookieJar("")
	receive(t, j, "https://a.test/", "a=1", "b=2; Path=/x/y", "c=3; Path=/x", "s=1; Secure")
	receive(t, j, "https://a.test/", "a=9")
	receive(t, j, "http://a.test/", "s=evil") // http の応答で Secure の Cookie を置き換えられない
	if got := j.header(cookieURL(t, "https://a.test/x/y")); got != "b=2; c=3; a=9; s=1" {
		t.Errorf("got %q", got)
	}
	now := time.Now()
	receive(t, j, "https://a.test/", "a=1; Max-Age=60")
	j.now = func() time.Time { return now.Add(time.Hour) }
	if got := j.header(cookieURL(t, "https://a.test/")); got != "s=1" {
		t.Errorf("期限切れの Cookie を送った: %q", got)
	}
}

func TestCookieLimit(t *testing.T) {
	j := newCookieJar("")
	for i := range maxCookiesPerDomain + 5 {
		receive(t, j, "https://a.test/", fmt.Sprintf("n%d=v", i))
	}
	got := j.header(cookieURL(t, "https://a.test/"))
	if n := strings.Count(got, "="); n != maxCookiesPerDomain || strings.Contains(got, "n4=") || !strings.Contains(got, "n5=") {
		t.Errorf("%d 個: %.80q", n, got)
	}
}

func TestCookieFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dir", "cookies.txt")
	j := newCookieJar(path)
	receive(t, j, "https://www.a.test/", "sess=1; HttpOnly; Secure", "dom=2; Domain=a.test; Max-Age=3600", "gone=3")
	receive(t, j, "https://www.a.test/", "gone=; Max-Age=0")
	if err := j.takeError(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, %v", info.Mode(), err)
	}
	body, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(body), "# Netscape HTTP Cookie File\n") ||
		!strings.Contains(string(body), "#HttpOnly_www.a.test\tFALSE\t/\tTRUE\t\tsess\t1\n") ||
		!strings.Contains(string(body), ".a.test\tTRUE\t/\tFALSE\t") || strings.Contains(string(body), "gone") {
		t.Errorf("file = %s", body)
	}
	// 再起動しても、セッション Cookie を含めて残る
	if got := newCookieJar(path).header(cookieURL(t, "https://www.a.test/")); got != "sess=1; dom=2" {
		t.Errorf("読み直し = %q", got)
	}
	if files, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*")); len(files) != 2 { // 本体とロック
		t.Errorf("一時ファイルが残った: %v", files)
	}
}

// 2つの ktb を同時に使っても、互いの Cookie を消さない。
func TestCookieFileShared(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies.txt")
	receive(t, newCookieJar(path), "https://a.test/", "old=1", "del=1")
	a, b := newCookieJar(path), newCookieJar(path)
	receive(t, a, "https://a.test/", "a=1", "same=a", "del=; Max-Age=0")
	receive(t, b, "https://a.test/", "b=1", "same=b")
	if got := newCookieJar(path).header(cookieURL(t, "https://a.test/")); got != "old=1; a=1; same=b; b=1" {
		t.Errorf("file = %q", got)
	}
	if got := b.header(cookieURL(t, "https://a.test/")); got != "old=1; a=1; same=b; b=1" {
		t.Errorf("別の ktb の Cookie を取り込んでいない: %q", got)
	}

	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			newCookieJar(path).receive(&url.URL{Scheme: "https", Host: "c.test"}, http.Header{"Set-Cookie": {fmt.Sprintf("n%d=1", i)}})
		})
	}
	wg.Wait()
	if got := newCookieJar(path).header(cookieURL(t, "https://c.test/")); strings.Count(got, "=") != 8 {
		t.Errorf("同時の保存で失われた: %q", got)
	}
}

// 別の ktb が保存した Cookie に対しても、削除と Secure の保護が働く。
func TestCookieFileSharedChecks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies.txt")
	a, b := newCookieJar(path), newCookieJar(path)
	receive(t, a, "https://a.test/", "sid=secret; Secure", "del=1; Path=/")
	receive(t, b, "http://a.test/", "sid=plain", "del=; Path=/; Max-Age=0")
	if got := newCookieJar(path).header(cookieURL(t, "https://a.test/")); got != "sid=secret" {
		t.Errorf("got %q", got)
	}
}

func TestCookieExpiredSecureDoesNotBlock(t *testing.T) {
	j := newCookieJar("")
	now := time.Now()
	receive(t, j, "https://a.test/", "sid=old; Secure; Max-Age=1")
	j.now = func() time.Time { return now.Add(time.Minute) }
	receive(t, j, "http://a.test/", "sid=new")
	if got := j.header(cookieURL(t, "http://a.test/")); got != "sid=new" {
		t.Errorf("got %q", got)
	}
}

// 保存できない間に受け取った Cookie も、後で保存する。
func TestCookieSaveRetry(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cookies.txt")
	if err := os.Mkdir(path, 0o700); err != nil { // フォルダーなので読めない
		t.Fatal(err)
	}
	j := newCookieJar(path)
	receive(t, j, "https://a.test/", "a=1")
	receive(t, j, "https://a.test/", "b=2")
	receive(t, j, "https://a.test/", "big="+strings.Repeat("x", 1<<20))
	for range maxCookies + 10 { // 同じ Cookie を何度受け取っても、他の変更を押し出さない
		receive(t, j, "https://a.test/", "b=2")
	}
	if len(j.pending) != 2 {
		t.Errorf("保存待ち = %d", len(j.pending))
	}
	if got := j.header(cookieURL(t, "https://a.test/")); got != "a=1; b=2" {
		t.Errorf("メモリ上 = %q", got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	j.flush()
	if got := newCookieJar(path).header(cookieURL(t, "https://a.test/")); got != "a=1; b=2" {
		t.Errorf("保存 = %q", got)
	}
}

// 保存待ちの Secure の Cookie を、http の応答が置き換えない。
func TestCookiePendingSecure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies.txt")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	j := newCookieJar(path)
	receive(t, j, "https://a.test/", "sid=login; Secure; Path=/")
	receive(t, j, "http://a.test/", "sid=plain; Path=/")
	receive(t, j, "https://b.test/", "sid=old; Secure; Path=/")
	for i := range maxCookiesPerDomain { // b.test の sid が件数の制限で消える
		receive(t, j, "https://b.test/", fmt.Sprintf("c%d=1; Secure; Path=/", i))
	}
	receive(t, j, "https://b.test/", "c0=; Max-Age=0; Path=/") // http の Cookie が入る余地を作る
	receive(t, j, "http://b.test/", "sid=new; Path=/")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	j.flush()
	saved := newCookieJar(path)
	if got := saved.header(cookieURL(t, "https://a.test/")); got != "sid=login" {
		t.Errorf("got %q", got)
	}
	if got := saved.header(cookieURL(t, "https://b.test/")); !strings.Contains(got, "sid=new") {
		t.Errorf("got %q", got)
	}
}

// http の応答で拒否した Cookie は、後で https 用の Cookie が消えても保存しない。
func TestCookiePendingRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies.txt")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	j := newCookieJar(path)
	receive(t, j, "https://a.test/", "sid=login; Secure; Path=/")
	receive(t, j, "http://a.test/account", "sid=shadow; Path=/account")
	for i := range maxCookiesPerDomain {
		receive(t, j, "https://a.test/", fmt.Sprintf("c%d=1; Secure; Path=/", i))
	}
	receive(t, j, "https://a.test/", "c0=; Max-Age=0; Path=/") // http の Cookie が入る余地を作る
	receive(t, j, "http://a.test/", "sid=plain; Path=/")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	want := j.header(cookieURL(t, "https://a.test/account"))
	j.flush()
	got := newCookieJar(path).header(cookieURL(t, "https://a.test/account"))
	if got != want || strings.Contains(got, "shadow") || !strings.Contains(got, "sid=plain") {
		t.Errorf("保存後 %q, 保存前 %q", got, want)
	}
}

// 他の ktb がロックしていて保存できないときも、最新のファイルにある https 用の Cookie を守る。
func TestCookieFileLocked(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies.txt")
	a := newCookieJar(path)
	receive(t, newCookieJar(path), "https://a.test/", "sid=login; Secure; Path=/")
	unlock, err := lockFile(path + ".lock")
	if err != nil {
		t.Fatal(err)
	}
	receive(t, a, "http://a.test/", "sid=plain; Path=/", "aux=1; Path=/")
	unlock()
	if got := a.header(cookieURL(t, "https://a.test/")); got != "sid=login; aux=1" {
		t.Errorf("メモリ上 = %q", got)
	}
	a.flush()
	if got := newCookieJar(path).header(cookieURL(t, "https://a.test/")); got != "sid=login; aux=1" {
		t.Errorf("保存後 = %q", got)
	}
}

// 保存できない間に、ない Cookie の削除を大量に指示されても、保存待ちの Cookie は消えない。
func TestCookiePendingDeletes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies.txt")
	j := newCookieJar(path)
	j.retryAt = time.Now().Add(time.Hour)
	receive(t, j, "https://a.test/", "sid=session; Path=/")
	for i := 0; i <= maxCookies; i += maxSetCookies {
		var lines []string
		for n := range maxSetCookies {
			lines = append(lines, fmt.Sprintf("d%d=; Max-Age=0; Path=/", i+n))
		}
		receive(t, j, "https://a.test/", lines...)
	}
	receive(t, j, "https://a.test/", "aux=1; Path=/")
	if got := j.header(cookieURL(t, "https://a.test/")); got != "sid=session; aux=1" {
		t.Errorf("メモリ上 = %q", got)
	}
}

// 保存ファイルを読めない間に受け取った削除も、後で反映する。
func TestCookieDeleteWhileUnreadable(t *testing.T) {
	dir := t.TempDir()
	path, away := filepath.Join(dir, "cookies.txt"), filepath.Join(dir, "away")
	receive(t, newCookieJar(path), "https://a.test/", "sid=login; Path=/")
	if err := os.Rename(path, away); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	j := newCookieJar(path)
	receive(t, j, "https://a.test/", "sid=; Max-Age=0; Path=/")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(away, path); err != nil {
		t.Fatal(err)
	}
	j.flush()
	if got := newCookieJar(path).header(cookieURL(t, "https://a.test/")); got != "" {
		t.Errorf("got %q", got)
	}
}

// 件数の上限を超えたファイルでも、https 用の Cookie を http の応答から守る。
func TestCookieFileOverLimitSecure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies.txt")
	body := cookieFileHeader + "\na.test\tFALSE\t/\tTRUE\t\tsid\tlogin\n"
	for i := range maxCookiesPerDomain {
		body += fmt.Sprintf("a.test\tFALSE\t/\tFALSE\t\tc%d\t1\n", i)
	}
	j := newCookieJar("")
	j.path = path
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	receive(t, j, "http://a.test/", "sid=plain; Path=/")
	if got := newCookieJar(path).header(cookieURL(t, "https://a.test/")); strings.Contains(got, "plain") {
		t.Errorf("got %q", got)
	}
}

// 期限切れの Cookie と同じ名前の新しい Cookie は、最も新しいものとして扱う。
func TestCookieReplacesExpired(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies.txt")
	body := cookieFileHeader + "\na.test\tFALSE\t/\tFALSE\t1\tsid\told\n"
	for i := 1; i < maxCookiesPerDomain; i++ {
		body += fmt.Sprintf("a.test\tFALSE\t/\tFALSE\t\tc%d\t1\n", i)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	receive(t, newCookieJar(path), "https://a.test/", "sid=new; Secure; Path=/", "extra=1; Path=/")
	if got := newCookieJar(path).header(cookieURL(t, "https://a.test/")); !strings.Contains(got, "sid=new") || strings.Contains(got, "c1=") {
		t.Errorf("got %q", got)
	}
}

// 送り直されたログイン Cookie は、保存の再試行と件数の制限が重なっても残る。
func TestCookieReissuedAfterRetry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies.txt")
	j := newCookieJar(path)
	now := time.Now()
	lines := []string{"sid=old; Secure; Path=/"}
	for i := 1; i < maxCookiesPerDomain; i++ {
		lines = append(lines, fmt.Sprintf("c%d=1; Path=/", i))
	}
	receive(t, j, "https://a.test/", lines...)
	j.retryAt = now.Add(time.Second)
	receive(t, j, "https://a.test/", "extra=1; Path=/")
	j.now = func() time.Time { return now.Add(2 * time.Second) }
	receive(t, j, "https://a.test/", "sid=new; Secure; Path=/")
	if got := newCookieJar(path).header(cookieURL(t, "https://a.test/")); !strings.Contains(got, "sid=new") || !strings.Contains(got, "extra=1") {
		t.Errorf("got %q", got)
	}
}

// 件数の制限では、保存の再試行や http の応答と重なっても、https 用のログイン Cookie を残す。
func TestCookieEvictionKeepsSecure(t *testing.T) {
	setup := func(t *testing.T) (string, *cookieJar) {
		path := filepath.Join(t.TempDir(), "cookies.txt")
		j := newCookieJar(path)
		now := time.Now()
		lines := []string{"sid=login; Secure; Path=/"}
		for i := 1; i < maxCookiesPerDomain-1; i++ {
			lines = append(lines, fmt.Sprintf("c%d=1; Path=/", i))
		}
		receive(t, j, "https://a.test/", lines...)
		j.retryAt = now.Add(time.Second)
		receive(t, j, "https://a.test/", "extra=1; Path=/")
		receive(t, newCookieJar(path), "https://a.test/", "c99=1; Path=/")
		j.now = func() time.Time { return now.Add(2 * time.Second) }
		return path, j
	}
	for _, tt := range []struct {
		url   string
		lines []string
	}{
		{"http://a.test/", []string{"c99=; Max-Age=0; Path=/", "sid=attacker; Path=/"}},
		{"https://a.test/", []string{"c99=; Max-Age=0; Path=/"}},
	} {
		path, j := setup(t)
		receive(t, j, tt.url, tt.lines...)
		if got := newCookieJar(path).header(cookieURL(t, "https://a.test/")); !strings.Contains(got, "sid=login") || !strings.Contains(got, "extra=1") {
			t.Errorf("%s: got %q", tt.url, got)
		}
	}
	path, j := setup(t)
	var flood []string
	for i := range maxSetCookies {
		flood = append(flood, fmt.Sprintf("z%d=1; Path=/", i))
	}
	receive(t, j, "http://a.test/", flood...)
	if got := newCookieJar(path).header(cookieURL(t, "https://a.test/")); !strings.Contains(got, "sid=login") {
		t.Errorf("http の応答に押し出された: %q", got)
	}
}

// https 用の Cookie が上限まであるサイトで受け取ったログイン Cookie も、再起動後に残る。
func TestCookieEvictionSaved(t *testing.T) {
	const url = "https://a.test/"
	full := cookieFileHeader + "\n"
	for i := range maxCookiesPerDomain {
		full += fmt.Sprintf("a.test\tFALSE\t/\tTRUE\t\tc%d\t1\n", i)
	}
	for name, tt := range map[string]struct {
		extra string
		retry bool
	}{
		"保存の再試行":  {"", true},
		"同じ値の再発行": {"a.test\tFALSE\t/\tFALSE\t\tsid\tlogin\n", false},
	} {
		path := filepath.Join(t.TempDir(), "cookies.txt")
		if err := os.WriteFile(path, []byte(full+tt.extra), 0o600); err != nil {
			t.Fatal(err)
		}
		j := newCookieJar(path)
		if tt.retry {
			j.retryAt = time.Now().Add(time.Hour)
		}
		receive(t, j, url, "sid=login; Path=/")
		j.flush()
		if got := newCookieJar(path).header(cookieURL(t, url)); !strings.Contains(got, "sid=login") {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

// 保存待ちが件数の上限まであっても、今の応答で受け取ったログイン Cookie を優先する。
func TestCookieEvictionPrefersLatest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies.txt")
	j := newCookieJar(path)
	now := time.Now()
	receive(t, j, "https://a.test/", "sid=old; Secure; Path=/")
	j.retryAt = now.Add(time.Second)
	var lines []string
	for i := range maxCookiesPerDomain {
		lines = append(lines, fmt.Sprintf("c%d=1; Path=/", i))
	}
	receive(t, j, "https://a.test/", lines...)
	j.now = func() time.Time { return now.Add(2 * time.Second) }
	receive(t, j, "https://a.test/", "sid=new; Secure; Path=/")
	for name, jar := range map[string]*cookieJar{"メモリ上": j, "再起動後": newCookieJar(path)} {
		if got := jar.header(cookieURL(t, "https://a.test/")); !strings.Contains(got, "sid=new") {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

// http で置き換えた Cookie は、保存待ちの古い値が https のものでも、https 用の Cookie を押し出さない。
func TestCookieEvictionInsecureOverPending(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies.txt")
	j := newCookieJar(path)
	now := time.Now()
	var lines []string
	for i := range maxCookiesPerDomain - 1 {
		lines = append(lines, fmt.Sprintf("s%d=1; Secure; Path=/", i))
	}
	receive(t, j, "https://a.test/", lines...)
	j.retryAt = now.Add(time.Second)
	receive(t, j, "https://a.test/", "pref=old; Path=/")
	receive(t, newCookieJar(path), "https://a.test/", "last=1; Secure; Path=/")
	j.now = func() time.Time { return now.Add(2 * time.Second) }
	receive(t, j, "http://a.test/", "pref=new; Path=/")
	if got := newCookieJar(path).header(cookieURL(t, "https://a.test/")); !strings.Contains(got, "s0=1") || strings.Contains(got, "pref") {
		t.Errorf("got %q", got)
	}
}

// http の応答で拒否した Cookie は、保存待ちの Cookie の優先度を下げない。
func TestCookieEvictionIgnoresRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies.txt")
	j := newCookieJar(path)
	now := time.Now()
	lines := []string{"sid=root; Secure; Path=/"}
	for i := range maxCookiesPerDomain - 1 {
		lines = append(lines, fmt.Sprintf("s%d=1; Secure; Path=/", i))
	}
	receive(t, j, "https://a.test/", lines...)
	j.retryAt = now.Add(time.Second)
	receive(t, j, "https://a.test/app", "sid=login; Path=/app")
	receive(t, j, "http://a.test/app", "sid=changed; Path=/app")
	if got := j.header(cookieURL(t, "https://a.test/app")); !strings.HasPrefix(got, "sid=login") {
		t.Errorf("再試行待ち: got %q", got)
	}
	j.now = func() time.Time { return now.Add(2 * time.Second) }
	receive(t, j, "http://a.test/app", "sid=changed; Path=/app")
	if got := newCookieJar(path).header(cookieURL(t, "https://a.test/app")); !strings.HasPrefix(got, "sid=login") {
		t.Errorf("got %q", got)
	}
}

// 大きすぎる保存ファイルでも、保存待ちの反映に時間をかけない。
func TestCookieHugeFilePerformance(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	path := filepath.Join(t.TempDir(), "cookies.txt")
	j := newCookieJar(path)
	j.retryAt = time.Now().Add(time.Hour)
	for i := range 1000 {
		receive(t, j, fmt.Sprintf("http://h%d.test/", i), "x=1; Path=/")
	}
	var b strings.Builder
	b.WriteString(cookieFileHeader + "\n")
	for i := range 300000 {
		fmt.Fprintf(&b, "f%06d.test\tFALSE\t/\tTRUE\t\told\t1\n", i)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	receive(t, j, "http://a.test/", "aux=1; Path=/")
	d := time.Since(start)
	t.Log(d)
	if d > 5*time.Second {
		t.Errorf("%v", d)
	}
}

// 件数の制限と https 用の Cookie の保護は、メモリではなく最新のファイルに対して調べる。
func TestCookieFileFreshState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies.txt")
	a := newCookieJar(path)
	lines := []string{"sid=old; Secure; Path=/"}
	for i := 1; i < maxCookiesPerDomain; i++ {
		lines = append(lines, fmt.Sprintf("c%d=1; Path=/", i))
	}
	receive(t, a, "https://a.test/", lines...)
	receive(t, newCookieJar(path), "https://a.test/", "c1=; Max-Age=0; Path=/")
	receive(t, a, "https://a.test/", "sid=new; Secure; Path=/", "extra=1; Path=/")
	if got := newCookieJar(path).header(cookieURL(t, "https://a.test/")); !strings.Contains(got, "sid=new") || !strings.Contains(got, "extra=1") {
		t.Errorf("got %q", got)
	}

	// 保存待ちがあっても、別の ktb が消した https 用の Cookie を理由に拒否しない
	receive(t, a, "https://b.test/", "sid=old; Secure; Path=/")
	now := time.Now()
	a.retryAt = now.Add(time.Second)
	receive(t, a, "https://b.test/", "aux=1; Path=/")
	receive(t, newCookieJar(path), "https://b.test/", "sid=; Max-Age=0; Path=/")
	a.now = func() time.Time { return now.Add(2 * time.Second) }
	receive(t, a, "http://b.test/", "sid=new; Path=/")
	if got := newCookieJar(path).header(cookieURL(t, "http://b.test/")); got != "aux=1; sid=new" {
		t.Errorf("got %q", got)
	}
}

// 書き直すと上限を超えて次に読めなくなるなら、元のファイルを残す。
func TestCookieFileSizeLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies.txt")
	body := cookieFileHeader + "\na.test\tFALSE\t/\tFALSE\tbad\tx\t"
	body += strings.Repeat("x", maxCookieFileBytes-len(body)-1) + "\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	j := newCookieJar(path)
	receive(t, j, "https://a.test/", "n=1")
	if info, err := os.Stat(path); err != nil || info.Size() != maxCookieFileBytes || j.takeError() == nil {
		t.Errorf("info = %v, err = %v", info, err)
	}
}

func TestCookieFileSymlink(t *testing.T) {
	dir := t.TempDir()
	link, target := filepath.Join(dir, "cookies.txt"), filepath.Join(dir, "sub", "new.txt")
	if err := os.Symlink(filepath.Join("sub", "new.txt"), link); err != nil {
		t.Skip(err)
	}
	for _, line := range []string{"a=1", "b=2"} { // リンク先がまだないときと、あるとき
		receive(t, newCookieJar(link), "https://a.test/", line)
		if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("リンクを置き換えた: %v, %v", info, err)
		}
	}
	if got := newCookieJar(target).header(cookieURL(t, "https://a.test/")); got != "a=1; b=2" {
		t.Errorf("got %q", got)
	}
}

// ".." を含むリンクは、OS と同じように、途中のリンクをたどってから親へ進む。
func TestCookieFileSymlinkParent(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "real", "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	sep := string(filepath.Separator)
	if err := os.Symlink("real"+sep+"sub", filepath.Join(dir, "alias")); err != nil {
		t.Skip(err)
	}
	link := filepath.Join(dir, "cookies.txt")
	if err := os.Symlink("alias"+sep+".."+sep+"jar.txt", link); err != nil {
		t.Skip(err)
	}
	receive(t, newCookieJar(link), "https://a.test/", "a=1")
	if _, err := os.Stat(filepath.Join(dir, "real", "jar.txt")); err != nil {
		t.Error(err)
	}
}

// 行き先の決まらないリンクで、別の場所に保存しない。
func TestCookieFileSymlinkMissingParent(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "real", "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "cookies.txt")
	for name, target := range map[string]string{filepath.Join(dir, "alias"): "real/sub", link: "alias/../missing/jar.txt"} {
		if err := os.Symlink(filepath.FromSlash(target), name); err != nil {
			t.Skip(err)
		}
	}
	j := newCookieJar(link)
	receive(t, j, "https://a.test/", "a=1")
	if _, err := os.Stat(filepath.Join(dir, "missing")); !os.IsNotExist(err) || j.takeError() == nil {
		t.Errorf("別の場所に保存した: %v", err)
	}
}

// 使えない行は送らず、書き直しても残す。
func TestCookieFileKeepsUnknownLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies.txt")
	bad := []string{"a.test\tFALSE\t/\tTRU\t\tsid\tx", "a.test\tFALSE\t/\tTRUE\tbad\tsid2\tx", "#HttpOnly_a.test\tFALSE\t/\tFALSE\t\tn\tあ"}
	if err := os.WriteFile(path, []byte(cookieFileHeader+"\n"+strings.Join(bad, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	j := newCookieJar(path)
	receive(t, j, "https://a.test/", "ok=1")
	if got := j.header(cookieURL(t, "https://a.test/")); got != "ok=1" {
		t.Errorf("got %q", got)
	}
	body, _ := os.ReadFile(path)
	for _, line := range append(bad, "ok\t1") {
		if !strings.Contains(string(body), line+"\n") {
			t.Errorf("%q が消えた:\n%s", line, body)
		}
	}
}

// 別の ktb が Secure を外した Cookie は、メモリに古い内容が残っていても、http の応答で削除できる。
func TestCookieFileStaleSecure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies.txt")
	a := newCookieJar(path)
	receive(t, a, "https://a.test/", "sid=old; Secure; Path=/")
	receive(t, newCookieJar(path), "https://a.test/", "sid=new; Path=/")
	receive(t, a, "http://a.test/", "sid=; Path=/; Max-Age=0")
	if got := newCookieJar(path).header(cookieURL(t, "https://a.test/")); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestCookieManyHeaders(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	lines := make([]string, 50000)
	for i := range lines {
		lines[i] = fmt.Sprintf("n%05d=x; Path=/", i)
	}
	start := time.Now()
	receive(t, newCookieJar(""), "http://a.test/", lines...)
	if d := time.Since(start); d > time.Second {
		t.Errorf("%v", d)
	}
}

// 途中で切れたファイルを、読めた分だけで書き直さない。
func TestCookieFileBroken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies.txt")
	const body = "# Netscape HTTP Cookie File\na.test\tFALSE\t/\tFAL"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	j := newCookieJar(path)
	receive(t, j, "https://a.test/", "n=v")
	if got, _ := os.ReadFile(path); string(got) != body || j.takeError() == nil {
		t.Errorf("got %q", got)
	}
}

// 別のファイルを間違えて指定しても、上書きしない。
func TestCookieFileWrongFormat(t *testing.T) {
	const memo = "# Netscape HTTP Cookie File の作業メモ\n"
	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte(memo), 0o644); err != nil {
		t.Fatal(err)
	}
	j := newCookieJar(path)
	receive(t, j, "https://a.test/", "n=v")
	if err := j.takeError(); err == nil {
		t.Error("失敗を知らせていない")
	}
	if body, _ := os.ReadFile(path); string(body) != memo {
		t.Errorf("上書きした: %q", body)
	}
	if got := j.header(cookieURL(t, "https://a.test/")); got != "n=v" {
		t.Errorf("起動中も使えない: %q", got)
	}
	if err := j.takeError(); err != nil {
		t.Error("同じ失敗を何度も知らせている")
	}
}

func TestParseCookieLine(t *testing.T) {
	for _, line := range []string{
		"", "# comment\ta\tb\tc\td\te\tf", "a.test\tFALSE\t/\tFALSE\t\tn", "a.test\tFALSE\tx\tFALSE\t\tn\tv",
		"a.test\tFALSE\t/\tFALSE\tx\tn\tv", "a.test\tFALSE\t/\tFALSE\t\tn\tv\r\nX: y", "a.test\tFALSE\t/\tFALSE\t\tn;m\tv",
		".co.uk\tTRUE\t/\tFALSE\t\tn\tv", "\tFALSE\t/\tFALSE\t\tn\tv", "a.test\tFALSE\t/\tFALSE\tNaN\tn\tv",
	} {
		if k, d, ok := parseCookieLine(line); ok {
			t.Errorf("%q を読んだ: %+v %+v", line, k, d)
		}
	}
	if k, _, ok := parseCookieLine(".127.0.0.1\tTRUE\t/\tFALSE\t\tn\tv"); !ok || !k.hostOnly {
		t.Errorf("IP アドレスをサブドメインにも送る: %+v %v", k, ok)
	}
	// Python 版が書いた行
	if k, d, ok := parseCookieLine(".a.test\tTRUE\t/\tTRUE\t1900000000\tn\tv"); !ok || k.hostOnly || !d.secure || d.expires != 1900000000 {
		t.Errorf("%+v %+v %v", k, d, ok)
	}
}

func TestSameSite(t *testing.T) {
	for _, tt := range []struct {
		a, b string
		want bool
	}{
		{"https://a.test/", "https://a.test:8443/x", true},
		{"https://www.example.co.uk/", "https://img.example.co.uk/", true},
		{"https://x.co.uk/", "https://y.co.uk/", false},
		{"https://x.github.io/", "https://y.github.io/", false},
		{"http://a.test/", "https://a.test/", false},
		{"https://www.example.com./", "https://media.example.com./", true},
		{"https://www.example.com/", "https://media.example.com./", false},
		{"http://10.0.0.1/", "http://10.0.0.2/", false},
		{"http://localhost/", "http://localhost/", true},
	} {
		if got := sameSite(cookieURL(t, tt.a), cookieURL(t, tt.b)); got != tt.want {
			t.Errorf("%s と %s: %v", tt.a, tt.b, got)
		}
	}
}

// Cookie はリダイレクトのたびに、その URL のものだけを送る。
func TestCookieRedirect(t *testing.T) {
	var got []string
	a, _, _ := newConfirmApp(t, 80, 24, func(r *http.Request) *http.Response {
		got = append(got, r.URL.Host+r.URL.Path+" "+r.Header.Get("Cookie"))
		switch r.URL.Path {
		case "/1":
			resp := response54(302, "text/html", "", "/2")
			resp.Header.Set("Set-Cookie", "sid=1; Path=/")
			return resp
		case "/2":
			return response54(302, "text/html", "", "https://b.test/3")
		}
		return response54(200, "text/html", `<meta http-equiv=refresh content="0;url=https://a.test/4">`, "")
	})
	a.fetcher.MaxRefresh = 1
	submitURL(a, "https://a.test/1")
	if want := "a.test/1 |a.test/2 sid=1|b.test/3 |a.test/4 sid=1"; strings.Join(got, "|") != want {
		t.Errorf("got %q (%s)", strings.Join(got, "|"), a.status)
	}
}

// 別のサイトからの POST と、別のサイトの画像には Cookie を付けない。
func TestCookieCrossSite(t *testing.T) {
	var got []string
	f := NewFetcher()
	f.Client.Transport = roundTripFunc51(func(r *http.Request) (*http.Response, error) {
		got = append(got, r.Method+" "+r.Header.Get("Cookie"))
		ct := "text/html"
		if r.URL.Path == "/i.png" {
			ct = "image/png"
		}
		resp := response54(200, ct, "", "")
		resp.Header.Set("Set-Cookie", "new=1")
		resp.Request = r
		return resp, nil
	})
	check := func(name, want string) {
		t.Helper()
		if len(got) != 1 || got[0] != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
		got = nil
	}
	reset := func() {
		f.cookies = newCookieJar("")
		receive(t, f.cookies, "https://bank.test/", "sid=1; Path=/")
	}
	reset()
	_, _ = f.FetchPost("https://bank.test/pay", "", "https://evil.test")
	check("別サイトからの POST", "POST ")
	if !strings.Contains(f.cookies.header(cookieURL(t, "https://bank.test/")), "new=1") {
		t.Error("応答の Cookie を受け取っていない")
	}
	reset()
	_, _ = f.FetchPost("https://bank.test/pay", "", "https://bank.test")
	check("同じサイトの POST", "POST sid=1")
	_, _ = f.FetchPost("https://bank.test/pay", "", "")
	check("送信元の分からない POST", "POST ")
	reset()
	_, _ = f.Fetch("https://bank.test/")
	check("リンク", "GET sid=1")
	reset()
	_, _ = f.FetchImage(context.Background(), "https://bank.test/i.png", cookieURL(t, "https://evil.test/"))
	check("別サイトの画像", "GET ")
	if h := f.cookies.header(cookieURL(t, "https://bank.test/")); h != "sid=1" {
		t.Errorf("別サイトの画像の Cookie を受け取った: %q", h)
	}
	_, _ = f.FetchImage(context.Background(), "https://bank.test/i.png", cookieURL(t, "https://bank.test/"))
	check("同じサイトの画像", "GET sid=1")
}

// 保存先は、環境変数、設定ファイルの cookie_file、既定の場所の順に決める（Issue #88）。
func TestCookiePath(t *testing.T) {
	home, dir, abs := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "abs.txt")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows
	t.Setenv("KTB_COOKIE_FILE", "")
	a, _ := newTestApp(t, 40, 10)
	a.bookmarks.path = filepath.Join(dir, "config.toml")
	standard := filepath.Join(home, ".local", "share", "ktb", "cookies.txt")
	check := func(name, want string, bad bool) {
		t.Helper()
		if got, err := a.cookiePath(); got != want || (err != nil) != bad {
			t.Errorf("%s: %q, %v, want %q", name, got, err, want)
		}
	}
	check("設定ファイルがない", standard, false)
	for _, c := range []struct {
		value, want string
		bad         bool
	}{
		{`""`, standard, false},
		{"'" + abs + "'", abs, false},
		{`"~/my/c.txt"`, filepath.Join(home, "my", "c.txt"), false},
		{`"sub/c.txt"`, filepath.Join(dir, "sub", "c.txt"), false},
		{"1", "", true},
	} {
		writeFile(t, a.bookmarks.path, "[http]\ncookie_file = "+c.value+"\n")
		check(c.value, c.want, c.bad)
	}
	t.Setenv("KTB_COOKIE_FILE", abs)
	check("環境変数を優先する", abs, false)
}

// cookie_file の場所に保存し、次の起動で読み込む。誤りがあれば既定の場所に保存せず、理由を知らせる。
func TestLoadCookiesFromConfig(t *testing.T) {
	home, dir := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("KTB_COOKIE_FILE", "")
	a, _ := newTestApp(t, 40, 10)
	a.bookmarks.path = filepath.Join(dir, "config.toml")
	writeFile(t, a.bookmarks.path, "[http]\ncookie_file = \"sub/c.txt\"\n")
	u := cookieURL(t, "https://a.test/")

	a.loadCookies()
	receive(t, a.fetcher.cookies, "https://a.test/", "n=v")
	if _, err := os.Stat(filepath.Join(dir, "sub", "c.txt")); err != nil {
		t.Errorf("指定した場所に保存していない: %v", err)
	}
	a.loadCookies()
	if got := a.fetcher.cookies.header(u); got != "n=v" {
		t.Errorf("読み込んだ Cookie = %q", got)
	}

	writeFile(t, a.bookmarks.path, "[http]\ncookie_file = 1\n")
	a.loadCookies()
	receive(t, a.fetcher.cookies, "https://a.test/", "n=w")
	if got := a.fetcher.cookies.header(u); got != "n=w" {
		t.Errorf("起動中も使えない: %q", got)
	}
	if err := a.fetcher.cookies.takeError(); !errors.Is(err, core.ErrCookieFile) {
		t.Errorf("err = %v", err)
	}
	if entries, _ := os.ReadDir(home); len(entries) != 0 {
		t.Errorf("既定の場所に保存した: %v", entries)
	}
}
