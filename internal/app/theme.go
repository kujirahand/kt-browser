package app

import (
	"math"
	"slices"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
)

// appTheme は画面の部品ごとのスタイル。
type appTheme struct {
	text, prompt, field   tcell.Style // 本文、入力欄の案内、フォームの欄
	link, candidate       tcell.Style // リンクの文字、コマンドの候補
	linkLabel, fieldLabel tcell.Style
	heading               [3]tcell.Style // <h1>、<h2>、<h3> 以降
	headingLink           [3]tcell.Color // 見出しの帯の上での、リンクの文字の色
	topBar                tcell.Style
	bar                   tcell.Style
	barDisabled, barError tcell.Style // 使えないボタン、エラーの文字
	match, currentMatch   tcell.Style
	selection             tcell.Style
}

// preset は名前を付けた配色。
type preset struct {
	name  string
	theme appTheme
}

// presets は :theme で切り替える順に並べる。最初のものが既定。変えたら README の表も直す。
// 文字と背景の明るさの差や、リンク・選択範囲・検索結果の見分けやすさは theme_test.go で確かめる。
var presets = []preset{
	{"default", defaultTheme()},
	{"light", newTheme(themeColors{
		fg: palette(235), bg: palette(231), link: palette(25), candidate: palette(23),
		label: pair{palette(231), palette(26)}, topBar: pair{palette(231), palette(17)},
		bar: pair{palette(16), palette(252)}, disabled: palette(240), err: palette(88),
		headingFG: palette(231), headings: [3]tcell.Color{palette(125), palette(23), palette(240)},
		match: pair{palette(16), palette(222)}, current: pair{palette(16), palette(208)}, selection: pair{palette(16), palette(153)},
	})},
	{"dark", newTheme(themeColors{
		fg: palette(252), bg: palette(234), link: palette(117), candidate: palette(80),
		label: pair{palette(231), palette(26)}, topBar: pair{palette(231), palette(24)},
		bar: pair{palette(253), palette(238)}, disabled: palette(249), err: palette(217),
		headingFG: palette(231), headings: [3]tcell.Color{palette(125), palette(23), palette(240)},
		match: pair{palette(16), palette(222)}, current: pair{palette(16), palette(208)}, selection: pair{palette(16), palette(153)},
	})},
	{"soft", newTheme(themeColors{ // 明暗の差を抑える
		fg: palette(248), bg: palette(236), link: palette(110), candidate: palette(109),
		label: pair{palette(255), palette(61)}, topBar: pair{palette(255), palette(60)},
		bar: pair{palette(252), palette(238)}, disabled: palette(249), err: palette(217),
		headingFG: palette(255), headings: [3]tcell.Color{palette(95), palette(24), palette(240)},
		match: pair{palette(16), palette(187)}, current: pair{palette(16), palette(173)}, selection: pair{palette(16), palette(152)},
	})},
	{"sepia", newTheme(themeColors{ // 256色には紙に近い色がない。表示できない端末では、tcell が近い色に置き換える
		fg: rgb(0x4f3b2b), bg: rgb(0xf4ecd8), link: rgb(0x1d5c8f), candidate: rgb(0x2f5f5f),
		label: pair{rgb(0xfff7e6), rgb(0x1d5c8f)}, topBar: pair{rgb(0xfff7e6), rgb(0x6b4f3a)},
		bar: pair{rgb(0x3b2a1e), rgb(0xd9c9a8)}, disabled: rgb(0x5f4f3f), err: rgb(0x8b1a1a),
		headingFG: rgb(0xfff7e6), headings: [3]tcell.Color{rgb(0x8a3b2e), rgb(0x3f5f4f), rgb(0x6b5f52)},
		match: pair{rgb(0x2b1d0e), rgb(0xf2c14e)}, current: pair{rgb(0x2b1d0e), rgb(0xd9803a)}, selection: pair{rgb(0x2b1d0e), rgb(0xb7d3e0)},
	})},
}

func palette(n int) tcell.Color { return tcell.PaletteColor(n) }
func rgb(v int32) tcell.Color   { return tcell.NewHexColor(v) }

// pair は文字と背景の色の組。
type pair struct{ fg, bg tcell.Color }

func (p pair) style() tcell.Style { return tcell.StyleDefault.Foreground(p.fg).Background(p.bg) }

type themeColors struct {
	fg, bg, link, candidate tcell.Color
	label, topBar, bar      pair
	disabled, err           tcell.Color // 下部バーの背景の上での文字の色
	headingFG               tcell.Color
	headings                [3]tcell.Color // 見出しの背景
	match, current          pair
	selection               pair
}

func newTheme(c themeColors) appTheme {
	text := pair{c.fg, c.bg}.style()
	t := appTheme{
		text: text, prompt: text.Bold(true), field: text.Underline(true),
		link: text.Foreground(c.link).Underline(true), candidate: text.Foreground(c.candidate),
		linkLabel: c.label.style().Bold(true), fieldLabel: c.label.style().Bold(true),
		topBar: c.topBar.style(), bar: c.bar.style(),
		barDisabled: c.bar.style().Foreground(c.disabled), barError: c.bar.style().Foreground(c.err).Bold(true),
		match: c.match.style(), currentMatch: c.current.style().Bold(true), selection: c.selection.style(),
	}
	for i, bg := range c.headings {
		t.heading[i] = pair{c.headingFG, bg}.style().Bold(true)
		t.headingLink[i] = headingLinkColor(t.heading[i])
	}
	return t
}

