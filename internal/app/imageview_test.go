package app

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

const viewPage = `<p>top <img src="/1.png" alt="最初の画像"></p><p><a href="/next">link</a></p><p>x<img src="/2.png" alt="two"></p>`

func openViewPage(t *testing.T, protocol imageProtocol, w, h int, body string) (*App, tcell.SimulationScreen, *bytes.Buffer, *imageSite) {
	t.Helper()
	site := newImageSite(t, body)
	a, s, out := newImageApp(t, protocol, w, h)
	a.open(site.URL + "/")
	return a, s, out, site
}

func TestImageShowKitty(t *testing.T) {
	a, s, out, site := openViewPage(t, protocolKitty, 60, 22, viewPage+strings.Repeat("<p>line</p>", 30))
	close(site.release)
	waitImages(t, a, 2)
	a.scrollBy(9)
	scroll := a.scroll
	command(a, "image-show")
	a.draw()
	if a.scroll != scroll || !a.imageShow || a.statusErr {
		t.Fatalf("scroll = %d, want %d, status = %q", a.scroll, scroll, a.status)
	}
	found := false
	for y := 1; y < 21; y++ {
		if strings.HasPrefix(rowText(s, y, 60), "xm2[画像: two]") {
			_, _, style, _ := s.GetContent(1, y)
			found = style == a.theme.fieldLabel
		}
	}
	if !found {
		t.Error("番号が強調表示されていない")
	}
	out.Reset()
	pressRune(a, 'm')
	pressRune(a, '1')
	a.draw()
	// 100×100 の画像を、10×20 の文字の画面の 60桁×19行（説明とバーを除く）に収めると 38桁×19行
	if a.mode != modeImage || !strings.Contains(out.String(), "c=38,r=19,") {
		t.Fatalf("mode = %v, out = %.120q", a.mode, out)
	}
	if got := rowText(s, 0, 60); !strings.HasPrefix(got, "画像 m1  100×100") {
		t.Errorf("上部バー = %q", got)
	}
	if got := rowText(s, 20, 60); !strings.HasPrefix(got, "最初の画像") {
		t.Errorf("説明 = %q", got)
	}
	if got := rowText(s, 21, 60); !strings.HasPrefix(got, "[d]ダウンロード [Esc]閉じる") {
		t.Errorf("下部バー = %q", got)
	}
	for _, x := range []int{11, 48} {
		if r, _, _, _ := s.GetContent(x, 19); r != placeholder {
			t.Errorf("(%d, 19) = %q", x, r)
		}
	}
	for _, x := range []int{10, 49} {
		if r, _, _, _ := s.GetContent(x, 19); r == placeholder {
			t.Errorf("(%d, 19) が画像", x)
		}
	}
	// 端末の大きさに合わせ直す
	s.SetSize(30, 22)
	a.resize()
	out.Reset()
	a.draw()
	if !strings.Contains(out.String(), "c=30,r=15,") {
		t.Errorf("大きさを変えた後: %.120q", out)
	}
	s.SetSize(60, 22)
	a.resize()
	pressKey(a, tcell.KeyEscape)
	a.draw()
	if a.mode != modeView || !a.imageShow || a.scroll != scroll {
		t.Errorf("mode = %v, 番号 = %v, scroll = %d, want %d", a.mode, a.imageShow, a.scroll, scroll)
	}
	pressKey(a, tcell.KeyEscape)
	if a.imageShow || a.scroll != scroll || strings.Contains(pageText(a), "m1[") {
		t.Errorf("番号が残っている: scroll = %d, want %d", a.scroll, scroll)
	}
	pressRune(a, 'm') // 番号を消したら、m は何もしない
	if a.digits != "" || a.mode != modeView {
		t.Errorf("digits = %q", a.digits)
	}
}

func pageText(a *App) string {
	var b strings.Builder
	for _, l := range a.page.Lines {
		b.WriteString(l.Text + "\n")
	}
	return b.String()
}

