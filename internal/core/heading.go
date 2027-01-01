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
	for i := 0; i < len(p.Lines); {
		first := p.Lines[i]
		if !first.HeadingStart {
			i++
			continue
		}
		h := Heading{Line: i, Level: first.Heading}
		var words []string
		col := first.HeadingMark // KTB が行頭に付けた記号は、題名に含めない
		// 次の見出しまでの間にある同じ見出しの行を集める。<br><br> や <hr> で間が空いていることもある
		for i == h.Line || i < len(p.Lines) && !p.Lines[i].HeadingStart {
			if p.Lines[i].Heading != h.Level {
				i++
				continue
			}
			from := i
			for i++; i < len(p.Lines) && p.Lines[i].Heading == h.Level && !p.Lines[i].HeadingStart; i++ {
			}
			text := SelectedText(p.Lines, TextPos{Line: from, Col: col}, TextPos{Line: i - 1, Col: LineEnd})
			words, col = append(words, strings.Fields(text)...), 0
		}
		h.Text = strings.Join(words, " ")
		list = append(list, h)
	}
	return list
}
