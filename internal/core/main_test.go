package core

import (
	"os"
	"testing"

	"github.com/mattn/go-runewidth"
)

// 画面では tcell が East Asian Ambiguous の文字の幅を1桁にする。core だけのテストでは tcell を読み込まず、
// 日本語のロケールで2桁になるので、実行する環境に左右されないよう同じ設定にそろえる。
func TestMain(m *testing.M) {
	runewidth.DefaultCondition.EastAsianWidth = false
	os.Exit(m.Run())
}

// 罫線が2桁になる設定では、列がずれないよう ASCII の文字を使う。
func TestTableLinesWide(t *testing.T) {
	runewidth.DefaultCondition.EastAsianWidth = true
	defer func() { runewidth.DefaultCondition.EastAsianWidth = false }()
	got := pageText(formPage(t, `<table><tr><th>名前<th>値<tr><td>りんご<td>100</table>`, nil))
	if want := "名前   | 値\n-------+----\nりんご | 100"; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
