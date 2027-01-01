package app

import (
	"bytes"
	"io"
	"net/http"
	"strings"

	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// InputFormat は標準入力から受け取る文書の形式。
type InputFormat int

const (
	// FormatAuto は内容から HTML・JSON・フィード・プレーンテキストのどれかを判定する。
	FormatAuto InputFormat = iota
	// FormatHTML は HTML として表示する。
	FormatHTML
	// FormatMarkdown は Markdown を HTML に変換して表示する。
	FormatMarkdown
	// FormatJSON は JSON を字下げして表示する。
	FormatJSON
	// FormatFeed は RSS・Atom を記事一覧として表示する。
	FormatFeed
	// FormatText はプレーンテキストとして表示する。
	FormatText
)

// ErrInvalidFormat は -format に未対応の値が指定されたときのエラー。
var ErrInvalidFormat = i18n.Error("未対応の形式です（auto / html / markdown / json / feed / text を指定してください）")

// ParseInputFormat は -format オプションの文字列を InputFormat に変換する。空文字は FormatAuto。
func ParseInputFormat(s string) (InputFormat, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "auto":
		return FormatAuto, nil
	case "html", "htm":
		return FormatHTML, nil
	case "markdown", "md":
		return FormatMarkdown, nil
	case "json":
		return FormatJSON, nil
	case "feed", "rss", "atom", "xml":
		return FormatFeed, nil
	case "text", "txt", "plain":
		return FormatText, nil
	default:
		return FormatAuto, ErrInvalidFormat
	}
}

// ReadStdin は標準入力 r から文書を読み取り、format に応じた Result を返す。
// 通信で取得するページと同じく、変換前・変換後ともに DefaultMaxBodySize を上限とする。
func ReadStdin(r io.Reader, format InputFormat) (*Result, error) {
	raw, err := readLimited(r, DefaultMaxBodySize)
	if err != nil {
		return nil, err
	}
	if format == FormatAuto {
		format = detectInputFormat(raw)
	}
	switch format {
	case FormatHTML:
		body, err := decodeLimited(raw, "text/html", DefaultMaxBodySize)
		if err != nil {
			return nil, err
		}
		return &Result{FinalURL: stdinURL, ContentType: "text/html", StatusCode: http.StatusOK, Body: body}, nil
	case FormatMarkdown:
		decoded, err := decodeLimited(raw, "text/plain", DefaultMaxBodySize)
		if err != nil {
			return nil, err
		}
		src := strings.TrimPrefix(strings.ToValidUTF8(string(decoded), "\uFFFD"), "\ufeff")
		// 変数の展開は起動画面だけの仕組みなので、MarkdownTemplateToHTML ではなく MarkdownToHTML を使う
		body := "<main>" + core.MarkdownToHTML(src, nil) + "</main>"
		if len(body) > DefaultMaxBodySize {
			return nil, ErrTooLarge
		}
		return &Result{FinalURL: stdinURL, ContentType: "text/html", StatusCode: http.StatusOK, Body: []byte(body)}, nil
	default:
		// JSON とフィードは、通信で取得したページと同じく、描画のときに整形する。読み取れなければ元の文字を表示する
		ct := "text/plain"
		switch format {
		case FormatJSON:
			ct = "application/json"
		case FormatFeed:
			ct = "text/xml"
		}
		body, err := decodeLimited(raw, ct, DefaultMaxBodySize)
		if err != nil {
			return nil, err
		}
		return &Result{FinalURL: stdinURL, ContentType: ct, StatusCode: http.StatusOK, Body: body}, nil
	}
}

func readLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, ErrTooLarge
	}
	return data, nil
}

func decodeLimited(raw []byte, ct string, limit int64) ([]byte, error) {
	dec, err := decodeBody(bytes.NewReader(raw), ct)
	if err != nil {
		return nil, err
	}
	return readLimited(dec, limit)
}

