package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
)

// どのプリセットでも文字が読め、本文・リンク・選択範囲・検索結果を見分けられる。
func TestPresetsAreReadable(t *testing.T) {
	for _, p := range presets {
		th := p.theme
		styles := map[string]tcell.Style{
			"linkLabel": th.linkLabel, "fieldLabel": th.fieldLabel, "topBar": th.topBar, "bar": th.bar, "barDisabled": th.barDisabled,
			"barError": th.barError, "match": th.match, "currentMatch": th.currentMatch, "selection": th.selection,
		}
		if p.name != "default" { // 既定の配色では、本文の色は端末が決める
			styles["text"], styles["link"], styles["candidate"], styles["field"], styles["prompt"] = th.text, th.link, th.candidate, th.field, th.prompt
			for i, s := range th.heading {
				styles["heading"+string(rune('1'+i))] = s
				styles["headingLink"+string(rune('1'+i))] = s.Foreground(th.headingLink[i])
			}
		}
		for name, s := range styles {
			fg, bg, _ := s.Decompose()
			if fg < tcell.PaletteColor(16) || bg < tcell.PaletteColor(16) {
				t.Errorf("%s の %s は、端末の配色で色が変わる", p.name, name)
			}
			if c := contrast(fg, bg); c < 4.5 {
				t.Errorf("%s の %s のコントラスト比 = %.2f, 4.5 以上にする", p.name, name, c)
			}
		}
		textFG, _, _ := th.text.Decompose()
		if linkFG, _, _ := th.link.Decompose(); linkFG == textFG {
			t.Errorf("%s のリンクが本文と同じ色", p.name)
		}
		seen := map[tcell.Color]string{}
		for name, s := range map[string]tcell.Style{"text": th.text, "linkLabel": th.linkLabel, "match": th.match, "currentMatch": th.currentMatch, "selection": th.selection} {
			_, bg, _ := s.Decompose()
			if other, ok := seen[bg]; ok {
				t.Errorf("%s の %s と %s の背景が同じ", p.name, name, other)
			}
			seen[bg] = name
		}
	}
}

func TestThemeCommand(t *testing.T) {
	a, s := newTestApp(t, 80, 10)
	a.res = htmlResult("https://h.test/", `<p>text <a href="/a">link</a>`)
	a.rerender()
	for _, p := range append(presets[1:], presets[0]) { // 名前を省くと、次の配色になる
		command(a, "theme")
		a.draw()
		if a.themeName != p.name || a.status != "テーマ: "+p.name {
			t.Fatalf("テーマ = %q, status = %q, want %q", a.themeName, a.status, p.name)
		}
		_, want, _ := p.theme.text.Decompose()
		for _, at := range [][2]int{{0, 1}, {60, 1}, {60, 5}} { // 文字のない場所も塗る
			if _, _, style, _ := s.GetContent(at[0], at[1]); style != p.theme.text {
				_, bg, _ := style.Decompose()
				t.Errorf("%s: %v の背景 = %v, want %v", p.name, at, bg, want)
			}
		}
		if _, _, style, _ := s.GetContent(7, 1); style != p.theme.link {
			t.Errorf("%s: リンクのスタイル = %v", p.name, style)
		}
	}
	command(a, "theme SEPIA")
	command(a, "theme none")
	if a.themeName != "sepia" || !a.statusErr || !strings.Contains(a.status, "default, light, dark, soft, sepia") {
		t.Errorf("テーマ = %q, status = %q", a.themeName, a.status)
	}
}

func TestThemeConfig(t *testing.T) {
	a, _ := newTestApp(t, 40, 8)
	a.bookmarks.path = filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, a.bookmarks.path, "[color]\ntheme = \"Dark\"\nlink = \"#ffcc00\"\nselection_bg = \"120\"\nheading_bg = \"bad\"\n")
	a.loadColors()
	link, label := presets[2].theme.link.Foreground(tcell.NewHexColor(0xffcc00)), presets[2].theme.linkLabel
	if a.themeName != "dark" || a.theme.link != link || a.theme.linkLabel != label || a.theme.heading != presets[2].theme.heading {
		t.Errorf("テーマ = %q, リンク = %v", a.themeName, a.theme.link)
	}
	command(a, "theme light") // 個別の色は、切り替えても残る
	if _, bg, _ := a.theme.selection.Decompose(); bg != tcell.PaletteColor(120) || a.theme.text != presets[1].theme.text {
		t.Errorf("選択範囲の背景 = %v", bg)
	}
	writeFile(t, a.bookmarks.path, "[color]\ntheme = \"none\"\n")
	a.loadColors()
	if a.themeName != "default" || a.theme != defaultTheme() {
		t.Errorf("テーマ = %q", a.themeName)
	}
}

