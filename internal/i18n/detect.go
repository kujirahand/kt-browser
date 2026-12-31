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
	if lang := normalize(configLanguage(readConfig(configPath()))); lang != "" {
		return lang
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

// configPath は設定ファイルの場所を返す。Python 版の ktb と同じファイルを使う。
func configPath() string {
	if path := os.Getenv("KTB_CONFIG_FILE"); path != "" {
		return path
	}
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "ktb", "config.toml")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "ktb", "config.toml")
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
		if multiline != "" { // 複数行の文字列の中にある "[ui]" などは設定ではない
			if strings.Contains(line, multiline) {
				multiline = ""
			}
			continue
		}
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			continue
		}
		if _, value, ok := strings.Cut(line, "="); ok {
			value = strings.TrimSpace(value)
			for _, quote := range []string{`"""`, "'''"} {
				if rest, ok := strings.CutPrefix(value, quote); ok && !strings.Contains(rest, quote) {
					multiline = quote
				}
			}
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
