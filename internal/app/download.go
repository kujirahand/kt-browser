package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// DownloadResult はダウンロードして保存したファイルの情報。
type DownloadResult struct {
	Path string
	Name string
	Size int64
}

// Download は rawurl のファイルを dir へ保存する。既存ファイルは上書きせず、連番を付ける。
// 送信関門と Cookie ルールを通すため、通信は Fetcher.request を使う。
func (f *Fetcher) Download(ctx context.Context, rawurl, dir string) (*DownloadResult, error) {
	if dir == "" {
		return nil, i18n.Error("保存先フォルダーが決まりません")
	}
	timeout := f.DownloadTimeout
	if timeout <= 0 {
		timeout = DefaultDownloadTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	resp, tracker, err := f.request(ctx, rawurl, "", downloadAccept, nil, cookieRule{}, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	limit := f.MaxDownloadSize
	if limit <= 0 {
		limit = DefaultMaxDownloadSize
	}
	if resp.ContentLength > limit {
		return nil, i18n.Errorf("%w（%d バイト、上限 %d バイト）", ErrDownloadTooLarge, resp.ContentLength, limit)
	}

	finalURL := tracker.lastURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	name := downloadFilename(resp.Header.Get("Content-Disposition"), finalURL, resp.Header.Get("Content-Type"))

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	file, dst, err := createUniqueFile(dir, name)
	if err != nil {
		return nil, err
	}

	written, copyErr := io.Copy(file, io.LimitReader(resp.Body, limit+1))
	closeErr := file.Close()
	if written > limit {
		_ = os.Remove(dst)
		return nil, i18n.Errorf("%w（上限 %d バイト）", ErrDownloadTooLarge, limit)
	}
	if copyErr != nil {
		_ = os.Remove(dst)
		return nil, copyErr
	}
	if err := ctx.Err(); err != nil {
		_ = os.Remove(dst)
		return nil, err
	}
	if closeErr != nil {
		_ = os.Remove(dst)
		return nil, closeErr
	}
	return &DownloadResult{
		Path: dst,
		Name: filepath.Base(dst),
		Size: written,
	}, nil
}

// loadDownloadDir は設定ファイルの [ui] download_dir を読み込む。未指定なら ~/Downloads を使う。
func (a *App) loadDownloadDir() {
	if src, err := a.bookmarks.read(a.bookmarks.path); err == nil {
		if dir, err := core.ParseDownloadDir(src); err == nil && dir != "" {
			if expanded, ok := expandHomeDir(dir); ok {
				a.downloadDir = expanded
				return
			}
		}
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		a.downloadDir = filepath.Join(home, "Downloads")
	}
}

func expandHomeDir(p string) (string, bool) {
	if p == "~" {
		home, err := os.UserHomeDir()
		return home, err == nil && home != ""
	}
	if rest, ok := strings.CutPrefix(p, "~"); ok && rest != "" && (rest[0] == '/' || rest[0] == '\\') {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return "", false
		}
		return filepath.Join(home, rest[1:]), true
	}
	return p, true
}

// downloadCommand は :download（:dl）コマンドを実行する。
func (a *App) downloadCommand(cmd core.Command) {
	var target string
	switch {
	case cmd.URL != "":
		lower := strings.ToLower(cmd.URL)
		if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
			a.setError(i18n.T("http:// か https:// で始まる URL かリンク番号を指定してください"))
			return
		}
		resolved, err := core.ResolveInput(cmd.URL, nil)
		if err != nil {
			a.setError(err.Error())
			return
		}
		if resolved.Search || resolved.URL == "" {
			a.setError(i18n.T("http:// か https:// で始まる URL かリンク番号を指定してください"))
			return
		}
		if resolved.Confirm {
			a.setError(i18n.T("認証情報を含む可能性がある URL はダウンロードできません"))
			return
		}
		target = resolved.URL
	case cmd.Link > 0:
		if a.page == nil || cmd.Link > len(a.page.Links) {
			a.setError(i18n.T("リンク番号 %02d はありません", cmd.Link))
			return
		}
		target = a.page.Links[cmd.Link-1].URL
	case a.res != nil:
		target = a.res.FinalURL
	default:
		a.setError(i18n.T("ページがありません"))
		return
	}
	if _, builtin := builtinName(target); builtin {
		a.setError(i18n.T("KTB に組み込まれたページはダウンロードできません"))
		return
	}
	a.downloadURL(target)
}

