package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestDownloadFilename(t *testing.T) {
	for _, tc := range []struct {
		disp, rawurl, ct, want string
	}{
		{`attachment; filename="archive.zip"`, "https://h.test/dl", "application/zip", "archive.zip"},
		{`attachment; filename*=UTF-8''%E7%94%BB%E5%83%8F.png`, "https://h.test/dl", "image/png", "画像.png"},
		{`attachment; filename="../../etc/passwd"`, "https://h.test/dl", "application/octet-stream", "passwd"},
		{`attachment; filename="..\\evil.exe"`, "https://h.test/dl", "application/octet-stream", "evil.exe"},
		{`attachment; filename=".bashrc"`, "https://h.test/dl", "text/plain", "bashrc"},
		{`attachment; filename="a<b>c:d|e?f*g.txt"`, "https://h.test/dl", "text/plain", "a_b_c_d_e_f_g.txt"},
		{`attachment; filename=".."`, "https://h.test/files/photo.jpg", "image/jpeg", "photo.jpg"},
		{"", "https://h.test/files/release.tar.gz?v=1", "application/gzip", "release.tar.gz"},
		{"", "https://h.test/", "image/png", "download.png"},
		{"", "https://h.test/", "application/zip", "download.zip"},
		{"", "https://h.test/", "application/octet-stream", "download"},
	} {
		if got := downloadFilename(tc.disp, tc.rawurl, tc.ct); got != tc.want {
			t.Errorf("downloadFilename(%q, %q, %q) = %q, want %q", tc.disp, tc.rawurl, tc.ct, got, tc.want)
		}
	}
	// 長すぎるファイル名は拡張子を保って切り詰める
	long := strings.Repeat("あ", 100) + ".zip"
	got := sanitizeFilename(long)
	if len(got) > 200 || !strings.HasSuffix(got, ".zip") {
		t.Errorf("長いファイル名の結果が不正: len=%d, %q", len(got), got)
	}
}

func TestFetcherDownload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/file.zip":
			w.Header().Set("Content-Type", "application/zip")
			w.Write([]byte("PK\x03\x04dummy-zip"))
		case "/named":
			w.Header().Set("Content-Disposition", `attachment; filename="report.pdf"`)
			w.Header().Set("Content-Type", "application/pdf")
			w.Write([]byte("%PDF-1.4"))
		case "/big":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Write([]byte(strings.Repeat("x", 100)))
		case "/missing":
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	f := NewFetcher()

	// 通常ダウンロードと同名ファイルの連番
	res1, err := f.Download(context.Background(), srv.URL+"/file.zip", dir)
	if err != nil {
		t.Fatalf("Download 1: %v", err)
	}
	if res1.Name != "file.zip" || res1.Size != int64(len("PK\x03\x04dummy-zip")) {
		t.Fatalf("res1 = %+v", res1)
	}
	data, err := os.ReadFile(res1.Path)
	if err != nil || string(data) != "PK\x03\x04dummy-zip" {
		t.Fatalf("saved data = %q, %v", data, err)
	}
	res2, err := f.Download(context.Background(), srv.URL+"/file.zip", dir)
	if err != nil {
		t.Fatalf("Download 2: %v", err)
	}
	if res2.Name != "file (1).zip" {
		t.Errorf("2回目のファイル名 = %q, want %q", res2.Name, "file (1).zip")
	}

	// Content-Disposition のファイル名
	res3, err := f.Download(context.Background(), srv.URL+"/named", dir)
	if err != nil || res3.Name != "report.pdf" {
		t.Fatalf("named download = %+v, %v", res3, err)
	}

	// サイズ上限を超えたら失敗し、不完全なファイルを残さない
	f.MaxDownloadSize = 10
	if _, err := f.Download(context.Background(), srv.URL+"/big", dir); err == nil {
		t.Fatal("上限超過をエラーにしなかった")
	}
	if _, err := os.Stat(filepath.Join(dir, "big")); !os.IsNotExist(err) {
		t.Errorf("上限超過で不完全なファイルが残った: %v", err)
	}
	f.MaxDownloadSize = 0

	// 404 ではファイルを作らない
	if _, err := f.Download(context.Background(), srv.URL+"/missing", dir); err == nil {
		t.Fatal("404 をエラーにしなかった")
	}
	if _, err := os.Stat(filepath.Join(dir, "missing")); !os.IsNotExist(err) {
		t.Errorf("404 でファイルが作られた: %v", err)
	}

	// 認証情報を含む URL は送信関門で拒否する
	if _, err := f.Download(context.Background(), srv.URL+"/user:secret@host", dir); err == nil {
		t.Fatal("認証情報を含む URL を拒否しなかった")
	}
}

