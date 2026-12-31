package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/kujirahand/kt-browser/internal/core"
)

var red = color.RGBA{255, 0, 0, 255}

func solid(w, h int, c color.Color) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	return img
}

func pngBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestDecodeImageFormats(t *testing.T) {
	var jpg, gifs bytes.Buffer
	if err := jpeg.Encode(&jpg, solid(40, 50, red), nil); err != nil {
		t.Fatal(err)
	}
	pal := color.Palette{color.Transparent, red}
	frame := image.NewPaletted(image.Rect(10, 10, 20, 20), pal)
	for i := range frame.Pix {
		frame.Pix[i] = 1
	}
	if err := gif.EncodeAll(&gifs, &gif.GIF{Image: []*image.Paletted{frame}, Delay: []int{0}, Config: image.Config{ColorModel: pal, Width: 40, Height: 50}}); err != nil {
		t.Fatal(err)
	}
	// 40x50 の赤一色の WebP（可逆）。Go には WebP の符号化器がないので、作成済みのデータを使う
	webp, err := base64.StdEncoding.DecodeString("UklGRiIAAABXRUJQVlA4TBUAAAAvJ0AMAAcQ/Y/+B4CE8P+8GtH/FAcA")
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string][]byte{"png": pngBytes(t, solid(40, 50, red)), "jpeg": jpg.Bytes(), "gif": gifs.Bytes(), "webp": webp} {
		img, err := decodeImage(body)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if img.width != 40 || img.height != 50 || img.pixels.Bounds() != image.Rect(0, 0, 40, 50) {
			t.Errorf("%s: %dx%d, %v", name, img.width, img.height, img.pixels.Bounds())
		}
		if c := img.pixels.RGBAAt(15, 15); c.R < 250 || c.G > 5 {
			t.Errorf("%s: (15,15) = %v, want 赤", name, c)
		}
		if c := img.pixels.RGBAAt(0, 0); name == "gif" && c != (color.RGBA{255, 255, 255, 255}) {
			t.Errorf("gif の透明な部分 = %v, want 白", c)
		}
	}
}

func TestDecodeImageRejects(t *testing.T) {
	valid := pngBytes(t, solid(64, 64, red))
	// 実際のデータは小さいのに、巨大な寸法を名乗る PNG
	huge := bytes.Clone(valid)
	binary.BigEndian.PutUint32(huge[16:], 50000)
	binary.BigEndian.PutUint32(huge[20:], 50000)
	binary.BigEndian.PutUint32(huge[29:], crc32.ChecksumIEEE(huge[12:29]))
	if _, err := decodeImage(huge); !errors.Is(err, ErrTooLarge) {
		t.Errorf("巨大な寸法: err = %v, want ErrTooLarge", err)
	}
	for name, body := range map[string][]byte{
		"小さい": pngBytes(t, solid(31, 100, red)), "途中で切れた": valid[:len(valid)/2], "SVG": []byte("<svg/>"), "空": nil,
	} {
		if _, err := decodeImage(body); err == nil {
			t.Errorf("%s: エラーにならない", name)
		}
	}
}

func TestDecodeImageShrinks(t *testing.T) {
	img, err := decodeImage(pngBytes(t, solid(2400, 600, red)))
	if err != nil {
		t.Fatal(err)
	}
	if img.width != 2400 || img.height != 600 || img.pixels.Bounds().Max != image.Pt(1200, 300) {
		t.Errorf("%dx%d, pixels %v", img.width, img.height, img.pixels.Bounds())
	}
}

