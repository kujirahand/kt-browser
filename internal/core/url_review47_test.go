package core

import (
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/kt-browser/internal/testenv"
)

// TestNormalizeInputCredentialRegionsReview47 はレビュー47回目の指摘の回帰テスト。
func TestNormalizeInputCredentialRegionsReview47(t *testing.T) {
	for _, input := range []string{
		// 2. ゾーン部に ":" "@" 空白を含むものは IPv6 リテラルとみなさない
		"[::1% user:secret@example.com]",
		"ping [::1%user:secret@example.com]",
		"open [::1%25user:secret@example.com]",
		// 3. パス・クエリ内のコロンは同じ語の中の "@" で候補に戻す（ドットなしホスト・末尾の "@" でも）
		"open https://a.example/user:secret@intranet",
		"open https://a.example/go?cred=user:secret@localhost",
		"open https://a.example/user:secret@",
		"open https://a.example/user:sec/ret@b.example",
		"open https://a.example?next=https://user:secret@intranet/",
		// 4. ポート番号らしいコロンの免除の取り消し
		"alice@corp.com:8080/secret @b.example",
		"open first.last:1234/secret@example.com",
		"first.last:1234/secret @example.com",
		"open first.last:1234?secret@example.com",
		"first.last:8080 @[::1]/",
		"alice@corp.com:8080 @intranet",
		// 5. スラッシュ入りのパスワード
		"open user:a://b@example.com",
		"user:my secret/part @example.com",
		"user: my.secret/part@example.com",
	} {
		if got, err := NormalizeInput(input, nil); err == nil || got != "" {
			t.Errorf("NormalizeInput(%q) = %q, %v; want error and empty URL", input, got, err)
		}
	}
	// 全角文字はエスケープ表記で書く（"\u5b9b\u5148" は「宛先」、"\u3001" は「、」、
	// "\u4f1a\u8b70" は「会議」、"\u4f1a\u8b70\u5ba4" は「会議室」）。
	for _, input := range []string{
		// 1. 空白を含む入力はスキーム接頭辞で拒否しない
		"http: connection refused",
		"git: command not found",
		"data: science tutorial",
		"mailto: html link syntax",
		// 2. ゾーンのない IPv6 リテラルとポート番号
		"connect to [::1]:8080 @team",
		// 3. パス内のコロンと別の語のメールアドレス（空白の後ろの "@" とは結びつけない）
		"https://en.wikipedia.org/wiki/Help:Contents alice@example.com",
		"see https://en.wikipedia.org/wiki/Help:Contents by alice@example.com",
		// 4. ポート番号の免除のまま
		"connect to localhost:8080 @team",
		"see example.com:8080/api @team",
		"localhost:8080 alice@example.com",
		"connect to [::1]:8080 alice@example.com",
		// 5. localhost に続くパス
		"Note: see localhost:8080/users/alice@example.com",
		// 6. 区切り文字で並んだ複数のメールアドレス
		"to: alice@example.com,bob@example.com",
		"\u5b9b\u5148: alice@example.com\u3001bob@example.com",
		"cc: alice@example.com;bob@example.com",
		// 7. 単独の時刻らしい入力
		"2026-12-31T10:30:00Z",
		"2026-12-31T10:30:00",
		"\u4f1a\u8b7010:00",
		"(10:30)",
		// 8. 時刻の境界（"+" "Z" 時刻同士の "/"）
		"2026-12-31T10:30:00+09:00 @team",
		"10:30:00Z-11:30:00Z @team",
		"10:30/11:30 @\u4f1a\u8b70\u5ba4",
	} {
		if got, err := NormalizeInput(input, nil); err != nil || got != SearchURL(input) {
			t.Errorf("NormalizeInput(%q) = %q, %v; want %q", input, got, err, SearchURL(input))
		}
	}
	// 1. 空白のないスキーム付きの入力は従来どおり拒否する
	for _, input := range []string{"git://example.com/repo", "data:text/html,hello", "mailto:alice", "tel:123"} {
		if got, err := NormalizeInput(input, nil); err == nil || got != "" {
			t.Errorf("NormalizeInput(%q) = %q, %v; want error", input, got, err)
		}
	}
}

// TestCredentialsInLinearTime は、":" や "[" を大量に並べた入力でも判定が実用時間で終わることを確かめる（レビュー47回目）。
// 二乗時間の実装では各入力に数秒以上かかる。
func TestCredentialsInLinearTime(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	const n = 40000
	// "\u3042" は「あ」、"\uff1a" は全角コロン。
	for _, input := range []string{
		// exemptColons: コロンごとの後ろの走査・語の走査
		strings.Repeat(":", n) + " @example.com",
		strings.Repeat("a:", n) + "@",
		"https://a.example/" + strings.Repeat("x:", n) + " @example.com",
		strings.Repeat("(", n) + strings.Repeat(":", n) + " @example.com",
		// slashedSecret: コロンごとの区間の走査（どのラベルのコロンでも区間に "/" とホストらしい語があり、早く終わらない）
		strings.Repeat("Note: a.b/ ", n) + "x/@example.com",
		strings.Repeat("Note: localhost/ ", n) + "x/@example.com",
		strings.Repeat("Note: a.b/ ", n) + "x/ y @example.com",
		// ipv6LiteralEnd: 閉じ括弧のない "[" の繰り返し、閉じ括弧までが長いもの
		strings.Repeat("[", n) + " @example.com",
		strings.Repeat("[::1", n) + " @example.com",
		strings.Repeat("[a", n) + "] @example.com",
		strings.Repeat("[::1%", n) + "] @example.com",
		// そのほか: クエリ内のコロン、同じ "@" のホスト部、全角コロン、メールアドレスの並び
		"?" + strings.Repeat(":", n) + "@example.com",
		strings.Repeat("Note: ", n) + "@" + strings.Repeat("a", n),
		strings.Repeat("\u3042", n) + "x" + strings.Repeat("\uff1ax", n) + " @example.com",
		strings.Repeat("a@b.c, ", n) + "x:y@example.com",
	} {
		start := time.Now()
		NormalizeInput(input, nil)
		credentialsIn(input, false)
		credentialsIn(input, true)
		if d := time.Since(start); d > 2*time.Second {
			t.Errorf("input %.20q... (%d bytes) took %v", input, len(input), d)
		}
	}
}
