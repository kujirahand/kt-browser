package core

import (
	"strings"
	"testing"
	"time"
)

func TestParseAcceptLanguage(t *testing.T) {
	for _, c := range []struct {
		src, want string
		bad       bool
	}{
		{"", "", false},
		{"[http]\naccept_language = \"ja,en;q=0.8\" # 日本語\n", "ja,en;q=0.8", false},
		{"http.Accept_Language = ' en-US, *;q=0.1 '\n", "en-US, *;q=0.1", false},
		{"[ui]\naccept_language = \"ja\"\n", "", false},
		{"[http]\naccept_language = ja\n", "", true},
		{"[http]\naccept_language = \"日本語\"\n", "", true},
		{"[http]\naccept_language = \"ja\\r\\nX: 1\"\n", "", true},
		{"[http\n", "", true},
	} {
		if got, err := ParseAcceptLanguage(c.src); got != c.want || (err != nil) != c.bad {
			t.Errorf("%q: %q, %v", c.src, got, err)
		}
	}
}

func TestParseTimeout(t *testing.T) {
	for _, c := range []struct {
		src  string
		want time.Duration
		bad  bool
	}{
		{"", 0, false},
		{"[http]\ntimeout = 30 # 秒\n", 30 * time.Second, false},
		{"http.timeout = 3600\n", time.Hour, false},
		{"[ui]\ntimeout = 5\n", 0, false},
		{"[http]\ntimeout = 0\n", 0, true},
		{"[http]\ntimeout = -1\n", 0, true},
		{"[http]\ntimeout = 3601\n", 0, true},
		{"[http]\ntimeout = 99999999999999999999\n", 0, true},
		{"[http]\ntimeout = 1.5\n", 0, true},
		{"[http]\ntimeout = \"30\"\n", 0, true},
	} {
		if got, err := ParseTimeout(c.src); got != c.want || (err != nil) != c.bad {
			t.Errorf("%q: %v, %v", c.src, got, err)
		}
	}
}

func TestParseProxy(t *testing.T) {
	for _, c := range []struct {
		src, want string
		bad       bool
	}{
		{"", "", false},
		{"[http]\nproxy = \"\"\n", "", false},
		{"[http]\nproxy = \"http://127.0.0.1:8080\" # x\n", "http://127.0.0.1:8080", false},
		{"http.proxy = 'socks5://localhost:1080'\n", "socks5://localhost:1080", false},
		{"[http]\nproxy = \"socks5h://[::1]:1080\"\n", "socks5h://[::1]:1080", false},
		{"[http]\nproxy = \"https://me:p%40ss@proxy.test\"\n", "https://me:p%40ss@proxy.test", false},
		{"[ui]\nproxy = 1\n", "", false},
		{"[http]\nproxy = \"127.0.0.1:8080\"\n", "", true},
		{"[http]\nproxy = \"localhost:8080\"\n", "", true},
		{"[http]\nproxy = \"ftp://proxy.test\"\n", "", true},
		{"[http]\nproxy = \"http://\"\n", "", true},
		{"[http]\nproxy = \"http://me:se%zzcret@proxy.test\"\n", "", true},
		{"[http]\nproxy = \"http://proxy.test:99999\"\n", "", true},
		{"[http]\nproxy = http://secret.test\n", "", true},
		{"[http]\nproxy = true\n", "", true},
		{"http = {proxy = \"http://secret.test\"}\n", "", true},
		{"http = {user_agent = \"x\"}\n", "", false},
		// ファイル全体を読めなければ、指定の形跡があるときだけエラーにする
		{"[http\nproxy = \"http://secret.test\"\n", "", true},
		{"[ui\n\"http\" . 'proxy' = \"http://secret.test\"\n", "", true},
		{"[http\n# proxy = \"http://secret.test\"\n", "", false},
		{"[http\nlanguage = \"ja\"\n", "", false},
	} {
		got, err := ParseProxy(c.src)
		s := ""
		if got != nil {
			s = got.String()
		}
		if s != c.want || (err != nil) != c.bad {
			t.Errorf("%q: %q, %v", c.src, s, err)
		}
		if err != nil && strings.Contains(err.Error(), "secret") {
			t.Errorf("エラーに値が出た: %v", err)
		}
	}
	// 通信の設定の誤りで、ブックマークまで使えなくしない
	if list, err := ParseBookmarks("[http]\nproxy = 1\ntimeout = 0\naccept_language = 1\n[bookmark]\n0 = {\"url\" = \"https://b.test/\"}\n"); err != nil || len(list) != 1 {
		t.Errorf("list = %v, %v", list, err)
	}
}
