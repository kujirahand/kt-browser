package app

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
)

type imageProtocol int

const (
	protocolNone imageProtocol = iota
	protocolKitty
	protocolSixel
)

const (
	maxImageCols = 200
	maxImageRows = 20

	// firstImageID は kitty 方式の画像番号の先頭。番号は文字色のパレット番号で端末に伝える。
	// 0〜15 は端末によって別の指定（SGR 30〜37 など）で送られるので使わない。
	firstImageID = 16
)

// placeholder は kitty 方式で画像の表示位置を示す文字。
const placeholder = '\U0010EEEE'

// rowDiacritics は placeholder に付けて画像内の行を示す結合文字（kitty の rowcolumn-diacritics.txt の全体）。
// 拡大表示では、この数が行数の上限になる。
var rowDiacritics = [...]rune{
	0x0305, 0x030D, 0x030E, 0x0310, 0x0312, 0x033D, 0x033E, 0x033F, 0x0346, 0x034A,
	0x034B, 0x034C, 0x0350, 0x0351, 0x0352, 0x0357, 0x035B, 0x0363, 0x0364, 0x0365,
	0x0366, 0x0367, 0x0368, 0x0369, 0x036A, 0x036B, 0x036C, 0x036D, 0x036E, 0x036F,
	0x0483, 0x0484, 0x0485, 0x0486, 0x0487, 0x0592, 0x0593, 0x0594, 0x0595, 0x0597,
	0x0598, 0x0599, 0x059C, 0x059D, 0x059E, 0x059F, 0x05A0, 0x05A1, 0x05A8, 0x05A9,
	0x05AB, 0x05AC, 0x05AF, 0x05C4, 0x0610, 0x0611, 0x0612, 0x0613, 0x0614, 0x0615,
	0x0616, 0x0617, 0x0657, 0x0658, 0x0659, 0x065A, 0x065B, 0x065D, 0x065E, 0x06D6,
	0x06D7, 0x06D8, 0x06D9, 0x06DA, 0x06DB, 0x06DC, 0x06DF, 0x06E0, 0x06E1, 0x06E2,
	0x06E4, 0x06E7, 0x06E8, 0x06EB, 0x06EC, 0x0730, 0x0732, 0x0733, 0x0735, 0x0736,
	0x073A, 0x073D, 0x073F, 0x0740, 0x0741, 0x0743, 0x0745, 0x0747, 0x0749, 0x074A,
	0x07EB, 0x07EC, 0x07ED, 0x07EE, 0x07EF, 0x07F0, 0x07F1, 0x07F3, 0x0816, 0x0817,
	0x0818, 0x0819, 0x081B, 0x081C, 0x081D, 0x081E, 0x081F, 0x0820, 0x0821, 0x0822,
	0x0823, 0x0825, 0x0826, 0x0827, 0x0829, 0x082A, 0x082B, 0x082C, 0x082D, 0x0951,
	0x0953, 0x0954, 0x0F82, 0x0F83, 0x0F86, 0x0F87, 0x135D, 0x135E, 0x135F, 0x17DD,
	0x193A, 0x1A17, 0x1A75, 0x1A76, 0x1A77, 0x1A78, 0x1A79, 0x1A7A, 0x1A7B, 0x1A7C,
	0x1B6B, 0x1B6D, 0x1B6E, 0x1B6F, 0x1B70, 0x1B71, 0x1B72, 0x1B73, 0x1CD0, 0x1CD1,
	0x1CD2, 0x1CDA, 0x1CDB, 0x1CE0, 0x1DC0, 0x1DC1, 0x1DC3, 0x1DC4, 0x1DC5, 0x1DC6,
	0x1DC7, 0x1DC8, 0x1DC9, 0x1DCB, 0x1DCC, 0x1DD1, 0x1DD2, 0x1DD3, 0x1DD4, 0x1DD5,
	0x1DD6, 0x1DD7, 0x1DD8, 0x1DD9, 0x1DDA, 0x1DDB, 0x1DDC, 0x1DDD, 0x1DDE, 0x1DDF,
	0x1DE0, 0x1DE1, 0x1DE2, 0x1DE3, 0x1DE4, 0x1DE5, 0x1DE6, 0x1DFE, 0x20D0, 0x20D1,
	0x20D4, 0x20D5, 0x20D6, 0x20D7, 0x20DB, 0x20DC, 0x20E1, 0x20E7, 0x20E9, 0x20F0,
	0x2CEF, 0x2CF0, 0x2CF1, 0x2DE0, 0x2DE1, 0x2DE2, 0x2DE3, 0x2DE4, 0x2DE5, 0x2DE6,
	0x2DE7, 0x2DE8, 0x2DE9, 0x2DEA, 0x2DEB, 0x2DEC, 0x2DED, 0x2DEE, 0x2DEF, 0x2DF0,
	0x2DF1, 0x2DF2, 0x2DF3, 0x2DF4, 0x2DF5, 0x2DF6, 0x2DF7, 0x2DF8, 0x2DF9, 0x2DFA,
	0x2DFB, 0x2DFC, 0x2DFD, 0x2DFE, 0x2DFF, 0xA66F, 0xA67C, 0xA67D, 0xA6F0, 0xA6F1,
	0xA8E0, 0xA8E1, 0xA8E2, 0xA8E3, 0xA8E4, 0xA8E5, 0xA8E6, 0xA8E7, 0xA8E8, 0xA8E9,
	0xA8EA, 0xA8EB, 0xA8EC, 0xA8ED, 0xA8EE, 0xA8EF, 0xA8F0, 0xA8F1, 0xAAB0, 0xAAB2,
	0xAAB3, 0xAAB7, 0xAAB8, 0xAABE, 0xAABF, 0xAAC1, 0xFE20, 0xFE21, 0xFE22, 0xFE23,
	0xFE24, 0xFE25, 0xFE26, 0x10A0F, 0x10A38, 0x1D185, 0x1D186, 0x1D187, 0x1D188, 0x1D189,
	0x1D1AA, 0x1D1AB, 0x1D1AC, 0x1D1AD, 0x1D242, 0x1D243, 0x1D244,
}

