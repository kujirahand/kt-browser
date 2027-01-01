package core

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/kt-browser/internal/testenv"
)

func findPage(t *testing.T, src string, width int) *Page {
	t.Helper()
	p, err := RenderPage(strings.NewReader(src), nil, RenderOptions{Width: width})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// matchText は、見つかった範囲に表示されている文字を、行の境目を "|" にして返す。
func matchText(lines []Line, m Match) string {
	var b strings.Builder
	for i := m.Line; i <= m.EndLine; i++ {
		if i > m.Line {
			b.WriteByte('|')
		}
		col := 0
		for _, r := range lines[i].Text {
			if (i > m.Line || col >= m.Col) && (i < m.EndLine || col < m.EndCol) && (i == m.Line || col >= lines[i].Indent) {
				b.WriteRune(r)
			}
			col += RuneWidth(r)
		}
	}
	return b.String()
}

func TestFind(t *testing.T) {
	for _, c := range []struct {
		name, src string
		width     int
		query     string
		want      []string
	}{
		{"大文字と小文字", "<p>Go go GO</p>", 80, "gO", []string{"Go", "go", "GO"}},
		{"重ならない", "<p>aaaaa</p>", 80, "aa", []string{"aa", "aa"}},
		{"KMP の戻り", "<p>ababac abac</p>", 80, "abac", []string{"abac", "abac"}},
		{"全角の途中の折り返し", "<p>あいうえお</p>", 4, "いうえ", []string{"い|うえ"}},
		{"3行にまたがる", "<p>あいうえお</p>", 2, "いうえ", []string{"い|う|え"}},
		{"空白での折り返し", "<p>hello big world</p>", 6, "hello big w", []string{"hello|big|w"}},
		{"空白なしでは見つからない", "<p>hello world</p>", 6, "helloworld", nil},
		{"長い語の分割", "<p>abcdefgh</p>", 4, "defg", []string{"d|efg"}},
		{"別の段落にはつなげない", "<p>あい</p><p>うえ</p>", 80, "いう", nil},
		{"<br> にはつなげない", "あい<br>うえ", 80, "いう", nil},
		{"リンク番号を飛ばす", `<p>read the <a href="https://h.test/x">docs</a> now</p>`, 80, "the docs now", []string{"the 01docs now"}},
		{"番号は探さない", `<p><a href="https://h.test/x">docs</a></p>`, 80, "01", nil},
		{"番号と同じ数字の本文", `<p><a href="https://h.test/x">01</a></p>`, 80, "01", []string{"01"}},
		{"箇条書きの字下げ", "<ul><li>あいうえお</ul>", 6, "いうえ", []string{"い|うえ"}},
		{"番号の直前の結合文字", "<p>か\u3099<a href='https://h.test/x'>き</a></p>", 80, "かき", nil},
		{"見つからない", "<p>abc</p>", 80, "abd", nil},
		{"空の語句", "<p>abc</p>", 80, "", nil},
	} {
		page := findPage(t, c.src, c.width)
		matches, more := Find(page.Lines, c.query)
		var got []string
		for _, m := range matches {
			got = append(got, matchText(page.Lines, m))
		}
		if !reflect.DeepEqual(got, c.want) || more {
			t.Errorf("%s: %q, want %q (more = %v)\n%v", c.name, got, c.want, more, page.Lines)
		}
	}
}

// 桁は表示幅で数え、結合文字は幅を持たない
func TestFindColumns(t *testing.T) {
	page := findPage(t, "<p>全角か\u3099abc</p>", 80)
	got, _ := Find(page.Lines, "abc")
	if want := []Match{{Line: 0, Col: 6, EndLine: 0, EndCol: 9}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// 折り返す幅によって、見つかる件数と文字が変わらないこと
func TestFindSameAtAnyWidth(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	words := []string{"a", "ab", "aba", "あ", "あい", "いあb", "abababab", "\u3099", `<a href="https://h.test/x">ab</a>`, "<li>", "<b>い</b>"}
	for n := range 300 {
		var b strings.Builder
		b.WriteString("<ul><li>")
		for range 20 {
			b.WriteString(words[rng.Intn(len(words))])
			if rng.Intn(3) == 0 {
				b.WriteByte(' ')
			}
		}
		src := b.String()
		for _, q := range []string{"ab", "a", "いあ", "b a", "あ あ", "aba"} {
			wide := findPage(t, src, 0)
			base, _ := Find(wide.Lines, q)
			for _, width := range []int{12, 17, 40} {
				p := findPage(t, src, width)
				got, _ := Find(p.Lines, q)
				if len(got) != len(base) {
					t.Fatalf("%d: %q で %q: 幅 %d は %d 件、折り返しなしは %d 件", n, src, q, width, len(got), len(base))
				}
				for i := range got { // 結合文字は幅がなく、桁だけでは範囲の内か外か決まらないので除く
					g := strings.NewReplacer("|", "", " ", "", "\u3099", "").Replace(matchText(p.Lines, got[i]))
					w := strings.NewReplacer(" ", "", "\u3099", "").Replace(matchText(wide.Lines, base[i]))
					if g != w {
						t.Fatalf("%d: %q で %q: 幅 %d の %q が %q と違う", n, src, q, width, g, w)
					}
				}
			}
		}
	}
}

func TestFindLimit(t *testing.T) {
	for _, extra := range []int{0, 1} {
		matches, more := Find([]Line{{Text: strings.Repeat("a", MaxMatches+extra)}}, "a")
		if len(matches) != MaxMatches || more != (extra > 0) {
			t.Errorf("+%d: %d 件, more = %v", extra, len(matches), more)
		}
	}
}

// 一致しかけては外れる語句でも、本文と語句の長さの積の時間はかからない
func TestFindLinearTime(t *testing.T) {
	testenv.SkipTimingUnderRace(t)
	line := Line{Text: strings.Repeat("a", 60)}
	lines := make([]Line, 30000)
	for i := range lines {
		lines[i] = line
		lines[i].Wrapped = i > 0
	}
	start := time.Now()
	if got, _ := Find(lines, strings.Repeat("a", 4000)+"b"); len(got) != 0 {
		t.Fatal(fmt.Sprint(len(got)))
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("%v かかった", d)
	}
}