func TestImageShowSixel(t *testing.T) {
	a, _, out, site := openViewPage(t, protocolSixel, 60, 22, viewPage)
	close(site.release)
	waitImages(t, a, 2)
	command(a, "image-show")
	a.draw()
	out.Reset()
	typeImage(a, "1")
	a.draw()
	// 中央に寄せ、拡大した 380×380 ピクセルで描く
	if !strings.Contains(out.String(), "\x1b[2;12H") || !strings.Contains(out.String(), `"1;1;380;380`) {
		t.Errorf("out = %.200q", out)
	}
	if out.Reset(); true {
		a.draw()
		if out.Len() != 0 {
			t.Error("変わっていないのに描き直した")
		}
	}
	pressRune(a, 'q')
	a.draw()
	if !strings.Contains(out.String(), `"1;1;100;100`) {
		t.Errorf("本文の画像が元の大きさに戻らない: %.200q", out)
	}
}

func typeImage(a *App, number string) {
	pressRune(a, 'm')
	for _, r := range number {
		pressRune(a, r)
	}
}

// 10枚以上あるときは2桁にそろえ、数字だけで入力が終わる。g は番号を付けている間も、先頭への移動に使える。
func TestImageNumberInput(t *testing.T) {
	for _, tt := range []struct {
		images int
		keys   string
		want   int // 0 なら開かない
	}{
		{9, "1", 1}, {9, "９", 9}, {9, "0", 0}, {9, "x", 0},
		{10, "01", 1}, {10, "10", 10}, {12, "１２", 12}, {12, "13", 0}, {12, "00", 0}, {12, "1x", 0},
	} {
		var b strings.Builder
		for i := range tt.images {
			b.WriteString(`<p><img src="/` + strings.Repeat("a", i+1) + `.png" alt="x">`)
		}
		a, _ := newTestApp(t, 60, 8)
		a.res = htmlResult("https://h.test/", b.String())
		a.rerender()
		command(a, "image-show")
		label := "m1"
		if tt.images > 9 {
			label = "m01"
		}
		if !strings.HasPrefix(pageText(a), label+"[") || !strings.Contains(a.status, label+" ") {
			t.Errorf("%d 枚: %q, status = %q", tt.images, a.page.Lines[0].Text, a.status)
		}
		typeImage(a, tt.keys)
		if a.viewing.Number != tt.want || (a.mode == modeImage) != (tt.want > 0) || a.digits != "" || !a.imageShow {
			t.Errorf("%d 枚 %q: mode = %v, 番号 = %d, digits = %q", tt.images, tt.keys, a.mode, a.viewing.Number, a.digits)
		}
		a.leaveInput()
		typeImage(a, "")
		if pressKey(a, tcell.KeyEscape); a.digits != "" || !a.imageShow { // 番号の入力だけを取り消す
			t.Errorf("digits = %q, 番号 = %v", a.digits, a.imageShow)
		}
		a.scrollBy(3)
		if pressRune(a, 'g'); a.scroll != 0 || a.digits != "" {
			t.Errorf("g: scroll = %d, digits = %q", a.scroll, a.digits)
		}
	}
}

// 画像に対応しない端末でも、番号で選んで、説明を読み、保存できる。取得するのは保存するときだけ。
func TestImageShowWithoutGraphics(t *testing.T) {
	site := newImageSite(t, viewPage)
	close(site.release)
	a, s := newTestApp(t, 60, 12)
	a.downloadDir = t.TempDir()
	a.open(site.URL + "/")
	if strings.Contains(pageText(a), "画像") {
		t.Fatalf("lines = %q", pageText(a))
	}
	command(a, "image-show")
	a.draw()
	for y := 1; y < 11; y++ { // 番号のクリックでも開く
		if strings.HasPrefix(rowText(s, y, 60), "top m1[") {
			mouse(a, 4, y, tcell.Button1)
			mouse(a, 4, y, tcell.ButtonNone)
		}
	}
	a.draw()
	if a.mode != modeImage || !strings.Contains(rowText(s, 5, 60), "この端末は画像の表示に対応していません") || !strings.HasPrefix(rowText(s, 10, 60), "最初の画像") {
		t.Fatalf("mode = %v, %q, %q", a.mode, rowText(s, 5, 60), rowText(s, 10, 60))
	}
	mouse(a, 30, 3, tcell.Button1) // 隠れている本文のリンクは働かない
	mouse(a, 30, 3, tcell.ButtonNone)
	if n := site.hits.Load(); n != 0 || a.mode != modeImage {
		t.Errorf("取得 %d 回, mode = %v", n, a.mode)
	}
	pressRune(a, 'd')
	a.draw()
	if _, err := os.Stat(filepath.Join(a.downloadDir, "1.png")); err != nil || !strings.HasPrefix(rowText(s, 0, 60), "保存しました: 1.png") || a.mode != modeImage {
		t.Errorf("%v, 上部バー = %q", err, rowText(s, 0, 60))
	}
	pressRune(a, 'q')
	command(a, "image-show")
	if a.imageShow || strings.Contains(pageText(a), "画像") {
		t.Errorf("lines = %q", pageText(a))
	}
}