// graphics は端末に画像を表示する方法。
type graphics struct {
	protocol     imageProtocol
	cellW, cellH int // 1文字のピクセル数
	out          io.Writer
}

// probeQuery は端末への問い合わせ。順に、kitty 方式の対応、端末の名前と版、1文字の大きさ、端末の属性（DA1）。
// DA1 にはほぼすべての端末が答えるので、その応答が来たら他の応答も出そろったとみなす。
// 最後に行を消すのは、APC を解釈しない端末に問い合わせの文字が残らないようにするため。
const probeQuery = "\x1b_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\\x1b[>q\x1b[16t\x1b[c\r\x1b[K"

var (
	reDA1      = regexp.MustCompile(`\x1b\[\?([0-9;]*)c`)
	reVersion  = regexp.MustCompile(`\x1bP>\|([^\x1b\x07]*)`)
	reCellSize = regexp.MustCompile(`\x1b\[6;([0-9]{1,4});([0-9]{1,4})t`)
)

// parseProbe は probeQuery への応答から、使える方式と1文字の大きさ（不明なら 0）を求める。
func parseProbe(reply []byte) graphics {
	var g graphics
	if m := reCellSize.FindSubmatch(reply); m != nil {
		g.cellH, _ = strconv.Atoi(string(m[1]))
		g.cellW, _ = strconv.Atoi(string(m[2]))
	}
	name := ""
	if m := reVersion.FindSubmatch(reply); m != nil {
		name = strings.ToLower(string(m[1]))
	}
	// kitty の画像プロトコルに応答しても、WezTerm のように placeholder を画像に置き換えない端末がある。
	// その場合は謎の文字が並ぶので、対応を確認できた端末だけで使う。
	if bytes.Contains(reply, []byte("\x1b_Gi=31;OK")) &&
		// Rex は Ghostty の部品（libghostty）で表示する。"rexterm" のような別の端末は含めない
		(strings.HasPrefix(name, "kitty") || strings.HasPrefix(name, "ghostty") || strings.HasPrefix(name, "rex ")) {
		g.protocol = protocolKitty
		return g
	}
	if m := reDA1.FindSubmatch(reply); m != nil {
		// 先頭は端末の種類なので、"4"（Sixel）は2番目以降から探す
		if attrs := strings.Split(string(m[1]), ";"); slices.Contains(attrs[1:], "4") {
			g.protocol = protocolSixel
		}
	}
	return g
}

// setup は画面 s に合わせて g を使える状態にする。使えなければ nil を返す。
func (g graphics) setup(s tcell.Screen) *graphics {
	tty, ok := s.Tty()
	if !ok || g.protocol == protocolNone {
		return nil
	}
	g.out = tty
	g.updateCellSize(s)
	if g.protocol == protocolKitty {
		// placeholder の幅は、RUNEWIDTH_EASTASIAN の設定によっては2桁と計算され、画像が欠ける。
		// 番号を文字色で伝えるので 256 色も必要
		if core.RuneWidth(placeholder) != 1 || s.Colors() < 256 {
			return nil
		}
		if g.cellW <= 0 || g.cellH <= 0 {
			g.cellW, g.cellH = 10, 20 // 縦横比を決めるだけなので、一般的な値で足りる
		}
	}
	if g.cellW <= 0 || g.cellH <= 0 {
		return nil // Sixel はピクセル単位で描くので、大きさが不明だと文字に重なる
	}
	return &g
}

