package app

import (
	"errors"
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

// switchTheme は配色を切り替える。name が空なら、次の配色にする。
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
	a.setStatus(i18n.T("テーマ: %s", a.themeName))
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
