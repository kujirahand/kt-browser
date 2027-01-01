package app

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"mime/multipart"
	"net/textproto"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// maxUploadBytes は1回に送信するファイルの合計の上限。内容をメモリに置いて送るため。
const maxUploadBytes = 100 << 20

var (
	errNotFile        = i18n.Error("通常のファイルではありません")
	errUploadTooLarge = i18n.Error("送信するファイルの合計が 100 MB を超えています")
)

// editFile はファイルの欄で、ファイルの場所を入力する編集行を開く。
func (a *App) editFile(number int, ref core.FieldRef, f *core.Field) {
	a.enterInput(modeField)
	if a.mode != modeField {
		return
	}
	a.editing, a.editLabel = ref, fmt.Sprintf("F%d %s", number, f.DisplayName())
	a.input = []rune(a.formValues[ref].File)
	a.cursor = len(a.input)
	a.setStatus(i18n.T("ファイルのパスを入力（空にすると選択を解除）、Enter で確定"))
}

// chooseFile は欄で送信するファイルを text の場所のものにする。送信はしない。text が空なら選択をやめる。
// 読めないファイルなら、今の選択のままにする。
func (a *App) chooseFile(ref core.FieldRef, f *core.Field, text string) {
	file := ""
	if strings.TrimSpace(text) != "" {
		var err error
		if file, err = findUpload(text); err == nil {
			err = checkUpload(file)
		}
		if err != nil {
			a.setError(i18n.T("ファイルを読み取れません: %s", fileErrorReason(err)))
			return
		}
	}
	if a.formValues == nil {
		a.formValues = core.FormValues{}
	}
	a.formValues.Set(a.page.Forms, ref, core.FieldValue{File: file})
	if file == "" {
		a.setStatus(i18n.T("%s のファイルの選択を解除しました", f.DisplayName()))
	} else {
		a.setStatus(i18n.T("%s のファイルを選びました（まだ送信していません）", f.DisplayName()))
	}
	a.rerender()
}

// findUpload は入力からファイルの場所を決める。端末にファイルをドラッグすると "'a b.txt'" や "a\ b.txt" の形で入るので、
// そのままの名前のファイルがなければ、引用符などを外して探す。
func findUpload(text string) (string, error) {
	candidates := []string{text, strings.TrimSpace(text)}
	s := candidates[1]
	if n := len(s); n >= 2 && s[0] == s[n-1] && (s[0] == '\'' || s[0] == '"') {
		candidates = append(candidates, s[1:n-1])
	} else if runtime.GOOS != "windows" {
		var b strings.Builder
		escaped := false
		for _, r := range s {
			if escaped = r == '\\' && !escaped; !escaped {
				b.WriteRune(r)
			}
		}
		candidates = append(candidates, b.String())
	}
	var first error
	for _, c := range candidates {
		expanded, ok := expandHomeDir(c)
		if !ok || expanded == "" {
			continue
		}
		full, err := filepath.Abs(expanded)
		if err == nil {
			if _, err = os.Stat(full); err == nil {
				return full, nil
			}
		}
		if first == nil {
			first = err
		}
	}
	if first == nil {
		first = fs.ErrNotExist
	}
	return "", first
}

// checkUpload は、file が読める通常のファイルかどうかを調べる。
func checkUpload(file string) error {
	f, _, err := openUpload(file)
	if err != nil {
		return err
	}
	return f.Close()
}

func openUpload(file string) (*os.File, int64, error) {
	info, err := os.Stat(file) // 名前付きパイプは、開くだけで止まることがあるので先に調べる
	if err != nil {
		return nil, 0, err
	}
	if !info.Mode().IsRegular() {
		return nil, 0, errNotFile
	}
	if info.Size() > maxUploadBytes {
		return nil, 0, errUploadTooLarge
	}
	f, err := os.Open(file)
	return f, info.Size(), err
}

// fileErrorReason は err の理由だけを返す。欄の値をエラーに出さない決まりなので、ファイルの場所は除く。
func fileErrorReason(err error) string {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		err = pathErr.Err
	}
	return err.Error()
}

var partNameEscaper = strings.NewReplacer("\r", "%0D", "\n", "%0A", `"`, "%22")

// multipartBody は parts を multipart/form-data の本文にする。サーバーにはファイル名だけを知らせ、フォルダーは知らせない。
func multipartBody(parts []core.FormPart) (body, contentType string, err error) {
	var b strings.Builder
	w := multipart.NewWriter(&b)
	left := int64(maxUploadBytes)
	for _, p := range parts {
		disposition := `form-data; name="` + partNameEscaper.Replace(p.Name) + `"`
		header := textproto.MIMEHeader{}
		if p.IsFile {
			name, kind := "", "application/octet-stream"
			if p.File != "" {
				name = filepath.Base(p.File)
				if k := mime.TypeByExtension(filepath.Ext(name)); k != "" {
					kind = k
				}
			}
			disposition += `; filename="` + partNameEscaper.Replace(name) + `"`
			header.Set("Content-Type", kind)
		}
		header.Set("Content-Disposition", disposition)
		out, err := w.CreatePart(header)
		if err != nil {
			return "", "", err
		}
		if !p.IsFile {
			_, _ = io.WriteString(out, p.Value)
			continue
		}
		if p.File == "" {
			continue
		}
		n, err := copyUpload(out, &b, p.File, left)
		if err != nil {
			return "", "", i18n.Errorf("ファイルを読み取れないため送信を中止しました: %s", fileErrorReason(err))
		}
		left -= n
	}
	if err := w.Close(); err != nil {
		return "", "", err
	}
	return b.String(), w.FormDataContentType(), nil
}

// copyUpload は file の内容を out に書く。limit バイトを超えたらエラーにする。b は out の書き込み先。
func copyUpload(out io.Writer, b *strings.Builder, file string, limit int64) (int64, error) {
	f, size, err := openUpload(file)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	b.Grow(int(size) + 1024)
	n, err := io.Copy(out, io.LimitReader(f, limit+1))
	if err == nil && n > limit {
		err = errUploadTooLarge
	}
	return n, err
}