// updateCellSize は1文字の大きさを画面のピクセル数から求め直す。分からなければ変えない。
func (g *graphics) updateCellSize(s tcell.Screen) {
	tty, ok := s.Tty()
	if !ok {
		return
	}
	if ws, err := tty.WindowSize(); err == nil && ws.Width > 0 && ws.Height > 0 {
		if w, h := ws.CellDimensions(); w > 0 && h > 0 {
			g.cellW, g.cellH = w, h
		}
	}
}

// fit は w×h ピクセルの画像を、縦横比を保って maxCols 桁と maxImageRows 行に収めたときの大きさを返す。
// 拡大はしない。
func (g *graphics) fit(w, h, maxCols int) (cols, rows int) {
	maxCols = max(min(maxCols, maxImageCols), 1)
	scale := g.scale(w, h, maxCols)
	cols = min(max(int(float64(w)*scale/float64(g.cellW)+0.999), 1), maxCols)
	rows = min(max(int(float64(h)*scale/float64(g.cellH)+0.999), 1), maxImageRows)
	return cols, rows
}

func (g *graphics) scale(w, h, maxCols int) float64 {
	return min(1, float64(maxCols*g.cellW)/float64(w), float64(maxImageRows*g.cellH)/float64(h))
}

// zoom は w×h ピクセルの画像を、縦横比を保って maxCols 桁 × maxRows 行いっぱいに広げたときの大きさを返す。
func (g *graphics) zoom(w, h, maxCols, maxRows int) (cols, rows int) {
	maxCols, maxRows = max(maxCols, 1), max(min(maxRows, len(rowDiacritics)), 1)
	scale := g.zoomScale(w, h, maxCols, maxRows)
	cols = min(max(int(float64(w)*scale/float64(g.cellW)+0.999), 1), maxCols)
	rows = min(max(int(float64(h)*scale/float64(g.cellH)+0.999), 1), maxRows)
	return cols, rows
}

func (g *graphics) zoomScale(w, h, cols, rows int) float64 {
	return min(float64(cols*g.cellW)/float64(w), float64(rows*g.cellH)/float64(h))
}

// write は b を端末へ送る。tcell の出力と混ざらないよう、1回の Write にまとめる。
func (g *graphics) write(b []byte) {
	if len(b) > 0 {
		_, _ = g.out.Write(b)
	}
}

// kittyTransmit は画像を送り、cols×rows の仮想的な配置を作る列を返す。
func kittyTransmit(id, cols, rows int, png []byte) []byte {
	const chunk = 4096 // 1回に送れる base64 の長さの上限
	data := base64.StdEncoding.EncodeToString(png)
	var b bytes.Buffer
	fmt.Fprintf(&b, "\x1b_Ga=T,U=1,q=2,f=100,i=%d,p=1,c=%d,r=%d,", id, cols, rows)
	for first := true; first || len(data) > 0; first = false {
		n := min(len(data), chunk)
		if !first {
			b.WriteString("\x1b_Gq=2,")
		}
		more := 0
		if n < len(data) {
			more = 1
		}
		fmt.Fprintf(&b, "m=%d;%s\x1b\\", more, data[:n])
		data = data[n:]
	}
	return b.Bytes()
}

// kittyDelete は id の画像を端末から消す列を返す。
func kittyDelete(id int) string {
	return fmt.Sprintf("\x1b_Ga=d,d=I,q=2,i=%d\x1b\\", id)
}

