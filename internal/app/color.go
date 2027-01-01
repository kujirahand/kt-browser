package app

import (
	"errors"
	"fmt"
	"html"
	"slices"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// loadColors は設定ファイルの [color] を読み込んで画面のスタイルに反映する。読めない項目は既定のままにする。
func (a *App) loadColors() {
	src, err := a.bookmarks.read(a.bookmarks.path)
	if err != nil {
		return
	}
	cfg, err := core.ParseColors(src)
	if err != nil && !errors.Is(err, core.ErrColor) {
		return
	}
	a.colors = cfg
	if !a.setTheme(cfg.Theme) { // 指定がないか、読めない
		a.setTheme(presets[0].name)
	}
}

// setTheme は名前 name の配色に、設定ファイルの色を重ねて使う。name がなければ false を返す。
func (a *App) setTheme(name string) bool {
	i := slices.IndexFunc(presets, func(p preset) bool { return strings.EqualFold(p.name, strings.TrimSpace(name)) })
	if i < 0 {
		return false
	}
	a.themeName, a.theme = presets[i].name, applyColors(presets[i].theme, a.colors)
	return true
}

// switchTheme は配色を切り替え、次の起動でも使うよう設定ファイルに保存する。name が空なら、次の配色にする。
func (a *App) switchTheme(name string) {
	if name == "" {
		i := slices.IndexFunc(presets, func(p preset) bool { return p.name == a.themeName })
		name = presets[(i+1)%len(presets)].name
	}
	if !a.setTheme(name) {
		var names []string
		for _, p := range presets {
			names = append(names, p.name)
		}
		a.setError(i18n.T("テーマは %s から選んでください", strings.Join(names, ", ")))
		return
	}
	if a.res != nil && withoutFragment(a.res.FinalURL) == themesURL {
		a.res = a.themesPage() // 一覧の「使用中」を移す
		a.rerender()
	}
	err := a.bookmarks.update(func(src string) (string, error) { return core.SetTheme(src, a.themeName) }, core.ErrConfigSyntax)
	if err != nil {
		a.setError(i18n.T("テーマ: %s（保存できないため、終了するまで有効です）: %v", a.themeName, err))
		return
	}
	a.setStatus(i18n.T("テーマ: %s", a.themeName))
}

// themesPage は、選べる配色の一覧を HTML で作る。
func (a *App) themesPage() *Result {
	var rows [][2]string
	for _, p := range presets {
		help := themeHelp(p.name)
		if p.name == a.themeName {
			help = i18n.T("%s（使用中）", help)
		}
		rows = append(rows, [2]string{p.name, help})
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<main><h1>%s</h1>", html.EscapeString(i18n.T("配色の一覧")))
	writeHelpTable(&b, i18n.T("名前"), i18n.T("配色"), rows)
	for _, s := range []string{
		i18n.T(":theme sepia のように入力すると、その配色に切り替えます。:theme だけなら、次の配色にします。"),
		i18n.T("選んだ配色は、設定ファイルの [color] の theme に保存し、次の起動でも使います。"),
	} {
		fmt.Fprintf(&b, "<p>%s</p>", html.EscapeString(s))
	}
	b.WriteString("</main>")
	return htmlResult(themesURL, b.String())
}

// themeHelp は配色の説明を返す。変えたら README の表も直す。
func themeHelp(name string) string {
	switch name {
	case "default":
		return i18n.T("本文の文字と背景を端末の色のままにする")
	case "light":
		return i18n.T("白い背景")
	case "dark":
		return i18n.T("暗い背景")
	case "soft":
		return i18n.T("明暗の差を抑えた、暗い灰色の背景")
	case "sepia":
		return i18n.T("紙のような、セピア調の背景")
	}
	return ""
}

// parseColor は色名（"blue" など）、"#rrggbb"・"#rgb"、256色番号（"0"〜"255"）、"default" を tcell.Color に変換する。
func parseColor(name string) (tcell.Color, bool) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		return tcell.ColorDefault, false
	}
	switch s {
	case "default":
		return tcell.ColorDefault, true
	case "cyan": // tcell.ColorNames には W3C 名の aqua / fuchsia しかないので、端末でよく使う別名も受ける
		return tcell.ColorAqua, true
	case "magenta":
		return tcell.ColorFuchsia, true
	}
	if c, ok := tcell.ColorNames[s]; ok {
		return c, true
	}
	if strings.HasPrefix(s, "#") {
		hex := s[1:]
		if len(hex) == 3 && isHex(hex) {
			hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
		}
		if len(hex) == 6 && isHex(hex) {
			v, err := strconv.ParseUint(hex, 16, 32)
			if err == nil {
				return tcell.NewHexColor(int32(v)), true
			}
		}
		return tcell.ColorDefault, false
	}
	if n, err := strconv.Atoi(s); err == nil && n >= 0 && n <= 255 && s[0] != '+' {
		return tcell.PaletteColor(n), true
	}
	return tcell.ColorDefault, false
}

func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