func TestAppDownloadCommandAndConfirm(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte(`<p><a href="/a.zip">zip</a> <a href="/img.png">png</a> <a href="/att">att</a></p>`))
		case "/a.zip":
			w.Header().Set("Content-Type", "application/zip")
			w.Write([]byte("zipdata"))
		case "/img.png":
			w.Header().Set("Content-Type", "image/png")
			w.Write([]byte("\x89PNG\r\n\x1a\n"))
		case "/att":
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Content-Disposition", `attachment; filename="saved.html"`)
			w.Write([]byte("<h1>hi</h1>"))
		}
	}))
	defer srv.Close()

	a, _ := newTestApp(t, 80, 12)
	dir := t.TempDir()
	a.downloadDir = dir
	a.open(srv.URL + "/")

	// :download 1 でリンク 01 を直接保存
	a.execCommand(":download 1")
	if a.statusErr || !strings.Contains(a.status, "a.zip") {
		t.Fatalf(":download 1 status = %q (err=%v)", a.status, a.statusErr)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "a.zip")); err != nil || string(got) != "zipdata" {
		t.Fatalf("a.zip = %q, %v", got, err)
	}

	// :dl URL で直接保存
	a.execCommand(":dl " + srv.URL + "/img.png")
	if a.statusErr || !strings.Contains(a.status, "img.png") {
		t.Fatalf(":dl URL status = %q (err=%v)", a.status, a.statusErr)
	}

	// 未対応 Content-Type のリンクを開くと確認モードになり、y で保存される
	a.follow(2)
	if a.mode != modeConfirm || a.pendingDownload != srv.URL+"/img.png" {
		t.Fatalf("mode = %v, pendingDownload = %q", a.mode, a.pendingDownload)
	}
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, 'y', tcell.ModNone))
	if a.mode != modeView || a.statusErr || !strings.Contains(a.status, "img (1).png") {
		t.Fatalf("確認後: mode=%v, status=%q (err=%v)", a.mode, a.status, a.statusErr)
	}

	// Content-Disposition: attachment のリンクも確認モードになり、n で取り消される
	a.follow(3)
	if a.mode != modeConfirm || a.pendingDownload != srv.URL+"/att" {
		t.Fatalf("attachment: mode=%v, pendingDownload=%q", a.mode, a.pendingDownload)
	}
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, 'n', tcell.ModNone))
	if a.mode != modeView || a.statusErr {
		t.Fatalf("取り消し後: mode=%v, status=%q (err=%v)", a.mode, a.status, a.statusErr)
	}
	if _, err := os.Stat(filepath.Join(dir, "saved.html")); !os.IsNotExist(err) {
		t.Errorf("取り消したのにファイルが作られた: %v", err)
	}

	// 設定ファイルの [ui] download_dir を読み込める
	cfg := filepath.Join(t.TempDir(), "config.toml")
	custom := filepath.Join(t.TempDir(), "custom-dl")
	writeFile(t, cfg, "[ui]\ndownload_dir = "+quoteTOML(custom)+"\n")
	a.bookmarks.path = cfg
	a.loadDownloadDir()
	if a.downloadDir != custom {
		t.Errorf("downloadDir = %q, want %q", a.downloadDir, custom)
	}
}

func quoteTOML(s string) string {
	return `"` + strings.ReplaceAll(s, `\`, `\\`) + `"`
}
