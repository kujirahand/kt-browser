// ktb は端末で動くテキストブラウザ KTB のエントリポイント。
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"unicode/utf8"

	"github.com/kujirahand/kt-browser/internal/app"
	"github.com/kujirahand/kt-browser/internal/i18n"
)

// docs は起動画面と、そこから開く README。通信できなくても、入れたバージョンの説明を読めるよう埋め込む。
//
//go:embed README.md README-ja.md docs/FrontPage.md docs/FrontPage-ja.md
var docs embed.FS

// version は配布用のビルドで scripts/build-release.sh が -ldflags で埋め込む。
var version string

// versionString は表示用のバージョンを返す。go install で入れたときは version が空なので、
// Go がバイナリに記録したモジュールのバージョンを使う。
func versionString() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

func main() {
	i18n.Set(i18n.Detect())
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("ktb", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	// flag パッケージは -name と --name の両方を受け付けるので、1回の定義で
	// -no-images / --no-images、-h / --help の両方に対応できる。
	noImages := fs.Bool("no-images", false, i18n.T("画像を取得・表示しない（起動後に Ctrl+G で切り替えられる）"))
	continueLast := fs.Bool("continue", false, i18n.T("前回終了したときに開いていたページを開く"))
	noCache := fs.Bool("no-cache", false, i18n.T("キャッシュを使わない"))
	dump := fs.Bool("dump", false, i18n.T("端末の画面を開かず、ページのテキストとリンクの一覧を標準出力に書き出す"))
	format := fs.String("format", "", i18n.T("標準入力（-）の形式（auto / html / markdown / json / feed / text）"))
	showVersion := fs.Bool("version", false, i18n.T("バージョンを表示する"))
	fs.Usage = func() {
		out := fs.Output()
		// インストーラーは kt-browser、手元のビルドは ktb という名前なので、起動された名前を示す
		name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
		fmt.Fprintln(out, i18n.T("使い方: %s [オプション] [URL または検索語句 | -]", name))
		fmt.Fprintln(out)
		fmt.Fprintln(out, i18n.T("オプション:"))
		fs.PrintDefaults()
		fmt.Fprintln(out, "  -h, --help")
		fmt.Fprintln(out, "    \t"+i18n.T("このヘルプを表示する"))
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fs.SetOutput(os.Stderr)
			fs.Usage()
			return 0
		}
		fmt.Fprintln(os.Stderr, "ktb:", i18n.T("オプションが不正です"))
		return 2
	}
	if *showVersion {
		fmt.Println("kt-browser " + versionString())
		return 0
	}
	if fs.NArg() > 1 {
		fmt.Fprintln(os.Stderr, "ktb:", i18n.T("URL は1つだけ指定してください（検索語句に空白を含めるときは引用符で囲んでください）"))
		fs.SetOutput(os.Stderr)
		fs.Usage()
		return 2
	}

	if *continueLast && fs.NArg() > 0 {
		fmt.Fprintln(os.Stderr, "ktb:", i18n.T("--continue は、URL・検索語句・標準入力（-）と同時に指定できません"))
		return 2
	}

	if *format != "" && (fs.NArg() != 1 || fs.Arg(0) != "-") {
		fmt.Fprintln(os.Stderr, "ktb:", i18n.T("-format は標準入力（-）と組み合わせて指定してください"))
		return 2
	}

	if *dump && (fs.NArg() == 0 || strings.TrimSpace(fs.Arg(0)) == "") {
		fmt.Fprintln(os.Stderr, "ktb:", i18n.T("--dump には URL か検索語句、または標準入力（-）を指定してください"))
		return 2
	}

	opts := app.Options{NoImages: *noImages, NoCache: *noCache, Continue: *continueLast, Docs: docs}
	if fs.NArg() == 1 {
		if fs.Arg(0) == "-" {
			inFormat, err := app.ParseInputFormat(*format)
			if err != nil {
				fmt.Fprintf(os.Stderr, "ktb: %v\n", err)
				return 2
			}
			res, err := app.ReadStdin(os.Stdin, inFormat)
			if err != nil {
				fmt.Fprintf(os.Stderr, "ktb: %v\n", err)
				return 1
			}
			opts.Stdin = res
		} else {
			if utf8.RuneCountInString(fs.Arg(0)) > app.MaxInputRunes {
				fmt.Fprintln(os.Stderr, "ktb:", i18n.T("URL は %d 文字までです", app.MaxInputRunes))
				return 2
			}
			var err error
			opts.Start, err = app.ResolveArgument(fs.Arg(0))
			if err != nil {
				fmt.Fprintf(os.Stderr, "ktb: %v\n", err)
				return 2
			}
		}
	}
	if *dump {
		if err := app.Dump(os.Stdout, os.Stderr, opts); err != nil {
			fmt.Fprintf(os.Stderr, "ktb: %v\n", err)
			return 1
		}
		return 0
	}
	if err := app.Run(opts); err != nil {
		fmt.Fprintf(os.Stderr, "ktb: %v\n", err)
		return 1
	}
	return 0
}
