package app

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/kt-browser/internal/core"
)

func TestSearchEngines(t *testing.T) {
	var urls []string
	a, _, _ := newConfirmApp(t, 100, 12, func(r *http.Request) *http.Response {
		urls = append(urls, r.URL.String())
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/plain"}}, Body: http.NoBody, Request: r}
	})
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, "[search]\ndefault = \"https://d.test/?q=%s\"\nw = \"https://w.test/%s\"\n")
	a.search = readSearchEngines(path)
	command(a, "open a b")
	command(a, "open w a b")
	if got := strings.Join(urls, " "); got != "https://d.test/?q=a+b https://w.test/a%20b" {
		t.Errorf("%q", got)
	}
	// 確認の文言には、設定した検索先を出す。確認するまで送信しない
	command(a, "open w std::vector @ cpp")
	if a.mode != modeConfirm || !strings.Contains(a.confirmText(100), "w.test") || len(urls) != 2 {
		t.Errorf("mode = %v, %q, %v", a.mode, a.confirmText(100), urls)
	}
	pressRune(a, 'y')
	if len(urls) != 3 {
		t.Errorf("承認後: %v", urls)
	}

	// 読めない設定では、検索だけをやめる
	writeFile(t, path, "[search]\ndefault = \"https://d.test/\"\n")
	a.search = readSearchEngines(path)
	command(a, "open a b")
	if len(urls) != 3 || !a.statusErr || !strings.Contains(a.status, "[search]") {
		t.Errorf("%v, status = %q", urls, a.status)
	}
	command(a, "open https://e.test/")
	if len(urls) != 4 {
		t.Errorf("URL を開けない: %v", urls)
	}
	if s := readSearchEngines(filepath.Join(t.TempDir(), "none")); s.err != nil {
		t.Error(s.err)
	}
	if got, err := readSearchEngines(path+".none").resolve("a b", nil); err != nil || got.URL != core.SearchURL("a b") {
		t.Errorf("%+v, %v", got, err)
	}
}
