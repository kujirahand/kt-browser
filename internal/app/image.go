package app

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"slices"
	"sync"

	// 復号できる形式はここで登録したものだけ。SVG などは未対応
	_ "image/gif"
	_ "image/jpeg"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/kujirahand/kt-browser/internal/i18n"
)

const (
	maxImagePixels = 25_000_000 // 小さなファイルでも、展開すると巨大になる画像がある
	minImageSide   = 32         // これより小さい画像は、アイコンや計測用とみなして表示しない
	maxStoredSide  = 1200       // メモリを節約するため、長辺がこの大きさに収まるよう縮めて持つ
	imageWorkers   = 4          // 同時に取得する画像の数

	maxDecodedImages     = 128      // 復号済み画像のキャッシュ件数の上限
	maxDecodedImageBytes = 64 << 20 // 復号済み画像のキャッシュの合計バイト数の上限
)

// decodeMu は復号を1枚ずつに制限する。2500万画素の画像は展開すると100MBを超えるため。
var decodeMu sync.Mutex

// loadedImage は取得して表示用に縮めた画像。
type loadedImage struct {
	id            int // kitty 方式で使う画像番号
	width, height int // 元の大きさ（向きの補正後のピクセル）
	pixels        *image.RGBA
	png           []byte // kitty 方式で送るデータ
}

func (img *loadedImage) byteSize() int64 {
	var n int64
	if img.pixels != nil {
		n += int64(len(img.pixels.Pix))
	}
	n += int64(len(img.png))
	return max(n, 64)
}

func (img *loadedImage) clone() *loadedImage {
	return &loadedImage{width: img.width, height: img.height, pixels: img.pixels, png: img.png}
}

// decodedImageCache は復号・縮小済みの画像を URL ごとに保持する LRU キャッシュ。
// 戻る・進むや同じページの再表示で、取得も復号もせずに即座に画像を描くために使う。
// 期限は持たないので、HTTP キャッシュが有効期限内のときだけ使う。
type decodedImageCache struct {
	mu      sync.Mutex
	entries map[string]*loadedImage
	order   []string
	bytes   int64
}

func newDecodedImageCache() *decodedImageCache {
	return &decodedImageCache{entries: make(map[string]*loadedImage)}
}

func decodedImageKey(rawurl string, usePNG bool) string {
	key := cacheKey(true, rawurl)
	if usePNG {
		return "png:" + key
	}
	return "rgba:" + key
}

func (c *decodedImageCache) get(rawurl string, usePNG bool) *loadedImage {
	if c == nil {
		return nil
	}
	key := decodedImageKey(rawurl, usePNG)
	c.mu.Lock()
	defer c.mu.Unlock()
	img, ok := c.entries[key]
	if !ok {
		return nil
	}
	if i := slices.Index(c.order, key); i >= 0 {
		c.order = slices.Delete(c.order, i, i+1)
		c.order = append(c.order, key)
	}
	return img.clone()
}

func (c *decodedImageCache) put(rawurl string, usePNG bool, img *loadedImage) {
	if c == nil || img == nil {
		return
	}
	size := img.byteSize()
	if size > maxDecodedImageBytes {
		return
	}
	key := decodedImageKey(rawurl, usePNG)
	saved := img.clone()

	c.mu.Lock()
	defer c.mu.Unlock()
	c.removeLocked(key)
	for len(c.order) > 0 && (len(c.order) >= maxDecodedImages || c.bytes+size > maxDecodedImageBytes) {
		c.removeLocked(c.order[0])
	}
	c.entries[key] = saved
	c.order = append(c.order, key)
	c.bytes += size
}

func (c *decodedImageCache) removeLocked(key string) {
	if old, ok := c.entries[key]; ok {
		c.bytes -= old.byteSize()
		delete(c.entries, key)
		if i := slices.Index(c.order, key); i >= 0 {
			c.order = slices.Delete(c.order, i, i+1)
		}
	}
}

func (c *decodedImageCache) clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.entries = make(map[string]*loadedImage)
	c.order = nil
	c.bytes = 0
	c.mu.Unlock()
}

// decodeImage は body を復号し、向きを直して縮め、白い背景に重ねる。
func decodeImage(body []byte) (out *loadedImage, err error) {
	// 壊れた画像で復号器が panic しても、ブラウザごと落ちないようにする
	defer func() {
		if r := recover(); r != nil {
			out, err = nil, i18n.Errorf("画像を復号できません: %v", r)
		}
	}()
	cfg, format, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return nil, ErrTooLarge
	}
	if min(cfg.Width, cfg.Height) < minImageSide {
		return nil, i18n.Error("画像が小さすぎます")
	}
	src, _, err := image.Decode(bytes.NewReader(body)) // GIF は最初の1コマだけを読む
	if err != nil {
		return nil, err
	}
	// GIF のコマは画面全体より小さいことがあるので、画面全体に置き直してから縮める
	if full := image.Rect(0, 0, cfg.Width, cfg.Height); format == "gif" && src.Bounds() != full {
		canvas := image.NewRGBA(full)
		draw.Draw(canvas, src.Bounds(), src, src.Bounds().Min, draw.Src)
		src = canvas
	}
	b := src.Bounds()
	scale := min(1, maxStoredSide/float64(max(b.Dx(), b.Dy())))
	dst := scaleOnWhite(src, scaled(b.Dx(), scale), scaled(b.Dy(), scale))
	width, height := b.Dx(), b.Dy()
	if format == "jpeg" {
		if o := jpegOrientation(body); o > 1 {
			dst = orient(dst, o)
			if o >= 5 {
				width, height = height, width
			}
		}
	}
	return &loadedImage{width: width, height: height, pixels: dst}, nil
}

