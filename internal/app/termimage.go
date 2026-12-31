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

// rowDiacritics は placeholder に付けて画像内の行を示す結合文字（kitty の rowcolumn-diacritics.txt の先頭）。
var rowDiacritics = [maxImageRows]rune{
	0x0305, 0x030D, 0x030E, 0x0310, 0x0312, 0x033D, 0x033E, 0x033F, 0x0346, 0x034A,
	0x034B, 0x034C, 0x0350, 0x0351, 0x0352, 0x0357, 0x035B, 0x0363, 0x0364, 0x0365,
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
