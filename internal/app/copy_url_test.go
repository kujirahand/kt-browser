package app

import (
	"strings"
	"testing"
)

func TestCopyURL(t *testing.T) {
	a, _, copied := newSelectApp(t, "<p><a href='/a?x=1#y'>A</a> <a href='https://bob@h.test/b'>B</a> <a href='/?q=b\u202ec'>C</a>")
	command(a, "copy")
	if *copied != a.res.FinalURL || a.statusErr || !strings.Contains(a.status, "URL をコピーしました: https://h.test/") {
		t.Errorf("copied = %q, status = %q", *copied, a.status)
	}
	command(a, "copy 1")
	if *copied != "https://h.test/a?x=1#y" || !strings.Contains(a.status, "/a?x=1#y") {
		t.Errorf("copied = %q, status = %q", *copied, a.status)
	}
	command(a, "copy 3")
	if got := *copied; got != "https://h.test/?q=b%E2%80%AEc" {
		t.Errorf("copied = %q, status = %q", got, a.status)
	}
	command(a, "copy 2") // リンクのユーザー名は、開くときと同じく含まない
	if *copied != "https://h.test/b" {
		t.Errorf("copied = %q, status = %q", *copied, a.status)
	}
	*copied = ""
	for _, c := range []string{"copy 4", "copy x"} { // ない番号、番号でない
		command(a, c)
		if *copied != "" || !a.statusErr {
			t.Errorf("%s: copied = %q, status = %q", c, *copied, a.status)
		}
	}
}

func TestCopyURLRefuses(t *testing.T) {
	a, _, sent := newConfirmApp(t, 80, 24, nil)
	copied := ""
	a.clipboard = func(text string) (bool, error) { copied = text; return true, nil }
	command(a, "copy") // ページがない
	if copied != "" || !a.statusErr {
		t.Errorf("copied = %q, status = %q", copied, a.status)
	}
	submitURL(a, "bob: my secret @example.com") // 送信を認めても、コピーは認めていない
	pressRune(a, 'y')
	if len(*sent) != 1 {
		t.Fatalf("sent = %v", *sent)
	}
	command(a, "copy")
	if copied != "" || !a.statusErr || strings.Contains(a.status, "secret") {
		t.Errorf("copied = %q, status = %q", copied, a.status)
	}
	command(a, "help")
	command(a, "copy")
	if copied != "" || !a.statusErr {
		t.Errorf("copied = %q, status = %q", copied, a.status)
	}
}
