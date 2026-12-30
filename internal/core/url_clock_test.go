package core

import "testing"

// TestNormalizeInputInvalidClockNotExempt は、分・秒が60以上、時が24以上の時刻らしい部分は時刻として免除せず、
// 認証情報らしい入力として拒否することを確かめる（sexagesimalAt・clockEnd の範囲チェックの回帰テスト）。
func TestNormalizeInputInvalidClockNotExempt(t *testing.T) {
	for _, input := range []string{
		"10:99 my secret @intranet",
		"10:60 my secret @intranet",
		"10:30:99 my secret @intranet",
		"10:30:60 my secret @intranet",
		"25:00 my secret @intranet",
		"24:00 my secret @intranet",
	} {
		if got, err := NormalizeInput(input, nil); err == nil || got != "" {
			t.Errorf("NormalizeInput(%q) = %q, %v; want error and empty URL", input, got, err)
		}
	}
	// 範囲内の時刻は従来どおり検索にする
	for _, input := range []string{
		"10:59 @station",
		"23:59:59 @station",
		"00:00 @station",
	} {
		if got, err := NormalizeInput(input, nil); err != nil || got != SearchURL(input) {
			t.Errorf("NormalizeInput(%q) = %q, %v; want %q", input, got, err, SearchURL(input))
		}
	}
}
