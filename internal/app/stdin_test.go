package app

import (
	"bytes"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/unicode"
)

func TestParseInputFormat(t *testing.T) {
	tests := []struct {
		in   string
		want InputFormat
		err  bool
	}{
		{"", FormatAuto, false},
		{"auto", FormatAuto, false},
		{" AUTO ", FormatAuto, false},
		{"html", FormatHTML, false},
		{"HTM", FormatHTML, false},
		{"markdown", FormatMarkdown, false},
		{"md", FormatMarkdown, false},
		{"MD", FormatMarkdown, false},
		{"text", FormatText, false},
		{"txt", FormatText, false},
		{"plain", FormatText, false},
		{"xml", FormatFeed, false},
		{"feed", FormatFeed, false},
		{"Atom", FormatFeed, false},
		{"yaml", FormatAuto, true},
		{"json", FormatJSON, false},
	}
	for _, tt := range tests {
		got, err := ParseInputFormat(tt.in)
		if (err != nil) != tt.err {
			t.Errorf("ParseInputFormat(%q) err = %v, wantErr %v", tt.in, err, tt.err)
			continue
		}
		if !tt.err && got != tt.want {
			t.Errorf("ParseInputFormat(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestReadStdinAuto(t *testing.T) {
	htmlCases := []struct {
		name string
		src  string
	}{
		{"doctype", "<!DOCTYPE html><html><body><p>hello</p></body></html>"},
		{"html tag", "<html><head><title>T</title></head><body>hi</body></html>"},
		{"comment then div", "  <!-- header -->\n<div>content</div>"},
		{"xml decl then html", "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<html><body>x</body></html>"},
		{"fragment p", "\n  <p>段落</p>"},
		{"fragment h1", "<h1>見出し</h1>"},
	}
	for _, tc := range htmlCases {
		res, err := ReadStdin(strings.NewReader(tc.src), FormatAuto)
		if err != nil {
			t.Fatalf("%s: ReadStdin err = %v", tc.name, err)
		}
		if !res.IsHTML() || res.FinalURL != stdinURL {
			t.Errorf("%s: ContentType = %q, FinalURL = %q; want HTML and %q", tc.name, res.ContentType, res.FinalURL, stdinURL)
		}
	}

	textCases := []struct {
		name string
		src  string
	}{
		{"plain", "hello world\nsecond line"},
		{"markdown-like comment", "# comment line\n- item 1\n"},
		{"email angle", "From: Alice <alice@example.com>"},
		{"unknown angle", "<alice@example.com>"},
		{"comparison", "if a < b && c > d {\n}"},
		{"unclosed comment", "<!-- not closed"},
		{"empty", ""},
	}
	for _, tc := range textCases {
		res, err := ReadStdin(strings.NewReader(tc.src), FormatAuto)
		if err != nil {
			t.Fatalf("%s: ReadStdin err = %v", tc.name, err)
		}
		if res.IsHTML() || res.ContentType != "text/plain" {
			t.Errorf("%s: ContentType = %q; want text/plain", tc.name, res.ContentType)
		}
	}
}

func TestReadStdinCharsets(t *testing.T) {
	// Shift_JIS の HTML を自動判定かつ UTF-8 にデコードできる
	sjisHTML, err := japanese.ShiftJIS.NewEncoder().Bytes([]byte(`<meta charset="Shift_JIS"><p>日本語テスト</p>`))
	if err != nil {
		t.Fatal(err)
	}
	res, err := ReadStdin(bytes.NewReader(sjisHTML), FormatAuto)
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsHTML() || !strings.Contains(string(res.Body), "日本語テスト") {
		t.Errorf("Shift_JIS HTML: ct=%q body=%q", res.ContentType, string(res.Body))
	}

	// UTF-16 LE BOM 付きの HTML を自動判定かつ UTF-8 にデコードできる
	utf16HTML, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewEncoder().Bytes([]byte(`<!DOCTYPE html><p>こんにちは</p>`))
	if err != nil {
		t.Fatal(err)
	}
	res, err = ReadStdin(bytes.NewReader(utf16HTML), FormatAuto)
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsHTML() || !strings.Contains(string(res.Body), "こんにちは") {
		t.Errorf("UTF-16 HTML: ct=%q body=%q", res.ContentType, string(res.Body))
	}
}

func TestReadStdinExplicitFormats(t *testing.T) {
	// -format markdown: 見出し・リンクが HTML になり、起動画面用の変数は展開されない
	mdSrc := "# タイトル\n\n{{$searchbox}}\n\n[例](https://example.com/)\n"
	res, err := ReadStdin(strings.NewReader(mdSrc), FormatMarkdown)
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsHTML() {
		t.Fatalf("markdown ContentType = %q; want HTML", res.ContentType)
	}
	body := string(res.Body)
	if !strings.Contains(body, "<h1") || !strings.Contains(body, `href="https://example.com/"`) {
		t.Errorf("markdown HTML = %q", body)
	}
	if strings.Contains(body, "<form") || !strings.Contains(body, "{{$searchbox}}") {
		t.Errorf("起動画面の変数が展開された: %q", body)
	}

	// -format text: HTML タグもそのまま文字として残る
	res, err = ReadStdin(strings.NewReader("<h1>見出し</h1>"), FormatText)
	if err != nil {
		t.Fatal(err)
	}
	if res.IsHTML() || string(res.Body) != "<h1>見出し</h1>" {
		t.Errorf("text ct=%q body=%q", res.ContentType, string(res.Body))
	}

	// -format html: タグがなくても HTML として扱う
	res, err = ReadStdin(strings.NewReader("plain text"), FormatHTML)
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsHTML() {
		t.Errorf("html ct=%q", res.ContentType)
	}
}

func TestReadStdinTooLarge(t *testing.T) {
	tooBig := bytes.Repeat([]byte("a"), int(DefaultMaxBodySize)+1)
	if _, err := ReadStdin(bytes.NewReader(tooBig), FormatText); err != ErrTooLarge {
		t.Errorf("err = %v; want ErrTooLarge", err)
	}
}

func TestReadStdinMarkdownOutputLimit(t *testing.T) {
	// & は &amp; に展開されるため、入力が上限内でも HTML は上限を超えうる。
	contentLimit := DefaultMaxBodySize - len("<main><p></p>\n</main>")
	src := strings.Repeat("&", contentLimit/len("&amp;")) + strings.Repeat("x", contentLimit%len("&amp;"))
	res, err := ReadStdin(strings.NewReader(src), FormatMarkdown)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Body) != DefaultMaxBodySize {
		t.Fatalf("HTML = %d バイト、上限 = %d バイト", len(res.Body), DefaultMaxBodySize)
	}
	if _, err := ReadStdin(strings.NewReader(src+"x"), FormatMarkdown); err != ErrTooLarge {
		t.Errorf("err = %v; want ErrTooLarge", err)
	}
}

func TestStdinAppViewScrollFindAndBack(t *testing.T) {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html><html><head><title>標準入力の題名</title></head><body>")
	b.WriteString(`<p><a href="#bottom">末尾へ</a> <a href="https://h.test/">外部リンク</a></p>`)
	for range 30 {
		b.WriteString("<p>途中の行</p>")
	}
	b.WriteString(`<h2 id="bottom">探す語句ここ</h2></body></html>`)

	res, err := ReadStdin(strings.NewReader(b.String()), FormatAuto)
	if err != nil {
		t.Fatal(err)
	}

	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	s.SetSize(80, 12)
	t.Cleanup(s.Fini)

	a := newApp(s, Options{Stdin: res, NoCache: true})
	tr := &startTransport{}
	a.fetcher.Client.Transport = tr
	a.openApproved(stdinURL)
	a.draw()

	if a.statusErr || len(tr.sent) != 0 {
		t.Fatalf("status=%q sent=%v", a.status, tr.sent)
	}
	if got := strings.TrimSpace(rowText(s, 0, 80)); got != "標準入力の題名 | 標準入力" {
		t.Errorf("上部バー = %q", got)
	}
	// 閲覧履歴には記録されない
	if len(a.visits.memory) != 0 {
		t.Errorf("標準入力が閲覧履歴に記録された: %v", a.visits.memory)
	}

	// スクロールできる
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, 'j', 0))
	if a.scroll != 1 {
		t.Errorf("scroll = %d; want 1", a.scroll)
	}

	// ページ内検索で下部の語句へ移動できる
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, '/', 0))
	typeKeys(a, "探す語句ここ")
	if a.statusErr || a.scroll <= 1 {
		t.Errorf("find failed: scroll=%d status=%q", a.scroll, a.status)
	}

	// 外部リンクへ移動した後、-no-cache でも通信せずに標準入力ページへ戻れる
	a.handleKey(tcell.NewEventKey(tcell.KeyEscape, 0, 0)) // 検索終了
	a.open("https://h.test/")
	if len(tr.sent) != 1 || a.res.FinalURL != "https://h.test/" {
		t.Fatalf("external open failed: url=%q sent=%v", a.res.FinalURL, tr.sent)
	}
	a.back()
	if a.res.FinalURL != stdinURL || len(tr.sent) != 1 || a.statusErr {
		t.Errorf("back failed: url=%q sent=%v status=%q", a.res.FinalURL, tr.sent, a.status)
	}

	// 再読込してもエラーにならず標準入力の内容を保つ
	a.reload()
	if a.res.FinalURL != stdinURL || a.statusErr || !strings.Contains(bodyText(a), "探す語句ここ") {
		t.Errorf("reload failed: url=%q status=%q", a.res.FinalURL, a.status)
	}
}