// quantize は img を最大256色に減らす。端末は256色までしか扱えないことが多い。
func quantize(img *image.RGBA) (pix []uint8, palette [][3]uint8) {
	// 各色を5ビットに丸めた32768個の箱に集計し、色の範囲が広い組から順に分ける（メディアンカット）
	type bin struct {
		key   int
		count int
		sum   [3]int
	}
	keyOf := func(p []uint8) int { return int(p[0])>>3<<10 | int(p[1])>>3<<5 | int(p[2])>>3 }
	all := make([]bin, 1<<15)
	for i := 0; i+3 < len(img.Pix); i += 4 {
		p := img.Pix[i:]
		b := &all[keyOf(p)]
		b.count++
		for c := range 3 {
			b.sum[c] += int(p[c])
		}
	}
	var used []bin
	for k, b := range all {
		if b.count > 0 {
			b.key = k
			used = append(used, b)
		}
	}
	channel := func(b bin, c int) int { return b.key >> (10 - 5*c) & 31 }
	type box struct {
		bins          []bin
		count         int
		axis, breadth int
	}
	newBox := func(bins []bin) box {
		x := box{bins: bins}
		for _, b := range bins {
			x.count += b.count
		}
		for c := range 3 {
			lo, hi := 31, 0
			for _, b := range bins {
				lo, hi = min(lo, channel(b, c)), max(hi, channel(b, c))
			}
			if hi-lo > x.breadth {
				x.axis, x.breadth = c, hi-lo
			}
		}
		return x
	}
	if len(used) == 0 {
		return nil, nil
	}
	boxes := []box{newBox(used)}
	for len(boxes) < 256 {
		best, score := -1, 0
		for i, x := range boxes {
			if s := x.count * x.breadth; s > score {
				best, score = i, s
			}
		}
		if best < 0 {
			break
		}
		x := boxes[best]
		slices.SortFunc(x.bins, func(a, b bin) int { return channel(a, x.axis) - channel(b, x.axis) })
		cut, seen := 1, x.bins[0].count
		for cut < len(x.bins)-1 && seen < x.count/2 {
			seen += x.bins[cut].count
			cut++
		}
		// 同じ明るさの色を2つの組に分けると、なだらかな部分に縞が出るので、明るさの境目で分ける
		same := func(i int) bool { return channel(x.bins[i-1], x.axis) == channel(x.bins[i], x.axis) }
		for cut < len(x.bins) && same(cut) {
			cut++
		}
		if cut == len(x.bins) {
			for cut--; same(cut); cut-- { // breadth > 0 なので、必ず境目がある
			}
		}
		boxes[best] = newBox(x.bins[:cut])
		boxes = append(boxes, newBox(x.bins[cut:]))
	}
	index := make([]uint8, 1<<15)
	for i, x := range boxes {
		var sum [3]int
		for _, b := range x.bins {
			index[b.key] = uint8(i)
			for c := range 3 {
				sum[c] += b.sum[c]
			}
		}
		palette = append(palette, [3]uint8{uint8(sum[0] / x.count), uint8(sum[1] / x.count), uint8(sum[2] / x.count)})
	}
	pix = make([]uint8, len(img.Pix)/4)
	for i := range pix {
		pix[i] = index[keyOf(img.Pix[i*4:])]
	}
	return pix, palette
}

// sixelImage は表示サイズに縮めて減色した画像。スクロールのたびに減色し直さないよう保持する。
type sixelImage struct {
	w, h    int
	pix     []uint8
	palette [][3]uint8
}

func newSixelImage(src *image.RGBA, w, h int) *sixelImage {
	pix, palette := quantize(scaleOnWhite(src, w, h))
	return &sixelImage{w: w, h: h, pix: pix, palette: palette}
}

// encode は y0 行目から y1 行目の手前までのピクセルを Sixel の列にして b に書く。
func (s *sixelImage) encode(b *bytes.Buffer, y0, y1 int) {
	y1 = min(y1, s.h)
	if y0 >= y1 {
		return
	}
	// P2=1: 塗らない画素は元のまま残す。高さが6の倍数でないとき、下の行を背景色で消さないため
	fmt.Fprintf(b, "\x1bP0;1;0q\"1;1;%d;%d", s.w, y1-y0)
	for i, c := range s.palette {
		pct := func(v uint8) int { return (int(v)*100 + 127) / 255 }
		fmt.Fprintf(b, "#%d;2;%d;%d;%d", i, pct(c[0]), pct(c[1]), pct(c[2]))
	}
	bits := make([]uint8, len(s.palette)*s.w) // 色ごとの、この帯（6行分）の点の並び
	for y := y0; y < y1; y += 6 {
		var present [256]bool
		for dy := range min(6, y1-y) {
			for x, c := range s.pix[(y+dy)*s.w:][:s.w] {
				bits[int(c)*s.w+x] |= 1 << dy
				present[c] = true
			}
		}
		first := true
		for c := range s.palette {
			if !present[c] {
				continue
			}
			if !first {
				b.WriteByte('$') // 帯の左端へ戻り、次の色を重ねる
			}
			first = false
			fmt.Fprintf(b, "#%d", c)
			row := bits[c*s.w:][:s.w]
			for x := 0; x < len(row); {
				n := 1
				for x+n < len(row) && row[x+n] == row[x] {
					n++
				}
				ch := row[x] + '?'
				if n > 3 {
					fmt.Fprintf(b, "!%d%c", n, ch)
				} else {
					for range n {
						b.WriteByte(ch)
					}
				}
				x += n
			}
			clear(row)
		}
		b.WriteByte('-')
	}
	b.WriteString("\x1b\\")
}
