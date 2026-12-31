package i18n

import (
	"io"
	"os"
	"path/filepath"
	"strings"
)

const maxConfigBytes = 1 << 20

// Detect は表示する言語を、設定ファイル、環境変数、OS の設定、英語の順に決める（Python 版の ktb と同じ）。
func Detect() string {
	for _, path := range []string{ConfigPath(), sharedConfigPath()} {
		if lang := normalize(configLanguage(readConfig(path))); lang != "" {
			return lang
		}
	}
	// LANGUAGE は "ja:en" のような、優先順の一覧
	for value := range strings.SplitSeq(os.Getenv("LANGUAGE"), ":") {
		if lang := normalize(value); lang != "" {
			return lang
		}
	}
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if lang := normalize(os.Getenv(name)); lang != "" {
			return lang
		}
	}
	if os.Getenv("LC_ALL") == "" { // LC_ALL=C などがあれば、LC_CTYPE は効かない
		if lang := normalize(os.Getenv("LC_CTYPE")); lang != "" {
			return lang
		}
	}
	for _, value := range systemLanguages() {
		if lang := normalize(value); lang != "" {
			return lang
		}
	}
	return "en"
}

// ConfigPath は設定ファイルの場所を返す。決められなければ空文字を返す。
func ConfigPath() string { return configPath("kt-browser") }

// sharedConfigPath は Python 版の ktb と共用する設定ファイルの場所を返す。言語の設定を読むだけで、書き込まない。
func sharedConfigPath() string { return configPath("ktb") }

func configPath(name string) string {
	if path := os.Getenv("KTB_CONFIG_FILE"); path != "" {
		return path
	}
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, name, "config.toml")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", name, "config.toml")
}

// readConfig は設定ファイルの内容を返す。設定がなくても使えるので、読めなければ空とみなす。
func readConfig(path string) string {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() { // 名前付きパイプなどを開いて、起動が止まらないようにする
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	body, err := io.ReadAll(io.LimitReader(f, maxConfigBytes))
	if err != nil {
		return ""
	}
	return string(body)
}

// configLanguage は TOML の [ui] にある language の値を返す。設定は1項目だけなので、TOML のライブラリを
// 依存に加えず、1行に書かれた文字列だけを読む。
func configLanguage(src string) string {
	table, multiline := "", ""
	for line := range strings.SplitSeq(strings.TrimPrefix(src, "\ufeff"), "\n") {
		inside := multiline != "" // 複数行の文字列の中にある "[ui]" などは設定ではない
		multiline = openString(line, multiline)
		line = strings.TrimSpace(line)
		if inside || strings.HasPrefix(line, "#") {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "["); ok {
			name, _, _ := strings.Cut(rest, "]")
			table = strings.TrimSpace(name)
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if key = strings.TrimSpace(key); !ok || !(table == "ui" && key == "language" || table == "" && key == "ui.language") {
			continue
		}
		value = strings.TrimSpace(value)
		if value == "" || (value[0] != '"' && value[0] != '\'') {
			return ""
		}
		value, _, ok = strings.Cut(value[1:], value[:1])
		if !ok {
			return ""
		}
		return value
	}
	return ""
}

// openString は、line の終わりで開いたままの複数行の文字列の引用符（なければ空文字）を返す。
// quote は line の始まりで開いている文字列の引用符。
func openString(line, quote string) string {
	for {
		if quote != "" {
			end := closing(line, quote)
			if end < 0 {
				if len(quote) == 1 {
					return "" // 1行の文字列は行をまたがない
				}
				return quote
			}
			line = line[end:]
		}
		i := strings.IndexAny(line, "\"'#")
		if i < 0 || line[i] == '#' {
			return ""
		}
		quote = line[i : i+1]
		if triple := strings.Repeat(quote, 3); strings.HasPrefix(line[i:], triple) {
			quote = triple
		}
		line = line[i+len(quote):]
	}
}

// closing は s の中で文字列を閉じる quote の直後の位置を返す。なければ -1。
func closing(s, quote string) int {
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && quote[0] == '"' {
			i++ // "\"" のような、文字列の中の引用符
		} else if strings.HasPrefix(s[i:], quote) {
			end := i + len(quote)
			for n := 0; len(quote) == 3 && n < 2 && end < len(s) && s[end] == quote[0]; n++ {
				end++ // 三重引用符の文字列は、最後に引用符を2つまで含められる
			}
			return end
		}
	}
	return -1
}
