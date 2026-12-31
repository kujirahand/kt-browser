package i18n

import "golang.org/x/sys/windows"

// systemLanguages は Windows の表示言語を返す。Windows では LANG などの環境変数がないことが多いため。
func systemLanguages() []string {
	langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil {
		return nil
	}
	return langs
}