// 画像が OFF なら、選んだ1枚だけを取得し、本文には出さない。
func TestImageShowWhileImagesOff(t *testing.T) {
	a, s, _, site := openViewPage(t, protocolKitty, 60, 12, viewPage)
	close(site.release)
	waitImages(t, a, 2)
	a.setImages(false)
	site.hits.Store(0)
	a.fetcher.cache = nil
	command(a, "image-show")
	typeImage(a, "2")
	waitImages(t, a, 1)
	if site.hits.Load() != 1 || len(a.regions) != 1 || a.viewing.Alt != "two" {
		t.Errorf("取得 %d 回, regions = %v", site.hits.Load(), a.regions)
	}
	pressRune(a, 'q')
	a.draw()
	if len(a.regions) != 0 || len(a.places) != 0 || !a.noImages {
		t.Errorf("本文に画像が出た: %v, %q", a.regions, rowText(s, 1, 60))
	}
}

// 取得できなければ知らせ、開き直すともう一度試す。
func TestImageViewFailure(t *testing.T) {
	ok := false
	data := pngBytes(t, solid(100, 100, red))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(viewPage))
		case ok && r.URL.Path == "/1.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(data)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	a, s, _ := newImageApp(t, protocolKitty, 60, 12)
	a.open(srv.URL + "/")
	for deadline := time.Now().Add(10 * time.Second); len(a.failed) < 2 && time.Now().Before(deadline); a.collectImages() {
		time.Sleep(time.Millisecond)
	}
	ok = true
	command(a, "image-show")
	a.openImage(2)
	for deadline := time.Now().Add(10 * time.Second); len(a.failed) < 2 && time.Now().Before(deadline); a.collectImages() {
		time.Sleep(time.Millisecond)
	}
	a.draw()
	if !strings.Contains(rowText(s, 5, 60), "この画像は表示できません") {
		t.Errorf("%q", rowText(s, 5, 60))
	}
	a.closeImage()
	a.openImage(1)
	waitImages(t, a, 1)
	if len(a.regions) != 1 {
		t.Errorf("regions = %v", a.regions)
	}
}

// 番号は、ほかのページにも、「戻る」で復元したページにも残さない。
func TestImageNumbersEndWithPage(t *testing.T) {
	a, _, _, site := openViewPage(t, protocolKitty, 60, 20, viewPage)
	close(site.release)
	waitImages(t, a, 2)
	command(a, "image-show")
	a.follow(1)
	if a.imageShow || !strings.Contains(pageText(a), "next page") {
		t.Fatalf("番号 = %v, %q", a.imageShow, pageText(a))
	}
	command(a, "image-show")
	if a.imageShow || !a.statusErr || !strings.Contains(a.status, "画像はありません") {
		t.Errorf("番号 = %v, status = %q", a.imageShow, a.status)
	}
	a.back()
	if a.imageShow || strings.Contains(pageText(a), "m1[") || !strings.Contains(pageText(a), "[画像: two]") {
		t.Errorf("戻った後: 番号 = %v, %q", a.imageShow, pageText(a))
	}
}

// 小さな画面・長い説明でも崩れない。
func TestImageViewSizes(t *testing.T) {
	a, s, _, site := openViewPage(t, protocolKitty, 60, 20, `<p><img src="/1.png" alt="`+strings.Repeat("長い説明 ", 200)+"\x1b]0;x\x07"+`">`)
	close(site.release)
	waitImages(t, a, 1)
	command(a, "image-show")
	typeImage(a, "1")
	for w := 1; w <= 60; w += 3 {
		for h := 1; h <= 400; h += 1 + h/4 {
			s.SetSize(w, h)
			a.resize()
			a.draw()
			if a.mode != modeImage {
				a.openImage(1)
				a.draw()
			}
			for _, r := range a.regions {
				if a.mode == modeImage && (r.x < 0 || r.x+r.cols > w || r.y < 1 || r.y+r.rows > h-1) {
					t.Fatalf("%d×%d: %+v", w, h, r)
				}
			}
		}
	}
}
