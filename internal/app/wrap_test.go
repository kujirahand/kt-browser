package app

import (
	"fmt"
	"strings"
	"testing"
)

func TestToggleWrap(t *testing.T) {
	long := strings.Repeat("0123456789", 12)
	var b strings.Builder
	for i := range 60 {
		fmt.Fprintf(&b, "行%d. %s\n", i, long)
	}
	a, _, copied := newSelectApp(t, "<pre>"+b.String()+`last <a href="/x">`+long+"</a></pre>")
	if n := len(a.page.Lines); n < 180 || !a.page.Lines[1].Wrapped {
		t.Fatalf("最初の表示で折り返していない: %d 行", n)
	}
	a.scroll = a.rowOfLine(0)
	for a.page.Lines[a.scroll].Wrapped || !strings.HasPrefix(a.page.Lines[a.scroll].Text, "行30.") {
		a.scroll++
	}
	for _, toggle := range []func(){func() { pressRune(a, 'w') }, func() { command(a, "wrap") }} { // 折り返さない表示にして、戻す
		toggle()
		if got := a.page.Lines[a.scroll].Text; !strings.HasPrefix(got, "行30.") || a.statusErr {
			t.Errorf("位置が変わった: %q, status = %q", got, a.status)
		}
	}
	if !a.wrapPre {
		t.Fatal("元に戻らない")
	}
	pressRune(a, 'v')
	for range 4 { // 画面では4行に折り返している
		pressRune(a, 'j')
	}
	pressRune(a, 'y')
	if want := "行30. " + long + "\n行"; *copied != want { // 続きの行はつなげ、印は含まない
		t.Errorf("copied = %q, want %q", *copied, want)
	}
	typeKeys(a, "/678901234567890123456789012345678901234567") // 折り返しをまたぐ
	if a.statusErr || len(a.find.matches) == 0 {
		t.Errorf("見つからない: %q", a.status)
	}
	a.endFind()

	// 設定を変えてから戻っても、今の設定で表示する
	a.open("https://h.test/next")
	pressRune(a, 'w')
	a.back()
	for _, l := range a.page.Lines {
		if l.Wrapped {
			t.Fatal("折り返さない設定なのに、折り返した画面を出した")
		}
	}
}
