package main

import (
	"io"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/kujirahand/kt-browser/internal/app"
	"github.com/kujirahand/kt-browser/internal/core"
)

// runWithStderr は run を実行し、終了コードと標準エラー出力を返す。
func runWithStderr(t *testing.T, args []string) (int, string) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = w
	defer func() { os.Stderr = stderr }()
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	code := run(args)
	w.Close()
	return code, <-done
}

// TestRunRejectsLongURL はレビュー46回目の指摘の回帰テスト。起動引数にも入力欄と同じ長さ上限を適用する。
func TestRunRejectsLongURL(t *testing.T) {
	limit := strconv.Itoa(app.MaxInputRunes)
	// 文字数（バイト数ではない）で数える。"あ" は全角の「あ」。
	for _, arg := range []string{
		"https://example.com/" + strings.Repeat("a", app.MaxInputRunes),
		strings.Repeat("あ", app.MaxInputRunes+1),
	} {
		code, stderr := runWithStderr(t, []string{arg})
		if code != 2 || !strings.Contains(stderr, limit) {
			t.Errorf("run(%d runes) = %d, stderr %q; want 2 and length error", len([]rune(arg)), code, stderr)
		}
	}
	// ちょうど上限の長さは長さでは拒否しない（NormalizeInput のエラーで終わる）。
	for _, arg := range []string{
		"mailto:" + strings.Repeat("a", app.MaxInputRunes-len("mailto:")),
		"mailto:" + strings.Repeat("あ", app.MaxInputRunes-len("mailto:")),
	} {
		_, err := core.NormalizeInput(arg, nil)
		if err == nil {
			t.Fatalf("NormalizeInput(%d runes) succeeded", len([]rune(arg)))
		}
		code, stderr := runWithStderr(t, []string{arg})
		if want := "ktb: " + err.Error() + "\n"; code != 2 || stderr != want {
			t.Errorf("run(%d runes) = %d, stderr %q; want 2 and %q", len([]rune(arg)), code, stderr, want)
		}
	}
}

func TestInvalidFlagDoesNotExposePassword(t *testing.T) {
	code, stderr := runWithStderr(t, []string{"--no-images=https://user:secret@example.test/"})
	if code != 2 || stderr == "" || strings.Contains(stderr, "secret") {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
}

// TestRunVersion は、インストーラーが動作確認に使う --version が端末なしで成功することを確かめる。
func TestRunVersion(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = stdout }()
	version = "v1.2.3"
	defer func() { version = "" }()
	code := run([]string{"--version"})
	w.Close()
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if want := "kt-browser v1.2.3\n"; code != 0 || string(out) != want {
		t.Errorf("run(--version) = %d, %q; want 0, %q", code, out, want)
	}
}

func TestRunHelpIncludesNoCache(t *testing.T) {
	code, stderr := runWithStderr(t, []string{"--help"})
	if code != 0 || !strings.Contains(stderr, "-no-cache") {
		t.Errorf("run(--help) = %d, %q", code, stderr)
	}
}
