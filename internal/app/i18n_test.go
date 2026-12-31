package app

import (
	"net/http"
	"testing"

	"github.com/kujirahand/kt-browser/internal/i18n"
)

// 訳が短い言語でも、日本語で確認できない幅では、確認の意味が伝わらないまま送信しない。
func TestConfirmWidthInEveryLanguage(t *testing.T) {
	t.Cleanup(func() { i18n.Set("ja") })
	for _, lang := range []string{"ja", "en", "zh", "ko"} {
		for _, width := range []int{15, 40} {
			i18n.Set(lang)
			sent := 0
			a, _, _ := newConfirmApp(t, width, 24, func(*http.Request) *http.Response {
				sent++
				return nil
			})
			if err := a.openInput("bob: my secret @example.com"); err != nil {
				t.Fatal(err)
			}
			if asked := a.mode == modeConfirm; asked != (width == 40) || sent != 0 {
				t.Errorf("%s 幅%d: 確認 = %v, 送信 = %d", lang, width, asked, sent)
			}
		}
	}
}
