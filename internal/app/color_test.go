package app

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// 既定のリンク番号は青背景・白文字・太字にする。
func TestDefaultLinkLabelColor(t *testing.T) {
	want := tcell.StyleDefault.Background(tcell.PaletteColor(26)).Foreground(tcell.PaletteColor(231)).Bold(true)
	if styleLinkLabel != want {
		t.Errorf("styleLinkLabel = %v, want %v", styleLinkLabel, want)
	}
	if styleFieldLabel != want {
		t.Errorf("styleFieldLabel = %v, want %v", styleFieldLabel, want)
	}
}

// 背景色を付けるスタイルは、端末の配色で変わる基本の16色を使わず、文字を読める明るさの差を保つ（Issue #90）。
func TestBarColorsDoNotDependOnTheme(t *testing.T) {
	luminance := func(c tcell.Color) float64 {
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
	for name, style := range map[string]tcell.Style{
		"styleTopBar":      styleTopBar,
		"styleBar":         styleBar,
		"styleBarDisabled": styleBarDisabled,
		"styleBarError":    styleBarError,
		"styleLinkLabel":   styleLinkLabel,
		"styleFieldLabel":  styleFieldLabel,
	} {
		fg, bg, _ := style.Decompose()
		for _, c := range []tcell.Color{fg, bg} {
			if c < tcell.PaletteColor(16) || c > tcell.PaletteColor(255) {
				t.Errorf("%s の色 %v は、端末の配色で変わる", name, c)
			}
		}
		l1, l2 := luminance(fg), luminance(bg)
		if ratio := (max(l1, l2) + 0.05) / (min(l1, l2) + 0.05); ratio < 4.5 {
			t.Errorf("%s のコントラスト比 = %.2f, 4.5 以上にする", name, ratio)
		}
	}
}

func TestParseColor(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want tcell.Color
		ok   bool
	}{
		{"blue", tcell.ColorBlue, true},
		{"White", tcell.ColorWhite, true},
		{" cyan ", tcell.ColorAqua, true},
		{"magenta", tcell.ColorFuchsia, true},
		{"default", tcell.ColorDefault, true},
		{"#005f87", tcell.NewHexColor(0x005f87), true},
		{"#FF00AA", tcell.NewHexColor(0xff00aa), true},
		{"#0f8", tcell.NewHexColor(0x00ff88), true},
		{"0", tcell.PaletteColor(0), true},
		{"30", tcell.PaletteColor(30), true},
		{"255", tcell.PaletteColor(255), true},
		{"", tcell.ColorDefault, false},
		{"   ", tcell.ColorDefault, false},
		{"notacolor", tcell.ColorDefault, false},
		{"-1", tcell.ColorDefault, false},
		{"256", tcell.ColorDefault, false},
		{"+10", tcell.ColorDefault, false},
		{"#12", tcell.ColorDefault, false},
		{"#12345", tcell.ColorDefault, false},
		{"#1234567", tcell.ColorDefault, false},
		{"#zzzzzz", tcell.ColorDefault, false},
		{"#+12345", tcell.ColorDefault, false},
	} {
		got, ok := parseColor(tc.in)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("parseColor(%q) = (%v, %v), want (%v, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

// 設定ファイルの [color] でリンク文字・リンク番号・フォーム欄番号の色を変更できる。
func TestLoadColorsAndDraw(t *testing.T) {
	a, s := newTestApp(t, 40, 8)
	cfg := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, cfg, "[color]\nlink = \"#00ffff\"\nlink_label_fg = \"black\"\nlink_label_bg = \"226\"\n")
	a.bookmarks.path = cfg
	a.loadColors()

	a.res = htmlResult("https://h.test/", `<p><a href="/a">go</a></p><form><input name=q></form>`)
	a.rerender()
	a.draw()

	wantLabel := tcell.StyleDefault.Foreground(tcell.ColorBlack).Background(tcell.PaletteColor(226)).Bold(true)
	wantLink := tcell.StyleDefault.Foreground(tcell.NewHexColor(0x00ffff)).Underline(true)

	// 1行目: "01go"
	if _, _, style, _ := s.GetContent(0, 1); style != wantLabel {
		t.Errorf("リンク番号のスタイル = %v, want %v", style, wantLabel)
	}
	if _, _, style, _ := s.GetContent(2, 1); style != wantLink {
		t.Errorf("リンク文字のスタイル = %v, want %v", style, wantLink)
	}
	// フォーム欄の番号もリンク番号と同じ色になる
	foundField := false
	for y := 1; y < 7; y++ {
		if r, _, style, _ := s.GetContent(0, y); r == 'F' {
			foundField = true
			if style != wantLabel {
				t.Errorf("欄番号のスタイル = %v, want %v", style, wantLabel)
			}
		}
	}
	if !foundField {
		t.Fatalf("フォーム欄が描かれていない")
	}

	// 不正な値や型違いが混ざっても、有効な項目だけ反映し、残りは既定色を使う
	writeFile(t, cfg, "[color]\nlink = \"notacolor\"\nlink_label_fg = \"yellow\"\nlink_label_bg = 123\n")
	a.loadColors()
	if a.theme.link != styleLink {
		t.Errorf("不正な link 色で既定が変わった: %v", a.theme.link)
	}
	wantPartial := styleLinkLabel.Foreground(tcell.ColorYellow)
	if a.theme.linkLabel != wantPartial {
		t.Errorf("部分的な適用 = %v, want %v", a.theme.linkLabel, wantPartial)
	}

	// 構文エラーでは既存のスタイルを壊さない
	prev := a.theme
	writeFile(t, cfg, "[color\n")
	a.loadColors()
	if a.theme != prev {
		t.Errorf("構文エラーでスタイルが変わった: %v", a.theme)
	}
}
