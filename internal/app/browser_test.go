package app

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestOpenExternal(t *testing.T) {
	a, _ := newFindApp(t, 80, 12, `<p><a href="/a?x=1&amp;y=$(id)">A</a> <a href="https://ktb.invalid/help">H</a>`)
	command(a, "browser") // 差し替えない限り、起動しない
	if !a.statusErr {
		t.Errorf("status = %q", a.status)
	}
	var opened []string
	a.browser = func(target string) error { opened = append(opened, target); return nil }
	url := a.res.FinalURL
	command(a, "browser")
	command(a, "external 1")
	if len(opened) != 2 || opened[0] != url || opened[1] != "https://h.test/a?x=1&y=$(id)" || a.statusErr || a.res.FinalURL != url {
		t.Errorf("opened = %q, status = %q", opened, a.status)
	}
	for _, c := range []string{"browser 2", "browser 3"} { // 組み込みのページと、ない番号
		command(a, c)
		if len(opened) != 2 || !a.statusErr {
			t.Errorf("%s: opened = %q, status = %q", c, opened, a.status)
		}
	}
	a.browser = func(string) error { return errors.New("x") }
	command(a, "browser")
	if !a.statusErr || !strings.Contains(a.status, "ブラウザで開けません: x") {
		t.Errorf("status = %q", a.status)
	}
}

// 送信を認めた URL でも、ほかのブラウザには渡さない
func TestOpenExternalRefusesCredentials(t *testing.T) {
	a, _, sent := newConfirmApp(t, 80, 24, nil)
	a.browser = func(target string) error { t.Errorf("開いた: %q", target); return nil }
	command(a, "browser") // ページがない
	submitURL(a, "bob: my secret @example.com")
	pressRune(a, 'y')
	if len(*sent) != 1 {
		t.Fatalf("sent = %v", *sent)
	}
	command(a, "browser")
	if !a.statusErr || strings.Contains(a.status, "secret") {
		t.Errorf("status = %q", a.status)
	}
}

func TestBrowserCommand(t *testing.T) {
	for _, c := range []struct{ goos, env, want string }{
		{"darwin", "", "open"},
		{"darwin", "SSH_TTY", ""},
		{"windows", "", "rundll32.exe"},
		{"linux", "DISPLAY", "xdg-open"},
		{"linux", "WAYLAND_DISPLAY", "xdg-open"},
		{"linux", "", ""},
	} {
		args := browserCommand(c.goos, func(k string) string {
			if k == c.env {
				return "x"
			}
			return ""
		})
		if got := strings.Join(append(args, "")[:1], ""); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
}

func TestStartDetached(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh がない")
	}
	out := filepath.Join(t.TempDir(), "out")
	const target = `https://h.test/?a=1&b=$(id);"'`
	if err := startDetached([]string{"sh", "-c", `printf %s "$2" > "$1"`, "sh", out, target}, 10*time.Second); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(out); string(got) != target {
		t.Errorf("引数 = %q", got)
	}
	if err := startDetached([]string{"sh", "-c", "exit 3"}, 10*time.Second); err == nil {
		t.Error("失敗を返さない")
	}
	if err := startDetached([]string{"ktb-no-such-command"}, time.Second); err == nil {
		t.Error("ないコマンドで失敗しない")
	}
	begin := time.Now()
	if err := startDetached([]string{"sleep", "2"}, 50*time.Millisecond); err != nil || time.Since(begin) > time.Second {
		t.Errorf("終わらないコマンドを待った: %v, %v", err, time.Since(begin))
	}
}
