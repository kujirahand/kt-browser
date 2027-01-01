package core

import "strings"

// Heading はページに表示した見出し。
type Heading struct {
	Line  int // 先頭の行（Lines の添字）
	Level int // <h1> なら 1
	Text  string
}

// Headings は表示した見出しを文書順に返す。描画した行から作るので、id のないものも含み、「本文のみ」で省いたものは含まない。
func (p *Page) Headings() []Heading {
	var list []Heading
	for i := 0; i < len(p.Lines); i++ {
		if !p.Lines[i].HeadingStart {
			continue
		}
		start, level := i, p.Lines[i].Heading
		for i+1 < len(p.Lines) && p.Lines[i+1].Heading == level && !p.Lines[i+1].HeadingStart { // 折り返しや <br> の続き
			i++
		}
		text := SelectedText(p.Lines, TextPos{Line: start}, TextPos{Line: i, Col: LineEnd})
		text = strings.TrimPrefix(text, strings.Repeat("#", level)+" ") // KTB が行頭に付けた記号
		list = append(list, Heading{Line: start, Level: level, Text: strings.Join(strings.Fields(text), " ")})
	}
	return list
}