func scaled(n int, scale float64) int {
	return max(int(float64(n)*scale+0.5), 1)
}

// scaleOnWhite は src を w×h に縮め、透明な部分を白で塗る。
// Web の画像は白い背景を想定していることが多く、暗い端末では見えなくなるため。
func scaleOnWhite(src image.Image, w, h int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	if src.Bounds().Dx() == w && src.Bounds().Dy() == h {
		draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Over)
	} else {
		draw.BiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	}
	return dst
}

// jpegOrientation は Exif の向き（1〜8）を返す。スマートフォンの縦の写真は、横向きのデータに
// 向きの指定を付けたものが多い。読み取れなければ 1（そのまま）を返す。
func jpegOrientation(b []byte) int {
	for i := 2; i+4 <= len(b) && b[i] == 0xff; {
		marker, size := b[i+1], int(binary.BigEndian.Uint16(b[i+2:]))
		if marker == 0xda || size < 2 || i+2+size > len(b) { // SOS より後ろは画素データ
			break
		}
		seg := b[i+4 : i+2+size]
		i += 2 + size
		if marker != 0xe1 || !bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
			continue
		}
		tiff := seg[6:]
		if len(tiff) < 8 {
			break
		}
		var order binary.ByteOrder = binary.LittleEndian
		if tiff[0] == 'M' {
			order = binary.BigEndian
		}
		ifd := int64(order.Uint32(tiff[4:]))
		if ifd+2 > int64(len(tiff)) {
			break
		}
		entries := tiff[ifd+2:]
		for n := int(order.Uint16(tiff[ifd:])); n > 0 && len(entries) >= 12; n-- {
			if order.Uint16(entries) == 0x0112 {
				if o := int(order.Uint16(entries[8:])); o >= 1 && o <= 8 {
					return o
				}
				return 1
			}
			entries = entries[12:]
		}
		break
	}
	return 1
}

// orient は Exif の向き o に従って回転・反転する。
func orient(src *image.RGBA, o int) *image.RGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range h {
		for x := range w {
			var dx, dy int
			switch o {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			default:
				dx, dy = x, y
			}
			copy(dst.Pix[dst.PixOffset(dx, dy):][:4], src.Pix[src.PixOffset(x, y):][:4])
		}
	}
	return dst
}

// imageResult は裏で取得した画像。img が nil なら表示できなかった。
type imageResult struct {
	url string
	img *loadedImage
}

// imageLoader は1ページ分の画像を裏で取得する。別のページへ移るときは作り直す。
type imageLoader struct {
	fetcher *Fetcher
	decoded *decodedImageCache
	page    *url.URL // 画像を載せているページ
	usePNG  bool
	reload  bool
	ctx     context.Context
	cancel  context.CancelFunc
	slots   chan struct{}
	notify  func() // 結果が届いたことを UI に知らせる。別の goroutine から呼ぶ

	mu      sync.Mutex
	results []imageResult
}

func newImageLoader(f *Fetcher, decoded *decodedImageCache, page *url.URL, usePNG, reload bool, notify func()) *imageLoader {
	ctx, cancel := context.WithCancel(context.Background())
	return &imageLoader{
		fetcher: f,
		decoded: decoded,
		page:    page,
		usePNG:  usePNG,
		reload:  reload,
		ctx:     ctx,
		cancel:  cancel,
		slots:   make(chan struct{}, imageWorkers),
		notify:  notify,
	}
}

// load は urls を先頭から順に、同時に imageWorkers 件まで取得し始める。待たずに戻る。
func (l *imageLoader) load(urls []string) {
	go func() {
		for _, u := range urls {
			select {
			case l.slots <- struct{}{}:
			case <-l.ctx.Done():
				return
			}
			go func() {
				defer func() { <-l.slots }()
				l.fetch(u)
			}()
		}
	}()
}

func (l *imageLoader) fetch(u string) {
	key := l.fetcher.imageCacheKey(u, l.page) // 応答で Cookie が変わる前に求める
	var img *loadedImage
	body, err := l.fetcher.fetchImage(l.ctx, u, l.page, l.reload)
	if err == nil {
		img, err = l.decode(body)
	}
	if l.ctx.Err() != nil {
		return
	}
	if err != nil {
		img = nil // 本文では説明の文字だけにする
	} else {
		l.decoded.put(key, l.usePNG, img)
	}
	l.mu.Lock()
	l.results = append(l.results, imageResult{u, img})
	l.mu.Unlock()
	l.notify()
}

func (l *imageLoader) decode(body []byte) (*loadedImage, error) {
	decodeMu.Lock()
	defer decodeMu.Unlock()
	if err := l.ctx.Err(); err != nil {
		return nil, err
	}
	img, err := decodeImage(body)
	if err != nil || !l.usePNG {
		return img, err
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img.pixels); err != nil {
		return nil, err
	}
	img.png, img.pixels = buf.Bytes(), nil // 送るのは PNG だけなので、画素は残さない
	return img, nil
}

// take は届いた画像を取り出す。
func (l *imageLoader) take() []imageResult {
	l.mu.Lock()
	defer l.mu.Unlock()
	r := l.results
	l.results = nil
	return r
}