// 背景だけを変えても、その上の文字を読めるようにする。
func TestThemeOverridesStayReadable(t *testing.T) {
	for _, bg := range []string{"#000000", "#202020", "#ffffff", "default"} {
		th := applyColors(defaultTheme(), core.ColorConfig{BottomBarBG: bg, BottomBarFG: "#888888", HeadingBG: bg, HeadingFG: "#888888"})
		if th.barError == th.bar || th.barDisabled == th.bar {
			t.Errorf("%s: エラーなどを見分けられない", bg)
		}
		if bg == "default" {
			continue
		}
		for name, s := range map[string]tcell.Style{"barError": th.barError, "barDisabled": th.barDisabled, "headingLink": th.heading[0].Foreground(th.headingLink[0])} {
			fg, back, _ := s.Decompose()
			if c := contrast(fg, back); c < 4.5 {
				t.Errorf("%s: %s のコントラスト比 = %.2f", bg, name, c)
			}
		}
	}
}

// 設定のすべての項目が、対応する場所の色を変える。
func TestEveryColorSettingWorks(t *testing.T) {
	for _, name := range []string{"text_fg", "text_bg", "link", "link_label_fg", "link_label_bg", "heading_fg", "heading_bg", "top_bar_fg", "top_bar_bg",
		"bottom_bar_fg", "bottom_bar_bg", "selection_fg", "selection_bg", "match_fg", "match_bg", "current_match_fg", "current_match_bg"} {
		cfg, err := core.ParseColors("[color]\n" + name + " = \"#123456\"\n")
		if err != nil || applyColors(defaultTheme(), cfg) == defaultTheme() {
			t.Errorf("%s が反映されない: %v", name, err)
		}
	}
}

func TestThemeList(t *testing.T) {
	a, s, tr := newStartApp(t, 80, 24)
	inUse := func() string {
		t.Helper()
		var names []string
		for _, line := range strings.Split(bodyText(a), "\n") {
			if strings.Contains(line, "（使用中）") {
				names = append(names, strings.Fields(strings.Trim(line, "| "))[0])
			}
		}
		return strings.Join(names, " ")
	}
	command(a, "theme-list")
	a.draw()
	if a.res.FinalURL != themesURL || a.statusErr || !strings.HasPrefix(rowText(s, 0, 80), "kt-browser | 配色の一覧") {
		t.Fatalf("url = %q, status = %q", a.res.FinalURL, a.status)
	}
	for _, p := range presets {
		if help := themeHelp(p.name); help == "" || !strings.Contains(bodyText(a), p.name) || !strings.Contains(bodyText(a), help) {
			t.Errorf("一覧に %s がない:\n%s", p.name, bodyText(a))
		}
	}
	if got := inUse(); got != "default" {
		t.Errorf("使用中 = %q", got)
	}
	command(a, "theme sepia") // 一覧を見ながら切り替えたとき
	if got := inUse(); got != "sepia" {
		t.Errorf("使用中 = %q", got)
	}
	command(a, "help") // 別のページで切り替えて戻ったとき
	command(a, "theme dark")
	a.back()
	if got := inUse(); a.res.FinalURL != themesURL || got != "dark" {
		t.Errorf("url = %q, 使用中 = %q", a.res.FinalURL, got)
	}
	if len(tr.sent) != 0 {
		t.Errorf("通信した: %v", tr.sent)
	}
}

// :theme で選んだ配色は設定ファイルに残り、起動し直しても使う（Issue #122）。
func TestThemeIsSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.toml")
	start := func() *App {
		a, _ := newTestApp(t, 80, 8)
		a.bookmarks.path = path
		a.loadColors()
		return a
	}
	command(start(), "theme sepia") // ファイルもフォルダーもまだない
	a := start()
	if a.themeName != "sepia" {
		t.Errorf("起動し直した後のテーマ = %q", a.themeName)
	}
	command(a, "theme none") // 間違えた名前は保存しない
	if a = start(); a.themeName != "sepia" {
		t.Errorf("誤った名前の後のテーマ = %q", a.themeName)
	}
	command(a, "theme")
	if got := start().themeName; got != "default" {
		t.Errorf("次のテーマ = %q", got)
	}

	// 読み取れない設定ファイルは書き換えず、切り替えだけをする
	const broken = "[color\n"
	writeFile(t, path, broken)
	command(a, "theme dark")
	if src, _ := os.ReadFile(path); string(src) != broken || a.themeName != "dark" || !a.statusErr {
		t.Errorf("ファイル = %q, テーマ = %q, status = %q", src, a.themeName, a.status)
	}
}
