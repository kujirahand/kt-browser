package app

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kujirahand/kt-browser/internal/core"
)

const uploadForm = `<form method=post enctype="multipart/form-data" action="%s"><input name=q value='a"b'><input type=file name=up value=/etc/passwd><button>送る</button></form>`

// newUploadApp は、受け取ったフォームを got に記録するサーバーのページを開いた App を作る。
func newUploadApp(t *testing.T, action string) (a *App, got *[]string) {
	t.Helper()
	got = &[]string{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprintf(w, uploadForm, action)
			return
		}
		if r.URL.Path == "/307" {
			http.Redirect(w, r, "/up", http.StatusTemporaryRedirect)
			return
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			*got = append(*got, err.Error())
			return
		}
		line := "q=" + r.PostForm.Get("q")
		for _, h := range r.MultipartForm.File["up"] {
			f, _ := h.Open()
			b, _ := io.ReadAll(f)
			f.Close()
			line += fmt.Sprintf(" %s %s %q", h.Header.Get("Content-Disposition"), h.Header.Get("Content-Type"), b)
		}
		*got = append(*got, line)
	}))
	t.Cleanup(s.Close)
	a, _ = newTestApp(t, 100, 20)
	a.visit(core.Target{URL: s.URL + "/"})
	return a, got
}

func TestUpload(t *testing.T) {
	for _, action := range []string{"/up", "/307"} {
		a, got := newUploadApp(t, action)
		dir := t.TempDir()
		file := filepath.Join(dir, "画像 1.png")
		writeFile(t, file, "\x89PNG\r\n\x00中身")

		// 欄を操作してパスを入力する。選んだだけでは送信しない
		a.activateField(2)
		if a.mode != modeField || string(a.input) != "" {
			t.Fatalf("mode = %v, input = %q", a.mode, string(a.input))
		}
		typeText(a, file)
		pressKey(a, 13)
		if a.statusErr || len(*got) != 0 || !strings.Contains(a.page.Lines[0].Text, "F2up: 画像 1.png") {
			t.Fatalf("status = %q, %q, 送信 %v", a.status, a.page.Lines[0].Text, *got)
		}
		if strings.Contains(a.status, dir) {
			t.Errorf("状態欄に場所を出した: %q", a.status)
		}
		command(a, "submit")
		want := `q=a"b form-data; name="up"; filename="画像 1.png" image/png "\x89PNG\r\n\x00中身"`
		if len(*got) != 1 || (*got)[0] != want {
			t.Errorf("%s:\n got %v\nwant %s", action, *got, want)
		}
	}
}

func TestUploadClearAndEmpty(t *testing.T) {
	a, got := newUploadApp(t, "/up")
	file := filepath.Join(t.TempDir(), "a.bin")
	writeFile(t, file, "x")
	command(a, "fill F2 "+file)
	if a.statusErr || !strings.Contains(a.page.Lines[0].Text, "a.bin") {
		t.Fatalf("status = %q, %q", a.status, a.page.Lines[0].Text)
	}
	a.activateField(2)
	if string(a.input) != file { // 今の選択から直せる
		t.Errorf("input = %q", string(a.input))
	}
	a.input, a.cursor = nil, 0
	a.submitInput()
	if a.statusErr || !strings.Contains(a.page.Lines[0].Text, "（ファイル未選択）") {
		t.Errorf("解除 = %q, %q", a.status, a.page.Lines[0].Text)
	}
	command(a, "submit")
	if len(*got) != 1 || (*got)[0] != `q=a"b` {
		t.Errorf("%v", *got)
	}
	// ブラウザーと同じく、選んでいない欄も空のファイルとして送る（Go のサーバーは、これをファイルとして数えない）
	body, _, err := multipartBody([]core.FormPart{{Name: "up", IsFile: true}})
	if err != nil || !strings.Contains(body, "name=\"up\"; filename=\"\"\r\nContent-Type: application/octet-stream\r\n\r\n\r\n") {
		t.Errorf("%q, %v", body, err)
	}
}

func TestUploadUnreadable(t *testing.T) {
	a, got := newUploadApp(t, "/up")
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	writeFile(t, file, "x")
	command(a, "fill F2 "+file)
	for _, bad := range []string{filepath.Join(dir, "none"), dir} { // 選べないものを入れても、前の選択を残す
		command(a, "fill F2 "+bad)
		if !a.statusErr || strings.Contains(a.status, dir) || !strings.Contains(a.page.Lines[0].Text, "a.txt") {
			t.Errorf("%s: %q, %q", bad, a.status, a.page.Lines[0].Text)
		}
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	command(a, "submit")
	if len(*got) != 0 || !a.statusErr || !strings.Contains(a.status, "送信を中止しました") || strings.Contains(a.status, dir) {
		t.Errorf("status = %q, 送信 %v", a.status, *got)
	}
}

func TestUploadTooLarge(t *testing.T) {
	dir := t.TempDir()
	var parts []core.FormPart
	for i := range 2 { // 中身のない大きなファイル。1つずつは上限の内側で、合計が超える
		file := filepath.Join(dir, fmt.Sprint(i))
		writeFile(t, file, "")
		if err := os.Truncate(file, maxUploadBytes/2+1); err != nil {
			t.Fatal(err)
		}
		parts = append(parts, core.FormPart{Name: "f", IsFile: true, File: file})
	}
	if _, _, err := multipartBody(parts[:1]); err != nil {
		t.Error(err)
	}
	if _, _, err := multipartBody(parts); err == nil {
		t.Error("合計の上限を超えても送信する")
	}
}

func TestFindUpload(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "a b.txt")
	writeFile(t, plain, "x")
	inputs := []string{plain, " " + plain + " ", "'" + plain + "'", `"` + plain + `"`}
	if runtime.GOOS != "windows" {
		inputs = append(inputs, strings.ReplaceAll(plain, " ", `\ `))
		odd := filepath.Join(dir, `c\d'`)
		writeFile(t, odd, "x")
		if got, err := findUpload(odd); err != nil || got != odd {
			t.Errorf("%q = %q, %v", odd, got, err)
		}
	}
	for _, in := range inputs {
		if got, err := findUpload(in); err != nil || got != plain {
			t.Errorf("%q = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"''", `\`, dir + "/none"} {
		if got, err := findUpload(in); err == nil && checkUpload(got) == nil {
			t.Errorf("%q = %q", in, got)
		}
	}
}

func TestMultipartEscapes(t *testing.T) {
	body, _, err := multipartBody([]core.FormPart{{Name: "a\"\r\nX-Evil: 1", Value: "v"}})
	if err != nil || !strings.Contains(body, `name="a%22%0D%0AX-Evil: 1"`) {
		t.Errorf("%q, %v", body, err)
	}
}
