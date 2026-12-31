//go:build !windows

package i18n

// systemLanguages は何も返さない。macOS や Linux では、端末が環境変数 LANG などで言語を伝えるため。
func systemLanguages() []string { return nil }
