package app

import (
	"errors"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
)

// appTheme は設定ファイルで変更できる画面のスタイル。
type appTheme struct {
	link       tcell.Style
	linkLabel  tcell.Style
	fieldLabel tcell.Style
}

func defaultTheme() appTheme {
	return appTheme{
		link:       styleLink,
		linkLabel:  styleLinkLabel,
		fieldLabel: styleFieldLabel,
	}
}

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
	a.theme = applyColors(defaultTheme(), cfg)
}

// applyColors は base に cfg の色を重ねたスタイルを返す。未指定や不正な値は base のままにする。
func applyColors(base appTheme, cfg core.ColorConfig) appTheme {
	if c, ok := parseColor(cfg.Link); ok {
		base.link = base.link.Foreground(c)
	}
	if c, ok := parseColor(cfg.LinkLabelFG); ok {
		base.linkLabel = base.linkLabel.Foreground(c)
	}
	if c, ok := parseColor(cfg.LinkLabelBG); ok {
		base.linkLabel = base.linkLabel.Background(c)
	}
	base.fieldLabel = base.linkLabel
	return base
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