// defaultTheme は、本文の文字と背景を端末の色のままにする配色。
func defaultTheme() appTheme {
	t := appTheme{
		text: styleText, prompt: stylePrompt, field: styleField, link: styleLink, candidate: styleCandidate,
		linkLabel: styleLinkLabel, fieldLabel: styleFieldLabel,
		topBar: styleTopBar, bar: styleBar, barDisabled: styleBarDisabled, barError: styleBarError,
		match: styleMatch, currentMatch: styleCurrentMatch, selection: styleSelection,
	}
	for i := range t.heading {
		t.heading[i] = headingStyle(i + 1)
		t.headingLink[i] = palette(159) // 青は帯の上で読みにくいので水色にする
	}
	return t
}

// headingIndex は、level の見出しの heading などの添字を返す。
func headingIndex(level int) int { return min(max(level, 1), 3) - 1 }

// headingLinkColor は、見出しの帯の上で読めるリンクの文字の色を返す。
func headingLinkColor(heading tcell.Style) tcell.Color {
	fg, bg, _ := heading.Decompose()
	if c, ok := readable(bg, palette(159), palette(18)); ok {
		return c
	}
	return fg
}

// readable は、背景 bg の上で最も読みやすい色を candidates から選ぶ。端末の既定色のように、実際の色が
// 分からなければ false を返す。
func readable(bg tcell.Color, candidates ...tcell.Color) (tcell.Color, bool) {
	if r, _, _ := bg.RGB(); r < 0 {
		return tcell.ColorDefault, false
	}
	return slices.MaxFunc(candidates, func(a, b tcell.Color) int {
		if contrast(a, bg) < contrast(b, bg) {
			return -1
		}
		return 1
	}), true
}

// contrast は2つの色のコントラスト比（WCAG の定義。1〜21）を返す。
func contrast(a, b tcell.Color) float64 {
	l1, l2 := luminance(a), luminance(b)
	return (max(l1, l2) + 0.05) / (min(l1, l2) + 0.05)
}

func luminance(c tcell.Color) float64 {
	linear := func(v int32) float64 {
		f := float64(v) / 255
		if f <= 0.04045 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	r, g, b := c.RGB()
	return 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
}

// applyColors は base に cfg の色を重ねたスタイルを返す。未指定や不正な値は base のままにする。
func applyColors(base appTheme, cfg core.ColorConfig) appTheme {
	setFG := func(value string, styles ...*tcell.Style) bool {
		c, ok := parseColor(value)
		for _, s := range styles {
			if ok {
				*s = s.Foreground(c)
			}
		}
		return ok
	}
	setBG := func(value string, styles ...*tcell.Style) bool {
		c, ok := parseColor(value)
		for _, s := range styles {
			if ok {
				*s = s.Background(c)
			}
		}
		return ok
	}
	t := &base
	setFG(cfg.TextFG, &t.text, &t.prompt, &t.field)
	setBG(cfg.TextBG, &t.text, &t.prompt, &t.field, &t.link, &t.candidate)
	setFG(cfg.Link, &t.link)
	setFG(cfg.LinkLabelFG, &t.linkLabel, &t.fieldLabel)
	setBG(cfg.LinkLabelBG, &t.linkLabel, &t.fieldLabel)
	setFG(cfg.TopBarFG, &t.topBar)
	setBG(cfg.TopBarBG, &t.topBar)
	setFG(cfg.SelectionFG, &t.selection)
	setBG(cfg.SelectionBG, &t.selection)
	setFG(cfg.MatchFG, &t.match)
	setBG(cfg.MatchBG, &t.match)
	setFG(cfg.CurrentMatchFG, &t.currentMatch)
	setBG(cfg.CurrentMatchBG, &t.currentMatch)
	fg := setFG(cfg.HeadingFG, &t.heading[0], &t.heading[1], &t.heading[2])
	bg := setBG(cfg.HeadingBG, &t.heading[0], &t.heading[1], &t.heading[2])
	if fg || bg {
		for i, s := range t.heading {
			t.headingLink[i] = headingLinkColor(s)
		}
	}
	setFG(cfg.BottomBarFG, &t.bar)
	if setBG(cfg.BottomBarBG, &t.bar) { // エラーなどの文字が、新しい背景に埋もれないようにする
		_, bg, _ := t.bar.Decompose()
		if c, ok := readable(bg, palette(88), palette(217)); ok {
			t.barError = t.bar.Foreground(c).Bold(true)
		} else {
			t.barError = t.bar.Bold(true).Reverse(true)
		}
		if c, ok := readable(bg, palette(240), palette(249)); ok {
			t.barDisabled = t.bar.Foreground(c)
		} else {
			t.barDisabled = t.bar.Dim(true)
		}
	}
	return base
}
