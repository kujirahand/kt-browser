// Package tests は、ビルドした ktb を起動して、コマンド全体の動作を確かめる。
package tests

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/kujirahand/kt-browser/internal/app"
	"github.com/kujirahand/kt-browser/internal/core"
	"github.com/kujirahand/kt-browser/internal/testenv"
)

// binary はテスト対象の ktb のパス。main パッケージは import できないので、ビルドして起動する。
var binary string

func TestMain(m *testing.M) {
	os.Exit(buildAndRun(m))
}

// buildAndRun を TestMain と分けるのは、os.Exit の前に defer で一時フォルダーを消すため。
func buildAndRun(m *testing.M) int {
	dir, err := os.MkdirTemp("", "ktb-test-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	// Windows では .exe がないと起動できない。ほかの OS では付いていても差し支えない
	binary = filepath.Join(dir, "ktb.exe")
	// -X は scripts/build-release.sh と同じ指定。変数名が変わって埋め込めなくなったら気づけるようにする
	args := []string{"build", "-ldflags", "-X main.version=v1.2.3", "-o", binary}
	// go test -race のときは同じ -race でビルドし、コンパイル済みの依存を使い回す。そろえないと依存をすべて
	// コンパイルし直し、その負荷で、並行して動くほかのパッケージの処理時間のテストが上限を超えることがある
	if testenv.RaceEnabled() {
		args = append(args, "-race")
	}
	build := exec.Command("go", append(args, "..")...)
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "ビルドに失敗: %v\n%s", err, out)
		return 1
	}
	return m.Run()
}

// runKTB は ktb を起動し、終了コード・標準出力・標準エラー出力を返す。
func runKTB(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	return runKTBWithStdin(t, nil, args...)
}

// runKTBWithStdin は標準入力 stdin を渡して ktb を起動し、終了コード・標準出力・標準エラー出力を返す。
func runKTBWithStdin(t *testing.T, stdin []byte, args ...string) (int, string, string) {
	t.Helper()
	// go test は、ここで参照したファイルが変わると結果を使い回さない。main.go は import していないので、
	// 参照しておかないと、変更してもキャッシュされた古い結果が出る
	if _, err := os.Stat("../main.go"); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, args...)
	// 利用者の設定ファイルや環境の言語に左右されないよう、原文の日本語にそろえる
	cmd.Env = append(os.Environ(), "KTB_CONFIG_FILE="+os.DevNull, "LANGUAGE=ja")
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()
}

// TestRunRejectsLongURL はレビュー46回目の指摘の回帰テスト。起動引数にも入力欄と同じ長さ上限を適用する。
func TestRunRejectsLongURL(t *testing.T) {
	limit := strconv.Itoa(app.MaxInputRunes)
	// 文字数（バイト数ではない）で数える。"あ" は全角の「あ」。
	for _, arg := range []string{
		"https://example.com/" + strings.Repeat("a", app.MaxInputRunes),
		strings.Repeat("あ", app.MaxInputRunes+1),
	} {
		code, _, stderr := runKTB(t, arg)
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
		code, _, stderr := runKTB(t, arg)
		if want := "ktb: " + err.Error() + "\n"; code != 2 || stderr != want {
			t.Errorf("run(%d runes) = %d, stderr %q; want 2 and %q", len([]rune(arg)), code, stderr, want)
		}
	}
}

func TestInvalidFlagDoesNotExposePassword(t *testing.T) {
	code, _, stderr := runKTB(t, "--no-images=https://user:secret@example.test/")
	if code != 2 || stderr == "" || strings.Contains(stderr, "secret") {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
}

// TestRunVersion は、インストーラーが動作確認に使う --version が端末なしで成功することを確かめる。
func TestRunVersion(t *testing.T) {
	code, stdout, _ := runKTB(t, "--version")
	if want := "kt-browser v1.2.3\n"; code != 0 || stdout != want {
		t.Errorf("run(--version) = %d, %q; want 0, %q", code, stdout, want)
	}
}

func TestRunHelpIncludesNoCache(t *testing.T) {
	code, _, stderr := runKTB(t, "--help")
	if code != 0 || !strings.Contains(stderr, "-no-cache") || !strings.Contains(stderr, "-format") {
		t.Errorf("run(--help) = %d, %q", code, stderr)
	}
}

func TestRunStdinArgs(t *testing.T) {
	// -format に未対応の値
	code, _, stderr := runKTBWithStdin(t, []byte("hi"), "-format", "unknown", "-")
	if code != 2 || !strings.Contains(stderr, "未対応の形式") {
		t.Errorf("invalid format: code=%d stderr=%q", code, stderr)
	}
	// -format を "-" なしで指定
	for _, args := range [][]string{{"-format", "md"}, {"-format", "html", "https://example.com"}} {
		code, _, stderr = runKTB(t, args...)
		if code != 2 || !strings.Contains(stderr, "-format") {
			t.Errorf("format without '-': args=%v code=%d stderr=%q", args, code, stderr)
		}
	}
	// サイズ上限を超える標準入力は、端末を開く前に終了コード 1 で拒否する
	tooBig := bytes.Repeat([]byte("a"), int(app.DefaultMaxBodySize)+1)
	code, _, stderr = runKTBWithStdin(t, tooBig, "-")
	if code != 1 || !strings.Contains(stderr, app.ErrTooLarge.Error()) {
		t.Errorf("too large stdin: code=%d stderr=%q", code, stderr)
	}
}

// TestRunDump は、端末のない環境で --dump が本文を標準出力に、エラーを標準エラー出力に分けて出すことを確かめる。
func TestRunDump(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path != "/" {
			w.WriteHeader(http.StatusNotFound)
		}
		fmt.Fprint(w, `<p>本文 <a href="/next">次</a></p>`)
	}))
	defer srv.Close()
	code, stdout, stderr := runKTB(t, "--dump", srv.URL+"/")
	if want := "本文 01次\n\nリンク一覧:\n01 " + srv.URL + "/next\n"; code != 0 || stdout != want || stderr != "" {
		t.Errorf("dump: code=%d stdout=%q stderr=%q; want %q", code, stdout, stderr, want)
	}
	code, stdout, stderr = runKTB(t, "--dump", srv.URL+"/none")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "HTTP 404") {
		t.Errorf("404: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	code, stdout, stderr = runKTBWithStdin(t, []byte("# 題\n\n[名](https://example.com/)"), "--dump", "-format", "md", "-")
	if want := "# 題\n\n01名\n\nリンク一覧:\n01 https://example.com/\n"; code != 0 || stdout != want {
		t.Errorf("stdin: code=%d stdout=%q stderr=%q; want %q", code, stdout, stderr, want)
	}
	for _, args := range [][]string{{"--dump"}, {"--dump", " "}} {
		code, stdout, stderr = runKTB(t, args...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "--dump") {
			t.Errorf("args %q: code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
}

// TestRunContinueArgs は、--continue と開くページの指定を同時に受け付けないことを確かめる。
func TestRunContinueArgs(t *testing.T) {
	for _, arg := range []string{"https://example.com/", "-"} {
		code, stdout, stderr := runKTBWithStdin(t, []byte("hi"), "--continue", arg)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "--continue") {
			t.Errorf("%q: code=%d stdout=%q stderr=%q", arg, code, stdout, stderr)
		}
	}
}