func TestStdinTopBarRedactsTitleCredentials(t *testing.T) {
	res, err := ReadStdin(strings.NewReader("<title>https://alice:secret@example.com/</title><p>ok</p>"), FormatHTML)
	if err != nil {
		t.Fatal(err)
	}
	a, s := newTestApp(t, 80, 12)
	a.stdin = res
	a.openApproved(stdinURL)
	a.draw()
	if got := rowText(s, 0, 80); strings.Contains(got, "secret") {
		t.Errorf("上部バーにパスワードが露出した: %q", got)
	}
}

func TestReadStdinJSONAndFeed(t *testing.T) {
	const feed = `<rss><channel><title>題</title><item><title>記事</title><link>https://h.test/1</link></item></channel></rss>`
	utf16JSON, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewEncoder().Bytes([]byte(`{"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, format, src, ct, want string
	}{
		{"オブジェクト", "", ` {"a":1}`, "application/json", "{\n  \"a\": 1\n}\n"},
		{"配列", "auto", "\ufeff[1]", "application/json", "[\n  1\n]\n"},
		{"UTF-16", "", string(utf16JSON), "application/json", "{\n  \"a\": 1\n}\n"},
		{"ログ", "", "[INFO] start", "text/plain", "[INFO] start\n"},
		{"JSON Lines", "", "{\"a\":1}\n{\"a\":2}", "text/plain", "{\"a\":1}\n{\"a\":2}\n"},
		{"数だけ", "", "123", "text/plain", "123\n"},
		{"形式を指定した JSON", "json", "{broken", "application/json", "{broken\n"},
		{"テキストとして", "text", `{"a":1}`, "text/plain", "{\"a\":1}\n"},
		{"RSS", "", feed, "text/xml", "# 題\n\n## 01記事\n\nリンク一覧:\n01 https://h.test/1\n"},
		{"Shift_JIS の RSS", "rss", string(sjis(t, `<?xml version="1.0" encoding="Shift_JIS"?>`+feed)), "text/xml", "# 題\n\n## 01記事\n\nリンク一覧:\n01 https://h.test/1\n"},
		{"自動判定の Shift_JIS の RSS", "", string(sjis(t, `<?xml version="1.0" encoding="Shift_JIS"?>`+feed)), "text/xml", "# 題\n\n## 01記事\n\nリンク一覧:\n01 https://h.test/1\n"},
		{"フィードでない XML", "", "<config/>", "text/plain", "<config/>\n"},
	} {
		format, err := ParseInputFormat(tt.format)
		if err != nil {
			t.Fatal(err)
		}
		res, err := ReadStdin(strings.NewReader(tt.src), format)
		if err != nil {
			t.Fatal(err)
		}
		var out, warn strings.Builder
		if err := dump(&out, &warn, NewFetcher(), Options{Stdin: res}); err != nil || res.ContentType != tt.ct || out.String() != tt.want {
			t.Errorf("%s: ct=%q err=%v\n got %q\nwant %q", tt.name, res.ContentType, err, out.String(), tt.want)
		}
	}
}