// confirmDownload は未対応の Content-Type や attachment 応答をダウンロードするか利用者に確認する。
func (a *App) confirmDownload(target string) {
	a.leaveInput()
	a.pendingDownload = target
	if !a.inputFits(modeConfirm) {
		a.setError(i18n.T("画面の%sが足りず確認できないためダウンロードしません", a.inputMissingDimension(modeConfirm)))
		a.leaveInput()
		return
	}
	a.mode = modeConfirm
	a.setStatus("")
}

// downloadURL は target をダウンロードして保存し、結果を状態欄に表示する。
func (a *App) downloadURL(target string) {
	a.setStatus(i18n.T("ダウンロード中（Esc で中止）: %s", displayURL(target)))
	a.draw()
	f, dir := a.fetcher, a.downloadDir
	res, err, ok := awaitTask(a, func(ctx context.Context) (*DownloadResult, error) {
		return f.Download(ctx, target, dir)
	})
	if !ok {
		a.setStatus(i18n.T("ダウンロードを中止しました"))
		return
	}
	if err != nil {
		a.setError(i18n.T("ダウンロード失敗: %s", redactURLPasswords(err.Error())))
		return
	}
	a.setStatus(i18n.T("保存しました: %s（%s）", res.Name, formatBytes(res.Size)))
}

// downloadFilename は Content-Disposition・URL・Content-Type から安全なファイル名を決める。
func downloadFilename(disposition, rawurl, contentType string) string {
	if disposition != "" {
		if _, params, err := mime.ParseMediaType(disposition); err == nil {
			if name := sanitizeFilename(params["filename"]); name != "" {
				return name
			}
		}
	}
	if u, err := url.Parse(rawurl); err == nil && u.Path != "" && !strings.HasSuffix(u.Path, "/") {
		if base := path.Base(u.Path); base != "" && base != "." && base != "/" {
			if name := sanitizeFilename(base); name != "" {
				return name
			}
		}
	}
	return "download" + extForMediaType(contentType)
}

// sanitizeFilename はディレクトリ区切り・制御文字・禁止文字を除いた安全なファイル名を返す。
// 空や "." / ".." しか残らなければ空文字を返す。
func sanitizeFilename(raw string) string {
	// POSIX では "\" もパス区切りになりうるため、両方とも最後の要素だけを取る
	if i := strings.LastIndexAny(raw, "/\\"); i >= 0 {
		raw = raw[i+1:]
	}
	var b strings.Builder
	for _, r := range raw {
		switch {
		case r < 0x20 || r == 0x7f || unicode.Is(unicode.Cf, r):
			b.WriteByte('_')
		case strings.ContainsRune(`<>:"/\|?*`, r):
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	// 先頭の "." を除き、隠しファイルや ".." を作らせない
	name := strings.TrimLeft(strings.TrimSpace(b.String()), ".")
	name = strings.TrimRight(name, " .")
	if name == "" {
		return ""
	}
	const maxFilenameBytes = 200
	if len(name) > maxFilenameBytes {
		ext := path.Ext(name)
		if len(ext) > 32 {
			ext = ""
		}
		stem := name[:len(name)-len(ext)]
		limit := maxFilenameBytes - len(ext)
		for len(stem) > limit {
			// UTF-8 の途中で切らないよう、最後のルーンを1つずつ削る
			_, size := lastRune(stem)
			stem = stem[:len(stem)-size]
		}
		name = stem + ext
	}
	return name
}

func lastRune(s string) (rune, int) {
	if s == "" {
		return 0, 0
	}
	for i := len(s) - 1; i >= 0; i-- {
		if (s[i] & 0xc0) != 0x80 {
			return rune(s[i]), len(s) - i
		}
	}
	return rune(s[0]), 1
}

func extForMediaType(ct string) string {
	switch mediaType(ct) {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "application/zip":
		return ".zip"
	case "application/pdf":
		return ".pdf"
	case "application/gzip":
		return ".gz"
	case "text/html", "application/xhtml+xml":
		return ".html"
	case "text/plain":
		return ".txt"
	default:
		return ""
	}
}

// createUniqueFile は dir に name で新しいファイルを作る。同名があれば "name (1).ext" のように連番を付ける。
func createUniqueFile(dir, name string) (*os.File, string, error) {
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if stem == "" {
		stem, ext = name, ""
	}
	for i := 0; i < 10000; i++ {
		candidate := name
		if i > 0 {
			candidate = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}
		full := filepath.Join(dir, candidate)
		f, err := os.OpenFile(full, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			return f, full, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, "", err
		}
	}
	return nil, "", i18n.Error("同じ名前のファイルが多すぎるため保存できません")
}

func formatBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}
