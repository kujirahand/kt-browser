package core

import (
	"net/url"
	"strings"
	"testing"
)

// TestSearchURLPrefixValue は検索先が DuckDuckGo Lite であることを固定する。
// 他のテストが SearchURLPrefix 定数自体を使って期待値を組むため、
// 定数の値そのものをここでリテラルと比較する（ミューテーションテストで検出）。
func TestSearchURLPrefixValue(t *testing.T) {
	if SearchURLPrefix != "https://lite.duckduckgo.com/lite/?q=" {
		t.Errorf("SearchURLPrefix = %q, want DuckDuckGo Lite URL", SearchURLPrefix)
	}
}

func TestNormalizeInput(t *testing.T) {
	base, err := url.Parse("https://example.com/dir/page.html")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		input string
		base  *url.URL
		want  string
	}{
		{"空入力", "   ", nil, ""},
		{"スキーム省略", "example.com", nil, "https://example.com"},
		{"スキーム省略パス付き", "example.com/a/b?x=1", nil, "https://example.com/a/b?x=1"},
		{"https 前後空白と大文字ホスト", "  https://Example.COM/path?q=1  ", nil, "https://example.com/path?q=1"},
		{"http はそのまま", "http://example.com", nil, "http://example.com"},
		{"エスケープされたパス", "https://example.com/My%20File", nil, "https://example.com/My%20File"},
		{"エスケープされたフラグメント", "https://example.com/#part%201", nil, "https://example.com/#part%201"},
		{"localhost とポート", "localhost:8080/x", nil, "https://localhost:8080/x"},
		{"ポート上限", "example.com:65535/x", nil, "https://example.com:65535/x"},
		{"ポートとクエリ", "localhost:8080?q=1", nil, "https://localhost:8080?q=1"},
		{"ポートとフラグメント", "localhost:8080#top", nil, "https://localhost:8080#top"},
		{"ポートのみ", "localhost:1", nil, "https://localhost:1"},
		{"IPv4", "127.0.0.1", nil, "https://127.0.0.1"},
		{"IPv6", "[::1]:8080", nil, "https://[::1]:8080"},
		{"IPv6 ゾーン", "[fe80::1%25Eth0]/", nil, "https://[fe80::1%25Eth0]/"},
		{"IPv6 ゾーンとポート", "[fe80::1%25Eth0]:8080/", nil, "https://[fe80::1%25Eth0]:8080/"},
		{"ドットなしは検索", "hello", nil, SearchURLPrefix + "hello"},
		{"空白を含むと検索", "hello world", nil, SearchURLPrefix + "hello+world"},
		{"メールアドレスは検索", "alice@example.com", nil, SearchURL("alice@example.com")},
		{"時刻を含む検索", "time: 10:30 @station", nil, SearchURL("time: 10:30 @station")},
		{"先頭の時刻を含む検索", "10:30 @station", nil, SearchURL("10:30 @station")},
		{"ポート付き URL とメンションの検索", "see https://example.com:443 @team", nil, SearchURL("see https://example.com:443 @team")},
		{"数字のみの時刻を含む検索", "meet at 10:30 @station", nil, SearchURL("meet at 10:30 @station")},
		{"IPv6 ゾーンと認証", "user:pass@[fe80::1%25Eth0]/", nil, "https://user:pass@[fe80::1%25Eth0]/"},
		{"IPv6 ゾーンと明示スキーム", "https://user:pass@[fe80::1%25Eth0]/", nil, "https://user:pass@[fe80::1%25Eth0]/"},
		{"URL とメンションを含む検索", "example at https://example.com @team", nil, SearchURL("example at https://example.com @team")},
		{"メールアドレスを含む検索", "contact alice@example.com", nil, SearchURL("contact alice@example.com")},
		{"コロンとメールアドレスを含む検索", "Note: contact alice@example.com", nil, SearchURL("Note: contact alice@example.com")},

		{"単一ラベルの認証先", "first.last:secret@intranet", nil, "https://first.last:secret@intranet"},
		{"ポートとメール風クエリ", "example.com:8080/?q=foo@bar.example", nil, "https://example.com:8080/?q=foo@bar.example"},
		{"認証とメール風クエリ", "user:pass@example.com/?q=foo@bar.example", nil, "https://user:pass@example.com/?q=foo@bar.example"},
		// 最初の / で authority が終わるため、secret がホストで残りはパス。
		{"パス中の @", "user:my@secret/part@example.com", nil, "https://user:my@secret/part@example.com"},
		{"スキーム名に見えるユーザー名", "mailto:alice@example.com", nil, "https://mailto:alice@example.com"},
		{"パスワード付き URL", "user:pass@example.com", nil, "https://user:pass@example.com"},
		{"空のユーザー名", ":secret@example.com", nil, "https://:secret@example.com"},
		{"空白とドメイン風の語", "golang tutorial.com", nil, SearchURLPrefix + "golang+tutorial.com"},
		{"数値は検索", "3.14", nil, SearchURLPrefix + "3.14"},
		{"末尾ドットは検索", "foo.", nil, SearchURLPrefix + "foo."},
		{"記号はエスケープ", "c++", nil, SearchURLPrefix + "c%2B%2B"},
		{"日本語は検索", "日本語", nil, SearchURLPrefix + "%E6%97%A5%E6%9C%AC%E8%AA%9E"},
		{"末尾ドット付きホスト", "example.com./path", nil, "https://example.com./path"},
		{"末尾ドット付きホストのみ", "Example.COM.", nil, "https://example.com."},
		{"末尾ドット2つは検索", "example.com..", nil, SearchURLPrefix + "example.com.."},
		{"絶対パス", "/about", base, "https://example.com/about"},
		{"親ディレクトリ", "../up.html", base, "https://example.com/up.html"},
		{"カレントディレクトリ", "./next.html", base, "https://example.com/dir/next.html"},
		{"コロンと @ を含むクエリ", "?q=foo:bar@example.com", base, "https://example.com/dir/page.html?q=foo:bar@example.com"},
		{"任意ホストのポート", "server:8080/x", nil, "https://server:8080/x"},
		{"@ を含むクエリ", "?q=a@b", base, "https://example.com/dir/page.html?q=a@b"},
		{"@ を含むフラグメント", "#a@b", base, "https://example.com/dir/page.html#a@b"},
		{"URL を含むクエリ", "?next=https://example.org/", base, "https://example.com/dir/page.html?next=https://example.org/"},
		{"URL を含むパス", "/go?next=https://example.org/", base, "https://example.com/go?next=https://example.org/"},
		{"不正なスキーム形式は検索", "bad scheme://example.com", nil, SearchURL("bad scheme://example.com")},
		{"クエリのみ", "?q=2", base, "https://example.com/dir/page.html?q=2"},
		{"フラグメントのみ", "#top", base, "https://example.com/dir/page.html#top"},
		{"プロトコル相対 base あり", "//cdn.example.org/x", base, "https://cdn.example.org/x"},
		{"プロトコル相対 base なし", "//cdn.example.org/x", nil, "https://cdn.example.org/x"},
		{"base なしの相対パスは検索", "/about", nil, SearchURLPrefix + "%2Fabout"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := NormalizeInput(tt.input, tt.base); err != nil || got != tt.want {
				t.Errorf("NormalizeInput(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestIsNavigableScheme(t *testing.T) {
	tests := []struct {
		scheme string
		want   bool
	}{
		{"http", true},
		{"https", true},
		{"HTTPS", true},
		{"mailto", false},
		{"javascript", false},
		{"tel", false},
		{"data", false},
		{"ftp", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := IsNavigableScheme(tt.scheme); got != tt.want {
			t.Errorf("IsNavigableScheme(%q) = %v, want %v", tt.scheme, got, tt.want)
		}
	}
}

func TestNormalizeInputInvalidCredentialsWithSpaceBeforeAt(t *testing.T) {
	for _, input := range []string{":my secret@example.com", "user: contact secret@example.com", "123:4 my secret @intranet", "user: my secret@example.com", "123:my secret @intranet", "123:4my secret @intranet", "user: my secret@intranet", "user: 10:30 secret @ intranet", "user: 10:30secret @ intranet", "user: my secret @ intranet", "user: my secret: phrase @ intranet", "first.last: my secret @intranet", "first.last: my secret @ intranet", "first.last: my secret @/intranet", "first.last: my secret @?# intranet", "first.last: my:secret @intranet", "first.last:my secret/part @example.com", "first.last:my secret @example.com", "first.last:my secret @intranet", "first.last:my:secret @intranet", "first.last:my:secret @intranet @", "user:secret @localhost/path", "user:secret @[::1]/"} {
		t.Run(input, func(t *testing.T) {
			got, err := NormalizeInput(input, nil)
			if err == nil || got != "" {
				t.Fatalf("got %q, %v; want error and empty URL", got, err)
			}
		})
	}
}

func TestNormalizeInputInvalidExplicitURL(t *testing.T) {
	for _, input := range []string{"first.last:my secret/part@example.com", "https://:443/", "https://example.com:/", "//example.com:/", "user:pass@example.com:/", "example.com:", "[::1]:", "https://[::1]:/", "[::1]:70000", "127.0.0.1:70000/x", "tel:123", "http:80", "custom://alice@example.com", "ftp://example.com", "custom:value", "http:example.com", "user:my/secret@example.com", "example.com:70000/x", "a:b", "http://", "http://example.com:70000/", "//example.com:0/", "https://user:secret@example.com:70000/", "user:secret@example.com:70000/", "user:my secret@example.com", "//user:my secret@example.com"} {
		t.Run(input, func(t *testing.T) {
			got, err := NormalizeInput(input, nil)
			if err == nil || got != "" {
				t.Fatalf("got %q, %v; want error and empty URL", got, err)
			}
		})
	}
}

func TestNormalizeRelativeSearchCredentials(t *testing.T) {
	base, err := url.Parse("https://example.com/")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		input string
		base  *url.URL
	}{
		{"./first.last: my:secret @intranet", nil},
		{"./path user:secret @intranet/%zz", base},
		{"./path user:secret@example.com/%zz", base},
	} {
		if got, err := NormalizeInput(tt.input, tt.base); err == nil || got != "" {
			t.Errorf("NormalizeInput(%q) = %q, %v; want error", tt.input, got, err)
		}
	}
	for _, tt := range []struct {
		input string
		base  *url.URL
	}{{"./ordinary path", nil}, {"./ordinary%zz", base}} {
		if got, err := NormalizeInput(tt.input, tt.base); err != nil || got != SearchURL(tt.input) {
			t.Errorf("NormalizeInput(%q) = %q, %v", tt.input, got, err)
		}
	}
}

func TestNormalizeInputCredentialGuard(t *testing.T) {
	base, err := url.Parse("https://example.com/dir/page.html")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		input   string
		base    *url.URL
		wantErr bool
	}{
		// 1. ユーザー名に "@" を含む認証情報
		{"メール形式のユーザー名と空白入りパスワード", "alice@corp.com:my pw@example.com", nil, true},
		{"メール形式のユーザー名と単一ラベルのホスト", "alice@corp.com:pw @intranet", nil, true},
		// 2. 時刻とメールアドレス・メンションを含む文章
		{"文中の時刻とメールアドレス", "meeting at 10:30 with alice@example.com", nil, false},
		{"先頭の時刻とメールアドレス", "10:30 contact alice@example.com", nil, false},
		{"時刻の範囲とメンション", "14:00-15:00 @会議室", nil, false},
		{"am 付きの時刻とメンション", "10:30am @station", nil, false},
		{"秒付きの時刻とメンション", "10:30:00 @station", nil, false},
		// 3. ラベルの後のメールアドレス
		{"日本語ラベル 宛先", "宛先: alice@example.com", nil, false},
		{"日本語ラベル メール", "メール: alice@example.com", nil, false},
		{"小文字ラベル from", "from: alice@example.com", nil, false},
		{"小文字ラベル note と連絡語", "note: contact alice@example.com", nil, false},
		{"大文字ラベル Re", "Re: alice@example.com", nil, false},
		{"大文字ラベルと連絡語以外", "Note: see alice@example.com", nil, false},
		// 4. base ありの相対参照
		{"ルートと空白後の認証情報", "/ user:secret@example.com", base, true},
		{"相対パスと空白後の認証情報", "./path user:secret@example.com", base, true},
		// 5. 全角コロン・全角アット
		{"全角コロン", "user：pass@example.com", nil, true},
		{"全角コロンと全角アット", "user：pass＠example.com", nil, true},
		{"全角コロンの時刻は検索語のまま", "10：30 @station", nil, false},
		// 6. 全角コロン（空白なし）のラベルの後のメールアドレス
		{"日本語ラベル 宛先と全角コロン", "宛先：alice@example.com", nil, false},
		{"カナのラベルと全角コロン", "メール：alice@example.com", nil, false},
		{"既知のラベル語と全角コロン", "Note：alice@example.com", nil, false},
		{"小文字の既知ラベル語と全角コロン", "from：alice@example.com", nil, false},
		{"全角コロンラベルの後の認証情報", "宛先：user：pass@example.com", nil, true},
		{"既知でない大文字始まりの語と全角コロン", "User：pass@example.com", nil, true},
		{"全角コロンの認証情報（エスケープ表記）", "user：pass@example.com", nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizeInput(tt.input, tt.base)
			if tt.wantErr {
				if err == nil || got != "" {
					t.Fatalf("NormalizeInput(%q) = %q, %v; want error and empty URL", tt.input, got, err)
				}
				return
			}
			if err != nil || got != SearchURL(tt.input) {
				t.Errorf("NormalizeInput(%q) = %q, %v; want %q", tt.input, got, err, SearchURL(tt.input))
			}
		})
	}
}

// TestNormalizeInputCredentialRegions は、コロンから次の "@" までの区間で認証情報らしさを判定することと、
// 時刻・ポート番号・バージョン表記のコロンを候補から外すことを確かめる。
func TestNormalizeInputCredentialRegions(t *testing.T) {
	base, err := url.Parse("https://example.com/dir/page.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		input string
		base  *url.URL
	}{
		// 1. 前にある "/" はコロンの候補を無効化しない
		{"open https://user:secret@example.com", nil},
		{"see //user:secret@example.com", nil},
		{"foo/user:secret@example.com", nil},
		{"/user:secret@example.com", nil},
		{"./user:secret@example.com", nil},
		{"/user:my secret@example.com", nil},
		// 2. base ありの相対参照は空白がなくても判定する
		{"/user:secret@example.com", base},
		{"./user:secret@example.com", base},
		{"/user:my secret@example.com", base},
		// 3. 有効な時刻でなければ数値でも免除しない（全角コロン U+FF1A を含む）
		{"123456：999999@example.com", nil},
		{"user: 1234:5678@example.com", nil},
		{"user: 10:30@example.com", nil},
		// 4. ドメイン部に ":" を含むものはメールアドレスではない
		{"contact alice@corp.com:my secret@example.com", nil},
		// 7. 後ろにホストがない末尾の "@"
		{"foo user:secret@", nil},
		{"user: my secret @", nil},
		// 8. URL の権限部のコロンは、パスにコロンがあっても候補のまま
		{"see https://user:secret@example.com/wiki/Help:Contents", nil},
		// 9. ラベルのコロンがあっても、別の候補コロンと末尾の "@" は認証情報らしい
		{"Note: user:secret@", nil},
	} {
		if got, err := NormalizeInput(tt.input, tt.base); err == nil || got != "" {
			t.Errorf("NormalizeInput(%q, base=%v) = %q, %v; want error and empty URL", tt.input, tt.base != nil, got, err)
		}
	}
	// "から" は「から」、"会議室" は「会議室」。
	for _, input := range []string{
		"10:30から @会議室",
		"(10:30) @station",
		"10:30, alice@example.com",
		"10:30am @station",
		"14:00-15:00 @会議室",
		"Note: contact alice@example.com",
		"connect to localhost:8080 @team",
		"see example.com:8080/api @team",
		"version 1.2: contact alice@example.com",
		"step 1: email alice@example.com",
		// URL のパス内部のコロン
		"see https://en.wikipedia.org/wiki/Help:Contents @team",
		// ラベルのコロンと後ろにホストがない末尾の "@"
		"Note: ping @",
	} {
		if got, err := NormalizeInput(input, nil); err != nil || got != SearchURL(input) {
			t.Errorf("NormalizeInput(%q) = %q, %v; want %q", input, got, err, SearchURL(input))
		}
	}
	// 通常の相対パス・クエリは従来どおり解決する。
	for _, tt := range []struct{ input, want string }{
		{"/wiki/Help:Contents", "https://example.com/wiki/Help:Contents"},
		{"./x?q=user:pw@example.com", "https://example.com/dir/x?q=user:pw@example.com"},
		{"#a:b@c", "https://example.com/dir/page.html#a:b@c"},
	} {
		if got, err := NormalizeInput(tt.input, base); err != nil || got != tt.want {
			t.Errorf("NormalizeInput(%q) = %q, %v; want %q", tt.input, got, err, tt.want)
		}
	}
}

// TestNormalizeInputCredentialRegionsReview45 はレビュー45回目の指摘の回帰テスト。
func TestNormalizeInputCredentialRegionsReview45(t *testing.T) {
	base, err := url.Parse("https://example.com/dir/page.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		input string
		base  *url.URL
	}{
		// 1. "@" のホスト部にドットがあればポート番号らしいコロンの免除を取り消す
		{"first.last:123456 @example.com", nil},
		{"alice@corp.com:123456 @example.com", nil},
		// 2. バージョン・番号表記の免除は連絡語が続く場合だけ
		{"123: my secret @intranet", nil},
		{"123456: secret@example.com", nil},
		{"user.1: secret@example.com", nil},
		// 3. パスワード中の "/"
		{"user:my secret/part@example.com", nil},
		{"open https://user:sec/ret@example.com", nil},
		{"/user:sec/ret@example.com", nil},
		{"/user:sec/ret@example.com", base},
		// 4. 相対参照は "?" "#" より後ろの "@" も含めて判定する
		{"/user:sec?ret@example.com", base},
		// 5. 2つ目のスキームの権限部、パス内の認証情報
		{"open https://a.example/go?next=https://user:secret@b.example/", nil},
		{"see https://a.example/user:secret@b.example", nil},
		// 6. メンション語のコロン
		{"@user:my secret@example.com", nil},
		{"login @user:secret@example.com", nil},
		// 7. 大文字始まりなだけの語はラベルではない
		{"User: pass@example.com", nil},
		{"Admin: my secret@example.com", nil},
	} {
		if got, err := NormalizeInput(tt.input, tt.base); err == nil || got != "" {
			t.Errorf("NormalizeInput(%q, base=%v) = %q, %v; want error and empty URL", tt.input, tt.base != nil, got, err)
		}
	}
	// "会議室" は「会議室」、"渋谷" は「渋谷」。
	for _, input := range []string{
		// 1. ドットのないメンションならポート番号の免除のまま
		"see example.com:8080/api @team",
		"connect to localhost:8080 @team",
		// 2. 連絡語が続くバージョン・番号表記
		"version 1.2: contact alice@example.com",
		"step 1: email alice@example.com",
		// 5. URL のパス内部のコロン
		"see https://en.wikipedia.org/wiki/Help:Contents @team",
		// 7. 既知のラベル語・日本語ラベル（「宛先」）
		"Note: contact alice@example.com",
		"Error: foo@bar.com not found",
		"宛先: alice@example.com",
		// 8. 日本語に接する時刻（「会議」「集合」「頃」、全角チルダ）
		"会議10:30 @会議室",
		"10:30集合 @会議室",
		"10:30頃 @渋谷",
		"10:30～ @会議室",
		"10:30(JST) @会議室",
		// 9. ラベルの後のドットのないメンション
		"Note: ping @alice",
		"宛先: @alice",
		"Note: meeting at 10:30 @station",
		// 10. ポート番号の後の区切り、IPv6 リテラル、数字を含む日本語ラベル（「第1章」と全角コロン）、単独の時刻
		"see http://localhost:8080, @team",
		"connect to localhost:8080?q=1 @team",
		"connect to (localhost:8080) @team",
		"connect to [::1]:8080 @team",
		"第1章：alice@example.com",
		"10:30",
	} {
		if got, err := NormalizeInput(input, nil); err != nil || got != SearchURL(input) {
			t.Errorf("NormalizeInput(%q) = %q, %v; want %q", input, got, err, SearchURL(input))
		}
	}
	// 4. 通常の相対パス・クエリ（時刻を含むものも）は従来どおり解決する。
	for _, tt := range []struct{ input, want string }{
		{"/about", "https://example.com/about"},
		{"?q=10:30", "https://example.com/dir/page.html?q=10:30"},
		{"/search?q=10:30#top", "https://example.com/search?q=10:30#top"},
		{"?q=foo:bar@example.com", "https://example.com/dir/page.html?q=foo:bar@example.com"},
	} {
		if got, err := NormalizeInput(tt.input, base); err != nil || got != tt.want {
			t.Errorf("NormalizeInput(%q) = %q, %v; want %q", tt.input, got, err, tt.want)
		}
	}
}

// TestNormalizeInputCredentialRegionsReview46 はレビュー46回目の指摘の回帰テスト。
func TestNormalizeInputCredentialRegionsReview46(t *testing.T) {
	base, err := url.Parse("https://example.com/dir/page.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		input string
		base  *url.URL
	}{
		// 1. スラッシュやメンション語の中のコロンは、後ろのメールアドレスの免除判定を壊さない
		{"/user: contact secret@example.com", nil},
		{"Note: /user: secret@example.com", nil},
		{"@user: contact secret@example.com", nil},
		{"foo/user: to secret@example.com", nil},
		// 2. スラッシュ入りのパスワード
		{"open https://user:my.sec/ret@example.com", nil},
		{"user:sec/ret @example.com", nil},
		{"open user:sec/ret@intranet", nil},
		{"open https://user://secret@example.com", nil},
		{"/user:sec/ret@intranet", base},
		// 3. ポート番号らしいコロンの免除の取り消し
		{"first.last:123456 @intranet", nil},
		{"alice@corp.com:8080/secret@b.example", nil},
		{"open first.last:123456/secret@example.com", nil},
		// 4. クエリ部のコロン
		{"open https://a.example/go?next=//user:secret@b.example/", nil},
		{"open https://a.example/go?cred=user:secret@b.example", nil},
		// "open https://a.example/user:my secret@b.example" はレビュー47回目の指摘（パス内のコロンは同じ語の中の "@" とだけ
		// 結びつける）で検索に変わった（TestNormalizeInputCredentialRegionsReview47）。
		{"/go?next=https://user:secret@b.example/", base},
		// 5. 時刻の直後の "?" "!" は時刻の境界にしない
		{"10:30?secret@example.com", nil},
		{"10:30!my secret@example.com", nil},
	} {
		if got, err := NormalizeInput(tt.input, tt.base); err == nil || got != "" {
			t.Errorf("NormalizeInput(%q, base=%v) = %q, %v; want error and empty URL", tt.input, tt.base != nil, got, err)
		}
	}
	// 全角文字は UTF-8 のバイト列で書く（"\xe3\x81\x8b\xe3\x82\x89" は「から」、
	// "\xe5\xae\x9b\xe5\x85\x88" は「宛先」、"\xe4\xbc\x9a\xe8\xad\xb0\xe5\xae\xa4" は「会議室」）。
	for _, input := range []string{
		// 1. ラベルの後の連絡語とメールアドレス
		"Note: contact alice@example.com",
		// 2. ホストらしい語に続くパス
		"see example.com:8080/users/bob@example.com",
		// 3. ドットのないメンション
		"connect to localhost:8080 @team",
		"see example.com:8080/api @team",
		// 6. 単独の時刻
		"10:00",
		"09:00",
		"10:30:00",
		"10:30:05",
		"10:30am",
		"14:00-15:00",
		"10:30\xe3\x81\x8b\xe3\x82\x89",
		// 7. URL とメールアドレスを含む文章
		"see https://example.com Note: contact alice@example.com",
		"https://example.com \xe5\xae\x9b\xe5\x85\x88: alice@example.com",
		"see https://example.com:443 contact alice@example.com",
		"localhost:8080 alice@example.com",
		"connect to [::1]:8080 alice@example.com",
		// 8. 時刻の境界（"T" "Z" "~" "-"）
		"2026-12-31T10:30:00Z @team",
		"10:30~ @\xe4\xbc\x9a\xe8\xad\xb0\xe5\xae\xa4",
		"10:30- @\xe4\xbc\x9a\xe8\xad\xb0\xe5\xae\xa4",
		// 境界の確認: 空白が続く "!"、メンション同士、パス内のコロンの後の連絡語とメールアドレス
		"meet at 10:30! @station",
		"@alice: ping @bob",
		"see https://en.wikipedia.org/wiki/Help:Contents contact alice@example.com",
	} {
		if got, err := NormalizeInput(input, nil); err != nil || got != SearchURL(input) {
			t.Errorf("NormalizeInput(%q) = %q, %v; want %q", input, got, err, SearchURL(input))
		}
	}
}

func TestNumericTokenEnd(t *testing.T) {
	long := "8080" + strings.Repeat(" ", 1<<16) + "x"
	for _, tt := range []struct {
		s    string
		want bool
	}{
		{"8080", true},
		{"8080 @team", true},
		{"8080/api", true},
		{"8080, @team", true},
		{"8080?q=1", true},
		{"8080) @team", true},
		{long, true},
		{"8080@example.com", false},
		{"80x", false},
		{"", false},
		{" 8080", false},
	} {
		if got := numericTokenEnd(tt.s); got != tt.want {
			t.Errorf("numericTokenEnd(%.20q) = %v, want %v", tt.s, got, tt.want)
		}
	}
}

func TestRelativeURLValidation(t *testing.T) {
	for _, raw := range []string{"ftp://example.com/", "https://example.com:70000/"} {
		base, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := NormalizeInput("?q=test", base); err == nil || got != "" {
			t.Errorf("NormalizeInput with base %q = %q, %v; want error", raw, got, err)
		}
	}
}