func TestDecodeJPEGOrientation(t *testing.T) {
	// 左半分が赤、右半分が青の横長の画像。向き6（時計回りに90度）なら、上半分が赤の縦長になる
	src := solid(80, 40, color.RGBA{0, 0, 255, 255})
	for y := range 40 {
		for x := range 40 {
			src.Set(x, y, red)
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, src, nil); err != nil {
		t.Fatal(err)
	}
	exif := "Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00"
	seg := binary.BigEndian.AppendUint16([]byte{0xff, 0xe1}, uint16(len(exif)+2))
	body := append(append(bytes.Clone(b.Bytes()[:2]), append(seg, exif...)...), b.Bytes()[2:]...)
	img, err := decodeImage(body)
	if err != nil {
		t.Fatal(err)
	}
	if img.width != 40 || img.height != 80 {
		t.Fatalf("%dx%d, want 40x80", img.width, img.height)
	}
	if top, bottom := img.pixels.RGBAAt(20, 10), img.pixels.RGBAAt(20, 70); top.R < 200 || bottom.B < 200 {
		t.Errorf("上 = %v, 下 = %v, want 赤, 青", top, bottom)
	}
	// 壊れた Exif で範囲外を読まない
	for i := range len(body) {
		jpegOrientation(body[:i])
	}
}

func TestFetchImage(t *testing.T) {
	var mu sync.Mutex
	var seen []*http.Request
	data := pngBytes(t, solid(40, 40, red))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Clone(context.Background()))
		mu.Unlock()
		switch r.URL.Path {
		case "/ok.png", "/photo:12@2x.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(data)
		case "/redirect":
			http.Redirect(w, r, "/ok.png", http.StatusFound)
		case "/leak":
			w.Header().Set("Location", "/user:secret@host/i.png")
			w.WriteHeader(http.StatusFound)
		case "/html":
			w.Header().Set("Content-Type", "text/html")
		case "/big":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(make([]byte, 2000))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	f := NewFetcher()
	f.MaxBodySize = 1000
	get := func(u string) error {
		_, err := f.FetchImage(context.Background(), u, nil)
		return err
	}
	for _, p := range []string{"/ok.png", "/redirect"} {
		if err := get(srv.URL + p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	if err := get(strings.Replace(srv.URL, "://", "://user:pw@", 1) + "/ok.png"); err != nil {
		t.Errorf("userinfo 付き: %v", err)
	}
	for _, p := range []string{"/leak", "/html", "/big", "/missing"} {
		if get(srv.URL+p) == nil {
			t.Errorf("%s: エラーにならない", p)
		}
	}
	n := len(seen)
	if get(srv.URL+"/user:secret@host/i.png") == nil || len(seen) != n {
		t.Error("認証情報らしい URL を送信した")
	}
	for _, r := range seen {
		if r.Header.Get("Referer") != "" || r.Header.Get("Authorization") != "" || strings.Contains(r.URL.String(), "secret") {
			t.Errorf("%s: 送ってはいけない情報: %v", r.URL, r.Header)
		}
	}
}

func TestParseProbe(t *testing.T) {
	const ok, size = "\x1b_Gi=31;OK\x1b\\", "\x1b[6;20;10t"
	tests := []struct {
		name, reply string
		want        graphics
	}{
		{"kitty", ok + "\x1bP>|kitty(0.40.0)\x1b\\" + size + "\x1b[?62;c", graphics{protocol: protocolKitty, cellW: 10, cellH: 20}},
		{"Ghostty", ok + "\x1bP>|ghostty 1.2.0\x1b\\\x1b[?62;22c", graphics{protocol: protocolKitty}},
		{"Rex", ok + "\x1bP>|rex 1.0.1\x1b\\\x1b[6;16;8t\x1b[?62;22c", graphics{protocol: protocolKitty, cellW: 8, cellH: 16}},
		{"placeholder のない端末は Sixel", ok + "\x1bP>|WezTerm 2024\x1b\\" + size + "\x1b[?65;4;6;18;22c", graphics{protocol: protocolSixel, cellW: 10, cellH: 20}},
		{"端末の種類の4はSixelではない", "\x1b[?4;6c", graphics{}},
		{"未対応", "\x1b[?1;2c", graphics{}},
		{"44 は 4 ではない", "\x1b[?62;44c", graphics{}},
		{"応答なし", "", graphics{}},
	}
	for _, tt := range tests {
		if got := parseProbe([]byte(tt.reply)); got != tt.want {
			t.Errorf("%s: %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

func TestFit(t *testing.T) {
	g := &graphics{cellW: 10, cellH: 20}
	for _, tt := range []struct{ w, h, max, cols, rows int }{
		{100, 100, 80, 10, 5},   // 拡大しない
		{1600, 400, 80, 80, 10}, // 幅に合わせる
		{400, 4000, 80, 4, 20},  // 高さに合わせる
		{105, 101, 80, 11, 6},   // 端数は切り上げる
		{9000, 40, 300, 200, 1}, // 桁数の上限
		{32, 20000, 80, 1, 20},  // 極端に細長い
		{1000, 1000, 1, 1, 1},   // 極端に狭い画面
	} {
		if c, r := g.fit(tt.w, tt.h, tt.max); c != tt.cols || r != tt.rows {
			t.Errorf("fit(%d, %d, %d) = %d, %d, want %d, %d", tt.w, tt.h, tt.max, c, r, tt.cols, tt.rows)
		}
	}
}

func TestKittyTransmitChunks(t *testing.T) {
	data := bytes.Repeat([]byte("abc"), 4000)
	out := string(kittyTransmit(16, 5, 3, data))
	parts := regexp.MustCompile("\x1b_G([^;]*);([^\x1b]*)\x1b\\\\").FindAllStringSubmatch(out, -1)
	var payload strings.Builder
	for i, p := range parts {
		more := "m=1"
		if i == len(parts)-1 {
			more = "m=0"
		}
		if !strings.HasSuffix(p[1], more) || len(p[2]) > 4096 || (i == 0) != strings.Contains(p[1], "i=16,p=1,c=5,r=3") {
			t.Errorf("chunk %d: %q（%d バイト）", i, p[1], len(p[2]))
		}
		payload.WriteString(p[2])
	}
	if got, err := base64.StdEncoding.DecodeString(payload.String()); err != nil || !bytes.Equal(got, data) {
		t.Errorf("復元できない: %v", err)
	}
}

// decodeSixel は encode の出力を画素に戻す。塗られていない画素は透明のままにする。
func decodeSixel(t *testing.T, s string) *image.RGBA {
	t.Helper()
	m := regexp.MustCompile("^\x1bP0;1;0q\"1;1;(\\d+);(\\d+)").FindStringSubmatch(s)
	if m == nil || !strings.HasSuffix(s, "\x1b\\") {
		t.Fatalf("Sixel の形式ではない: %.40q", s)
	}
	var w, h int
	fmt.Sscan(m[1]+" "+m[2], &w, &h)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	palette := map[int]color.RGBA{}
	x, y, cur := 0, 0, 0
	for _, tok := range regexp.MustCompile(`#\d+(;2;\d+;\d+;\d+)?|!\d+.|[$\-?-~]`).FindAllString(strings.TrimSuffix(s[len(m[0]):], "\x1b\\"), -1) {
		switch {
		case tok[0] == '#' && strings.Contains(tok, ";"):
			var id, r, g, b int
			fmt.Sscanf(tok, "#%d;2;%d;%d;%d", &id, &r, &g, &b)
			palette[id] = color.RGBA{uint8(r * 255 / 100), uint8(g * 255 / 100), uint8(b * 255 / 100), 255}
		case tok[0] == '#':
			fmt.Sscanf(tok, "#%d", &cur)
		case tok == "$":
			x = 0
		case tok == "-":
			x, y = 0, y+6
		default:
			n := 1
			if tok[0] == '!' {
				fmt.Sscanf(tok, "!%d", &n)
			}
			bits := tok[len(tok)-1] - '?'
			for range n {
				for dy := range 6 {
					if bits>>dy&1 != 0 {
						if x >= w || y+dy >= h {
							t.Fatalf("範囲外 (%d, %d) を塗った", x, y+dy)
						}
						img.SetRGBA(x, y+dy, palette[cur])
					}
				}
				x++
			}
		}
	}
	return img
}

func TestSixelRoundTrip(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 70, 50))
	for y := range 50 {
		for x := range 70 {
			src.SetRGBA(x, y, color.RGBA{uint8(x * 3), uint8(y * 5), uint8(x + y), 255})
		}
	}
	s := newSixelImage(src, 70, 50)
	if len(s.palette) > 256 {
		t.Fatalf("%d 色", len(s.palette))
	}
	for _, crop := range [][2]int{{0, 50}, {17, 34}, {34, 100}} {
		var b bytes.Buffer
		s.encode(&b, crop[0], crop[1])
		got := decodeSixel(t, b.String())
		if want := min(crop[1], 50) - crop[0]; got.Bounds().Dy() != want {
			t.Fatalf("%v: 高さ %d, want %d", crop, got.Bounds().Dy(), want)
		}
		for y := range got.Bounds().Dy() {
			for x := range 70 {
				g, w := got.RGBAAt(x, y), src.RGBAAt(x, y+crop[0])
				diff := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
				if g.A == 0 || diff(g.R, w.R) > 30 || diff(g.G, w.G) > 30 || diff(g.B, w.B) > 30 {
					t.Fatalf("%v (%d, %d) = %v, want %v 付近", crop, x, y, g, w)
				}
			}
		}
	}
}

// imageSite は、画像を含むページを返すサーバー。画像は release が閉じるまで返さない。
type imageSite struct {
	*httptest.Server
	release chan struct{}
	hits    atomic.Int32
}

func newImageSite(t *testing.T, body string) *imageSite {
	t.Helper()
	data := pngBytes(t, solid(100, 100, red)) // 10x20 の文字なら 10桁×5行
	s := &imageSite{release: make(chan struct{})}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".png") {
			s.hits.Add(1)
			select {
			case <-s.release:
			case <-r.Context().Done():
			}
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(data)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Path == "/" {
			_, _ = w.Write([]byte(body))
		} else {
			_, _ = w.Write([]byte("<p>next page</p>"))
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func newImageApp(t *testing.T, protocol imageProtocol, w, h int) (*App, tcell.SimulationScreen, *bytes.Buffer) {
	t.Helper()
	a, s := newTestApp(t, w, h)
	var out bytes.Buffer
	a.gfx = &graphics{protocol: protocol, cellW: 10, cellH: 20, out: &out}
	t.Cleanup(a.resetImages)
	return a, s, &out
}

// waitImages は n 種類の画像が届くまで待って、画面に反映する。
func waitImages(t *testing.T, a *App, n int) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); len(a.images) < n; {
		if time.Now().After(deadline) {
			t.Fatalf("画像が %d 枚しか届かない（want %d）", len(a.images), n)
		}
		time.Sleep(time.Millisecond)
		a.collectImages()
	}
	a.draw()
}

const twoImages = `<p>top <img src="/1.png" alt="one"></p><p><a href="/next">link</a></p><p>x<img src="/2.png" alt="two"></p><p>end</p>`

func TestKittyImagesInPage(t *testing.T) {
	site := newImageSite(t, twoImages)
	a, s, out := newImageApp(t, protocolKitty, 80, 30)
	a.open(site.URL + "/")
	a.draw()
	if got := rowText(s, 1, 80); !strings.HasPrefix(got, "top [画像: one]") {
		t.Errorf("取得前の1行目 = %q", got)
	}
	close(site.release)
	waitImages(t, a, 2)
	// 本文1行目、画像5行、空行、リンク
	for row := range 5 {
		for x := range 10 {
			main, comb, style, _ := s.GetContent(x, 2+row)
			if main != placeholder || comb[0] != rowDiacritics[row] {
				t.Fatalf("(%d, %d) = %U %U", x, 2+row, main, comb)
			}
			if fg, _, _ := style.Decompose(); fg != tcell.PaletteColor(firstImageID) {
				t.Fatalf("文字色 = %v", fg)
			}
		}
	}
	if main, _, _, _ := s.GetContent(10, 2); main == placeholder {
		t.Error("画像の右にはみ出した")
	}
	if got := rowText(s, 8, 80); !strings.HasPrefix(got, "[01]link") {
		t.Errorf("画像の下 = %q", got)
	}
	if n := strings.Count(out.String(), "a=T"); n != 2 {
		t.Errorf("送信 %d 回, want 2", n)
	}
	a.scrollBy(1)
	a.draw()
	if n := strings.Count(out.String(), "a=T"); n != 2 {
		t.Errorf("スクロールで送り直した（%d 回）", n)
	}
	// 画像の行はクリックしても何も起きず、その下のリンクは正しく開く
	a.scroll = 0
	a.draw()
	a.click(2, 4)
	if a.res.FinalURL != site.URL+"/" {
		t.Fatal("画像の行のクリックで移動した")
	}
	a.click(5, 8)
	if a.res.FinalURL != site.URL+"/next" {
		t.Fatalf("リンクを開けない: %s", a.res.FinalURL)
	}
	if strings.Count(out.String(), "a=d,d=I") != 2 || len(a.places) != 0 {
		t.Error("前のページの画像が残っている")
	}
}

func TestImagesKeepReadingPosition(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<p><img src="/1.png" alt="one"></p>`)
	for i := range 50 {
		fmt.Fprintf(&b, "<div>line%02d</div>", i)
	}
	site := newImageSite(t, b.String())
	a, s, _ := newImageApp(t, protocolKitty, 80, 10)
	a.open(site.URL + "/")
	a.scroll = 20
	a.draw()
	before := rowText(s, 1, 80)
	close(site.release)
	waitImages(t, a, 1)
	if after := rowText(s, 1, 80); after != before {
		t.Errorf("先頭の行が %q から %q に変わった", before, after)
	}
	// 末尾までスクロールでき、画面の幅を変えても同じ行に留まる
	a.scrollBy(1 << 30)
	a.draw()
	if got := rowText(s, 8, 80); !strings.HasPrefix(got, "line49") {
		t.Errorf("末尾 = %q", got)
	}
	before = rowText(s, 1, 40)
	s.SetSize(40, 10)
	a.resize()
	a.draw()
	if after := rowText(s, 1, 40); after != before {
		t.Errorf("画面の幅の変更で %q から %q に変わった", before, after)
	}
}

func TestRowMapping(t *testing.T) {
	a, _, _ := newImageApp(t, protocolKitty, 80, 10)
	a.page = &core.Page{Lines: make([]core.Line, 4), Images: []core.Image{{URL: "a", Line: 0}, {URL: "b", Line: 0}, {URL: "a", Line: 2}}}
	a.images = map[string]*loadedImage{"a": {width: 10, height: 40}, "b": {width: 10, height: 20}}
	a.layoutImages()
	want := []string{"L0", "0.0", "0.1", "1.0", "L1", "L2", "2.0", "2.1", "L3", "L4"}
	for row, w := range want {
		line, place, sub := a.rowAt(row)
		got := fmt.Sprintf("L%d", line)
		if place >= 0 {
			got = fmt.Sprintf("%d.%d", place, sub)
		} else if a.rowOfLine(line) != row {
			t.Errorf("rowOfLine(%d) = %d, want %d", line, a.rowOfLine(line), row)
		}
		if got != w {
			t.Errorf("rowAt(%d) = %s, want %s", row, got, w)
		}
	}
	if n := a.rowCount(); n != 9 {
		t.Errorf("rowCount = %d, want 9", n)
	}
}

func TestToggleImages(t *testing.T) {
	site := newImageSite(t, twoImages)
	close(site.release)
	a, s, _ := newImageApp(t, protocolKitty, 120, 30)
	a.noImages = true
	a.open(site.URL + "/")
	a.draw()
	if site.hits.Load() != 0 || !strings.HasPrefix(rowText(s, 1, 120), "top ") || strings.Contains(rowText(s, 1, 120), "画像") {
		t.Errorf("OFF で取得 %d 回、1行目 = %q", site.hits.Load(), rowText(s, 1, 120))
	}
	if got := strings.ReplaceAll(rowText(s, 29, 120), " ", ""); !strings.Contains(got, "[画像OFF]") {
		t.Errorf("下部バー = %q", got)
	}
	key := tcell.NewEventKey(tcell.KeyCtrlG, 0, tcell.ModCtrl)
	a.handleKey(key)
	waitImages(t, a, 2)
	a.handleKey(key)
	a.draw()
	if main, _, _, _ := s.GetContent(0, 2); main == placeholder || a.loader != nil || len(a.places) != 0 {
		t.Error("OFF にしても画像が残っている")
	}
}

// 画像の ON/OFF で画像と説明の行が増減しても、先頭に見えている本文の行を保つ。
func TestToggleImagesKeepsPosition(t *testing.T) {
	var b strings.Builder
	for i := range 60 {
		if i%7 == 3 { // 単独の画像、文中の画像、画像だけのリンク
			fmt.Fprintf(&b, `<p><img src="/%d.png" alt="n"></p><p>mid <img src="/1.png"> dle</p><a href="/x"><img src="/1.png" alt="link"></a>`, i)
		}
		fmt.Fprintf(&b, "<div>line%02d</div>", i)
	}
	b.WriteString("<p>para</p><p>graph</p>")
	site := newImageSite(t, b.String())
	close(site.release)
	for _, protocol := range []imageProtocol{protocolKitty, protocolSixel} {
		a, s, _ := newImageApp(t, protocol, 80, 10)
		a.open(site.URL + "/")
		n := len(a.requested)
		waitImages(t, a, n)
		tested := 0
		for row := 1; row < a.rowCount()-60; row += 5 {
			a.scroll = row
			a.draw()
			before := rowText(s, 1, 80)
			if !strings.HasPrefix(before, "line") {
				continue
			}
			tested++
			a.toggleImages()
			a.draw()
			if off := rowText(s, 1, 80); off != before {
				t.Fatalf("OFF: 先頭の行が %q から %q に変わった", before, off)
			}
			a.toggleImages()
			a.draw()
			if on := rowText(s, 1, 80); on != before {
				t.Fatalf("ON（取得前）: 先頭の行が %q から %q に変わった", before, on)
			}
			waitImages(t, a, n)
			if on := rowText(s, 1, 80); on != before {
				t.Fatalf("ON（取得後）: 先頭の行が %q から %q に変わった", before, on)
			}
		}
		if tested < 5 {
			t.Fatalf("確かめた位置が %d か所しかない", tested)
		}
	}
}

// 画像の行が先頭に見えているときに OFF にしたら、その画像の次の本文を先頭にする。
func TestToggleImagesOffOnImageRow(t *testing.T) {
	site := newImageSite(t, `<p>before</p><p><img src="/1.png"></p>`+strings.Repeat("<div>after</div>", 30))
	close(site.release)
	a, s, _ := newImageApp(t, protocolKitty, 80, 10)
	a.open(site.URL + "/")
	waitImages(t, a, 1)
	a.scroll = 5
	a.toggleImages()
	a.draw()
	if got := rowText(s, 1, 80); a.scroll != 2 || !strings.HasPrefix(got, "after") {
		t.Errorf("scroll = %d、先頭の行 = %q", a.scroll, got)
	}
}

func TestToggleImagesUnsupported(t *testing.T) {
	a, _ := newTestApp(t, 80, 10)
	a.handleKey(tcell.NewEventKey(tcell.KeyCtrlG, 0, tcell.ModCtrl))
	if !a.statusErr || a.noImages {
		t.Errorf("status = %q, noImages = %v", a.status, a.noImages)
	}
}

// 別のページへ移ったら取得をやめ、遅れて届いた画像を新しいページに出さない。
func TestLeavingPageCancelsImages(t *testing.T) {
	site := newImageSite(t, twoImages)
	a, _, _ := newImageApp(t, protocolKitty, 80, 30)
	a.open(site.URL + "/")
	old := a.loader
	a.open(site.URL + "/next")
	if old.ctx.Err() == nil || a.loader != nil {
		t.Fatal("取得が続いている")
	}
	close(site.release)
	time.Sleep(20 * time.Millisecond)
	a.collectImages()
	if len(a.images) != 0 {
		t.Error("前のページの画像が届いた")
	}
}

func TestSixelInPage(t *testing.T) {
	site := newImageSite(t, twoImages)
	close(site.release)
	a, _, out := newImageApp(t, protocolSixel, 80, 12)
	a.open(site.URL + "/")
	waitImages(t, a, 2)
	reSixel := regexp.MustCompile("\x1b7\x1b\\[(\\d+);1H(\x1bP[^\x1b]*\x1b\\\\)\x1b8")
	check := func(when string, want ...[2]int) { // 画面の行（1始まり）と、ピクセルの高さ
		t.Helper()
		got := reSixel.FindAllStringSubmatch(out.String(), -1)
		if len(got) != len(want) {
			t.Fatalf("%s: Sixel %d 個, want %d", when, len(got), len(want))
		}
		for i, w := range want {
			if h := decodeSixel(t, got[i][2]).Bounds().Dy(); got[i][1] != fmt.Sprint(w[0]) || h != w[1] {
				t.Errorf("%s: %d 個目は %s 行目・高さ %d, want %v", when, i, got[i][1], h, w)
			}
		}
		out.Reset()
	}
	out.Reset()
	a.invalidateImages()
	a.draw()
	check("最初", [2]int{3, 100}) // 2枚目は下端より下
	a.draw()
	check("変化なし")
	a.scrollBy(3)
	a.draw()
	check("上下が欠ける", [2]int{2, 60}, [2]int{9, 60})
	a.toggleImages()
	a.draw()
	check("OFF")
	if len(a.sixelDrawn) != 0 {
		t.Error("範囲の固定が残っている")
	}
}

// ページの文字に placeholder が含まれていても、画像の表示を偽装できない。
func TestPlaceholderInTextIsReplaced(t *testing.T) {
	a, s := newTestApp(t, 20, 3)
	a.drawText(0, 0, 20, string(placeholder)+"x", styleText)
	checkCells(t, s, 0, []wantCell{{0, '\uFFFD', nil}, {1, 'x', nil}})
	if core.RuneWidth(placeholder) != core.RuneWidth('\uFFFD') {
		t.Error("置き換えると幅が変わる")
	}
}