// detectInputFormat は入力の先頭を見て HTML かどうかを判定する。JSON とフィードは、"[INFO] …" のようなログなどと
// 取り違えないよう、全体を正しく読み取れるときだけそう判定する。
// Markdown はプレーンテキスト（コメント行の "#" や箇条書き風の "-"）と区別しにくいため、
// 自動判定では Markdown にせず、必要なときは -format markdown で明示する。
func detectInputFormat(raw []byte) InputFormat {
	const sampleBytes = 4096
	sample := raw
	if len(sample) > sampleBytes {
		sample = sample[:sampleBytes]
	}
	// UTF-16 BOM 付きの HTML でも ASCII のタグを読み取れるよう、BOM に従って先頭だけ UTF-8 にする
	decoded, err := io.ReadAll(transform.NewReader(bytes.NewReader(sample), unicode.BOMOverride(unicode.UTF8.NewDecoder())))
	if err != nil {
		decoded = sample
	}
	if looksLikeHTML(string(decoded)) {
		return FormatHTML
	}
	head := strings.TrimSpace(strings.TrimPrefix(string(decoded), "\ufeff"))
	switch {
	case strings.HasPrefix(head, "{"), strings.HasPrefix(head, "["): // "123" や "true" だけの入力は、JSON でもテキストとして扱う
		if body, err := decodeLimited(raw, "application/json", DefaultMaxBodySize); err == nil {
			if _, ok := core.FormatJSON(body); ok {
				return FormatJSON
			}
		}
	case strings.HasPrefix(head, "<"):
		if body, err := decodeLimited(raw, "text/xml", DefaultMaxBodySize); err == nil {
			if _, ok := core.ParseFeed(body); ok {
				return FormatFeed
			}
		}
	}
	return FormatText
}

// looksLikeHTML は s の先頭（BOM・空白・XML 宣言・HTML コメントを除いた位置）が
// HTML の DOCTYPE または代表的な HTML 開始タグで始まっていれば true を返す。
func looksLikeHTML(s string) bool {
	s = strings.TrimPrefix(s, "\ufeff")
	for {
		s = strings.TrimSpace(s)
		switch {
		case strings.HasPrefix(strings.ToLower(s), "<?xml"):
			_, rest, ok := strings.Cut(s, "?>")
			if !ok {
				return false
			}
			s = rest
		case strings.HasPrefix(s, "<!--"):
			_, rest, ok := strings.Cut(s[4:], "-->")
			if !ok {
				return false
			}
			s = rest
		default:
			goto checkTag
		}
	}
checkTag:
	if !strings.HasPrefix(s, "<") {
		return false
	}
	rest := s[1:]
	if len(rest) >= len("!doctype") && strings.EqualFold(rest[:len("!doctype")], "!doctype") {
		if len(rest) == len("!doctype") {
			return false
		}
		c := rest[len("!doctype")]
		return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '>'
	}
	i := 0
	for i < len(rest) && ((rest[i] >= 'a' && rest[i] <= 'z') || (rest[i] >= 'A' && rest[i] <= 'Z') || (rest[i] >= '0' && rest[i] <= '9')) {
		i++
	}
	if i == 0 || i >= len(rest) {
		return false
	}
	switch rest[i] {
	case ' ', '\t', '\n', '\r', '>', '/':
	default:
		return false
	}
	return htmlStartTags[strings.ToLower(rest[:i])]
}

var htmlStartTags = map[string]bool{
	"html": true, "head": true, "body": true, "main": true, "article": true,
	"section": true, "aside": true, "header": true, "footer": true, "nav": true,
	"div": true, "p": true, "h1": true, "h2": true, "h3": true, "h4": true,
	"h5": true, "h6": true, "ul": true, "ol": true, "li": true, "dl": true,
	"table": true, "pre": true, "blockquote": true, "form": true, "figure": true,
	"details": true, "hr": true, "br": true, "a": true, "span": true,
	"script": true, "style": true, "meta": true, "link": true, "title": true,
	"img": true, "svg": true,
}
